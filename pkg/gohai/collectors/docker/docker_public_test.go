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

package docker_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/docker"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// canned output constants.
const (
	versionOut    = "24.0.5\n"
	containersOut = `{"ID":"abc123","Names":"/web","Image":"nginx:latest","State":"running","Status":"Up 2 hours"}
{"ID":"def456","Names":"/db","Image":"postgres:15","State":"exited","Status":"Exited (0)"}
`
	imagesOut = `{"ID":"sha256:abc","Repository":"nginx","Tag":"latest","Size":"187MB","CreatedAt":"2026-11-01 10:00:00 +0000 UTC","Digest":"sha256:0123"}
{"ID":"sha256:def","Repository":"postgres","Tag":"15","Size":"379MB"}
`
)

type DockerPublicTestSuite struct {
	suite.Suite
}

func TestDockerPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DockerPublicTestSuite))
}

// buildMock creates a mock Executor that responds to all three docker
// commands. Pass nil/error to simulate failure for individual commands.
func buildMock(
	t *testing.T,
	versionOut []byte,
	versionErr error,
	psOut []byte,
	psErr error,
	imagesOut []byte,
	imagesErr error,
) source.Runner {
	t.Helper()
	ctrl := gomock.NewController(t)
	m := mocks.NewMockRunner(ctrl)
	if versionOut != nil || versionErr != nil {
		m.EXPECT().Execute(gomock.Any(), "docker", "version", "--format", "{{.Server.Version}}").
			Return(versionOut, versionErr).AnyTimes()
	}
	if psOut != nil || psErr != nil {
		m.EXPECT().
			Execute(gomock.Any(), "docker", "ps", "-a", "--no-trunc", "--format", "{{json .}}").
			Return(psOut, psErr).
			AnyTimes()
	}
	if imagesOut != nil || imagesErr != nil {
		m.EXPECT().Execute(gomock.Any(), "docker", "images", "--format", "{{json .}}").
			Return(imagesOut, imagesErr).AnyTimes()
	}
	inspect(m, []byte("[]"), nil)
	return m
}

// inspect makes m answer each docker inspect with out and err.
func inspect(
	m *mocks.MockRunner,
	out []byte,
	err error,
) {
	m.EXPECT().Execute(gomock.Any(), "docker", gomock.Cond(func(x any) bool {
		args, ok := x.([]string)

		return ok && len(args) > 0 && args[0] == "inspect"
	})).Return(out, err).AnyTimes()
}

// inspectOut is docker inspect of the two containers of containersOut: web
// publishes a port, mounts a volume, has a health check, labels and a restart
// policy, runs privileged with resource limits, was stopped by an OOM kill,
// and holds a secret in its environment; db has no command, health check,
// label or limit, with -1, docker's no limit of tasks, and publishes
// nothing.
const inspectOut = `[
  {
    "Id": "abc123",
    "Created": "2026-11-22T10:00:00.123456789Z",
    "Path": "nginx",
    "Args": ["-g", "daemon off;"],
    "State": {"StartedAt": "2026-11-22T10:00:01Z", "OOMKilled": true, "Health": {"Status": "healthy"}},
    "Config": {
      "Env": ["PATH=/usr/bin", "DB_PASSWORD=hunter2", "EMPTY"],
      "Labels": {"role": "web"}
    },
    "HostConfig": {
      "Privileged": true, "RestartPolicy": {"Name": "unless-stopped"},
      "Memory": 536870912, "MemoryReservation": 268435456, "NanoCpus": 1500000000,
      "CpuShares": 2048, "PidsLimit": 64, "BlkioWeight": 250
    },
    "Mounts": [
      {"Name": "data", "Type": "volume", "Source": "/var/lib/docker/volumes/data/_data", "Destination": "/data", "RW": true},
      {"Type": "bind", "Source": "/etc/nginx", "Destination": "/etc/nginx", "RW": false}
    ],
    "NetworkSettings": {
      "Ports": {
        "80/tcp": [{"HostIp": "0.0.0.0", "HostPort": "8080"}, {"HostIp": "::", "HostPort": "8080"}],
        "443/tcp": null
      },
      "Networks": {
        "frontend": {"IPAddress": "172.19.0.2", "Gateway": "172.19.0.1"},
        "bridge": {"IPAddress": "172.17.0.2", "Gateway": "172.17.0.1"}
      }
    }
  },
  {
    "Id": "def456",
    "Created": "2026-11-21T09:00:00Z",
    "State": {},
    "Config": {"Env": []},
    "HostConfig": {"PidsLimit": -1},
    "Mounts": [],
    "NetworkSettings": {"Ports": {}, "Networks": {}}
  },
  {
    "Id": "not-listed",
    "Created": "2026-11-20T09:00:00Z"
  }
]`

// inspectMock is a runner on which docker version, ps and images answer,
// and docker inspect answers out and err.
func inspectMock(
	t *testing.T,
	out []byte,
	err error,
) source.Runner {
	ctrl := gomock.NewController(t)
	m := mocks.NewMockRunner(ctrl)
	m.EXPECT().
		Execute(gomock.Any(), "docker", "version", "--format", "{{.Server.Version}}").
		Return([]byte(versionOut), nil)
	m.EXPECT().
		Execute(gomock.Any(), "docker", "ps", "-a", "--no-trunc", "--format", "{{json .}}").
		Return([]byte(containersOut), nil)
	// A cancelled inspect stops the collector before docker images.
	m.EXPECT().Execute(gomock.Any(), "docker", "images", "--format", "{{json .}}").
		Return([]byte(imagesOut), nil).
		MaxTimes(1)
	inspect(m, out, err)

	return m
}

func (s *DockerPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the docker collector, in software, opt-in",
			validateFunc: func(c collector.Collector) {
				s.Equal("docker", c.Name())
				s.Equal("software", string(c.Category()))
				s.False(c.DefaultEnabled())
				s.False(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Empty(c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(docker.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *DockerPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		exec         source.Runner
		validateFunc func(any, error)
	}{
		{
			name:    "linux: when inspect answers, each container has its details in sorted order, and no env value",
			variant: "linux",
			exec:    inspectMock(s.T(), []byte(inspectOut), nil),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				cs := info.Containers
				s.Require().Len(cs, 2)
				web := cs[0]
				s.Equal("abc123", web.ID)
				s.Equal("2026-11-22T10:00:00.123456789Z", web.Created)
				s.Equal("2026-11-22T10:00:01Z", web.StartedAt)
				s.Equal([]string{"nginx", "-g", "daemon off;"}, web.Command)
				s.Equal(map[string]string{"role": "web"}, web.Labels)
				s.Equal(new(true), web.Privileged)
				s.Equal("unless-stopped", web.RestartPolicy)
				s.Equal(&docker.Resources{
					Memory:            536870912,
					MemoryReservation: 268435456,
					NanoCPUs:          1500000000,
					CPUShares:         2048,
					PidsLimit:         64,
					BlkioWeight:       250,
				}, web.Resources)
				s.True(web.OOMKilled)
				s.Equal("healthy", web.Health)
				s.Equal([]string{"PATH", "DB_PASSWORD", "EMPTY"}, web.EnvNames)
				for _, n := range web.EnvNames {
					s.NotContains(n, "hunter2")
				}
				s.Equal([]docker.Mount{
					{
						Name:        "data",
						Type:        "volume",
						Source:      "/var/lib/docker/volumes/data/_data",
						Destination: "/data",
					},
					{Type: "bind", Source: "/etc/nginx", Destination: "/etc/nginx", ReadOnly: true},
				}, web.Mounts)
				s.Equal([]docker.Port{
					{ContainerPort: "443/tcp"},
					{ContainerPort: "80/tcp", HostIP: "0.0.0.0", HostPort: "8080"},
					{ContainerPort: "80/tcp", HostIP: "::", HostPort: "8080"},
				}, web.Ports)
				s.Equal([]docker.Network{
					{Name: "bridge", IPAddress: "172.17.0.2", Gateway: "172.17.0.1"},
					{Name: "frontend", IPAddress: "172.19.0.2", Gateway: "172.19.0.1"},
				}, web.Networks)

				db := cs[1]
				s.Equal("2026-11-21T09:00:00Z", db.Created)
				s.Nil(db.Command)
				s.Nil(db.Labels)
				s.Equal(new(false), db.Privileged)
				s.Equal(&docker.Resources{}, db.Resources)
				s.False(db.OOMKilled)
				s.Empty(db.Health)
				s.Nil(db.Ports)
				s.Nil(db.Mounts)
				s.Nil(db.Networks)
				s.Nil(db.EnvNames)
			},
		},
		{
			name:    "linux: when inspect has only one of the containers, the other is as ps gave it",
			variant: "linux",
			exec: inspectMock(
				s.T(),
				[]byte(`[{"Id": "def456", "Created": "2026-11-21T09:00:00Z"}]`),
				nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				cs := info.Containers
				s.Require().Len(cs, 2)
				s.Empty(cs[0].Created)
				s.Nil(cs[0].Privileged)
				s.Equal("2026-11-21T09:00:00Z", cs[1].Created)
			},
		},
		{
			name:    "linux: when inspect answers with JSON that is not a list, the containers are as ps gave them, with the error",
			variant: "linux",
			exec:    inspectMock(s.T(), []byte(`{"not": "a list"}`), nil),
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "docker inspect: parse: ")
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				cs := info.Containers
				s.Require().Len(cs, 2)
				s.Empty(cs[0].Created)
			},
		},
		{
			name:    "linux: when inspect fails for a container that went away, the others have their details",
			variant: "linux",
			exec: inspectMock(
				s.T(),
				[]byte(`[{"Id": "def456", "Created": "2026-11-21T09:00:00Z"}]`),
				errors.New("exit status 1: no such object: abc123"),
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				cs := info.Containers
				s.Require().Len(cs, 2)
				s.Empty(cs[0].Created)
				s.Equal("2026-11-21T09:00:00Z", cs[1].Created)
			},
		},
		{
			name:    "linux: when inspect fails, the containers are as ps gave them, with the error",
			variant: "linux",
			exec:    inspectMock(s.T(), nil, errors.New("daemon gone")),
			validateFunc: func(got any, err error) {
				s.EqualError(err, "docker inspect: daemon gone")
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				cs := info.Containers
				s.Require().Len(cs, 2)
				s.Empty(cs[0].Created)
				s.Equal("web", cs[0].Name)
			},
		},
		{
			name:    "linux: a cancelled docker inspect gives no fact",
			variant: "linux",
			exec:    inspectMock(s.T(), nil, context.Canceled),
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: docker present, full result",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut), nil,
				[]byte(containersOut), nil,
				[]byte(imagesOut), nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal(&docker.Info{
					Version: "24.0.5",
					Containers: []docker.Container{
						{
							ID:     "abc123",
							Name:   "web",
							Image:  "nginx:latest",
							State:  "running",
							Status: "Up 2 hours",
						},
						{
							ID:     "def456",
							Name:   "db",
							Image:  "postgres:15",
							State:  "exited",
							Status: "Exited (0)",
						},
					},
					Images: []docker.Image{
						{
							ID:         "sha256:abc",
							Repository: "nginx",
							Tag:        "latest",
							Size:       "187MB",
							CreatedAt:  "2026-11-01 10:00:00 +0000 UTC",
							Digest:     "sha256:0123",
						},
						{ID: "sha256:def", Repository: "postgres", Tag: "15", Size: "379MB"},
					},
				}, info)
			},
		},
		{
			name:    "linux: a failed docker version is an error",
			variant: "linux",
			exec: buildMock(
				s.T(),
				nil,
				errors.New("permission denied while trying to connect to the Docker daemon socket"),
				nil,
				nil,
				nil,
				nil,
			),
			validateFunc: func(got any, err error) {
				s.EqualError(
					err,
					"docker version: permission denied while trying to connect to the Docker daemon socket",
				)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: docker not on the PATH gives no fact",
			variant: "linux",
			exec: buildMock(
				s.T(),
				nil, fmt.Errorf("docker: %w", exec.ErrNotFound),
				nil, nil, nil, nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a cancelled context is an error",
			variant: "linux",
			exec:    buildMock(s.T(), nil, context.Canceled, nil, nil, nil, nil),
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a failed docker ps keeps the version and images",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut), nil,
				nil, errors.New("ps failed"),
				[]byte(imagesOut), nil,
			),
			validateFunc: func(got any, err error) {
				s.EqualError(err, "docker ps: ps failed")
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("24.0.5", info.Version)
				s.Nil(info.Containers)
				s.NotEmpty(info.Images)
			},
		},
		{
			name:    "linux: a cancelled docker ps gives no fact",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut), nil,
				nil, context.Canceled,
				[]byte(imagesOut), nil,
			),
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: no containers and no images give empty lists that the schema takes",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut), nil,
				[]byte(""), nil,
				[]byte(""), nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal([]docker.Container{}, info.Containers)
				s.Equal([]docker.Image{}, info.Images)
			},
		},
		{
			name:    "linux: a failed docker images keeps the version and containers",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut), nil,
				[]byte(containersOut), nil,
				nil, errors.New("images failed"),
			),
			validateFunc: func(got any, err error) {
				s.EqualError(err, "docker images: images failed")
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("24.0.5", info.Version)
				s.NotEmpty(info.Containers)
				s.Nil(info.Images)
			},
		},
		{
			name:    "linux: a cancelled docker images gives no fact",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut), nil,
				[]byte(containersOut), nil,
				nil, context.Canceled,
			),
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: blank lines in containers output skipped",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut),
				nil,
				[]byte(
					"\n"+`{"ID":"abc123","Names":"/web","Image":"nginx","State":"running","Status":"Up"}`+"\n\n",
				),
				nil,
				[]byte(""),
				nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal(&docker.Info{
					Version: "24.0.5",
					Containers: []docker.Container{
						{ID: "abc123", Name: "web", Image: "nginx", State: "running", Status: "Up"},
					},
					Images: []docker.Image{},
				}, info)
			},
		},
		{
			name:    "linux: a container line longer than 64 KiB keeps it and the next one",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut),
				nil,
				[]byte(
					`{"ID":"abc123","Names":"/web","Image":"nginx","State":"running","Status":"Up","Labels":"`+
						strings.Repeat(
							"a",
							70*1024,
						)+`"}`+"\n"+
						`{"ID":"def456","Names":"/db","Image":"postgres","State":"exited","Status":"Exited"}`+"\n",
				),
				nil,
				[]byte(
					`{"ID":"sha256:abc","Repository":"nginx","Tag":"`+strings.Repeat(
						"t",
						70*1024,
					)+`","Size":"187MB"}`+"\n"+
						`{"ID":"sha256:def","Repository":"postgres","Tag":"16","Size":"400MB"}`+"\n",
				),
				nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal([]docker.Container{
					{ID: "abc123", Name: "web", Image: "nginx", State: "running", Status: "Up"},
					{
						ID:     "def456",
						Name:   "db",
						Image:  "postgres",
						State:  "exited",
						Status: "Exited",
					},
				}, info.Containers)
				s.Len(info.Images, 2)
				s.Equal("postgres", info.Images[1].Repository)
			},
		},
		{
			name:    "linux: a containers line that is not JSON is an error, and the other lines are kept",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut),
				nil,
				[]byte(
					"not-json\n"+`{"ID":"abc123","Names":"/web","Image":"nginx","State":"running","Status":"Up"}`+"\n",
				),
				nil,
				[]byte(""),
				nil,
			),
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "docker ps: parse container line: ")
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal(&docker.Info{
					Version: "24.0.5",
					Containers: []docker.Container{
						{ID: "abc123", Name: "web", Image: "nginx", State: "running", Status: "Up"},
					},
					Images: []docker.Image{},
				}, info)
			},
		},
		{
			name:    "linux: blank lines in images output skipped",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut),
				nil,
				[]byte(""),
				nil,
				[]byte(
					"\n"+`{"ID":"sha256:abc","Repository":"nginx","Tag":"latest","Size":"187MB"}`+"\n\n",
				),
				nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal(&docker.Info{
					Version:    "24.0.5",
					Containers: []docker.Container{},
					Images: []docker.Image{
						{ID: "sha256:abc", Repository: "nginx", Tag: "latest", Size: "187MB"},
					},
				}, info)
			},
		},
		{
			name:    "linux: an images line that is not JSON is an error, and the other lines are kept",
			variant: "linux",
			exec: buildMock(
				s.T(),
				[]byte(versionOut),
				nil,
				[]byte(""),
				nil,
				[]byte(
					"bad-json\n"+`{"ID":"sha256:abc","Repository":"nginx","Tag":"latest","Size":"187MB"}`+"\n",
				),
				nil,
			),
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "docker images: parse image line: ")
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal(&docker.Info{
					Version:    "24.0.5",
					Containers: []docker.Container{},
					Images: []docker.Image{
						{ID: "sha256:abc", Repository: "nginx", Tag: "latest", Size: "187MB"},
					},
				}, info)
			},
		},
		{
			name:    "darwin: docker present, full result",
			variant: "darwin",
			exec: buildMock(
				s.T(),
				[]byte(versionOut), nil,
				[]byte(containersOut), nil,
				[]byte(imagesOut), nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*docker.Info)
				s.Require().True(ok)
				s.Equal(&docker.Info{
					Version: "24.0.5",
					Containers: []docker.Container{
						{
							ID:     "abc123",
							Name:   "web",
							Image:  "nginx:latest",
							State:  "running",
							Status: "Up 2 hours",
						},
						{
							ID:     "def456",
							Name:   "db",
							Image:  "postgres:15",
							State:  "exited",
							Status: "Exited (0)",
						},
					},
					Images: []docker.Image{
						{
							ID:         "sha256:abc",
							Repository: "nginx",
							Tag:        "latest",
							Size:       "187MB",
							CreatedAt:  "2026-11-01 10:00:00 +0000 UTC",
							Digest:     "sha256:0123",
						},
						{ID: "sha256:def", Repository: "postgres", Tag: "15", Size: "379MB"},
					},
				}, info)
			},
		},
		{
			name:    "darwin: docker absent, returns nil",
			variant: "darwin",
			exec: buildMock(
				s.T(),
				nil, fmt.Errorf("docker: %w", exec.ErrNotFound),
				nil, nil, nil, nil,
			),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "linux":
				c = docker.Key.NewWith(
					source.Sources{
						Family: family.Debian,
						Exec:   tt.exec,
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			case "darwin":
				c = docker.Key.NewWith(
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
