// Copyright (c) 2026 John Dewey

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:

// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.

// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package dns

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// resolvectlDNS is the resolvectl subcommand that lists the DNS servers.
const resolvectlDNS = "dns"

// nmcliShow are the arguments of nmcli that give the servers and domains of
// each device, one `FIELD[n]:value` on a line.
var nmcliShow = []string{
	"-t",
	"-f",
	"GENERAL.DEVICE,IP4.DNS,IP6.DNS,IP4.DOMAIN,IP6.DOMAIN",
	"device",
	"show",
}

// nmNotRunning is the exit status of nmcli when NetworkManager does not run.
const nmNotRunning = 8

// linux reads /etc/resolv.conf through FS, and each link's servers and
// domains: from `resolvectl dns` and `resolvectl domain` when
// systemd-resolved runs, or from nmcli when only NetworkManager runs.
type linux struct {
	base

	FS   avfs.VFS
	Exec source.Runner
}

// newLinux returns a Linux variant that reads the host.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm(), Exec: source.Commands()}
}

// resolvedRuntimeDir is the runtime directory of systemd-resolved,
// which exists only while the service runs.
const resolvedRuntimeDir = "/run/systemd/resolve"

// resolvectlLinkRE is a link line of resolvectl: "Link 2 (eth0): 10.0.0.1".
var resolvectlLinkRE = pattern.New(`^Link \d+ \(([^)]+)\):(.*)$`)

// resolvectlGlobalRE is resolvectl's line for the resolver of no link:
// "Global: 1.1.1.1".
var resolvectlGlobalRE = pattern.New(`^Global:(.*)$`)

// ContentReads is the read of NetworkManager, which a host with
// systemd-resolved does not need.
func (l *linux) ContentReads(
	string,
) collector.Reads {
	return collector.Reads{Commands: []string{"nmcli " + strings.Join(nmcliShow, " ")}}
}

// Collect returns the dns Info.
func (l *linux) Collect(
	ctx context.Context,
	_ collector.PriorResults,
) (any, error) {
	info, err := readResolvConf(l.FS)
	if err != nil {
		return nil, err
	}
	// resolvectl answers only while systemd-resolved runs, and the
	// service's runtime directory exists only then. Without it, only
	// NetworkManager can know the resolvers of each link.
	if _, err := l.FS.Stat(resolvedRuntimeDir); err != nil {
		if collector.Absent(err) {
			return l.networkManager(ctx, info)
		}

		// The resolv.conf facts are kept, so the status is partial.
		return info, fmt.Errorf("stat %s: %w", resolvedRuntimeDir, err)
	}
	for _, kind := range []string{resolvectlDNS, "domain"} {
		out, err := l.Exec.Execute(ctx, "resolvectl", kind)
		if collector.Absent(err) {
			return l.networkManager(ctx, info)
		}
		if err != nil && collector.Cancelled(ctx, err) {
			return nil, fmt.Errorf("read resolvectl %s: %w", kind, err)
		}
		if err != nil {
			// resolvectl can fail while the runtime directory is left
			// from a stopped resolved. The facts read so far are kept,
			// so the status is partial.
			return info, fmt.Errorf("read resolvectl %s: %w", kind, err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if m := resolvectlGlobalRE.FindStringSubmatch(line); m != nil {
				values := strings.Fields(m[1])
				if len(values) == 0 {
					continue
				}
				if info.Global == nil {
					info.Global = &Resolver{}
				}
				if kind == resolvectlDNS {
					info.Global.Nameservers = append(
						info.Global.Nameservers,
						serverAddrs(values)...)
				} else {
					info.Global.Domains = append(info.Global.Domains, values...)
				}
				continue
			}
			m := resolvectlLinkRE.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			values := strings.Fields(m[2])
			if kind == resolvectlDNS {
				setResolver(info, m[1], serverAddrs(values), nil)
			} else {
				setResolver(info, m[1], nil, values)
			}
		}
	}

	return info, nil
}

// networkManager adds the servers and domains of each device that
// NetworkManager knows to info. A host with no nmcli, or where NetworkManager
// does not run, has no per-link resolvers, which is not a failed read.
func (l *linux) networkManager(
	ctx context.Context,
	info *Info,
) (any, error) {
	out, err := l.Exec.Execute(ctx, "nmcli", nmcliShow...)
	var status interface{ ExitCode() int }
	if collector.Absent(err) || (errors.As(err, &status) && status.ExitCode() == nmNotRunning) {
		return info, nil
	}
	if err != nil && collector.Cancelled(ctx, err) {
		return nil, fmt.Errorf("read nmcli device show: %w", err)
	}
	if err != nil {
		// The resolv.conf facts are kept, so the status is partial.
		return info, fmt.Errorf("read nmcli device show: %w", err)
	}

	device := ""
	for _, line := range strings.Split(string(out), "\n") {
		field, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		field, _, _ = strings.Cut(field, "[")
		switch {
		case value == "":
		case field == "GENERAL.DEVICE":
			device = value
		case strings.HasSuffix(field, ".DNS"):
			setResolver(info, device, serverAddrs([]string{value}), nil)
		// The IPv4 and the IPv6 config of a device can have the same domain.
		case !slices.Contains(info.Interfaces[device].Domains, value):
			setResolver(info, device, nil, []string{value})
		}
	}

	return info, nil
}

// serverAddrs gives the address of each server: without its
// "%eth0" zone, its "#name" TLS server name or its port, as in
// "1.1.1.1:853#cloudflare-dns.com" or "[2606:4700::1111]:853".
func serverAddrs(
	values []string,
) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		v, _, _ = strings.Cut(v, "#")
		if strings.HasPrefix(v, "[") {
			if end := strings.Index(v, "]"); end > 0 {
				v = v[1:end]
			}
		} else if strings.Count(v, ":") == 1 {
			v, _, _ = strings.Cut(v, ":")
		}
		v, _, _ = strings.Cut(v, "%")
		out = append(out, v)
	}

	return out
}
