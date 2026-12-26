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

package zpools_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/zpools"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of zpools is zpool list, whose default columns are the pool
// properties that zpool-list(8) names for -o
// (https://openzfs.github.io/openzfs-docs/man/master/8/zpool-list.8.html).
// The collector asks for eight of them, so the fixture is the output of its
// own command line, with example values.
const line = "zpool list -H -o name,size,alloc,free,health,altroot,fragmentation,dedupratio"

var (
	sourceKeys = []string{
		"name", "size", "allocated", "free", "checkpoint", "expandsize",
		"fragmentation", "capacity", "dedupratio", "health", "altroot",
	}

	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		"name":          "pools[].name",
		"size":          "pools[].size",
		"allocated":     "pools[].alloc",
		"free":          "pools[].free",
		"health":        "pools[].health",
		"altroot":       "pools[].altroot",
		"fragmentation": "pools[].fragmentation",
		"dedupratio":    "pools[].dedupratio",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		"checkpoint": "the space of a checkpoint of the pool, - when it has none",
		"expandsize": "the space of the devices past the pool, - on most pools",
		"capacity":   "the percent of size that allocated is; the fact has the two",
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
		fixture      string
		validateFunc func(any, error)
	}{
		{
			name:    "the documented columns of zpool list are mapped or dropped",
			fixture: "testdata/documented/zpool-list",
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
			c := zpools.Key.NewWith(source.Sources{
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
