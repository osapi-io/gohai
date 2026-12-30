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

package services_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/services"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// systemctlOut is a representative `systemctl list-units --type=service
// --all --no-pager --plain` output fragment.
const systemctlOut = `UNIT                        LOAD   ACTIVE   SUB     DESCRIPTION
ssh.service                 loaded active   running OpenSSH server daemon
cron.service                loaded active   running Regular background program
NetworkManager.service      loaded inactive dead    Network Manager

LOAD   = Reflects whether the unit definition was properly loaded.
`

// unitFilesOut is list-unit-files: ssh starts at boot, cron is enabled at
// runtime only, and NetworkManager is disabled although it is installed. A
// mount is a unit of a type that the collector does not list.
const unitFilesOut = `ssh.service                 enabled         enabled
cron.service                enabled-runtime enabled
NetworkManager.service      disabled        enabled
getty@.service              static          -
tmp.mount                   static          -
not-a-unit
`

// The command lines that the rows answer, as sourcetest.Commands keys them.
const (
	unitsLine     = "systemctl list-units --type=service,socket,timer --all --no-pager --plain"
	unitFilesLine = "systemctl list-unit-files --type=service,socket,timer --no-legend --no-pager"
	// showLine is systemctl show without its units: a row adds each unit
	// that only list-unit-files gave.
	showLine      = "systemctl show --property=Id,Description,Result --no-pager --"
	launchctlLine = "launchctl print system"
)

type ServicesPublicTestSuite struct {
	suite.Suite
}

func TestServicesPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ServicesPublicTestSuite))
}

func (s *ServicesPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the services collector, in software, opt-in",
			validateFunc: func(c collector.Collector) {
				s.Equal("services", c.Name())
				s.Equal("software", string(c.Category()))
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Empty(c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(services.Key.NewWith(source.Sources{}))
		})
	}
}

const launchctlServices = "system = {\n\ttype = system\n\tservice stats = {\n\t\tx = 1\n\t}\n" +
	"\tservices = {\n" +
	"\t\t     412      - \tcom.apple.cron\n" +
	"\t\t       0      0 \tio.osapi.app\n" +
	"\t\t       0     78 \tio.osapi.web\n" +
	"\t\t       0   (pe) \tcom.apple.lskdd\n" +
	"\t\tnot a row\n" +
	"\t}\n"

const launchctlDisabled = "\tdisabled services = {\n" +
	"\t\t\"io.osapi.app\" => disabled\n\t\t\"com.apple.cron\" => enabled\n" +
	"\t\t\"io.osapi.off\" => disabled\n\t\t\"io.osapi.idle\" => enabled\n\t}\n}\n"

func (s *ServicesPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		exec         source.Runner
		noSystemd    bool
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: a line over 64 KiB keeps the services after it",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "UNIT LOAD ACTIVE SUB DESCRIPTION\n" +
						"long.service loaded active running " + strings.Repeat("x", 70000) + "\n" +
						"ssh.service loaded active running OpenSSH server daemon\n",
					unitFilesLine: "ssh.service enabled enabled\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				var ssh services.Service
				for _, svc := range info.Services {
					if svc.Name == "ssh" {
						ssh = svc
					}
				}
				s.Equal("running", ssh.State)
				s.Equal("OpenSSH server daemon", ssh.Description)
			},
		},
		{
			name:    "linux: systemctl returns services",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{unitsLine: systemctlOut, unitFilesLine: unitFilesOut},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:          "ssh",
						Kind:          "service",
						State:         "running",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "OpenSSH server daemon",
					},
					{
						Name:          "cron",
						Kind:          "service",
						State:         "running",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled-runtime",
						Description:   "Regular background program",
					},
					{
						Name:          "NetworkManager",
						Kind:          "service",
						State:         "dead",
						Enabled:       false,
						Loaded:        true,
						UnitFileState: "disabled",
						Description:   "Network Manager",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: an instance takes the state of its template's unit file",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "getty@tty1.service       loaded    active   running Getty on tty1\n",
					unitFilesLine: "getty@.service           enabled   enabled\n" +
						"serial-getty@.service    disabled  enabled\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:          "getty@tty1",
						Kind:          "service",
						State:         "running",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "Getty on tty1",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: an instance with its own unit file keeps its own state",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "getty@tty2.service       loaded    inactive dead    Getty on tty2\n",
					unitFilesLine: "getty@.service           enabled   enabled\n" +
						"getty@tty2.service       masked    enabled\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Require().Len(info.Services, 1)
				s.Equal("getty@tty2", info.Services[0].Name)
				s.False(info.Services[0].Enabled)
				s.Equal("masked", info.Services[0].UnitFileState)
			},
		},
		{
			name:    "linux: an instance whose template is not listed has no unit-file state",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "user@1000.service        loaded    active   running User Manager for UID 1000\n",
					unitFilesLine: "getty@.service           enabled   enabled\n" +
						"ssh.service              enabled   enabled\n",
					showLine + " ssh.service": "",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				var user services.Service
				for _, svc := range info.Services {
					if svc.Name == "user@1000" {
						user = svc
					}
				}
				s.Equal("running", user.State)
				s.False(user.Enabled)
				s.Empty(user.UnitFileState)
			},
		},
		{
			name:    "linux: a unit whose LOAD is not loaded is not loaded",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "gone.service  not-found inactive dead gone.service\n" +
						"hidden.service masked   inactive dead hidden.service\n",
					unitFilesLine: unitFilesOut,
					showLine + " ssh.service cron.service NetworkManager.service": "",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Require().GreaterOrEqual(len(info.Services), 2)
				s.Equal("gone", info.Services[0].Name)
				s.False(info.Services[0].Loaded)
				s.Equal("hidden", info.Services[1].Name)
				s.False(info.Services[1].Loaded)
			},
		},
		{
			name:    "linux: a unit that systemd has not loaded is in the list, from its unit file, with its description",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine:     "ssh.service loaded active running OpenSSH server daemon\n",
					unitFilesLine: "ssh.service enabled enabled\nlabcheck.service disabled enabled\n",
					// show prints the properties in its own order.
					showLine + " labcheck.service": "Description=Lab check\nId=labcheck.service\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:          "ssh",
						Kind:          "service",
						State:         "running",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "OpenSSH server daemon",
					},
					{
						Name:          "labcheck",
						Kind:          "service",
						State:         "dead",
						Enabled:       false,
						UnitFileState: "disabled",
						Description:   "Lab check",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: systemctl show fails: the units with no description and the error",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine:     "ssh.service loaded active running OpenSSH server daemon\n",
					unitFilesLine: "ssh.service enabled enabled\nlabcheck.service disabled enabled\n",
				},
				Err: map[string]error{showLine + " labcheck.service": errors.New("boom")},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().EqualError(err, "systemctl show: boom")
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Require().Len(info.Services, 2)
				s.Equal("OpenSSH server daemon", info.Services[0].Description)
				s.Equal("labcheck", info.Services[1].Name)
				s.Empty(info.Services[1].Description)
			},
		},
		{
			name:    "linux: an alias, a template and a unit listed twice are in the list once",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "",
					unitFilesLine: "dbus-org.freedesktop.resolve1.service alias -\n" +
						"getty@.service static -\n" +
						"masked.service masked enabled\n" +
						"masked.service masked enabled\n",
					// systemd describes a unit that has no Description= by
					// its name.
					showLine + " masked.service": "Id=masked.service\nDescription=masked.service\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:          "masked",
						Kind:          "service",
						State:         "dead",
						Enabled:       false,
						UnitFileState: "masked",
						Description:   "masked.service",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: a unit that runs is not enabled unless its unit file is",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine:     systemctlOut,
					unitFilesLine: "ssh.service disabled enabled\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				// The ssh unit runs but is disabled.
				s.False(info.Services[0].Enabled)
			},
		},
		{
			name:    "linux: list-unit-files fails: the loaded services and the error",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{unitsLine: systemctlOut},
				Err: map[string]error{unitFilesLine: errors.New("boom")},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "systemctl list-unit-files: boom")
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.NotEmpty(info.Services)
				s.Equal("ssh", info.Services[0].Name)
				s.False(info.Services[0].Enabled)
			},
		},
		{
			name:    "linux: no systemctl: empty list",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{unitFilesLine: unitFilesOut},
				Err: map[string]error{unitsLine: fmt.Errorf("systemctl: %w", exec.ErrNotFound)},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{}, info.Services)
			},
		},
		{
			name:    "linux: systemctl fails on a systemd host: an error",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{unitFilesLine: unitFilesOut},
				Err: map[string]error{unitsLine: errors.New("signal: killed")},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "systemctl list-units: signal: killed")
				s.Exactly(nil, got)
			},
		},
		{
			name:      "linux: a host that systemd did not boot: empty list, no systemctl",
			variant:   "linux",
			noSystemd: true,
			exec:      mocks.NewMockRunner(gomock.NewController(s.T())),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{}, info.Services)
			},
		},
		{
			name:    "linux: no commands returns empty list",
			variant: "linux",
			exec:    nil,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{}, info.Services)
			},
		},
		{
			name:    "linux: empty output returns empty list",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{unitsLine: "", unitFilesLine: ""},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{}, info.Services)
			},
		},
		{
			name:    "linux: a unit that failed has the result of its last run",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "osapi-app.service loaded failed failed osapi app\n" +
						"ssh.service loaded active running OpenSSH server daemon\n",
					unitFilesLine: "osapi-app.service enabled enabled\n" +
						"ssh.service enabled enabled\n",
					showLine + " osapi-app.service": "Id=osapi-app.service\nDescription=osapi app\n" +
						"Result=oom-kill\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:          "osapi-app",
						Kind:          "service",
						State:         "failed",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "osapi app",
						Result:        "oom-kill",
					},
					{
						Name:          "ssh",
						Kind:          "service",
						State:         "running",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "OpenSSH server daemon",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: a socket and a service of the same name are two units",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "ssh.service loaded active running OpenSSH server daemon\n" +
						"ssh.socket loaded active listening OpenBSD Secure Shell server socket\n",
					unitFilesLine: "ssh.service disabled enabled\n" +
						"ssh.socket enabled enabled\n" +
						"osapi-app@.socket static -\n" +
						"osapi-broker.socket disabled enabled\n",
					showLine + " osapi-broker.socket": "Id=osapi-broker.socket\nDescription=osapi broker socket\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:          "ssh",
						Kind:          "service",
						State:         "running",
						Enabled:       false,
						Loaded:        true,
						UnitFileState: "disabled",
						Description:   "OpenSSH server daemon",
					},
					{
						Name:          "ssh",
						Kind:          "socket",
						State:         "listening",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "OpenBSD Secure Shell server socket",
					},
					{
						Name:          "osapi-broker",
						Kind:          "socket",
						State:         "dead",
						UnitFileState: "disabled",
						Description:   "osapi broker socket",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: a timer is a unit of the kind timer",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "fstrim.service loaded inactive dead Discard unused blocks\n" +
						"fstrim.timer loaded active waiting Discard unused blocks once a week\n",
					unitFilesLine: "fstrim.service static -\n" +
						"fstrim.timer enabled enabled\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:          "fstrim",
						Kind:          "service",
						State:         "dead",
						Loaded:        true,
						UnitFileState: "static",
						Description:   "Discard unused blocks",
					},
					{
						Name:          "fstrim",
						Kind:          "timer",
						State:         "waiting",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "Discard unused blocks once a week",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: a unit of another type is skipped",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{
					unitsLine: "not-a-service-line\n" +
						"tmp.mount loaded active mounted Temporary Directory\n" +
						"ssh.service loaded active running OpenSSH\n",
					unitFilesLine: unitFilesOut,
					showLine + " cron.service NetworkManager.service": "Id=cron.service\n" +
						"Description=Regular background program\n\n" +
						"Id=NetworkManager.service\nDescription=Network Manager\n",
				},
			}.Runner(
				s.T(),
			),
			// The unit files of the other tests add cron and NetworkManager.
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				// The getty@ unit is a template, so it is not in the list.
				s.Equal([]services.Service{
					{
						Name:          "ssh",
						Kind:          "service",
						State:         "running",
						Enabled:       true,
						Loaded:        true,
						UnitFileState: "enabled",
						Description:   "OpenSSH",
					},
					{
						Name:          "cron",
						Kind:          "service",
						State:         "dead",
						Enabled:       true,
						UnitFileState: "enabled-runtime",
						Description:   "Regular background program",
					},
					{
						Name:          "NetworkManager",
						Kind:          "service",
						State:         "dead",
						Enabled:       false,
						UnitFileState: "disabled",
						Description:   "Network Manager",
					},
				}, info.Services)
			},
		},
		{
			name:    "linux: short field lines skipped",
			variant: "linux",
			exec: sourcetest.Commands{
				Out: map[string]string{unitsLine: "ssh.service loaded\n", unitFilesLine: ""},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{}, info.Services)
			},
		},
		{
			name:    "darwin: each daemon, with its state and whether it is enabled, and the ones not loaded",
			variant: "darwin",
			exec: sourcetest.Commands{
				Out: map[string]string{launchctlLine: launchctlServices + launchctlDisabled},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:    "com.apple.cron",
						Kind:    "service",
						State:   "running",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
					{
						Name:    "io.osapi.app",
						Kind:    "service",
						State:   "dead",
						Enabled: false,
						Loaded:  true,
						Type:    "launchd",
					},
					{
						Name:    "io.osapi.web",
						Kind:    "service",
						State:   "failed",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
					{
						Name:    "com.apple.lskdd",
						Kind:    "service",
						State:   "dead",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
					{
						Name:    "io.osapi.idle",
						Kind:    "service",
						State:   "dead",
						Enabled: true,
						Type:    "launchd",
					},
					{
						Name:    "io.osapi.off",
						Kind:    "service",
						State:   "dead",
						Enabled: false,
						Type:    "launchd",
					},
				}, info.Services)
			},
		},
		{
			name:    "darwin: no disabled block: each is enabled",
			variant: "darwin",
			exec: sourcetest.Commands{
				Out: map[string]string{launchctlLine: launchctlServices + "}\n"},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:    "com.apple.cron",
						Kind:    "service",
						State:   "running",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
					{
						Name:    "io.osapi.app",
						Kind:    "service",
						State:   "dead",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
					{
						Name:    "io.osapi.web",
						Kind:    "service",
						State:   "failed",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
					{
						Name:    "com.apple.lskdd",
						Kind:    "service",
						State:   "dead",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
				}, info.Services)
			},
		},
		{
			name:    "darwin: output that stops inside the services block",
			variant: "darwin",
			exec: sourcetest.Commands{
				Out: map[string]string{
					launchctlLine: "\tservices = {\n\t\t     412      - \tcom.apple.cron\n",
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{
					{
						Name:    "com.apple.cron",
						Kind:    "service",
						State:   "running",
						Enabled: true,
						Loaded:  true,
						Type:    "launchd",
					},
				}, info.Services)
			},
		},
		{
			name:    "darwin: no launchctl is an empty list",
			variant: "darwin",
			exec: sourcetest.Commands{
				Err: map[string]error{
					launchctlLine: fmt.Errorf("exec launchctl: %w", exec.ErrNotFound),
				},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*services.Info)
				s.Require().True(ok)
				s.Equal([]services.Service{}, info.Services)
			},
		},
		{
			name:    "darwin: a launchctl that fails is an error",
			variant: "darwin",
			exec: sourcetest.Commands{
				Err: map[string]error{launchctlLine: errors.New("exec launchctl: exit status 5")},
			}.Runner(
				s.T(),
			),
			validateFunc: func(got any, err error) {
				s.Require().EqualError(err, "launchctl print system: exec launchctl: exit status 5")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real systemctl list-units and list-unit-files",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				// The capture has no systemctl show line: it names each unit
				// that systemd has not loaded, and no file name holds them.
				s.Require().ErrorContains(err, "systemctl show: ")
				info := got.(*services.Info)
				i := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "ssh" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(i, 0)
				s.Equal("running", info.Services[i].State)
				s.True(info.Services[i].Loaded)
				s.Equal("disabled", info.Services[i].UnitFileState)
				s.False(info.Services[i].Enabled)
				j := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "systemd-journald" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(j, 0)
				s.Equal("static", info.Services[j].UnitFileState)
				k := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool {
						return v.Name == "systemd-journald" && v.Kind == "socket"
					},
				)
				s.Require().GreaterOrEqual(k, 0)
				s.Equal("running", info.Services[k].State)
				s.Equal("static", info.Services[k].UnitFileState)
			},
		},
		{
			name:    "debian-13: the real systemctl list-units and list-unit-files",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				// The capture has no systemctl show line: it names each unit
				// that systemd has not loaded, and no file name holds them.
				s.Require().ErrorContains(err, "systemctl show: ")
				info := got.(*services.Info)
				i := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "ssh" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(i, 0)
				s.Equal("running", info.Services[i].State)
				s.True(info.Services[i].Loaded)
				s.Equal("enabled", info.Services[i].UnitFileState)
				s.True(info.Services[i].Enabled)
				j := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "systemd-journald" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(j, 0)
				s.Equal("static", info.Services[j].UnitFileState)
				k := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool {
						return v.Name == "systemd-journald" && v.Kind == "socket"
					},
				)
				s.Require().GreaterOrEqual(k, 0)
				s.Equal("running", info.Services[k].State)
				s.Equal("static", info.Services[k].UnitFileState)
				s.False(
					slices.ContainsFunc(
						info.Services,
						func(v services.Service) bool { return v.Name == "sshd" && v.Kind == "service" },
					),
				)
			},
		},
		{
			name:    "fedora-42: the real systemctl list-units and list-unit-files",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				// The capture has no systemctl show line: it names each unit
				// that systemd has not loaded, and no file name holds them.
				s.Require().ErrorContains(err, "systemctl show: ")
				info := got.(*services.Info)
				i := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "sshd" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(i, 0)
				s.Equal("running", info.Services[i].State)
				s.True(info.Services[i].Loaded)
				s.Equal("enabled", info.Services[i].UnitFileState)
				s.True(info.Services[i].Enabled)
				j := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "systemd-journald" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(j, 0)
				s.Equal("static", info.Services[j].UnitFileState)
				k := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool {
						return v.Name == "systemd-journald" && v.Kind == "socket"
					},
				)
				s.Require().GreaterOrEqual(k, 0)
				s.Equal("running", info.Services[k].State)
				s.Equal("static", info.Services[k].UnitFileState)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real systemctl list-units and list-unit-files",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				// The capture has no systemctl show line: it names each unit
				// that systemd has not loaded, and no file name holds them.
				s.Require().ErrorContains(err, "systemctl show: ")
				info := got.(*services.Info)
				i := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "sshd" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(i, 0)
				s.Equal("running", info.Services[i].State)
				s.True(info.Services[i].Loaded)
				s.Equal("enabled", info.Services[i].UnitFileState)
				s.True(info.Services[i].Enabled)
				j := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "systemd-journald" && v.Kind == "service" },
				)
				s.Require().GreaterOrEqual(j, 0)
				s.Equal("static", info.Services[j].UnitFileState)
				k := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool {
						return v.Name == "systemd-journald" && v.Kind == "socket"
					},
				)
				s.Require().GreaterOrEqual(k, 0)
				s.Equal("running", info.Services[k].State)
				s.Equal("static", info.Services[k].UnitFileState)
			},
		},
		{
			name:    "macos-26.5: the real launchctl print system",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*services.Info)
				i := slices.IndexFunc(
					info.Services,
					func(v services.Service) bool { return v.Name == "com.apple.syslogd" },
				)
				s.Require().GreaterOrEqual(i, 0)
				s.Equal("running", info.Services[i].State)
				s.Equal("launchd", info.Services[i].Type)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = services.Key.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				fs := memfs.New()
				if !tt.noSystemd {
					s.Require().NoError(fs.MkdirAll("/run/systemd/system", 0o755))
				}
				exec := tt.exec
				if exec == nil {
					// No commands: a host with none, never the real one.
					exec = sourcetest.Commands{}.Runner(s.T())
				}
				c = services.Key.NewWith(source.Sources{Family: family.Debian, FS: fs, Exec: exec})
			case "darwin":
				c = services.Key.NewWith(
					source.Sources{
						Family: family.Darwin,
						Exec:   tt.exec,
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}

func (s *ServicesPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux runs systemctl when systemd runs the host",
			detect: "debian",
			validateFunc: func(r collector.Reads) {
				s.Contains(
					r.Commands,
					"systemctl show --property=Id,Description,Result --no-pager -- <unit>...",
				)
			},
		},
		{
			name:   "macOS reads nothing more",
			detect: "darwin",
			validateFunc: func(r collector.Reads) {
				s.Empty(r)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := services.Key.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}
