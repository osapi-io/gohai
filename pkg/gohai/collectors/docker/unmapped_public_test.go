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
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/docker"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The command lines of docker that the collector runs.
const (
	versionLine = "docker version --format {{.Server.Version}}"
	psLine      = "docker ps -a --no-trunc --format {{json .}}"
	imagesLine  = "docker images --format {{json .}}"
)

// The source of docker is the output of four commands: the version of the
// server, a JSON line for each container from docker ps, the JSON of
// docker inspect for those containers, and a JSON line for each image from
// docker images. The ubuntu-24.04 fixture comes from ubuntu-1 of the lab,
// through scripts/fixtures/capture.sh: it has no container and one image.
// The documented fixture has every key of Docker's documentation, with
// example values: the --format placeholders of docker ps
// (https://docs.docker.com/reference/cli/docker/container/ls/) except
// .Label, a function, the placeholders of docker images
// (https://docs.docker.com/reference/cli/docker/image/ls/), and the
// response of "Inspect a container" of Engine API v1.47
// (https://docs.docker.com/reference/api/engine/version/v1.47/), with one
// example key in each map, such as the port 80/tcp and the network bridge.
// The reasons that more than one key of the source shares.
const (
	runtimeSetting = "a setting of the container that docker run or create gives, not a fact that osapi reads"
	networkSetting = "a setting of the container's endpoint on its network; the fact has the network's name, address and gateway"
	deprecated     = "deprecated in the API: never set, or set only on the default bridge, whose address the fact has"
	stateNow       = "the state of the container now; the fact has the State and Status of docker ps"
	healthLog      = "the log of the health check, which changes on each check"
	diskUse        = "the disk space of the container or the image, which changes as it writes"
	daemonPath     = "a path in the data directory of Docker"
	daemonSetting  = "the storage driver, a setting of the daemon"
	confinement    = "the confinement that the daemon gives the container"
	changes        = "changes on each run of the container or of docker"
	sameCommand    = "the command of inspect's Path and Args, quoted and cut"
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		"images[].ID":                    "images[].id",
		"images[].Repository":            "images[].repository",
		"images[].Size":                  "images[].size",
		"images[].Tag":                   "images[].tag",
		"inspect[].Config.Env[]":         "containers[].env_names[]",
		"inspect[].Created":              "containers[].created",
		"inspect[].Id":                   "containers[].id",
		"inspect[].Mounts[].Destination": "containers[].mounts[].destination",
		"inspect[].Mounts[].RW":          "containers[].mounts[].read_only",
		"inspect[].Mounts[].Source":      "containers[].mounts[].source",
		"inspect[].Mounts[].Type":        "containers[].mounts[].type",
		"inspect[].NetworkSettings.Networks.bridge.Gateway":   "containers[].networks[].gateway",
		"inspect[].NetworkSettings.Networks.bridge.IPAddress": "containers[].networks[].ip_address",
		"inspect[].NetworkSettings.Ports.80/tcp[].HostIp":     "containers[].ports[].host_ip",
		"inspect[].NetworkSettings.Ports.80/tcp[].HostPort":   "containers[].ports[].host_port",
		"inspect[].State.Health.Status":                       "containers[].health",
		"ps[].ID":                                             "containers[].id",
		"ps[].Image":                                          "containers[].image",
		"ps[].Names":                                          "containers[].name",
		"ps[].State":                                          "containers[].state",
		"ps[].Status":                                         "containers[].status",
		"version":                                             "version",
	}

	// realOnly are the keys of the real image line that the documentation
	// does not list, and why the fact drops them.
	realOnly = map[string]string{
		"images[].Containers": "changes as containers start and stop: the count of containers of the image",
		"images[].SharedSize": diskUse,
		"images[].UniqueSize": diskUse,
	}

	// dropped is each key of the documented source that the fact drops, and
	// why.
	dropped = map[string]string{
		"images[].CreatedAt":                                                    "to map in phase 2: images[].created",
		"images[].CreatedSince":                                                 changes,
		"images[].Digest":                                                       "to map in phase 2: images[].digest",
		"inspect[].AppArmorProfile":                                             confinement,
		"inspect[].Args[]":                                                      "to map in phase 2: containers[].command",
		"inspect[].Config.ArgsEscaped":                                          runtimeSetting,
		"inspect[].Config.AttachStderr":                                         runtimeSetting,
		"inspect[].Config.AttachStdin":                                          runtimeSetting,
		"inspect[].Config.AttachStdout":                                         runtimeSetting,
		"inspect[].Config.Cmd[]":                                                runtimeSetting,
		"inspect[].Config.Domainname":                                           "the domain inside the container, not of the host",
		"inspect[].Config.Entrypoint[]":                                         runtimeSetting,
		"inspect[].Config.ExposedPorts.80/tcp":                                  runtimeSetting,
		"inspect[].Config.Healthcheck.Interval":                                 runtimeSetting,
		"inspect[].Config.Healthcheck.Retries":                                  runtimeSetting,
		"inspect[].Config.Healthcheck.StartInterval":                            runtimeSetting,
		"inspect[].Config.Healthcheck.StartPeriod":                              runtimeSetting,
		"inspect[].Config.Healthcheck.Test[]":                                   runtimeSetting,
		"inspect[].Config.Healthcheck.Timeout":                                  runtimeSetting,
		"inspect[].Config.Hostname":                                             "the hostname inside the container, not of the host",
		"inspect[].Config.Image":                                                "the image name that docker ps gives",
		"inspect[].Config.Labels.role":                                          "to map in phase 2: containers[].labels",
		"inspect[].Config.MacAddress":                                           deprecated,
		"inspect[].Config.NetworkDisabled":                                      runtimeSetting,
		"inspect[].Config.OnBuild[]":                                            runtimeSetting,
		"inspect[].Config.OpenStdin":                                            runtimeSetting,
		"inspect[].Config.Shell[]":                                              runtimeSetting,
		"inspect[].Config.StdinOnce":                                            runtimeSetting,
		"inspect[].Config.StopSignal":                                           runtimeSetting,
		"inspect[].Config.StopTimeout":                                          runtimeSetting,
		"inspect[].Config.Tty":                                                  runtimeSetting,
		"inspect[].Config.User":                                                 runtimeSetting,
		"inspect[].Config.Volumes./data":                                        runtimeSetting,
		"inspect[].Config.WorkingDir":                                           runtimeSetting,
		"inspect[].Driver":                                                      daemonSetting,
		"inspect[].ExecIDs[]":                                                   changes,
		"inspect[].GraphDriver.Data.MergedDir":                                  daemonPath,
		"inspect[].GraphDriver.Name":                                            daemonSetting,
		"inspect[].HostConfig.Annotations.example":                              runtimeSetting,
		"inspect[].HostConfig.AutoRemove":                                       runtimeSetting,
		"inspect[].HostConfig.Binds[]":                                          runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceReadBps[].Path":                        runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceReadBps[].Rate":                        runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceReadIOps[].Path":                       runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceReadIOps[].Rate":                       runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceWriteBps[].Path":                       runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceWriteBps[].Rate":                       runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceWriteIOps[].Path":                      runtimeSetting,
		"inspect[].HostConfig.BlkioDeviceWriteIOps[].Rate":                      runtimeSetting,
		"inspect[].HostConfig.BlkioWeight":                                      runtimeSetting,
		"inspect[].HostConfig.BlkioWeightDevice[].Path":                         runtimeSetting,
		"inspect[].HostConfig.BlkioWeightDevice[].Weight":                       runtimeSetting,
		"inspect[].HostConfig.CapAdd[]":                                         runtimeSetting,
		"inspect[].HostConfig.CapDrop[]":                                        runtimeSetting,
		"inspect[].HostConfig.Cgroup":                                           runtimeSetting,
		"inspect[].HostConfig.CgroupParent":                                     runtimeSetting,
		"inspect[].HostConfig.CgroupnsMode":                                     runtimeSetting,
		"inspect[].HostConfig.ConsoleSize[]":                                    runtimeSetting,
		"inspect[].HostConfig.ContainerIDFile":                                  runtimeSetting,
		"inspect[].HostConfig.CpuCount":                                         runtimeSetting,
		"inspect[].HostConfig.CpuPercent":                                       runtimeSetting,
		"inspect[].HostConfig.CpuPeriod":                                        runtimeSetting,
		"inspect[].HostConfig.CpuQuota":                                         runtimeSetting,
		"inspect[].HostConfig.CpuRealtimePeriod":                                runtimeSetting,
		"inspect[].HostConfig.CpuRealtimeRuntime":                               runtimeSetting,
		"inspect[].HostConfig.CpuShares":                                        runtimeSetting,
		"inspect[].HostConfig.CpusetCpus":                                       runtimeSetting,
		"inspect[].HostConfig.CpusetMems":                                       runtimeSetting,
		"inspect[].HostConfig.DeviceCgroupRules[]":                              runtimeSetting,
		"inspect[].HostConfig.DeviceRequests[].Capabilities[][]":                runtimeSetting,
		"inspect[].HostConfig.DeviceRequests[].Count":                           runtimeSetting,
		"inspect[].HostConfig.DeviceRequests[].DeviceIDs[]":                     runtimeSetting,
		"inspect[].HostConfig.DeviceRequests[].Driver":                          runtimeSetting,
		"inspect[].HostConfig.DeviceRequests[].Options.example":                 runtimeSetting,
		"inspect[].HostConfig.Devices[].CgroupPermissions":                      runtimeSetting,
		"inspect[].HostConfig.Devices[].PathInContainer":                        runtimeSetting,
		"inspect[].HostConfig.Devices[].PathOnHost":                             runtimeSetting,
		"inspect[].HostConfig.DnsOptions[]":                                     runtimeSetting,
		"inspect[].HostConfig.DnsSearch[]":                                      runtimeSetting,
		"inspect[].HostConfig.Dns[]":                                            runtimeSetting,
		"inspect[].HostConfig.ExtraHosts[]":                                     runtimeSetting,
		"inspect[].HostConfig.GroupAdd[]":                                       runtimeSetting,
		"inspect[].HostConfig.IOMaximumBandwidth":                               runtimeSetting,
		"inspect[].HostConfig.IOMaximumIOps":                                    runtimeSetting,
		"inspect[].HostConfig.Init":                                             runtimeSetting,
		"inspect[].HostConfig.IpcMode":                                          runtimeSetting,
		"inspect[].HostConfig.Isolation":                                        runtimeSetting,
		"inspect[].HostConfig.KernelMemoryTCP":                                  runtimeSetting,
		"inspect[].HostConfig.Links[]":                                          runtimeSetting,
		"inspect[].HostConfig.LogConfig.Config.max-size":                        runtimeSetting,
		"inspect[].HostConfig.LogConfig.Type":                                   runtimeSetting,
		"inspect[].HostConfig.MaskedPaths[]":                                    runtimeSetting,
		"inspect[].HostConfig.Memory":                                           runtimeSetting,
		"inspect[].HostConfig.MemoryReservation":                                runtimeSetting,
		"inspect[].HostConfig.MemorySwap":                                       runtimeSetting,
		"inspect[].HostConfig.MemorySwappiness":                                 runtimeSetting,
		"inspect[].HostConfig.Mounts[].BindOptions.CreateMountpoint":            runtimeSetting,
		"inspect[].HostConfig.Mounts[].BindOptions.NonRecursive":                runtimeSetting,
		"inspect[].HostConfig.Mounts[].BindOptions.Propagation":                 runtimeSetting,
		"inspect[].HostConfig.Mounts[].BindOptions.ReadOnlyForceRecursive":      runtimeSetting,
		"inspect[].HostConfig.Mounts[].BindOptions.ReadOnlyNonRecursive":        runtimeSetting,
		"inspect[].HostConfig.Mounts[].Consistency":                             runtimeSetting,
		"inspect[].HostConfig.Mounts[].ReadOnly":                                runtimeSetting,
		"inspect[].HostConfig.Mounts[].Source":                                  runtimeSetting,
		"inspect[].HostConfig.Mounts[].Target":                                  runtimeSetting,
		"inspect[].HostConfig.Mounts[].TmpfsOptions.Mode":                       runtimeSetting,
		"inspect[].HostConfig.Mounts[].TmpfsOptions.Options[][]":                runtimeSetting,
		"inspect[].HostConfig.Mounts[].TmpfsOptions.SizeBytes":                  runtimeSetting,
		"inspect[].HostConfig.Mounts[].Type":                                    runtimeSetting,
		"inspect[].HostConfig.Mounts[].VolumeOptions.DriverConfig.Name":         runtimeSetting,
		"inspect[].HostConfig.Mounts[].VolumeOptions.DriverConfig.Options.type": runtimeSetting,
		"inspect[].HostConfig.Mounts[].VolumeOptions.Labels.role":               runtimeSetting,
		"inspect[].HostConfig.Mounts[].VolumeOptions.NoCopy":                    runtimeSetting,
		"inspect[].HostConfig.Mounts[].VolumeOptions.Subpath":                   runtimeSetting,
		"inspect[].HostConfig.NanoCpus":                                         runtimeSetting,
		"inspect[].HostConfig.NetworkMode":                                      runtimeSetting,
		"inspect[].HostConfig.OomKillDisable":                                   runtimeSetting,
		"inspect[].HostConfig.OomScoreAdj":                                      runtimeSetting,
		"inspect[].HostConfig.PidMode":                                          runtimeSetting,
		"inspect[].HostConfig.PidsLimit":                                        runtimeSetting,
		"inspect[].HostConfig.PortBindings.80/tcp[].HostIp":                     runtimeSetting,
		"inspect[].HostConfig.PortBindings.80/tcp[].HostPort":                   runtimeSetting,
		"inspect[].HostConfig.Privileged":                                       "to map in phase 2: containers[].privileged",
		"inspect[].HostConfig.PublishAllPorts":                                  runtimeSetting,
		"inspect[].HostConfig.ReadonlyPaths[]":                                  runtimeSetting,
		"inspect[].HostConfig.ReadonlyRootfs":                                   runtimeSetting,
		"inspect[].HostConfig.RestartPolicy.MaximumRetryCount":                  runtimeSetting,
		"inspect[].HostConfig.RestartPolicy.Name":                               "to map in phase 2: containers[].restart_policy",
		"inspect[].HostConfig.Runtime":                                          runtimeSetting,
		"inspect[].HostConfig.SecurityOpt[]":                                    runtimeSetting,
		"inspect[].HostConfig.ShmSize":                                          runtimeSetting,
		"inspect[].HostConfig.StorageOpt.size":                                  runtimeSetting,
		"inspect[].HostConfig.Sysctls.net.ipv4.ip_forward":                      runtimeSetting,
		"inspect[].HostConfig.Tmpfs./run":                                       runtimeSetting,
		"inspect[].HostConfig.UTSMode":                                          runtimeSetting,
		"inspect[].HostConfig.Ulimits[].Hard":                                   runtimeSetting,
		"inspect[].HostConfig.Ulimits[].Name":                                   runtimeSetting,
		"inspect[].HostConfig.Ulimits[].Soft":                                   runtimeSetting,
		"inspect[].HostConfig.UsernsMode":                                       runtimeSetting,
		"inspect[].HostConfig.VolumeDriver":                                     runtimeSetting,
		"inspect[].HostConfig.VolumesFrom[]":                                    runtimeSetting,
		"inspect[].HostnamePath":                                                daemonPath,
		"inspect[].HostsPath":                                                   daemonPath,
		"inspect[].Image":                                                       "the ID of the image; docker ps gives its name, and images[].id its ID",
		"inspect[].LogPath":                                                     daemonPath,
		"inspect[].MountLabel":                                                  confinement,
		"inspect[].Mounts[].Driver":                                             runtimeSetting,
		"inspect[].Mounts[].Mode":                                               runtimeSetting,
		"inspect[].Mounts[].Name":                                               "to map in phase 2: containers[].mounts[].name",
		"inspect[].Mounts[].Propagation":                                        runtimeSetting,
		"inspect[].Name":                                                        "the same as the Names of docker ps, with a leading /",
		"inspect[].NetworkSettings.Bridge":                                      networkSetting,
		"inspect[].NetworkSettings.EndpointID":                                  deprecated,
		"inspect[].NetworkSettings.Gateway":                                     deprecated,
		"inspect[].NetworkSettings.GlobalIPv6Address":                           deprecated,
		"inspect[].NetworkSettings.GlobalIPv6PrefixLen":                         deprecated,
		"inspect[].NetworkSettings.HairpinMode":                                 deprecated,
		"inspect[].NetworkSettings.IPAddress":                                   deprecated,
		"inspect[].NetworkSettings.IPPrefixLen":                                 deprecated,
		"inspect[].NetworkSettings.IPv6Gateway":                                 deprecated,
		"inspect[].NetworkSettings.LinkLocalIPv6Address":                        deprecated,
		"inspect[].NetworkSettings.LinkLocalIPv6PrefixLen":                      deprecated,
		"inspect[].NetworkSettings.MacAddress":                                  deprecated,
		"inspect[].NetworkSettings.Networks.bridge.Aliases[]":                   networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.DNSNames[]":                  networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.DriverOpts.mtu":              networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.EndpointID":                  networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.GlobalIPv6Address":           networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.GlobalIPv6PrefixLen":         networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.IPAMConfig.IPv4Address":      networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.IPAMConfig.IPv6Address":      networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.IPAMConfig.LinkLocalIPs[]":   networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.IPPrefixLen":                 networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.IPv6Gateway":                 networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.Links[]":                     networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.MacAddress":                  networkSetting,
		"inspect[].NetworkSettings.Networks.bridge.NetworkID":                   networkSetting,
		"inspect[].NetworkSettings.SandboxID":                                   changes,
		"inspect[].NetworkSettings.SandboxKey":                                  changes,
		"inspect[].NetworkSettings.SecondaryIPAddresses[].Addr":                 deprecated,
		"inspect[].NetworkSettings.SecondaryIPAddresses[].PrefixLen":            deprecated,
		"inspect[].NetworkSettings.SecondaryIPv6Addresses[].Addr":               deprecated,
		"inspect[].NetworkSettings.SecondaryIPv6Addresses[].PrefixLen":          deprecated,
		"inspect[].Path":                                                        "to map in phase 2: containers[].command",
		"inspect[].Platform":                                                    "the OS of the image, linux for each container on Linux",
		"inspect[].ProcessLabel":                                                confinement,
		"inspect[].ResolvConfPath":                                              daemonPath,
		"inspect[].RestartCount":                                                changes,
		"inspect[].SizeRootFs":                                                  diskUse,
		"inspect[].SizeRw":                                                      diskUse,
		"inspect[].State.Dead":                                                  stateNow,
		"inspect[].State.Error":                                                 stateNow,
		"inspect[].State.ExitCode":                                              stateNow,
		"inspect[].State.FinishedAt":                                            stateNow,
		"inspect[].State.Health.FailingStreak":                                  healthLog,
		"inspect[].State.Health.Log[].End":                                      healthLog,
		"inspect[].State.Health.Log[].ExitCode":                                 healthLog,
		"inspect[].State.Health.Log[].Output":                                   healthLog,
		"inspect[].State.Health.Log[].Start":                                    healthLog,
		"inspect[].State.OOMKilled":                                             stateNow,
		"inspect[].State.Paused":                                                stateNow,
		"inspect[].State.Pid":                                                   stateNow,
		"inspect[].State.Restarting":                                            stateNow,
		"inspect[].State.Running":                                               stateNow,
		"inspect[].State.StartedAt":                                             "to map in phase 2: containers[].started_at",
		"inspect[].State.Status":                                                "the same as the State of docker ps",
		"ps[].Command":                                                          sameCommand,
		"ps[].CreatedAt":                                                        "the time of inspect's Created, in another form",
		"ps[].HealthStatus":                                                     "the same as inspect's State.Health.Status",
		"ps[].Labels":                                                           "the labels of inspect's Config.Labels, as text",
		"ps[].Mounts":                                                           "the mounts of inspect's Mounts, by name",
		"ps[].Networks":                                                         "the networks of inspect's NetworkSettings.Networks, by name",
		"ps[].Ports":                                                            "the ports of inspect's NetworkSettings.Ports, as text",
		"ps[].RunningFor":                                                       changes,
		"ps[].Size":                                                             diskUse,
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
		sources      func() (map[string]any, source.Sources)
		mapped       map[string]string
		dropped      map[string]string
		validateFunc func(source []string, got any, err error, mapped, dropped map[string]string)
	}{
		{
			name: "ubuntu-24.04 decides each key of its image line",
			sources: func() (map[string]any, source.Sources) {
				const host = "testdata/ubuntu-24.04"
				doc := map[string]any{
					"images": s.lines(
						host + "/exec/docker%20images%20--format%20%7B%7Bjson%20.%7D%7D",
					),
				}
				version, err := os.ReadFile(
					host + "/exec/docker%20version%20--format%20%7B%7B.Server.Version%7D%7D",
				)
				s.Require().NoError(err)
				doc["version"] = strings.TrimSpace(string(version))

				return doc, sourcetest.Host(s.T(), host)
			},
			mapped:       prefixed(mapped, "version", "images[]"),
			dropped:      merged(prefixed(dropped, "images[]"), realOnly),
			validateFunc: s.decided,
		},
		{
			name: "the documented commands decide each key of the documentation",
			sources: func() (map[string]any, source.Sources) {
				b, err := os.ReadFile("testdata/documented/docker.json")
				s.Require().NoError(err)
				var doc map[string]any
				s.Require().NoError(json.Unmarshal(b, &doc))
				out := map[string]string{
					versionLine: doc["version"].(string) + "\n",
					psLine:      s.ndjson(doc["ps"]),
					imagesLine:  s.ndjson(doc["images"]),
				}
				inspect, err := json.Marshal(doc["inspect"])
				s.Require().NoError(err)
				ps := doc["ps"].([]any)[0].(map[string]any)
				out["docker inspect "+ps["ID"].(string)] = string(inspect)

				return doc, source.Sources{
					Family: family.Debian,
					Exec:   sourcetest.Commands{Out: out}.Runner(s.T()),
				}
			},
			mapped:       mapped,
			dropped:      dropped,
			validateFunc: s.decided,
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			doc, src := tt.sources()
			source, err := unmapped.Keys(doc)
			s.Require().NoError(err)
			got, err := docker.Key.NewWith(src).Collect(context.Background(), nil)
			tt.validateFunc(source, got, err, tt.mapped, tt.dropped)
		})
	}
}

// decided checks that each key of source is mapped or dropped.
func (s *UnmappedPublicTestSuite) decided(
	source []string,
	got any,
	err error,
	mapped map[string]string,
	dropped map[string]string,
) {
	s.Require().NoError(err)
	fact, err := unmapped.Keys(got)
	s.Require().NoError(err)
	s.Empty(unmapped.Problems(source, fact, mapped, dropped))
}

// lines are the JSON lines of the file at path, decoded.
func (s *UnmappedPublicTestSuite) lines(
	path string,
) []any {
	b, err := os.ReadFile(path)
	s.Require().NoError(err)
	var out []any
	for line := range bytes.Lines(b) {
		var v any
		s.Require().NoError(json.Unmarshal(line, &v))
		out = append(out, v)
	}

	return out
}

// ndjson is each item of items as a JSON line, as docker --format
// '{{json .}}' prints it.
func (s *UnmappedPublicTestSuite) ndjson(
	items any,
) string {
	var b strings.Builder
	for _, item := range items.([]any) {
		line, err := json.Marshal(item)
		s.Require().NoError(err)
		b.Write(line)
		b.WriteString("\n")
	}

	return b.String()
}

// prefixed are the decisions of m whose key starts with one of prefixes.
func prefixed(
	m map[string]string,
	prefixes ...string,
) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		for _, p := range prefixes {
			if strings.HasPrefix(k, p) {
				out[k] = v
			}
		}
	}

	return out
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
