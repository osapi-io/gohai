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

package scsi_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/scsi"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of scsi is the output of lsscsi with no option: a line for
// each device, with no key, whose fields are the [H:C:T:L] tuple, the
// type, the vendor, the model, the revision and the device node. lsscsi(8)
// (https://manpages.debian.org/unstable/lsscsi/lsscsi.8.en.html, the man
// page of the author) gives the tuple and the node; the page that it links
// for the rest, https://sg.danny.cz/scsi/lsscsi.html, could not be read.
// The fixture has example values.
const line = "lsscsi"

var (
	sourceKeys = []string{"[H:C:T:L]", "type", "vendor", "model", "rev", "device"}

	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		"[H:C:T:L]": "devices.0:0:0:0.scsi_addr",
		"type":      "devices.0:0:0:0.type",
		"vendor":    "devices.0:0:0:0.vendor",
		"model":     "devices.0:0:0:0.name",
		"rev":       "devices.0:0:0:0.revision",
		"device":    "devices.0:0:0:0.device",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{}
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
		fixture      string
		validateFunc func(any, error)
	}{
		{
			name:    "the documented lsscsi line maps each of its fields",
			fixture: "testdata/documented/lsscsi",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(sourceKeys, fact, mapped, dropped))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			out, err := os.ReadFile(tt.fixture)
			s.Require().NoError(err)
			c := scsi.Key.NewWith(source.Sources{
				Family: family.Debian,
				Exec: sourcetest.Commands{
					Out: map[string]string{line: string(out)},
				}.Runner(
					s.T(),
				),
			})
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
