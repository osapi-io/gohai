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

// Package hardware collects macOS-specific hardware facts: the
// identity, memory, and firmware fields surfaced by
// `system_profiler SPHardwareDataType`, attached storage from
// `SPStorageDataType`, and battery / AC charger info from
// `SPPowerDataType`. Mirrors Ohai's `darwin/hardware.rb` methodology.
//
// On other platforms the status is unsupported, because this collector
// has no Linux analogue. Linux hardware identity lives in the `dmi`,
// `cpu`, `memory`, `pci` and `block_device` collectors.
package hardware

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info is the hardware view. Top-level fields mirror the
// `SPHardwareDataType` keys Ohai merges into `node['hardware']`,
// with storage + battery + charger as typed sub-objects.
type Info struct {
	// Identity.
	MachineModel         string `json:"machine_model,omitempty"          doc:"The model identifier, for example MacBookPro18,2 or Macmini9,1."`
	MachineName          string `json:"machine_name,omitempty"           doc:"The marketing name, for example MacBook Pro or Mac mini."`
	SerialNumber         string `json:"serial_number,omitempty"          doc:"The hardware serial."`
	PlatformUUID         string `json:"platform_uuid,omitempty"          doc:"The platform UUID, from IOKit."`
	ProvisioningUDID     string `json:"provisioning_udid,omitempty"      doc:"The Apple provisioning UDID."`
	ModelNumber          string `json:"model_number,omitempty"           doc:"The Apple part number of the model, for example MU9D3LL/A."`
	ActivationLockStatus string `json:"activation_lock_status,omitempty" doc:"The state of Activation Lock, for example activation_lock_enabled. The value is as system_profiler gives it."`

	// CPU identity strings from system_profiler. Not a replacement for
	// the cpu collector. These carry Apple's marketing labels
	// ("Intel Core i7", "Apple M1 Pro") that sysctl doesn't give.
	CPUType               string `json:"cpu_type,omitempty"                doc:"The CPU label on Intel Macs, for example Intel Core i7."`                                                             // Intel Macs
	ChipType              string `json:"chip_type,omitempty"               doc:"The CPU label on Apple Silicon, for example Apple M1 Pro. Empty on Intel Macs. On Apple Silicon, cpu_type is empty."` // Apple Silicon
	CurrentProcessorSpeed string `json:"current_processor_speed,omitempty" doc:"The clock speed, as a string. Intel only. Apple Silicon does not have it."`                                           // Intel only
	NumberProcessors      string `json:"number_processors,omitempty"       doc:"Intel: '2'. Apple Silicon: the string that system_profiler gives, for example 'proc 10:8:2:0' on macOS 26.5. The collector does not parse it."`
	Packages              int    `json:"packages,omitempty"                doc:"The number of physical CPU sockets. Intel only."`
	L2CacheCore           string `json:"l2_cache_core,omitempty"           doc:"The L2 cache of each core. Intel only. A string with the unit."`
	L3Cache               string `json:"l3_cache,omitempty"                doc:"The shared L3 cache. Intel only. A string with the unit."`

	// Memory (verbatim string from system_profiler, e.g. "16 GB").
	PhysicalMemory string `json:"physical_memory,omitempty" doc:"The RAM size as a string, for example '16 GB'. The value is as system_profiler gives it."`

	// Firmware.
	BootROMVersion   string `json:"boot_rom_version,omitempty"   doc:"The Boot ROM or UEFI version."`
	OSLoaderVersion  string `json:"os_loader_version,omitempty"  doc:"The OS loader version on Apple Silicon. Not there on Intel."`
	SMCVersionSystem string `json:"smc_version_system,omitempty" doc:"The SMC firmware version. Intel only, because Apple Silicon has no SMC."`

	// Attached storage, one entry per logical volume.
	Storage []Storage `json:"storage,omitempty" doc:"Each logical volume: its name, its size, its free space, its filesystem and its mount point."`

	// Battery details, nil on desktop Macs without a battery.
	Battery *Battery `json:"battery,omitempty" doc:"The battery: its capacity, its charge, its cycle count and its health. Nil on a desktop Mac that has no battery."`

	// AC charger, nil when no charger is connected or reported.
	Charger *Charger `json:"charger,omitempty" doc:"The AC charger, when one is connected: its wattage, its family and its serial number."`

	// UPS, nil when system_profiler does not give the value.
	UPSInstalled *bool `json:"ups_installed,omitempty" doc:"Whether an uninterruptible power supply (UPS) is installed. Nil when system_profiler does not give the value."`
}

// Storage mirrors one entry of `SPStorageDataType`. DriveType,
// SmartStatus, and Partitions are CoreStorage-era signals and stay
// empty on modern APFS volumes.
type Storage struct {
	Name        string `json:"name,omitempty"`
	BSDName     string `json:"bsd_name,omitempty"`
	Capacity    int64  `json:"capacity,omitempty"`
	FileSystem  string `json:"file_system,omitempty"`
	MountPoint  string `json:"mount_point,omitempty"`
	FreeSpace   int64  `json:"free_space,omitempty"`
	Writable    bool   `json:"writable,omitempty"`
	DriveType   string `json:"drive_type,omitempty"`
	SmartStatus string `json:"smart_status,omitempty"`
	Partitions  int    `json:"partitions,omitempty"`
	// VolumeUUID is the UUID of the volume.
	VolumeUUID string `json:"volume_uuid,omitempty"`
	// DeviceName is the name of the disk of the volume, for example APPLE
	// SSD AP0256Z.
	DeviceName string `json:"device_name,omitempty"`
	// IsInternalDisk is whether the disk of the volume is inside the Mac. It
	// is nil when system_profiler does not give the value.
	IsInternalDisk *bool `json:"is_internal_disk,omitempty"`
	// Protocol is the bus of the disk, for example Apple Fabric, PCI-Express
	// or USB.
	Protocol string `json:"protocol,omitempty"`
}

// Battery mirrors the `spbattery_information` item of
// `SPPowerDataType`. Remaining is computed as
// `(current / max) * 100` per Ohai.
type Battery struct {
	CurrentCapacity  int    `json:"current_capacity,omitempty"`
	MaxCapacity      int    `json:"max_capacity,omitempty"`
	FullyCharged     bool   `json:"fully_charged,omitempty"`
	IsCharging       bool   `json:"is_charging,omitempty"`
	ChargeCycleCount int    `json:"charge_cycle_count,omitempty"`
	Health           string `json:"health,omitempty"`
	Serial           string `json:"serial,omitempty"`
	Remaining        int    `json:"remaining,omitempty"`
	Amperage         int    `json:"amperage,omitempty"`
	Voltage          int    `json:"voltage,omitempty"`
}

// Charger mirrors the `sppower_ac_charger_information` item of
// `SPPowerDataType`. Ohai skips this data; we surface it because
// fleet-management use cases care about adapter wattage mismatches.
type Charger struct {
	ID           string `json:"id,omitempty"`
	Family       string `json:"family,omitempty"`
	Revision     string `json:"revision,omitempty"`
	SerialNumber string `json:"serial_number,omitempty"`
	Watts        string `json:"watts,omitempty"`
	Connected    bool   `json:"connected,omitempty"`
}

// Key is the hardware collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"hardware",
	collector.CategoryHardware,
	collect,
	collector.OptIn(),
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
