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

// Package hostname collects the short hostname, fully qualified domain
// name, DNS domain, and machine name (the output of `hostname`). Mirrors
// Ohai's `hostname -s` + `hostname` + DNS-canonicalization methodology; FQDN
// canonicalization tolerates transient resolver failures by retrying
// the forward+reverse DNS chain up to three times before falling back
// to the short hostname.
package hostname

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// resolverRetries is how often the FQDN lookups are tried, and
// resolverBackoff how far apart.
const (
	resolverRetries = 3
	resolverBackoff = 100 * time.Millisecond
)

// kernelHostname is the name the kernel holds, on Linux.
const kernelHostname = "/proc/sys/kernel/hostname"

// readShortHostname is the kernel's hostname up to its first dot, the
// fallback when `hostname -s` fails.
func readShortHostname(
	fs avfs.VFS,
) (string, error) {
	b, err := fs.ReadFile(kernelHostname)
	if err != nil {
		return "", fmt.Errorf("no hostname: hostname -s failed, and %w", err)
	}
	short, _, _ := strings.Cut(strings.TrimSpace(string(b)), ".")

	return short, nil
}

// Info holds hostname identification data.
type Info struct {
	Name        string `json:"name"                   doc:"The short hostname, for example web01."`                                                                                // short hostname (OCSF: device.hostname, with the leaf that matches the collector name removed)
	MachineName string `json:"machine_name,omitempty" doc:"The output of hostname with no arguments. It is not the macOS ComputerName. On Linux, it is usually the same as name."` // raw `hostname` output (macOS: kern.hostname, not ComputerName)
	FQDN        string `json:"fqdn,omitempty"         doc:"The canonical FQDN. If DNS canonicalization fails on all tries, this is the short hostname."`                           // fully qualified (e.g., "web01.example.com")
	Domain      string `json:"domain,omitempty"       doc:"The DNS domain: all text after the first dot of the FQDN. Empty if the FQDN is the same as name."`                      // domain portion (e.g., "example.com")
}

// Key is the hostname collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"hostname",
	collector.CategorySystem,
	collect,
	collector.Unprivileged(),
)

// collect reads the fact with the variant for the family of src, which reads
// the host through src: its filesystem, its commands and its clock.
func collect(
	ctx context.Context,
	src source.Sources,
	prior collector.FactReader,
) (*Info, error) {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src).Collect(ctx, prior)
	}

	return wire.Wire(newLinux(), src).Collect(ctx, prior)
}

// collectWithExec is the shared Collect body. Linux and Darwin run
// the exact same commands (`hostname -s` for the short name,
// `hostname` for the machine name), matching Ohai's linux and darwin
// branches.
func collectWithExec(
	ctx context.Context,
	exec source.Runner,
	fs avfs.VFS,
	resolver source.Resolver,
) (*Info, error) {
	short, shortOK := "", false
	machine, machineOK := "", false

	out, err := runHostname(ctx, exec, "-s")
	if err != nil {
		return nil, err
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		short, shortOK = trimmed, true
	}
	out, err = runHostname(ctx, exec)
	if err != nil {
		return nil, err
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		machine, machineOK = trimmed, true
	}

	if !shortOK {
		kernelShort, err := readShortHostname(fs)
		if err != nil {
			return nil, err
		}
		short = kernelShort
	}
	if !machineOK {
		machine = short
	}

	info := &Info{Name: short, MachineName: machine}
	info.FQDN, info.Domain = canonicalFQDN(ctx, resolver, short)
	return info, nil
}

// runHostname runs hostname with args. A hostname that is not on the
// PATH gives no output and no error, so the collector falls back to the
// kernel's name. Any other failure, such as a cancelled context, is an
// error.
func runHostname(
	ctx context.Context,
	exec source.Runner,
	args ...string,
) ([]byte, error) {
	out, err := exec.Execute(ctx, "hostname", args...)
	if collector.Absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("hostname %s: %w", strings.Join(args, " "), err)
	}

	return out, nil
}

// canonicalFQDN resolves short hostname → IP → PTR (reverse DNS) to
// find the canonical FQDN. Retries the chain up to resolverRetries
// times with resolverBackoff between attempts to ride over transient
// resolver blips (split-horizon resolvers, systemd-resolved startup
// races). Retries only run on transient failures. A definitive
// "no such host" (net.DNSError.IsNotFound) or an empty answer stops
// the loop immediately. This matters on hosts without a PTR record
// (laptops, minimal containers) where the full retry budget used to
// add ~200ms of pure sleep. On final failure returns the short name
// as FQDN and empty domain, matching Ohai's
// canonicalize_hostname_with_retries behaviour.
func canonicalFQDN(
	ctx context.Context,
	resolver source.Resolver,
	short string,
) (fqdn, domain string) {
	if short == "" || resolver == nil {
		return "", ""
	}
	for attempt := 0; attempt < resolverRetries; attempt++ {
		if attempt > 0 {
			// A cancelled lookup is not a failure to retry: stop at once.
			select {
			case <-ctx.Done():
				return short, ""
			case <-time.After(resolverBackoff):
			}
		}
		ips, err := resolver.LookupHost(ctx, short)
		if err != nil {
			if isDNSNotFound(err) {
				break
			}
			continue
		}
		if len(ips) == 0 {
			break
		}
		names, err := resolver.LookupAddr(ctx, ips[0])
		if err != nil {
			if isDNSNotFound(err) {
				break
			}
			continue
		}
		if len(names) == 0 {
			break
		}
		fqdn = strings.TrimSuffix(names[0], ".")
		if i := strings.Index(fqdn, "."); i >= 0 {
			domain = fqdn[i+1:]
		}
		return fqdn, domain
	}
	return short, ""
}

// isDNSNotFound reports whether err is a definitive DNS "no such host"
// answer. Used by canonicalFQDN to short-circuit the retry loop on
// failures that won't resolve on a second attempt. Transient errors
// (timeouts, IO errors) still drive a retry.
func isDNSNotFound(
	err error,
) bool {
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}
