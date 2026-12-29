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

// Package gohai is the public SDK for collecting system facts.
package gohai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/alibaba"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/apparmor"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/azure"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/blockdevice"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cacertificates"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cgroup"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/command"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cpu"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/digitalocean"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/disk"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dns"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/docker"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ec2"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/filesystem"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/fips"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/gce"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/gpu"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/grub2"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hardware"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostname"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostnamectl"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/initd"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/interrupts"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ipc"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/kernel"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/kernelmodules"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/languages"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/libvirt"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/linode"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/livepatch"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/load"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/lsb"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/machineid"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/mdadm"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/memory"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/network"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/oci"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/openstack"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/osrelease"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/packagemgr"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/packages"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/pci"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/platform"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/process"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/rootgroup"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/rpm"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/scaleway"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/scsi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/selinux"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/services"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/sessions"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/shard"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/shells"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ssh"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/sysconf"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/sysctl"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/systemdpaths"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/tc"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/timezone"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/uptime"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/users"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/virtualbox"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/virtualization"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/vmware"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/zpools"
)

// Facts holds the result of a collection run. Each collector populates its
// own typed field; disabled or failed collectors leave their field nil.
// Facts round-trips through JSON cleanly: marshaled output can be
// unmarshaled back into a Facts value without losing type information.
type Facts struct {
	Platform       *platform.Info       `json:"platform,omitempty"`
	Hostname       *hostname.Info       `json:"hostname,omitempty"`
	Kernel         *kernel.Info         `json:"kernel,omitempty"`
	KernelModules  *kernelmodules.Info  `json:"kernel_modules,omitempty"`
	Uptime         *uptime.Info         `json:"uptime,omitempty"`
	Virtualization *virtualization.Info `json:"virtualization,omitempty"`
	MachineID      *machineid.Info      `json:"machine_id,omitempty"`
	CPU            *cpu.Info            `json:"cpu,omitempty"`
	Load           *load.Info           `json:"load,omitempty"`
	Memory         *memory.Info         `json:"memory,omitempty"`
	Filesystem     *filesystem.Info     `json:"filesystem,omitempty"`
	Disk           *disk.Info           `json:"disk,omitempty"`
	Network        *network.Info        `json:"network,omitempty"`
	Process        *process.Info        `json:"process,omitempty"`
	Users          *users.Info          `json:"users,omitempty"`
	Sessions       *sessions.Info       `json:"sessions,omitempty"`
	Timezone       *timezone.Info       `json:"timezone,omitempty"`
	DNS            *dns.Info            `json:"dns,omitempty"`
	RootGroup      *rootgroup.Info      `json:"root_group,omitempty"`
	Shells         *shells.Info         `json:"shells,omitempty"`
	FIPS           *fips.Info           `json:"fips,omitempty"`
	OSRelease      *osrelease.Info      `json:"os_release,omitempty"`
	LSB            *lsb.Info            `json:"lsb,omitempty"`
	Init           *initd.Info          `json:"init,omitempty"`
	Shard          *shard.Info          `json:"shard,omitempty"`
	PackageMgr     *packagemgr.Info     `json:"package_mgr,omitempty"`
	GCE            *gce.Info            `json:"gce,omitempty"`
	EC2            *ec2.Info            `json:"ec2,omitempty"`
	Azure          *azure.Info          `json:"azure,omitempty"`
	DigitalOcean   *digitalocean.Info   `json:"digital_ocean,omitempty"`
	OCI            *oci.Info            `json:"oci,omitempty"`
	Alibaba        *alibaba.Info        `json:"alibaba,omitempty"`
	Linode         *linode.Info         `json:"linode,omitempty"`
	OpenStack      *openstack.Info      `json:"openstack,omitempty"`
	Scaleway       *scaleway.Info       `json:"scaleway,omitempty"`
	DMI            *dmi.Info            `json:"dmi,omitempty"`
	GPU            *gpu.Info            `json:"gpu,omitempty"`
	PCI            *pci.Info            `json:"pci,omitempty"`
	SCSI           *scsi.Info           `json:"scsi,omitempty"`
	Hardware       *hardware.Info       `json:"hardware,omitempty"`
	BlockDevice    *blockdevice.Info    `json:"block_device,omitempty"`
	Cgroup         *cgroup.Info         `json:"cgroup,omitempty"`
	Command        *command.Info        `json:"command,omitempty"`
	Docker         *docker.Info         `json:"docker,omitempty"`
	Grub2          *grub2.Info          `json:"grub2,omitempty"`
	Hostnamectl    *hostnamectl.Info    `json:"hostnamectl,omitempty"`
	Interrupts     *interrupts.Info     `json:"interrupts,omitempty"`
	IPC            *ipc.Info            `json:"ipc,omitempty"`
	Languages      *languages.Info      `json:"languages,omitempty"`
	Libvirt        *libvirt.Info        `json:"libvirt,omitempty"`
	Livepatch      *livepatch.Info      `json:"livepatch,omitempty"`
	Mdadm          *mdadm.Info          `json:"mdadm,omitempty"`
	Packages       *packages.Info       `json:"packages,omitempty"`
	RPM            *rpm.Info            `json:"rpm,omitempty"`
	SELinux        *selinux.Info        `json:"selinux,omitempty"`
	AppArmor       *apparmor.Info       `json:"apparmor,omitempty"`
	Services       *services.Info       `json:"services,omitempty"`
	SSH            *ssh.Info            `json:"ssh,omitempty"`
	Sysconf        *sysconf.Info        `json:"sysconf,omitempty"`
	Sysctl         *sysctl.Info         `json:"sysctl,omitempty"`
	SystemdPaths   *systemdpaths.Info   `json:"systemd_paths,omitempty"`
	TC             *tc.Info             `json:"tc,omitempty"`
	VirtualBox     *virtualbox.Info     `json:"virtualbox,omitempty"`
	VMware         *vmware.Info         `json:"vmware,omitempty"`
	Zpools         *zpools.Info         `json:"zpools,omitempty"`
	CACertificates *cacertificates.Info `json:"ca_certificates,omitempty"`

	CollectTime     time.Time     `json:"collect_time"`
	CollectDuration time.Duration `json:"collect_duration_ns"`

	// Gohai is the gohai that collected the facts, and each extension that
	// it had. Collect sets it. Facts read back from JSON with no _gohai have
	// none.
	Gohai *Build `json:"_gohai,omitempty" jsonschema_description:"The gohai that collected the facts, and each extension that it had. A reader of stored facts reads which schemas the facts need from it."`

	// Errors is the error of each collector that failed, by its name. A
	// failed collector has no typed field above, the same as one that was
	// not selected, so this is how a caller tells the two apart.
	Errors map[string]string `json:"_errors,omitempty"`

	// Status is why each collector that ran has its fact, or has none:
	// ok, absent, unsupported, failed or partial. A failed or partial
	// collector also has its error in Errors.
	Status map[string]Status `json:"_status,omitempty"`

	// Timings is populated only when the Gohai instance was built with
	// WithTimings(). Contains per-collector wall-clock durations, the
	// status, and the error message of a failed or partial collector.
	Timings *Timings `json:"_timings,omitempty"`

	// errs is the error value of each collector that has one, which Err
	// returns. It is not in the JSON, because the text is in Errors.
	errs map[string]error

	// ext is the JSON of the fact of each extension (see WithExtension)
	// that gave one, by its name, which collector.Of.From decodes.
	// MarshalJSON writes each one beside the built-ins, under its name.
	ext map[string]json.RawMessage
}

// Fact is the fact of the collector k, and true, or false when these facts
// have none: the *T of a built-in collector, such as the *dmi.Info of DMI,
// or the JSON of an extension as a json.RawMessage. Read it typed with the
// From of the key of the collector, such as dmi.Key.From(f): Fact is what
// From reads. Nil Facts have no fact.
func (f *Facts) Fact(
	k collector.Key,
) (any, bool) {
	if f == nil {
		return nil, false
	}
	if v, ok := f.ext[k.Name()]; ok {
		return v, true
	}

	return f.builtin(k.Name())
}

// add puts the result of the collector called name in f: in its field for
// a built-in, or as JSON for an extension. The error is of a built-in
// result of a type that its field does not hold, or of an extension fact
// that does not encode.
func (f *Facts) add(
	name string,
	result any,
	extension bool,
) error {
	if !extension {
		if !f.set(name, result) {
			return fmt.Errorf("gave a %T, which its Facts field does not hold", result)
		}

		return nil
	}
	b, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("encode the fact: %w", err)
	}
	if f.ext == nil {
		f.ext = make(map[string]json.RawMessage)
	}
	f.ext[name] = b

	return nil
}

// factsJSON is Facts with no methods, so MarshalJSON and UnmarshalJSON can
// use the default encoding of its fields.
type factsJSON Facts

// MarshalJSON encodes f with the fact of each extension beside the
// built-ins, under its name, such as "acme.raid". The names are in order.
func (f *Facts) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal((*factsJSON)(f))
	if err != nil || len(f.ext) == 0 {
		return b, err
	}
	names := slices.Sorted(maps.Keys(f.ext))
	var buf bytes.Buffer
	buf.Write(b[:len(b)-1])
	for _, name := range names {
		v := f.ext[name]
		// Facts always has collect_time, so a field comes before this one.
		// A name has only lower case letters, digits, '.', '_' and '-', so
		// Quote is its JSON string.
		buf.WriteByte(',')
		buf.WriteString(strconv.Quote(name))
		buf.WriteByte(':')
		buf.Write(v)
	}
	buf.WriteByte('}')

	return buf.Bytes(), nil
}

// UnmarshalJSON decodes the facts that MarshalJSON encoded. A key that is
// the name of an extension keeps its value, so collector.Of.From reads it.
// The facts of extensions that f held before are removed, so f has only
// those of b.
func (f *Facts) UnmarshalJSON(
	b []byte,
) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return err
	}
	f.ext = nil
	if err := json.Unmarshal(b, (*factsJSON)(f)); err != nil {
		return err
	}
	for k, v := range keys {
		if !collector.IsExtensionName(k) {
			continue
		}
		if f.ext == nil {
			f.ext = make(map[string]json.RawMessage)
		}
		f.ext[k] = v
	}

	return nil
}

// Err is the error of the collector named name in the run that made these
// Facts, or nil. Errors has its text. For a collector that panicked, or whose
// dependency panicked, Err is a *collector.PanicError, which holds the stack: use
// errors.As to get it. Facts read
// back from JSON have only Errors, so Err is nil for them.
func (f *Facts) Err(
	name string,
) error {
	return f.errs[name]
}

// Timings captures the runtime observability data surfaced into Facts
// when WithTimings() is passed to gohai.New. Total wall-clock time
// for the run lives on Facts.CollectDuration. This struct is only
// the per-collector breakdown.
type Timings struct {
	Collectors map[string]CollectorTiming `json:"collectors"`
}

// CollectorTiming is one collector's per-run observability entry.
type CollectorTiming struct {
	DurationNs int64  `json:"duration_ns"`
	Status     Status `json:"status"`
	Error      string `json:"error,omitempty"`
}

// Status is why a collector has its fact, or has none. It is the Status of
// the public collector contract.
type Status = collector.Status

// The statuses of a collector after a run.
const (
	// StatusOK is a collector that returned its fact.
	StatusOK = collector.StatusOK
	// StatusAbsent is a collector that found nothing on the host to report.
	StatusAbsent = collector.StatusAbsent
	// StatusUnsupported is a collector with nothing to read on the platform,
	// such as the macOS variant of a Linux-only collector.
	StatusUnsupported = collector.StatusUnsupported
	// StatusFailed is a collector that failed with no fact, or that did not
	// run because a collector it depends on failed.
	StatusFailed = collector.StatusFailed
	// StatusPartial is a collector that returned a fact and an error: the
	// fact holds what it read before the error.
	StatusPartial = collector.StatusPartial
)

// JSON returns the compact JSON representation of the facts.
func (f *Facts) JSON() ([]byte, error) {
	return json.Marshal(f)
}

// PrettyJSON returns the indented JSON representation of the facts.
func (f *Facts) PrettyJSON() ([]byte, error) {
	return json.MarshalIndent(f, "", "  ")
}

// Flat returns a flat dot-separated key map of all facts. A number stays a
// json.Number, so an integer keeps every digit and prints as an integer. It
// returns an error when the facts do not encode as JSON, such as a NaN float.
func (f *Facts) Flat() (map[string]any, error) {
	var generic map[string]any

	b, err := f.MarshalJSON()
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		err = dec.Decode(&generic)
	}

	if err != nil {
		return nil, fmt.Errorf("flatten facts: %w", err)
	}

	return flattenMap(generic), nil
}

// Get returns the value at a dot-separated key path, or nil if absent. A
// number is a json.Number. It returns the error of Flat.
func (f *Facts) Get(
	path string,
) (any, error) {
	flat, err := f.Flat()
	if err != nil {
		return nil, err
	}

	return flat[path], nil
}

// String returns a printable summary.
func (f *Facts) String() string {
	return fmt.Sprintf("Facts{%d collectors, took %s}", f.countPopulated(), f.CollectDuration)
}

// countPopulated returns how many collectors have a fact: each collector
// field that is non-nil, and each extension fact. A collector field is each
// pointer field of Facts whose JSON name does not start with "_", which
// marks the run's own data, such as _timings. Reflection keeps the count in
// step with the fields, so a new collector is counted.
func (f *Facts) countPopulated() int {
	v := reflect.ValueOf(f).Elem()
	t := v.Type()
	n := 0
	for i := range t.NumField() {
		field := t.Field(i)
		if field.Type.Kind() != reflect.Pointer ||
			strings.HasPrefix(field.Tag.Get("json"), "_") {
			continue
		}
		if !v.Field(i).IsNil() {
			n++
		}
	}

	return n + len(f.ext)
}

// flattenMap is in with one dot-separated key for each value. A map's entries
// and a list's elements get keys of their own: cpu.model, and cpu.flags.0 for
// the first flag. An empty map or list has no key.
func flattenMap(
	in map[string]any,
) map[string]any {
	out := make(map[string]any)
	for k, v := range in {
		flattenValue(out, k, v)
	}
	return out
}

// flattenValue puts v into out under key, or, for a map or a list, each of its
// values under a key of its own.
func flattenValue(
	out map[string]any,
	key string,
	v any,
) {
	switch t := v.(type) {
	case map[string]any:
		for k, sv := range t {
			flattenValue(out, key+"."+k, sv)
		}
	case []any:
		for i, sv := range t {
			flattenValue(out, key+"."+strconv.Itoa(i), sv)
		}
	default:
		out[key] = v
	}
}
