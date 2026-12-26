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

package shard_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostname"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/machineid"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/shard"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of shard is the facts of hostname and machine_id, which it
// depends on, and on macOS the serial of system_profiler
// SPHardwareDataType and the IOPlatformUUID of ioreg. The seed hashes its
// inputs as the shard plugin of Ohai does. The fixtures come from ubuntu-1
// and the Mac hub of the lab, through scripts/fixtures/capture.sh. The
// resolver answers the host's name, so the hostname fact has each of its
// keys.

// The hostname keys that the seed does not hash, on each platform.
var hostnameDropped = map[string]string{
	"hostname.name":   "the short form of machine_name, which the seed hashes",
	"hostname.fqdn":   "from DNS, not from the host; Ohai's seed hashes machinename",
	"hostname.domain": "from DNS, not from the host; Ohai's seed hashes machinename",
}

// hardwareDropped is the reason for each key of SPHardwareDataType that is
// not an input of the seed.
const hardwareDropped = "not an input of Ohai's seed; the hardware collector reads it"

// linuxMapped is the field of the fact that maps each key of the source
// on Linux.
var linuxMapped = map[string]string{
	"hostname.machine_name": "seed",
	"machine_id.id":         "seed",
}

// linuxDropped is each key of the source on Linux that the fact drops, and
// why.
var linuxDropped = merged(hostnameDropped, map[string]string{
	"machine_id.source": "a gate: only an ID from a machine-id file seeds the shard",
})

// darwinMapped is the field of the fact that maps each key of the source
// on macOS.
var darwinMapped = map[string]string{
	"hostname.machine_name":              "seed",
	"SPHardwareDataType[].serial_number": "seed",
	"ioreg.IOPlatformUUID":               "seed",
}

// darwinDropped is each key of the source on macOS that the fact drops, and
// why.
var darwinDropped = merged(hostnameDropped, map[string]string{
	"machine_id.id":                               "the IOPlatformUUID, which shard reads from ioreg itself",
	"machine_id.source":                           "shard reads ioreg itself on macOS",
	"SPHardwareDataType[]._name":                  hardwareDropped,
	"SPHardwareDataType[].activation_lock_status": hardwareDropped,
	"SPHardwareDataType[].boot_rom_version":       hardwareDropped,
	"SPHardwareDataType[].chip_type":              hardwareDropped,
	"SPHardwareDataType[].machine_model":          hardwareDropped,
	"SPHardwareDataType[].machine_name":           hardwareDropped,
	"SPHardwareDataType[].model_number":           hardwareDropped,
	"SPHardwareDataType[].number_processors":      hardwareDropped,
	"SPHardwareDataType[].os_loader_version":      hardwareDropped,
	"SPHardwareDataType[].physical_memory":        hardwareDropped,
	"SPHardwareDataType[].platform_UUID":          hardwareDropped,
	"SPHardwareDataType[].provisioning_UDID":      hardwareDropped,
})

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
			name: "ubuntu-24.04 hashes the machine name and the machine ID",
			host: "testdata/ubuntu-24.04",
			validateFunc: func(source []string, got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(source, fact, linuxMapped, linuxDropped))
			},
		},
		{
			name: "macos-26.3 hashes the machine name, the serial and the platform UUID",
			host: "testdata/macos-26.3",
			validateFunc: func(source []string, got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(source, fact, darwinMapped, darwinDropped))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			src := sourcetest.Host(s.T(), tt.host)
			resolver := mocks.NewMockResolver(gomock.NewController(s.T()))
			resolver.EXPECT().LookupHost(gomock.Any(), gomock.Any()).
				Return([]string{"192.0.2.10"}, nil).AnyTimes()
			resolver.EXPECT().LookupAddr(gomock.Any(), gomock.Any()).
				Return([]string{"host.example.com."}, nil).AnyTimes()
			src.Resolver = resolver
			ctx := context.Background()
			hn, err := hostname.Key.NewWith(src).Collect(ctx, nil)
			s.Require().NoError(err)
			name, _ := hn.(*hostname.Info)
			mid, err := machineid.Key.NewWith(src).Collect(ctx, nil)
			s.Require().NoError(err)
			id, _ := mid.(*machineid.Info)
			prior := &gohai.Facts{Hostname: name, MachineID: id}
			source := map[string]any{"hostname": name, "machine_id": id}
			if out, err := os.ReadFile(filepath.Join(tt.host, "exec",
				"system_profiler%20SPHardwareDataType%20-json")); err == nil {
				var hw map[string]any
				s.Require().NoError(json.Unmarshal(out, &hw))
				source["SPHardwareDataType"] = hw["SPHardwareDataType"]
				// The capture keeps only the IOPlatformUUID line of ioreg.
				source["ioreg"] = map[string]any{"IOPlatformUUID": true}
			}
			sourceKeys, err := unmapped.Keys(source)
			s.Require().NoError(err)
			got, err := shard.Key.NewWith(src).Collect(ctx, prior)
			tt.validateFunc(sourceKeys, got, err)
		})
	}
}

// merged is a copy of a with the keys of b.
func merged(
	a map[string]string,
	b map[string]string,
) map[string]string {
	out := maps.Clone(a)
	maps.Copy(out, b)

	return out
}
