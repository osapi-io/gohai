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
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/hardware"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of hardware is the JSON of three system_profiler data types:
// SPHardwareDataType, SPStorageDataType and SPPowerDataType. The fixture
// comes from the Mac hub of the lab, a Mac mini with Apple silicon,
// through scripts/fixtures/capture.sh.

// energySetting is the reason for a setting of the energy saver, which
// pmset changes. It is not hardware.
const energySetting = "a setting of the energy saver, not hardware"

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		"SPHardwareDataType[].boot_rom_version":       "boot_rom_version",
		"SPHardwareDataType[].chip_type":              "chip_type",
		"SPHardwareDataType[].machine_model":          "machine_model",
		"SPHardwareDataType[].machine_name":           "machine_name",
		"SPHardwareDataType[].number_processors":      "number_processors",
		"SPHardwareDataType[].os_loader_version":      "os_loader_version",
		"SPHardwareDataType[].physical_memory":        "physical_memory",
		"SPHardwareDataType[].platform_UUID":          "platform_uuid",
		"SPHardwareDataType[].provisioning_UDID":      "provisioning_udid",
		"SPHardwareDataType[].serial_number":          "serial_number",
		"SPPowerDataType[].sppower_ac_charger_family": "charger.family",
		"SPStorageDataType[]._name":                   "storage[].name",
		"SPStorageDataType[].bsd_name":                "storage[].bsd_name",
		"SPStorageDataType[].file_system":             "storage[].file_system",
		"SPStorageDataType[].free_space_in_bytes":     "storage[].free_space",
		"SPStorageDataType[].mount_point":             "storage[].mount_point",
		"SPStorageDataType[].size_in_bytes":           "storage[].capacity",
		"SPStorageDataType[].writable":                "storage[].writable",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		"SPHardwareDataType[]._name":                                        "the name of the section, the same on each Mac",
		"SPHardwareDataType[].activation_lock_status":                       "to map in phase 2: activation_lock",
		"SPHardwareDataType[].model_number":                                 "to map in phase 2: model_number",
		"SPPowerDataType[]._name":                                           "the name of a section, the same on each Mac",
		"SPPowerDataType[].AC Power.Automatic Restart On Power Loss":        energySetting,
		"SPPowerDataType[].AC Power.Current Power Source":                   "changes as the power source changes, not hardware",
		"SPPowerDataType[].AC Power.Disk Sleep Timer":                       energySetting,
		"SPPowerDataType[].AC Power.Display Sleep Timer":                    energySetting,
		"SPPowerDataType[].AC Power.LowPowerMode":                           energySetting,
		"SPPowerDataType[].AC Power.PrioritizeNetworkReachabilityOverSleep": energySetting,
		"SPPowerDataType[].AC Power.Sleep On Power Button":                  energySetting,
		"SPPowerDataType[].AC Power.System Sleep Timer":                     energySetting,
		"SPPowerDataType[].AC Power.Wake On LAN":                            energySetting,
		"SPPowerDataType[].sppower_ups_installed":                           "to map in phase 2: ups_installed",
		"SPStorageDataType[].ignore_ownership":                              "a mount option of the volume, not hardware",
		"SPStorageDataType[].physical_drive.device_name":                    "to map in phase 2: storage[].device_name",
		"SPStorageDataType[].physical_drive.is_internal_disk":               "to map in phase 2: storage[].internal",
		"SPStorageDataType[].physical_drive.media_name":                     "the media of the APFS container, the same for each of its volumes",
		"SPStorageDataType[].physical_drive.medium_type":                    "to map in phase 2: storage[].drive_type, which reads com.apple.corestorage.pv, a key that an APFS volume does not have",
		"SPStorageDataType[].physical_drive.partition_map_type":             "the partition map of the disk, unknown for an APFS container",
		"SPStorageDataType[].physical_drive.protocol":                       "to map in phase 2: storage[].protocol",
		"SPStorageDataType[].physical_drive.smart_status":                   "to map in phase 2: storage[].smart_status, which reads com.apple.corestorage.pv, a key that an APFS volume does not have",
		"SPStorageDataType[].volume_uuid":                                   "to map in phase 2: storage[].volume_uuid",
	}
)

type UnmappedPublicTestSuite struct {
	suite.Suite
}

func TestUnmappedPublicTestSuite(t *testing.T) {
	suite.Run(t, new(UnmappedPublicTestSuite))
}

func (s *UnmappedPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		host         string
		validateFunc func(source []string, got any, err error)
	}{
		{
			name: "macos-26.3 decides each key of its three data types",
			host: "testdata/macos-26.3",
			validateFunc: func(source []string, got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(source, fact, mapped, dropped))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			doc := map[string]any{}
			for _, t := range []string{"SPHardwareDataType", "SPStorageDataType", "SPPowerDataType"} {
				out, err := os.ReadFile(tt.host + "/exec/system_profiler%20" + t + "%20-json")
				s.Require().NoError(err)
				s.Require().NoError(json.Unmarshal(out, &doc))
			}
			source, err := unmapped.Keys(doc)
			s.Require().NoError(err)
			c := hardware.NewWith(sourcetest.Host(s.T(), tt.host))
			got, err := c.Collect(context.Background(), nil)
			tt.validateFunc(source, got, err)
		})
	}
}
