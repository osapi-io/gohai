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

package virtualbox_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/virtualbox"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of virtualbox is VBoxControl guestproperty enumerate: a line
// for each guest property, "Name: <name>, value: <value>, timestamp: <t>,
// flags: <flags>". The fixture has each property that the Guest Properties
// section of the manual names
// (https://www.virtualbox.org/manual/topics/guestadditions.html), with
// example values, so the keys are the names of the properties and the two
// other fields of a line.
const line = "VBoxControl guestproperty enumerate"

// The reasons that more than one key of the source shares, and the
// prefixes of the names of the properties.
const (
	windowsPart  = "a component of the Windows Guest Additions; gohai reads Linux and macOS guests"
	guestOwn     = "a fact of the guest that its own collectors read: kernel, platform, network"
	usersNow     = "changes as users log in; the sessions collector reads the sessions"
	addsSetting  = "a setting of the Guest Additions, not of the host"
	guestAdd     = "/VirtualBox/GuestAdd/"
	guestInfo    = "/VirtualBox/GuestInfo/"
	hostInfo     = "/VirtualBox/HostInfo/"
	components   = guestAdd + "Components/"
	guestNetwork = guestInfo + "Net/"
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		guestAdd + "Revision":       "guest_additions_revision",
		hostInfo + "GUI/LanguageID": "language_id",
		hostInfo + "VBoxRev":        "revision",
		hostInfo + "VBoxVer":        "version",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		"flags":     "the access flags of a property, not a fact",
		"timestamp": "changes as a property changes",
		guestAdd + "Version": "to map in phase 2: guest_additions_version, which reads " +
			"GuestAdd/VersionExt, a property that the manual does not name",
		guestAdd + "InstallDir":                "a path of the Guest Additions in the guest",
		guestAdd + "CheckHostVersion":          addsSetting,
		guestAdd + "DRMIpcRestricted":          addsSetting,
		guestAdd + "SharedFolders/MountDir":    addsSetting,
		guestAdd + "SharedFolders/MountPrefix": addsSetting,
		components + "VBoxControl.exe":         windowsPart,
		components + "VBoxDisp.dll":            windowsPart,
		components + "VBoxGuest.sys":           windowsPart,
		components + "VBoxHook.dll":            windowsPart,
		components + "VBoxMRXNP.dll":           windowsPart,
		components + "VBoxMouse.sys":           windowsPart,
		components + "VBoxSF.sys":              windowsPart,
		components + "VBoxService.exe":         windowsPart,
		components + "VBoxTray.exe":            windowsPart,
		components + "VBoxVideo.sys":           windowsPart,
		guestInfo + "OS/Product":               guestOwn,
		guestInfo + "OS/Release":               guestOwn,
		guestInfo + "OS/Version":               guestOwn,
		guestInfo + "OS/ServicePack":           guestOwn,
		guestInfo + "OS/LoggedInUsers":         usersNow,
		guestInfo + "OS/LoggedInUsersList":     usersNow,
		guestInfo + "OS/NoLoggedInUsers":       usersNow,
		guestNetwork + "Count":                 guestOwn,
		guestNetwork + "0/Status":              guestOwn,
		guestNetwork + "0/V4/Broadcast":        guestOwn,
		guestNetwork + "0/V4/IP":               guestOwn,
		guestNetwork + "0/V4/Netmask":          guestOwn,
		hostInfo + "VBoxVerExt":                "the version of the host with its build suffix; version has VBoxVer",
		hostInfo + "ResumeCounter":             "changes on each resume of the VM",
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
		validateFunc func(source []string, got any, err error)
	}{
		{
			name:    "each documented guest property is mapped or dropped",
			fixture: "testdata/documented/guestproperty-enumerate",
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
			out, err := os.ReadFile(tt.fixture)
			s.Require().NoError(err)
			// The keys of a line: its property's name, its timestamp and its flags.
			doc := map[string]any{}
			for l := range strings.Lines(string(out)) {
				for f := range strings.SplitSeq(strings.TrimSpace(l), ", ") {
					k, v, _ := strings.Cut(f, ": ")
					switch k {
					case "Name":
						doc[v] = true
					case "value":
					default:
						doc[k] = true
					}
				}
			}
			keys, err := unmapped.Keys(doc)
			s.Require().NoError(err)
			c := virtualbox.Key.NewWith(source.Sources{
				Family: family.Debian,
				Exec: sourcetest.Commands{
					Out: map[string]string{line: string(out)},
				}.Runner(
					s.T(),
				),
			})
			got, err := c.Collect(context.Background(), nil)
			tt.validateFunc(keys, got, err)
		})
	}
}
