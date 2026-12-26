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

package hardware_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hardware"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

const hwJSONAppleSilicon = `{
  "SPHardwareDataType": [{
    "_name": "hardware_overview",
    "machine_model": "MacBookPro18,2",
    "machine_name": "MacBook Pro",
    "serial_number": "F5K123ABC",
    "platform_UUID": "00000000-1111-2222-3333-444444444444",
    "provisioning_UDID": "12345",
    "model_number": "MU9D3LL/A",
    "activation_lock_status": "activation_lock_enabled",
    "chip_type": "Apple M1 Pro",
    "number_processors": "proc 10:8:2",
    "physical_memory": "32 GB",
    "boot_rom_version": "10151.101.3",
    "os_loader_version": "10151.81.1"
  }]
}`

const hwJSONIntel = `{
  "SPHardwareDataType": [{
    "_name": "hardware_overview",
    "machine_model": "MacBookPro11,1",
    "cpu_type": "Intel Core i7",
    "current_processor_speed": "3 GHz",
    "number_processors": 2,
    "packages": 1,
    "l2_cache_core": "256 KB",
    "l3_cache": "4 MB",
    "physical_memory": "16 GB",
    "serial_number": "ABC123",
    "SMC_version_system": "2.16f68",
    "boot_rom_version": "MBP111.0138.B17"
  }]
}`

const storageJSON = `{
  "SPStorageDataType": [
    {
      "_name": "Macintosh HD",
      "bsd_name": "disk1s1",
      "size_in_bytes": 249661751296,
      "free_space_in_bytes": 123456789012,
      "file_system": "APFS",
      "mount_point": "/",
      "writable": "yes",
      "volume_uuid": "00000000-0000-4000-8000-000000000004",
      "physical_drive": {
        "device_name": "APPLE SSD AP0256Z",
        "is_internal_disk": "yes",
        "protocol": "Apple Fabric"
      }
    },
    {
      "_name": "Legacy HD",
      "bsd_name": "disk0s2",
      "size_in_bytes": 500000000000,
      "writable": "yes",
      "com.apple.corestorage.pv": [
        {"medium_type": "ssd", "smart_status": "Verified"},
        {"medium_type": "ssd", "smart_status": "Verified"}
      ]
    }
  ]
}`

const powerJSON = `{
  "SPPowerDataType": [
    {
      "_name": "spbattery_information",
      "sppower_current_amperage": 1240,
      "sppower_current_voltage": 12788,
      "sppower_battery_charge_info": {
        "sppower_battery_current_capacity": 5000,
        "sppower_battery_max_capacity": 6000,
        "sppower_battery_fully_charged": "FALSE",
        "sppower_battery_is_charging": "TRUE"
      },
      "sppower_battery_health_info": {
        "sppower_battery_cycle_count": 201,
        "sppower_battery_health": "Good"
      },
      "sppower_battery_model_info": {
        "sppower_battery_serial_number": "D123456789ABCDEFG"
      }
    },
    {
      "_name": "sppower_ac_charger_information",
      "sppower_ac_charger_ID": "0x0100",
      "sppower_ac_charger_family": "0x0085",
      "sppower_ac_charger_revision": "0x0000",
      "sppower_ac_charger_serial_number": "0x00a1dab7",
      "sppower_ac_charger_watts": "85",
      "sppower_battery_charger_connected": "TRUE"
    },
    {
      "_name": "sppower_hwconfig_information",
      "sppower_ups_installed": "FALSE"
    }
  ]
}`

// hwExec returns a MockRunner keyed by the data-type arg so the
// same mock answers all three system_profiler calls in one test case.
func hwExec(
	t *testing.T,
	hwOut, storageOut, powerOut []byte,
	hwErr, storageErr, powerErr error,
) source.Runner {
	ctrl := gomock.NewController(t)
	m := mocks.NewMockRunner(ctrl)
	m.EXPECT().
		Execute(gomock.Any(), "system_profiler", "SPHardwareDataType", "-json").
		Return(hwOut, hwErr).
		AnyTimes()
	m.EXPECT().
		Execute(gomock.Any(), "system_profiler", "SPStorageDataType", "-json").
		Return(storageOut, storageErr).
		AnyTimes()
	m.EXPECT().
		Execute(gomock.Any(), "system_profiler", "SPPowerDataType", "-json").
		Return(powerOut, powerErr).
		AnyTimes()
	return m
}

type HardwarePublicTestSuite struct {
	suite.Suite
}

func TestHardwarePublicTestSuite(t *testing.T) {
	suite.Run(t, new(HardwarePublicTestSuite))
}

func (s *HardwarePublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the hardware collector, in hardware, opt-in",
			validateFunc: func(c collector.Collector) {
				s.Equal("hardware", c.Name())
				s.Equal("hardware", string(c.Category()))
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Empty(c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(hardware.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *HardwarePublicTestSuite) TestCollect() {
	// hwModel is SPHardwareDataType with only a machine model, to show
	// which facts a partial result keeps.
	hwModel := []byte(`{"SPHardwareDataType": [{"machine_model": "MacBookPro11,1"}]}`)
	tests := []struct {
		name         string
		variant      string
		exec         func(*testing.T) source.Runner
		validateFunc func(any, error)
	}{
		{
			name:    "darwin: an APFS volume has its drive type and SMART status in physical_drive",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(
					t,
					hwModel,
					[]byte(`{"SPStorageDataType": [{"_name": "Data", "physical_drive": `+
						`{"medium_type": "ssd", "smart_status": "Verified"}}]}`),
					[]byte(`{"SPPowerDataType": []}`),
					nil,
					nil,
					nil,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().Len(info.Storage, 1)
				s.Equal("ssd", info.Storage[0].DriveType)
				s.Equal("Verified", info.Storage[0].SmartStatus)
			},
		},
		{
			name:    "darwin: happy path Apple Silicon + APFS + battery + charger",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(
					t,
					[]byte(hwJSONAppleSilicon),
					[]byte(storageJSON),
					[]byte(powerJSON),
					nil,
					nil,
					nil,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				// The battery has 5000 of 6000, so 83 percent remains.
				s.Equal(&hardware.Info{
					MachineModel:         "MacBookPro18,2",
					MachineName:          "MacBook Pro",
					SerialNumber:         "F5K123ABC",
					PlatformUUID:         "00000000-1111-2222-3333-444444444444",
					ProvisioningUDID:     "12345",
					ModelNumber:          "MU9D3LL/A",
					ActivationLockStatus: "activation_lock_enabled",
					ChipType:             "Apple M1 Pro",
					NumberProcessors:     "proc 10:8:2",
					PhysicalMemory:       "32 GB",
					BootROMVersion:       "10151.101.3",
					OSLoaderVersion:      "10151.81.1",
					Storage: []hardware.Storage{
						{
							Name: "Macintosh HD", BSDName: "disk1s1", Capacity: 249661751296,
							FileSystem: "APFS", MountPoint: "/", FreeSpace: 123456789012,
							Writable:       true,
							VolumeUUID:     "00000000-0000-4000-8000-000000000004",
							DeviceName:     "APPLE SSD AP0256Z",
							IsInternalDisk: new(true),
							Protocol:       "Apple Fabric",
						},
						{
							Name:        "Legacy HD",
							BSDName:     "disk0s2",
							Capacity:    500000000000,
							Writable:    true,
							DriveType:   "ssd",
							SmartStatus: "Verified",
							Partitions:  2,
						},
					},
					Battery: &hardware.Battery{
						CurrentCapacity: 5000, MaxCapacity: 6000, IsCharging: true,
						ChargeCycleCount: 201, Health: "Good", Serial: "D123456789ABCDEFG",
						Remaining: 83, Amperage: 1240, Voltage: 12788,
					},
					Charger: &hardware.Charger{
						ID: "0x0100", Family: "0x0085", Revision: "0x0000",
						SerialNumber: "0x00a1dab7", Watts: "85", Connected: true,
					},
					UPSInstalled: new(false),
				}, info)
			},
		},
		{
			name:    "darwin: Intel Mac populates cpu_type/packages",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, []byte(hwJSONIntel), []byte(`{}`), []byte(`{}`), nil, nil, nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Equal(&hardware.Info{
					MachineModel:          "MacBookPro11,1",
					SerialNumber:          "ABC123",
					CPUType:               "Intel Core i7",
					CurrentProcessorSpeed: "3 GHz",
					NumberProcessors:      "2",
					Packages:              1,
					L2CacheCore:           "256 KB",
					L3Cache:               "4 MB",
					PhysicalMemory:        "16 GB",
					BootROMVersion:        "MBP111.0138.B17",
					SMCVersionSystem:      "2.16f68",
				}, info)
			},
		},
		{
			name:    "darwin: a failed system_profiler call keeps the other parts",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, hwModel, nil, []byte(`{}`),
					nil, errors.New("exit status 1"), nil)
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read system_profiler")
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("MacBookPro11,1", info.MachineModel)
			},
		},
		{
			name:    "darwin: a storage call that is absent keeps the other parts",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				absent := fmt.Errorf("exec %s: %w", "x", exec.ErrNotFound)
				return hwExec(t, hwModel, nil, []byte(`{}`), nil, absent, nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("MacBookPro11,1", info.MachineModel)
			},
		},
		{
			name:    "darwin: a cancelled system_profiler call gives no fact",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, hwModel, nil, []byte(`{}`),
					nil, context.Canceled, nil)
			},
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: every system_profiler call failing gives no fact",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				boom := errors.New("exit status 1")
				return hwExec(t, nil, nil, nil, boom, boom, boom)
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read system_profiler")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: no system_profiler → empty Info",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				absent := fmt.Errorf("exec %s: %w", "x", exec.ErrNotFound)
				return hwExec(t, nil, nil, nil, absent, absent, absent)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Empty(info.MachineModel)
				s.Empty(info.Storage)
				s.Nil(info.Battery)
				s.Nil(info.Charger)
			},
		},
		{
			name:    "darwin: malformed hardware JSON is an error",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, []byte("not json"), []byte(`{}`), []byte(`{}`), nil, nil, nil)
			},
			validateFunc: func(_ any, err error) {
				s.ErrorContains(err, "parse system_profiler")
			},
		},
		{
			name:    "darwin: empty SPHardwareDataType items array tolerated",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(
					t,
					[]byte(`{"SPHardwareDataType": []}`),
					[]byte(`{}`),
					[]byte(`{}`),
					nil,
					nil,
					nil,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Empty(info.MachineModel)
			},
		},
		{
			name:    "darwin: storage without CoreStorage (modern APFS only)",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(
					t,
					[]byte(`{}`),
					[]byte(
						`{"SPStorageDataType": [{"_name": "Data", "bsd_name": "disk2", "size_in_bytes": 1000}]}`,
					),
					[]byte(`{}`),
					nil,
					nil,
					nil,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().Len(info.Storage, 1)
				s.Empty(info.Storage[0].DriveType)
				s.Empty(info.Storage[0].SmartStatus)
				s.Equal(0, info.Storage[0].Partitions)
			},
		},
		{
			name:    "darwin: malformed storage JSON keeps the other parts",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, hwModel, []byte("not json"), []byte(`{}`), nil, nil, nil)
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "parse system_profiler")
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("MacBookPro11,1", info.MachineModel)
			},
		},
		{
			name:    "darwin: malformed power JSON keeps the other parts",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, hwModel, []byte(`{}`), []byte("not json"), nil, nil, nil)
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "parse system_profiler")
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("MacBookPro11,1", info.MachineModel)
			},
		},
		{
			name:    "darwin: max_capacity zero → remaining stays 0",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, []byte(`{}`), []byte(`{}`), []byte(`{
                    "SPPowerDataType": [{
                        "_name": "spbattery_information",
                        "sppower_battery_charge_info": {
                            "sppower_battery_current_capacity": 0,
                            "sppower_battery_max_capacity": 0
                        }
                    }]
                }`), nil, nil, nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().NotNil(info.Battery)
				s.Equal(0, info.Battery.Remaining)
			},
		},
		{
			name:    "darwin: no commands yields empty",
			variant: "darwin",
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Empty(info.MachineModel)
			},
		},
		{
			name:    "darwin: int-as-string fields parse correctly",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(
					t,
					[]byte(`{"SPHardwareDataType": [{"packages": "4"}]}`),
					[]byte(`{}`),
					[]byte(`{}`),
					nil,
					nil,
					nil,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Equal(4, info.Packages)
			},
		},
		{
			name:    "darwin: battery ints and booleans in odd JSON shapes",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				// cycle_count as string, amperage missing entirely,
				// fully_charged as native bool, is_charging as "yes".
				return hwExec(t, []byte(`{}`), []byte(`{}`), []byte(`{
                    "SPPowerDataType": [{
                        "_name": "spbattery_information",
                        "sppower_battery_charge_info": {
                            "sppower_battery_current_capacity": 80,
                            "sppower_battery_max_capacity": 100,
                            "sppower_battery_fully_charged": true,
                            "sppower_battery_is_charging": "yes"
                        },
                        "sppower_battery_health_info": {
                            "sppower_battery_cycle_count": "42"
                        }
                    }]
                }`), nil, nil, nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().NotNil(info.Battery)
				s.Equal(42, info.Battery.ChargeCycleCount)
				s.True(info.Battery.FullyCharged)
				s.True(info.Battery.IsCharging)
			},
		},
		{
			name:    "darwin: battery unparseable string cycle count leaves zero",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(t, []byte(`{}`), []byte(`{}`), []byte(`{
                    "SPPowerDataType": [{
                        "_name": "spbattery_information",
                        "sppower_battery_health_info": {
                            "sppower_battery_cycle_count": "not-a-number"
                        }
                    }]
                }`), nil, nil, nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Require().NotNil(info.Battery)
				s.Equal(0, info.Battery.ChargeCycleCount)
			},
		},
		{
			name:    "darwin: number_processors as float parses to string",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return hwExec(
					t,
					[]byte(`{"SPHardwareDataType": [{"number_processors": 8}]}`),
					[]byte(`{}`),
					[]byte(`{}`),
					nil,
					nil,
					nil,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*hardware.Info)
				s.Require().True(ok)
				s.Equal("8", info.NumberProcessors)
			},
		},
		{
			name:    "linux: unsupported, with no fact",
			variant: "linux",
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, collector.ErrUnsupported)
				s.Exactly(nil, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "darwin":
				c = hardware.Key.NewWith(
					source.Sources{
						Family: family.Darwin,
						Exec:   tt.exec(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			case "linux":
				c = hardware.Key.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     sourcetest.FS(s.T(), nil),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
