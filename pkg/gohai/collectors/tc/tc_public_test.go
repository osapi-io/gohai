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

package tc_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/tc"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// tcOut is representative `tc -s qdisc show` output.
const tcOut = `qdisc noqueue 0: dev lo root refcnt 2
 Sent 0 bytes 0 pkt (dropped 0, overlimits 0 requeues 0)
qdisc fq_codel 0: dev eth0 root refcnt 2 limit 10240p flows 1024 quantum 1514
 Sent 4096 bytes 32 pkt
qdisc pfifo_fast 0: dev eth1 parent 1:1 bands 3 priomap 1 2 2 2 1 2 0 0 1 1 1 1 1 1 1 1
`

// The command lines that the rows answer, as sourcetest.Commands keys them.
const (
	tcLine = "tc -s qdisc show"
)

type TCPublicTestSuite struct {
	suite.Suite
}

func TestTCPublicTestSuite(t *testing.T) {
	suite.Run(t, new(TCPublicTestSuite))
}

func (s *TCPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		real         bool // New, on the real host
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*tc.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*tc.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*tc.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*tc.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*tc.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				s.NotNil(c)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := tc.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = tc.New()
			}
			s.Equal("tc", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *TCPublicTestSuite) TestCollect() {
	// realQDiscs checks a real host's tc output: lo, the uplink and
	// docker0, each with one root qdisc, and the uplink's counters.
	realQDiscs := func(
		uplink string,
		stats *tc.Stats,
	) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			info := got.(*tc.Info)
			s.Require().Len(info.Interfaces, 3)
			s.Equal("lo", info.Interfaces[0].Name)
			s.Equal("docker0", info.Interfaces[2].Name)
			s.Equal("noqueue", info.Interfaces[0].QDiscs[0].Kind)
			q := info.Interfaces[1].QDiscs
			s.Require().Len(q, 1)
			s.Equal(uplink, q[0].Kind)
			s.Equal("root", q[0].Parent)
			s.Equal(stats, q[0].Stats)
		}
	}
	tests := []struct {
		name         string
		variant      string
		exec         source.Runner
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: a line over 64 KiB keeps the qdiscs after it",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					tcLine: "qdisc htb 1: dev eth0 root " + strings.Repeat("x", 70000) + "\n" +
						"qdisc fq_codel 10: dev eth1 parent 1:10 limit 10240p\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 2)
				s.Equal("eth1", info.Interfaces[1].Name)
			},
		},
		{
			name:    "linux: statistics and backlog of each qdisc",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					tcLine: `qdisc htb 1: dev eth0 root refcnt 2 r2q 10 default 0x30
 Sent 98765 bytes 432 pkt (dropped 7, overlimits 21 requeues 3)
 backlog 1514b 1p requeues 3
qdisc fq_codel 10: dev eth0 parent 1:10 limit 10240p flows 1024
 Sent 1024 bytes 8 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 10Kb 7p requeues 0
  maxpacket 1514 drop_overlimit 0 new_flow_count 4 ecn_mark 0
`,
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Equal([]tc.Interface{
					{
						Name: "eth0",
						QDiscs: []tc.QDisc{
							{
								Kind:   "htb",
								Handle: "1",
								Parent: "root",
								Stats: &tc.Stats{
									SentBytes:      98765,
									SentPackets:    432,
									Dropped:        7,
									Overlimits:     21,
									Requeues:       3,
									BacklogBytes:   1514,
									BacklogPackets: 1,
								},
							},
							{
								Kind:   "fq_codel",
								Handle: "10",
								Parent: "1:10",
								Stats: &tc.Stats{
									SentBytes:      1024,
									SentPackets:    8,
									BacklogBytes:   10 * 1024,
									BacklogPackets: 7,
								},
							},
						},
					},
				}, info.Interfaces)
			},
		},
		{
			name:    "linux: a sent count that is not a number is 0",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 Sent x bytes 2 pkt (dropped 1, overlimits 0 requeues 0)
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(&tc.Stats{SentPackets: 2, Dropped: 1}, info.Interfaces[0].QDiscs[0].Stats)
			},
		},
		{
			name:    "linux: a backlog in Mb is in bytes",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog 2Mb 0p
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(
					&tc.Stats{BacklogBytes: 2 * 1024 * 1024},
					info.Interfaces[0].QDiscs[0].Stats,
				)
			},
		},
		{
			name:    "linux: a backlog in Gb is in bytes",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog 1Gb 3p
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(
					&tc.Stats{BacklogBytes: 1 << 30, BacklogPackets: 3},
					info.Interfaces[0].QDiscs[0].Stats,
				)
			},
		},
		{
			name:    "linux: backlog packets that are not a number are 0",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog 9b zp
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(&tc.Stats{BacklogBytes: 9}, info.Interfaces[0].QDiscs[0].Stats)
			},
		},
		{
			name:    "linux: a backlog size with an unknown unit is 0",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog 5Tb 2p
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(&tc.Stats{BacklogPackets: 2}, info.Interfaces[0].QDiscs[0].Stats)
			},
		},
		{
			name:    "linux: a negative backlog size is 0",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog -2b -1p
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(&tc.Stats{}, info.Interfaces[0].QDiscs[0].Stats)
			},
		},
		{
			name:    "linux: a backlog size with no unit is 0",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog 12 4p
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(&tc.Stats{BacklogPackets: 4}, info.Interfaces[0].QDiscs[0].Stats)
			},
		},
		{
			name:    "linux: a backlog line with no size gives empty stats",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(&tc.Stats{}, info.Interfaces[0].QDiscs[0].Stats)
			},
		},
		{
			name:    "linux: a backlog line with no packets keeps its size",
			variant: "linux",
			exec: sourcetest.Commands{Out: map[string]string{tcLine: `qdisc pfifo 1: dev eth0 root
 backlog 9b
`}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Require().Len(info.Interfaces, 1)
				s.Require().Len(info.Interfaces[0].QDiscs, 1)
				s.Equal(&tc.Stats{BacklogBytes: 9}, info.Interfaces[0].QDiscs[0].Stats)
			},
		},
		{
			name:    "linux: tc returns qdisc data",
			variant: "linux",
			exec:    sourcetest.Commands{Out: map[string]string{tcLine: tcOut}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Equal([]tc.Interface{
					{
						Name: "lo",
						QDiscs: []tc.QDisc{
							{
								Kind:   "noqueue",
								Handle: "0",
								Parent: "root",
								Stats:  &tc.Stats{},
							},
						},
					},
					{
						Name: "eth0",
						QDiscs: []tc.QDisc{
							{
								Kind:   "fq_codel",
								Handle: "0",
								Parent: "root",
								Stats:  &tc.Stats{SentBytes: 4096, SentPackets: 32},
							},
						},
					},
					{
						Name: "eth1",
						QDiscs: []tc.QDisc{
							{Kind: "pfifo_fast", Handle: "0", Parent: "1:1"},
						},
					},
				}, info.Interfaces)
			},
		},
		{
			name:    "linux: no tc on the host gives no fact",
			variant: "linux",
			exec: sourcetest.Commands{
				Err: map[string]error{tcLine: fmt.Errorf("exec tc: %w", exec.ErrNotFound)},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: tc fails, the error is returned",
			variant: "linux",
			exec: sourcetest.Commands{
				Err: map[string]error{tcLine: errors.New("exit status 2")},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.EqualError(err, "tc -s qdisc show: exit status 2")
			},
		},
		{
			name:    "linux: no commands gives no fact",
			variant: "linux",
			exec:    nil,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: empty output returns empty list",
			variant: "linux",
			exec:    sourcetest.Commands{Out: map[string]string{tcLine: ""}}.Runner(s.T()),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Equal([]tc.Interface{}, info.Interfaces)
			},
		},
		{
			name:    "linux: short qdisc lines skipped",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{tcLine: "qdisc noqueue 0:\n"},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Equal([]tc.Interface{}, info.Interfaces)
			},
		},
		{
			name:    "linux: non-qdisc lines and blank lines skipped",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					tcLine: "\n Sent 0 bytes\nqdisc fq_codel 0: dev eth0 root\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Equal([]tc.Interface{
					{
						Name: "eth0",
						QDiscs: []tc.QDisc{
							{Kind: "fq_codel", Handle: "0", Parent: "root"},
						},
					},
				}, info.Interfaces)
			},
		},
		{
			name:    "linux: qdisc line without dev keyword skipped",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{tcLine: "qdisc noqueue 0: root refcnt 2\n"},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*tc.Info)
				s.Require().True(ok)
				s.Equal([]tc.Interface{}, info.Interfaces)
			},
		},
		{
			name:    "darwin: unsupported",
			variant: "darwin",
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, collector.ErrUnsupported)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "fedora-42: no tc on the real host gives no fact",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "debian-13: the real tc -s qdisc show",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: realQDiscs("fq_codel", &tc.Stats{
				SentBytes:   392163171,
				SentPackets: 1367421,
				Requeues:    1,
			}),
		},
		{
			name:    "opensuse-leap-16.0: the real tc -s qdisc show",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: realQDiscs("pfifo_fast", &tc.Stats{
				SentBytes:   401804546,
				SentPackets: 1445411,
				Requeues:    3,
			}),
		},
		{
			name:    "ubuntu-24.04: the real tc -s qdisc show",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*tc.Info)
				s.Require().Len(info.Interfaces, 4)
				names := make([]string, 0, len(info.Interfaces))
				for _, i := range info.Interfaces {
					names = append(names, i.Name)
				}
				s.Equal([]string{"lo", "enp0s1", "docker0", "osapi0"}, names)
				q := info.Interfaces[1].QDiscs
				s.Require().Len(q, 1)
				s.Equal("fq_codel", q[0].Kind)
				s.Equal("0", q[0].Handle)
				s.Equal("root", q[0].Parent)
				s.Equal(&tc.Stats{
					SentBytes:   332895938,
					SentPackets: 1004212,
					Requeues:    33,
				}, q[0].Stats)
				s.Equal("noqueue", info.Interfaces[0].QDiscs[0].Kind)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = tc.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				exec := tt.exec
				if exec == nil {
					// No commands: a host with none, never the real one.
					exec = sourcetest.Commands{}.Runner(s.T())
				}
				c = tc.NewWith(
					source.Sources{
						Family: family.Debian,
						Exec:   exec,
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			case "darwin":
				c = tc.NewWith(
					source.Sources{
						Family: family.Darwin,
						FS:     sourcetest.FS(s.T(), nil),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
