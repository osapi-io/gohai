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

// Package network reports network interfaces, structured per-address
// data (family / prefix / scope / netmask / broadcast), per-interface
// I/O counters, the routing table, and top-level default interface +
// gateway facts (v4 + v6). On Linux we additionally derive the
// canonical encapsulation name from sysfs ARPHRD types and merge
// OpenVZ `venet0:N` aliases under the primary `venet0` interface.
package network

import (
	"context"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// The address families of the facts, as ip and ifconfig name them.
const (
	familyInet  = "inet"
	familyInet6 = "inet6"
)

// encapEthernet is the encapsulation of an Ethernet interface, as Ohai
// names it.
const encapEthernet = "Ethernet"

// The interface flags that Go's net.Flags names, which /sys and ifconfig
// also give.
const (
	flagBroadcast    = "broadcast"
	flagLoopback     = "loopback"
	flagPointToPoint = "pointtopoint"
	flagMulticast    = "multicast"
)

// The words of a tunnel's lines of `ip -d link`, each followed by its
// value.
const (
	keyRemote      = "remote"
	keyLocal       = "local"
	keyEncapLimit  = "encaplimit"
	keyHopLimit    = "hoplimit"
	keyTClass      = "tclass"
	keyFlowlabel   = "flowlabel"
	keyAddrGenMode = "addrgenmode"
	keyNumTxQueues = "numtxqueues"
	keyNumRxQueues = "numrxqueues"
	keyGsoMaxSize  = "gso_max_size"
	keyGsoMaxSegs  = "gso_max_segs"
)

// Info holds network interfaces plus top-level routing + neighbour
// facts.
type Info struct {
	Interfaces            []Interface `json:"interfaces"                        doc:"Each interface of the host, with the gohai extensions."`
	Routes                []Route     `json:"routes,omitempty"                  doc:"All routes: ip route show table main on Linux, netstat -rn on macOS (IPv4 and IPv6)."`
	Neighbours            []Neighbour `json:"neighbours,omitempty"              doc:"The kernel ARP and NDP cache (Linux only, ip neigh)."`
	DefaultInterface      string      `json:"default_interface,omitempty"       doc:"The interface that the default IPv4 route goes out through."`
	DefaultGateway        string      `json:"default_gateway,omitempty"         doc:"The next-hop IPv4 address of the default route."`
	DefaultInet6Interface string      `json:"default_inet6_interface,omitempty" doc:"The interface that the default IPv6 route goes out through."`
	DefaultInet6Gateway   string      `json:"default_inet6_gateway,omitempty"   doc:"The next-hop IPv6 address of the default route."`
}

// Interface describes a single network interface.
type Interface struct {
	Name          string       `json:"name"`
	Number        int          `json:"number,omitempty"` // kernel interface index (Ohai: iface[:number])
	State         string       `json:"state,omitempty"`  // admin state: "up" | "down" (Ohai: iface["state"])
	MTU           int          `json:"mtu"`
	MAC           string       `json:"mac,omitempty"`           // OCSF: network_interface.mac
	Encapsulation string       `json:"encapsulation,omitempty"` // canonical: Ethernet / Loopback / PPP / SLIP / IPIP / 6to4
	Kind          string       `json:"kind,omitempty"`          // linux: ethernet / bridge / bond / wifi / vlan / vxlan / wireguard / tun / loopback / virtual
	Driver        string       `json:"driver,omitempty"`        // sysfs driver name (e1000e, virtio_net, ixgbe, ...)
	Speed         string       `json:"speed,omitempty"`         // link speed string, such as "1000Mb/s"
	Duplex        string       `json:"duplex,omitempty"`        // Full | Half | Unknown!, as ethtool writes it
	Flags         []string     `json:"flags,omitempty"`
	Addresses     []Address    `json:"addresses,omitempty"`
	Routes        []Route      `json:"routes,omitempty"`
	Counters      *Counters    `json:"counters,omitempty"`
	Ethtool       *EthtoolInfo `json:"ethtool,omitempty"`     // linux only, when ethtool binary is on PATH
	VLAN          *VLANInfo    `json:"vlan,omitempty"`        // VLAN tag + protocol + flags (Linux, ip -d link)
	TunnelInfo    *TunnelInfo  `json:"tunnel_info,omitempty"` // ip6tnl / ipip tunnel metadata (Linux, ip -d link)
	XDP           *XDPInfo     `json:"xdp,omitempty"`         // attached XDP program info (Linux, ip -d link)
}

// VLANInfo describes a VLAN sub-interface as reported by `ip -d link`.
// Mirrors Ohai's `iface[:vlan]` Mash. Populated only on Linux for
// interfaces created with the VLAN device type.
type VLANInfo struct {
	ID       string   `json:"id"`                 // 802.1Q tag, decimal
	Protocol string   `json:"protocol,omitempty"` // "802.1Q" / "802.1ad", only on an ip-link line that names its protocol
	Flags    []string `json:"flags,omitempty"`    // REORDER_HDR / GVRP / LOOSE_BINDING
}

// TunnelInfo describes an IP-in-IP / IP6 tunnel as reported by
// `ip -d link` for `ip6tnl` and `ipip` device types. Mirrors Ohai's
// `iface[:tunnel_info]` Mash. All numeric fields stay as strings:
// `ip` prints them as decimals but Ohai never converts.
type TunnelInfo struct {
	Proto       string `json:"proto,omitempty"` // any / ipip6 / ip6ip6
	External    bool   `json:"external,omitempty"`
	Remote      string `json:"remote,omitempty"`
	Local       string `json:"local,omitempty"`
	EncapLimit  string `json:"encaplimit,omitempty"`
	HopLimit    string `json:"hoplimit,omitempty"`
	TClass      string `json:"tclass,omitempty"`
	Flowlabel   string `json:"flowlabel,omitempty"`
	AddrGenMode string `json:"addrgenmode,omitempty"`
	NumTxQueues string `json:"numtxqueues,omitempty"`
	NumRxQueues string `json:"numrxqueues,omitempty"`
	GsoMaxSize  string `json:"gso_max_size,omitempty"`
	GsoMaxSegs  string `json:"gso_max_segs,omitempty"`
}

// XDPInfo carries any attached XDP (eXpress Data Path) programs
// reported on the interface's ip-link block. Mirrors Ohai's
// `iface[:xdp]`.
type XDPInfo struct {
	Attached []XDPProgram `json:"attached,omitempty"`
}

// XDPProgram describes one attached eBPF program.
type XDPProgram struct {
	Mode string `json:"mode"` // xdpdrv / xdpgeneric / xdpoffload / xdpmulti
	ID   string `json:"id"`
	Tag  string `json:"tag,omitempty"`
}

// EthtoolInfo holds data sourced from `ethtool` subcommands per
// interface. Mirrors Ohai's six per-interface ethtool calls:
// driver_info, ring_params, channel_params, coalesce_params,
// offload_params, pause_params.
//
// Populated only on Linux for interfaces whose Encapsulation is
// "Ethernet" (matching Ohai's `iface[:encapsulation] == "Ethernet"`
// gate). Hosts without the ethtool binary leave Ethtool nil. Per-
// subcommand failures are independent: one ethtool subcommand
// erroring out doesn't suppress the others.
type EthtoolInfo struct {
	// DriverInfo mirrors `ethtool -i <iface>` output as a map. Common
	// keys: driver, version, firmware_version, bus_info,
	// supports_statistics, supports_test, supports_eeprom_access,
	// supports_register_dump, supports_priv_flags. Keys are normalized
	// to snake_case (Ohai only replaces spaces; we additionally
	// translate hyphens (`firmware-version` → `firmware_version`)
	// for Go-idiomatic consistency).
	DriverInfo map[string]string `json:"driver_info,omitempty"`

	// RingParams mirrors `ethtool -g <iface>` output. Keys are
	// prefixed with `max_` (from "Pre-set maximums") or `current_`
	// (from "Current hardware settings") then the ethtool field name
	// snake_cased, e.g. `max_rx`, `current_rx_jumbo`, `max_tx`.
	// Values are integers (buffer descriptor counts).
	RingParams map[string]int `json:"ring_params,omitempty"`

	// ChannelParams mirrors `ethtool -l <iface>` output with the
	// same `max_` / `current_` prefix convention. Keys: `rx`, `tx`,
	// `other`, `combined`. Values are integers (queue counts).
	ChannelParams map[string]int `json:"channel_params,omitempty"`

	// CoalesceParams mirrors `ethtool -c <iface>` output: each
	// parameter with an integer value (microseconds, frame counts),
	// such as `rx_usecs` and `tx_max_coalesced_frames`. A parameter
	// that the driver does not support, which ethtool prints as `n/a`,
	// is not in it. The set of parameters changes with the version of
	// ethtool, so it is a map.
	CoalesceParams map[string]int `json:"coalesce_params,omitempty"`

	// AdaptiveCoalesce is the `Adaptive RX: on  TX: off` line of
	// `ethtool -c <iface>`. Ohai puts its two values in the coalesce
	// parameters as strings; here they have their own type, so each
	// parameter of CoalesceParams is an integer.
	AdaptiveCoalesce *AdaptiveCoalesce `json:"adaptive_coalesce,omitempty"`

	// OffloadParams mirrors `ethtool -k <iface>` output. Values are
	// strings ("on" / "off"); Ohai strips the trailing
	// `[fixed]` / `[requested ...]` annotations.
	OffloadParams map[string]string `json:"offload_params,omitempty"`

	// PauseParams mirrors `ethtool -a <iface>` output. Values are
	// booleans: Ohai converts the "on"/"off" strings via
	// `.eql? "on"`. Keys: `autonegotiate`, `rx`, `tx`.
	PauseParams map[string]bool `json:"pause_params,omitempty"`
}

// Neighbour is one entry from the ARP / NDP cache.
type Neighbour struct {
	Address   string `json:"address"`             // IPv4 / IPv6
	Family    string `json:"family"`              // inet | inet6
	MAC       string `json:"mac,omitempty"`       // hardware address
	Interface string `json:"interface,omitempty"` // egress interface
	State     string `json:"state,omitempty"`     // REACHABLE / STALE / DELAY / PROBE / PERMANENT / NOARP
}

// Address represents a single IP bound to an interface, structured
// the way Ohai emits it: family, prefix length, netmask (IPv4),
// broadcast (IPv4), scope.
type Address struct {
	Addr      string `json:"addr"`
	Family    string `json:"family"`              // inet | inet6
	Prefixlen int    `json:"prefixlen"`           // 24, 64, ...
	Netmask   string `json:"netmask,omitempty"`   // IPv4 only
	Broadcast string `json:"broadcast,omitempty"` // IPv4 only
	Scope     string `json:"scope,omitempty"`     // Global | Link | Host | Site
	// Peer is the other end of a point-to-point address, from the peer
	// word of `ip addr`. It is empty for other addresses.
	Peer string `json:"peer,omitempty"`
}

// Route is one entry from the kernel routing table.
type Route struct {
	Destination string `json:"destination"`
	// Type is the route type that `ip route` prints before the
	// destination, such as blackhole, unreachable or prohibit. It is empty
	// for a unicast route, which has none.
	Type      string `json:"type,omitempty"`
	Family    string `json:"family"`
	Gateway   string `json:"gateway,omitempty"`
	Interface string `json:"interface,omitempty"`
	Source    string `json:"source,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Proto     string `json:"proto,omitempty"`
	Metric    int    `json:"metric,omitempty"`
}

// Counters holds I/O counters for one interface.
type Counters struct {
	BytesSent   uint64 `json:"bytes_sent"`
	BytesRecv   uint64 `json:"bytes_recv"`
	PacketsSent uint64 `json:"packets_sent"`
	PacketsRecv uint64 `json:"packets_recv"`
	Errin       uint64 `json:"errin,omitempty"`
	Errout      uint64 `json:"errout,omitempty"`
	Dropin      uint64 `json:"dropin,omitempty"`
	Dropout     uint64 `json:"dropout,omitempty"`
}

// Key is the network collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"network",
	collector.CategoryNetwork,
	collect,
	collector.ContentReads(contentReads),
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

// goFlags are the interface flags that gopsutil gave, as Go's net.Flags
// names them, in its order.
var goFlags = []string{"up", flagBroadcast, flagLoopback, flagPointToPoint, flagMulticast}

// orderFlags is the flags of set that Go names, in Go's order.
func orderFlags(
	set map[string]bool,
) []string {
	var out []string
	for _, f := range goFlags {
		if set[f] {
			out = append(out, f)
		}
	}

	return out
}

// parseUints is each of fields as a decimal number, or false when one of
// them is not a number.
func parseUints(
	fields []string,
) ([]uint64, bool) {
	n := make([]uint64, len(fields))
	for i, f := range fields {
		v, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			return nil, false
		}
		n[i] = v
	}

	return n, true
}

// withPrefix is cidr with a prefix: a host prefix when it has none, as
// a point-to-point address prints.
func withPrefix(
	cidr string,
) string {
	if strings.Contains(cidr, "/") {
		return cidr
	}
	if strings.Contains(cidr, ":") {
		return cidr + "/128"
	}

	return cidr + "/32"
}

// parseAddress turns a CIDR string into a structured Address.
// Each source gives `<ip>/<prefix>`; non-parseable input
// (defensive) returns ok=false and is skipped by the caller.
func parseAddress(
	cidr string,
) (Address, bool) {
	ip, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return Address{}, false
	}
	ones, _ := ipnet.Mask.Size()
	addr := Address{Addr: ip.String(), Prefixlen: ones}
	if v4 := ip.To4(); v4 != nil {
		addr.Family = familyInet
		addr.Netmask = net.IP(net.CIDRMask(ones, 32)).String()
		addr.Broadcast = ipv4Broadcast(v4, ones)
	} else {
		addr.Family = familyInet6
	}
	addr.Scope = scopeOf(ip)
	return addr, true
}

// ipv4Broadcast computes the broadcast address for the given IPv4 +
// prefix length.
func ipv4Broadcast(
	ip net.IP,
	prefixlen int,
) string {
	mask := net.CIDRMask(prefixlen, 32)
	bcast := make(net.IP, 4)
	for i := 0; i < 4; i++ {
		bcast[i] = ip[i] | ^mask[i]
	}
	return bcast.String()
}

// scopeOf classifies an IP into Ohai's title-cased scope buckets.
// Multicast classifications are intentionally collapsed into the
// nearest single answer. Ohai uses Global for routable, Link for
// link-local-anything, Host for loopback. We don't emit Site (no
// caller needs IPv6 site-local distinction in 2026).
func scopeOf(
	ip net.IP,
) string {
	switch {
	case ip.IsLoopback():
		return "Host"
	case ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast():
		return "Link"
	}
	return "Global"
}

// parseEthtoolDriverInfo turns `ethtool -i <iface>` output into the
// DriverInfo map. Mirrors Ohai's ethernet_driver_info parse: split
// each line on `<key>: <value>`, normalize the key to snake_case
// (Ohai replaces only spaces; we additionally replace hyphens since
// real ethtool keys like `firmware-version` and `bus-info` would
// otherwise pollute Go consumers with non-idiomatic identifiers).
//
// Empty lines and lines without a colon are skipped. Trailing
// whitespace on values is trimmed (matches Ohai's `.chomp`).
func parseEthtoolDriverInfo(
	raw []byte,
) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		key = strings.ToLower(key)
		key = strings.ReplaceAll(key, " ", "_")
		key = strings.ReplaceAll(key, "-", "_")
		out[key] = strings.TrimSpace(val)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseEthtoolSectionedInts parses ethtool subcommand output that
// has two sections, "Pre-set maximums:" and "Current hardware
// settings:", into a flat map keyed `max_<field>` / `current_<field>`
// with integer values. Used for both ring_params (`ethtool -g`) and
// channel_params (`ethtool -l`); Ohai's ethernet_ring_parameters and
// ethernet_channel_parameters share this exact shape.
//
// headerPrefix is the per-iface header line ethtool prints first
// ("Ring parameters for" / "Channel parameters for") which we skip.
func parseEthtoolSectionedInts(
	raw []byte,
	headerPrefix string,
) map[string]int {
	out := map[string]int{}
	section := ""
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, headerPrefix) {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "Pre-set maximums"):
			section = "max"
			continue
		case strings.HasPrefix(trimmed, "Current hardware settings"):
			section = "current"
			continue
		}
		if section == "" {
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}
		n, err := strconv.Atoi(val)
		if err != nil {
			continue
		}
		out[section+"_"+ethtoolKey(key)] = n
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// AdaptiveCoalesce is whether the driver of an interface moderates the
// interrupts of each direction itself, from the `Adaptive RX: on  TX:
// off` line of `ethtool -c <iface>`: "on", "off", or "n/a" for a driver
// that does not support it.
type AdaptiveCoalesce struct {
	RX string `json:"rx"`
	TX string `json:"tx"`
}

// parseEthtoolCoalesceParams parses `ethtool -c <iface>` output. The
// `Adaptive RX: on  TX: off` line gives adaptive; every other line is a
// `key: value` pair whose value is parsed as an integer, as Ohai's
// ethernet_coalesce_parameters does. Each is nil when the output has
// none.
func parseEthtoolCoalesceParams(
	raw []byte,
) (map[string]int, *AdaptiveCoalesce) {
	out := map[string]int{}
	var adaptive *AdaptiveCoalesce
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "Coalesce parameters for") {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "Adaptive") {
			rx, tx, ok := parseAdaptiveLine(trimmed)
			if ok {
				adaptive = &AdaptiveCoalesce{RX: rx, TX: tx}
			}
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}
		n, err := strconv.Atoi(val)
		if err != nil {
			continue
		}
		out[ethtoolKey(key)] = n
	}
	if len(out) == 0 {
		return nil, adaptive
	}
	return out, adaptive
}

// parseAdaptiveLine pulls the two on/off tokens out of an ethtool
// "Adaptive RX: on  TX: off" line. Returns ok=false when the shape
// doesn't match (so the caller skips a malformed line cleanly).
func parseAdaptiveLine(
	line string,
) (rx, tx string, ok bool) {
	rest := strings.TrimSpace(strings.TrimPrefix(line, "Adaptive"))
	rxRaw, txPart, ok := strings.Cut(rest, "TX:")
	if !ok {
		return "", "", false
	}
	_, rxVal, ok := strings.Cut(rxRaw, ":")
	if !ok {
		return "", "", false
	}
	return strings.TrimSpace(rxVal), strings.TrimSpace(txPart), true
}

// parseEthtoolOffloadParams parses `ethtool -k <iface>` output. Each
// non-header line is `feature: state[ annotation]`. Ohai lowercases
// the value and strips bracketed annotations like `[fixed]` or
// `[requested on]`. We mirror that exactly: the canonical state
// (`on` / `off`) is what consumers want; the annotation is noise.
func parseEthtoolOffloadParams(
	raw []byte,
) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "Features for") {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		val = strings.ToLower(strings.TrimSpace(val))
		if i := strings.Index(val, "["); i >= 0 {
			val = strings.TrimSpace(val[:i])
		}
		if val == "" {
			continue
		}
		out[ethtoolKey(key)] = val
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseEthtoolPauseParams parses `ethtool -a <iface>` output. Values
// are booleans, from Ohai's `.eql? "on"` truthy-check, lowercased.
func parseEthtoolPauseParams(
	raw []byte,
) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "Pause parameters for") {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}
		out[ethtoolKey(key)] = strings.EqualFold(val, "on")
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ethtoolKey normalizes an ethtool field label to snake_case by
// lowercasing and replacing both spaces and hyphens with underscores.
// Same convention as parseEthtoolDriverInfo.
func ethtoolKey(
	k string,
) string {
	k = strings.TrimSpace(strings.ToLower(k))
	k = strings.ReplaceAll(k, " ", "_")
	k = strings.ReplaceAll(k, "-", "_")
	return k
}

// ipLinkHeaderRE matches the iface header line from `ip -d link`:
//
//	2: eth0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 ...
//
// Captures the interface index and name. Mirrors Ohai's
// IPROUTE_INT_REGEX.
var ipLinkHeaderRE = pattern.New(`^(\d+):\s+([^@:\s]+)`)

// vlanIDOnlyRE, vlanProtocolIDRE and vlanFlagsRE match the vlan line of
// `ip -d link`: the tag alone, the tag with its protocol, and the flags.
var (
	vlanIDOnlyRE     = pattern.New(`vlan id (\d+)`)
	vlanProtocolIDRE = pattern.New(`vlan protocol ([\w.]+) id (\d+)`)
	vlanFlagsRE      = pattern.New(`(REORDER_HDR|GVRP|LOOSE_BINDING)`)
)

// xdpHeaderRE picks the per-interface XDP mode token from the
// interface header line (`... mtu 1500 xdp qdisc ...`); xdpAttachedRE
// pulls each attached program's id + tag from the `prog/<mode>` lines.
var (
	xdpHeaderRE   = pattern.New(`\s(xdp|xdpgeneric|xdpoffload|xdpmulti)\s`)
	xdpAttachedRE = pattern.New(`prog/(\w+) id (\d+) tag (\w+)`)
)

// tunnelHeaderRE matches the tunnel-type qualifier `ip` prints inside
// the iface block (after the header line). Captures the tunnel kind
// (ip6tnl / ipip).
var tunnelHeaderRE = pattern.New(`^\s+(ip6tnl|ipip)\b`)

// tunnelKVKeys is the set of `<word> <value>` keys Ohai pulls out of
// the tunnel info line. Stored as a set for fast membership checks
// inside parseIPLinkOutput.
var tunnelKVKeys = map[string]struct{}{
	keyRemote:      {},
	keyLocal:       {},
	keyEncapLimit:  {},
	keyHopLimit:    {},
	keyTClass:      {},
	keyFlowlabel:   {},
	keyAddrGenMode: {},
	keyNumTxQueues: {},
	keyNumRxQueues: {},
	keyGsoMaxSize:  {},
	keyGsoMaxSegs:  {},
}

// tunnelProtoValues are the bare-word `proto` values ip emits.
var tunnelProtoValues = map[string]struct{}{
	"any":    {},
	"ipip6":  {},
	"ip6ip6": {},
}

// ipLinkAnnotations is what parseIPLinkOutput reads for one interface:
// its vlan, tunnel and XDP details. Each is nil when the output has none.
type ipLinkAnnotations struct {
	VLAN       *VLANInfo
	TunnelInfo *TunnelInfo
	XDP        *XDPInfo
}

// parseIPLinkOutput walks `ip -d link` output and produces a
// per-interface annotation map. Tracks the "current interface" across
// lines (each interface is a header line followed by indented
// continuation lines) and dispatches each continuation to the vlan /
// tunnel / xdp branch when its line shape matches. Mirrors Ohai's
// link_statistics state machine, scoped to the three signals the
// ethtool family doesn't already cover.
//
// Per Ohai-parity observations:
//
//   - vlan flags come from a `vlan id N` line whose tail may carry
//     REORDER_HDR / GVRP / LOOSE_BINDING tokens.
//   - tunnel_info lines come from `ip -d link` only for ip6tnl/ipip
//     device types (other tunnel kinds, such as gre and vxlan, are not in
//     scope; Ohai doesn't parse them either).
//   - xdp shows a header line announcing the mode (xdp /
//     xdpgeneric / xdpoffload / xdpmulti) and one or more `prog/<m>
//     id N tag X` continuation lines per attached program. The bare
//     `xdp` mode token is normalized to `xdpdrv` when used as the
//     attached mode (matches Ohai's "keeping mode as xdpdrv" rule).
func parseIPLinkOutput(
	raw []byte,
) map[string]*ipLinkAnnotations {
	out := map[string]*ipLinkAnnotations{}
	// linkAttrs holds, for each interface, the link attributes that some
	// iproute2 versions print on a line of their own in the block, not
	// on the tunnel line: addrgenmode, numtxqueues and the like.
	linkAttrs := map[string]*TunnelInfo{}
	var currentName string
	var xdpMode string
	for _, line := range strings.Split(string(raw), "\n") {
		if m := ipLinkHeaderRE.FindStringSubmatch(line); m != nil {
			currentName = m[2]
			xdpMode = ""
			// iproute2 prints the XDP mode token on the header line,
			// before the prog lines that use it.
			if xdpHeaderRE.MatchString(line) {
				ann := &ipLinkAnnotations{}
				out[currentName] = ann
				parseXDPLine(line, ann, &xdpMode)
			}
			continue
		}
		if currentName == "" {
			continue
		}
		ann := out[currentName]
		if ann == nil {
			ann = &ipLinkAnnotations{}
			out[currentName] = ann
		}

		// The attributes can span more than one line, so each line adds
		// the ones it has and keeps the ones an earlier line gave.
		if attrs := parseLinkAttrs(line); attrs != nil {
			if prev := linkAttrs[currentName]; prev != nil {
				mergeLinkAttrs(prev, attrs)
			} else {
				linkAttrs[currentName] = attrs
			}
		}
		switch {
		case tunnelHeaderRE.MatchString(line):
			ann.TunnelInfo = parseTunnelLine(line)
		case strings.Contains(line, "vlan id ") ||
			strings.Contains(line, "vlan protocol "):
			ann.VLAN = parseVLANLine(line)
		case strings.Contains(line, "xdp"):
			parseXDPLine(line, ann, &xdpMode)
		}
	}
	for name, ann := range out {
		if ann.TunnelInfo != nil && linkAttrs[name] != nil {
			mergeLinkAttrs(ann.TunnelInfo, linkAttrs[name])
		}
	}
	// Drop interfaces with no annotations so callers can range over a
	// dense map instead of probing nil sub-fields.
	for name, ann := range out {
		if ann.VLAN == nil && ann.TunnelInfo == nil && ann.XDP == nil {
			delete(out, name)
		}
	}
	return out
}

// parseVLANLine extracts the VLAN id, protocol qualifier (when
// present), and flag set. Returns nil only when neither match
// regex fires (caller already gated on substring presence).
func parseVLANLine(
	line string,
) *VLANInfo {
	v := &VLANInfo{}
	if m := vlanProtocolIDRE.FindStringSubmatch(line); m != nil {
		v.Protocol = m[1]
		v.ID = m[2]
	} else if m := vlanIDOnlyRE.FindStringSubmatch(line); m != nil {
		v.ID = m[1]
	}
	if v.ID == "" {
		return nil
	}
	flags := vlanFlagsRE.FindAllString(line, -1)
	if len(flags) > 0 {
		seen := map[string]bool{}
		for _, f := range flags {
			if !seen[f] {
				seen[f] = true
				v.Flags = append(v.Flags, f)
			}
		}
	}
	return v
}

// parseTunnelLine walks the whitespace-tokenized words of an ip6tnl /
// ipip continuation line, picking out the keys Ohai recognises.
// Bareword tokens that match tunnelProtoValues become Proto;
// `external` becomes External=true; anything in tunnelKVKeys takes
// the next token as its value.
func parseTunnelLine(
	line string,
) *TunnelInfo {
	t := &TunnelInfo{}
	words := strings.Fields(line)
	for i, w := range words {
		if w == "external" {
			t.External = true
			continue
		}
		if _, ok := tunnelProtoValues[w]; ok {
			t.Proto = w
			continue
		}
		if _, ok := tunnelKVKeys[w]; !ok {
			continue
		}
		if i+1 >= len(words) {
			continue
		}
		val := words[i+1]
		switch w {
		case keyRemote:
			t.Remote = val
		case keyLocal:
			t.Local = val
		case keyEncapLimit:
			t.EncapLimit = val
		case keyHopLimit:
			t.HopLimit = val
		case keyTClass:
			t.TClass = val
		case keyFlowlabel:
			t.Flowlabel = val
		case keyAddrGenMode:
			t.AddrGenMode = val
		case keyNumTxQueues:
			t.NumTxQueues = val
		case keyNumRxQueues:
			t.NumRxQueues = val
		case keyGsoMaxSize:
			t.GsoMaxSize = val
		case keyGsoMaxSegs:
			t.GsoMaxSegs = val
		}
	}
	if *t == (TunnelInfo{}) {
		return nil
	}
	return t
}

// linkAttrKeys are the link attributes of a tunnel's block that iproute2
// prints on the tunnel line in some versions and on a line of their own
// in others.
var linkAttrKeys = []string{
	keyAddrGenMode, keyNumTxQueues, keyNumRxQueues, keyGsoMaxSize, keyGsoMaxSegs,
}

// parseLinkAttrs reads the link attributes of linkAttrKeys from any line
// of an interface's block, or returns nil when the line has none.
func parseLinkAttrs(
	line string,
) *TunnelInfo {
	words := strings.Fields(line)
	found := false
	t := &TunnelInfo{}
	for i, w := range words {
		if !slices.Contains(linkAttrKeys, w) || i+1 >= len(words) {
			continue
		}
		found = true
		val := words[i+1]
		switch w {
		case keyAddrGenMode:
			t.AddrGenMode = val
		case keyNumTxQueues:
			t.NumTxQueues = val
		case keyNumRxQueues:
			t.NumRxQueues = val
		case keyGsoMaxSize:
			t.GsoMaxSize = val
		case keyGsoMaxSegs:
			t.GsoMaxSegs = val
		}
	}
	if !found {
		return nil
	}
	return t
}

// mergeLinkAttrs sets each link attribute of t that the tunnel line did
// not give from attrs, read elsewhere in the interface's block.
func mergeLinkAttrs(
	t *TunnelInfo,
	attrs *TunnelInfo,
) {
	for _, f := range []struct{ dst, src *string }{
		{&t.AddrGenMode, &attrs.AddrGenMode},
		{&t.NumTxQueues, &attrs.NumTxQueues},
		{&t.NumRxQueues, &attrs.NumRxQueues},
		{&t.GsoMaxSize, &attrs.GsoMaxSize},
		{&t.GsoMaxSegs, &attrs.GsoMaxSegs},
	} {
		if *f.dst == "" {
			*f.dst = *f.src
		}
	}
}

// parseXDPLine handles the two XDP line shapes: a mode-announcing
// header and one or more `prog/<mode> id N tag X` attached-program
// lines. xdpMode carries the interface's mode across the lines of an
// XDP block (the prog line uses the bare
// `xdp` token to mean "use the announced mode", as in Ohai's
// "keeping mode as xdpdrv" comment).
func parseXDPLine(
	line string,
	ann *ipLinkAnnotations,
	xdpMode *string,
) {
	if m := xdpHeaderRE.FindStringSubmatch(line); m != nil {
		mode := m[1]
		if mode == "xdp" {
			mode = "xdpdrv"
		}
		*xdpMode = mode
		if ann.XDP == nil {
			ann.XDP = &XDPInfo{}
		}
	}
	if m := xdpAttachedRE.FindStringSubmatch(line); m != nil {
		mode := m[1]
		if mode == "xdp" {
			mode = *xdpMode
		}
		if ann.XDP == nil {
			ann.XDP = &XDPInfo{}
		}
		ann.XDP.Attached = append(ann.XDP.Attached, XDPProgram{
			Mode: mode,
			ID:   m[2],
			Tag:  m[3],
		})
	}
}

// stateFromFlags returns the admin state label (`"up"` / `"down"`)
// mirroring Ohai's `iface["state"]` (which reads from `ip link show`).
// The flags are lower case, so a simple membership check is
// enough; absence means the kernel has the interface admin-down.
func stateFromFlags(
	flags []string,
) string {
	for _, f := range flags {
		if strings.EqualFold(f, "up") {
			return "up"
		}
	}
	return "down"
}

// arphrdEncapsulation maps the ARPHRD_* integer (read from
// /sys/class/net/<iface>/type) to Ohai's canonical encapsulation
// name.
//
// Source: https://github.com/torvalds/linux/blob/master/include/uapi/linux/if_arp.h
var arphrdEncapsulation = map[int]string{
	1:   encapEthernet, // ARPHRD_ETHER
	256: "SLIP",        // ARPHRD_SLIP
	257: "VJSLIP",      // ARPHRD_CSLIP
	512: "PPP",         // ARPHRD_PPP
	768: "IPIP",        // ARPHRD_TUNNEL
	772: "Loopback",    // ARPHRD_LOOPBACK
	776: "6to4",        // ARPHRD_SIT
}

// isOpenVZAlias returns the base of name and true when name looks like
// `<base>:<n>`, the venet0 alias pattern OpenVZ guests use, and "" and
// false when it does not.
func isOpenVZAlias(
	name string,
) (string, bool) {
	if i := strings.Index(name, ":"); i > 0 {
		if _, err := strconv.Atoi(name[i+1:]); err == nil {
			return name[:i], true
		}
	}
	return "", false
}

// nicStat captures the per-interface link-layer fields we surface on
// `Interface.{Driver, Speed, Duplex}`. Speed is a string, such as
// "1000Mb/s", so it keeps its unit and an "Unknown!" value.
type nicStat struct {
	Driver string
	Speed  string
	Duplex string
}

// readNIC is the link speed and duplex of the interface name, from
// /sys/class/net, written as ethtool writes them: "1000Mb/s" and "Full".
// A link that is down, or a virtual interface, has neither file or a
// negative speed, and gets "Unknown!".
func readNIC(
	fs avfs.VFS,
	name string,
) nicStat {
	var st nicStat
	if b, err := fs.ReadFile("/sys/class/net/" + name + "/speed"); err == nil {
		st.Speed = "Unknown!"
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 {
			st.Speed = strconv.Itoa(n) + "Mb/s"
		}
	}
	if b, err := fs.ReadFile("/sys/class/net/" + name + "/duplex"); err == nil {
		switch d := strings.TrimSpace(string(b)); d {
		case "full", "half":
			st.Duplex = strings.ToUpper(d[:1]) + d[1:]
		default:
			st.Duplex = "Unknown!"
		}
	}

	return st
}

// parseIPNeigh is the neighbours of `ip neigh show`: "10.0.0.1 dev eth0
// lladdr aa:bb:cc:dd:ee:ff REACHABLE", the state last.
func parseIPNeigh(
	out []byte,
) []Neighbour {
	entries := []Neighbour{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		ip := net.ParseIP(f[0])
		if ip == nil {
			continue
		}
		n := Neighbour{Address: ip.String(), Family: familyInet6, State: f[len(f)-1]}
		if ip.To4() != nil {
			n.Family = familyInet
		}
		for i := 1; i+1 < len(f); i++ {
			switch f[i] {
			case "dev":
				n.Interface = f[i+1]
			case "lladdr":
				n.MAC = f[i+1]
			}
		}
		entries = append(entries, n)
	}

	return entries
}

// contentReads are the reads of the variant for platform on a host with
// content, past what it reads on the empty host.
func contentReads(
	platform string,
) collector.Reads {
	if platform == family.Darwin {
		return collector.Reads{}
	}

	return linuxContentReads()
}
