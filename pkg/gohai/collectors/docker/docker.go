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

// Package docker reports Docker server version, containers, and images
// on the host. If the docker command is not on the PATH, Collect returns
// no fact and no error, as Ohai's docker.rb does not fail the run when
// Docker is absent. A daemon that does not answer is an error.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Container holds metadata for a single Docker container. ID is the full
// ID, which docker start, stop, exec and rm take. The fields after Status
// come from docker inspect; they are empty when inspect fails, and the
// failure is the collector's error.
type Container struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Created string `json:"created,omitempty"`
	// StartedAt is when the container last started, such as
	// 2026-01-02T03:04:06Z, or 0001-01-01T00:00:00Z when it never started.
	StartedAt string `json:"started_at,omitempty"`
	// Command is the command that the container runs: its path, then its
	// arguments.
	Command []string `json:"command,omitempty"`
	// Labels are the labels of the container, by name.
	Labels map[string]string `json:"labels,omitempty"`
	// Privileged is whether the container has all the devices and
	// capabilities of the host. It is unset when docker inspect has no
	// details of the container.
	Privileged *bool `json:"privileged,omitempty"`
	// RestartPolicy is the policy that restarts the container, such as
	// unless-stopped, or no.
	RestartPolicy string `json:"restart_policy,omitempty"`
	// Health is the status of the container's health check, such as
	// healthy, or empty when it has none.
	Health   string    `json:"health,omitempty"`
	Ports    []Port    `json:"ports,omitempty"`
	Mounts   []Mount   `json:"mounts,omitempty"`
	Networks []Network `json:"networks,omitempty"`
	// EnvNames are the names of the container's environment variables. The
	// values are left out: they often hold secrets, such as a password.
	EnvNames []string `json:"env_names,omitempty"`
	// Resources are the resource limits of the container, from its
	// HostConfig. They are unset when docker inspect has no details of the
	// container.
	Resources *Resources `json:"resources,omitempty"`
	// OOMKilled is whether the kernel stopped the container because it
	// used more memory than it can have (an OOM kill), the last time that
	// the container stopped.
	OOMKilled bool `json:"oom_killed"`
}

// Resources are the resource limits of a container, as the flags of docker
// create set them. A field of 0 sets no limit.
type Resources struct {
	// Memory is the most memory, in bytes, from --memory.
	Memory int64 `json:"memory,omitempty"`
	// MemoryReservation is the memory that the kernel keeps for the
	// container when the host is short of memory, in bytes, from
	// --memory-reservation.
	MemoryReservation int64 `json:"memory_reservation,omitempty"`
	// NanoCPUs is the most CPU time, in billionths of one CPU, from --cpus.
	NanoCPUs int64 `json:"nano_cpus,omitempty"`
	// CPUShares is the share of the CPU against the other containers, from
	// --cpu-shares.
	CPUShares int64 `json:"cpu_shares,omitempty"`
	// PidsLimit is the most processes and threads, from --pids-limit.
	PidsLimit int64 `json:"pids_limit,omitempty"`
	// BlkioWeight is the share of the disks, from 10 to 1000, from
	// --blkio-weight.
	BlkioWeight int `json:"blkio_weight,omitempty"`
}

// Port is a port of a container, and the host address it is published on.
type Port struct {
	// ContainerPort is the port and protocol, such as 80/tcp.
	ContainerPort string `json:"container_port"`
	HostIP        string `json:"host_ip,omitempty"`
	HostPort      string `json:"host_port,omitempty"`
}

// Mount is a volume or a bind mount of a container.
type Mount struct {
	// Name is the name of a volume, or empty for a bind mount.
	Name        string `json:"name,omitempty"`
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"read_only"`
}

// Network is a network a container is on, with its address there.
type Network struct {
	Name      string `json:"name"`
	IPAddress string `json:"ip_address,omitempty"`
	Gateway   string `json:"gateway,omitempty"`
}

// Image holds metadata for a single Docker image.
type Image struct {
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Size       string `json:"size"`
	// CreatedAt is when the image was made, such as 2026-04-16 23:53:24 +0000
	// UTC.
	CreatedAt string `json:"created_at"`
	// Digest is the content digest of the image, such as sha256:0123..., or
	// <none> when the image has no digest.
	Digest string `json:"digest"`
}

// Info holds Docker server version and resource lists.
type Info struct {
	Version    string      `json:"version"    doc:"The Docker server version, for example 24.0.5."`
	Containers []Container `json:"containers" doc:"All containers, running and stopped."`
	Images     []Image     `json:"images"     doc:"The images on the local host."`
}

// Key is the docker collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"docker",
	collector.CategorySoftware,
	collect,
	// It is opt-in, because docker may not be on the host.
	collector.OptIn(),
	collector.Privileged(
		"the socket of the Docker daemon, which root and the docker group can open",
		"no fact and an error",
		collector.StatusFailed,
	),
)

// collect reads the fact with the variant for the family of src, which reads
// the host through src: its filesystem, its commands and its clock.
func collect(
	ctx context.Context,
	src source.Sources,
	prior collector.FactReader,
) (*Info, error) {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src).Collect(ctx, prior)
	}

	return wire.Wire(newLinux(), src).Collect(ctx, prior)
}

// dockerJSONContainer is the JSON shape produced by
// `docker ps -a --format '{{json .}}'`.
type dockerJSONContainer struct {
	ID     string `json:"ID"`
	Names  string `json:"Names"`
	Image  string `json:"Image"`
	State  string `json:"State"`
	Status string `json:"Status"`
}

// dockerInspect is the part of one element of `docker inspect` output that
// the collector reads.
type dockerInspect struct {
	ID      string   `json:"Id"`
	Created string   `json:"Created"`
	Path    string   `json:"Path"`
	Args    []string `json:"Args"`
	State   struct {
		StartedAt string `json:"StartedAt"`
		OOMKilled bool   `json:"OOMKilled"`
		Health    *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
	Config struct {
		Env    []string          `json:"Env"`
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	HostConfig struct {
		Privileged        bool   `json:"Privileged"`
		Memory            int64  `json:"Memory"`
		MemoryReservation int64  `json:"MemoryReservation"`
		NanoCPUs          int64  `json:"NanoCpus"`
		CPUShares         int64  `json:"CpuShares"`
		PidsLimit         *int64 `json:"PidsLimit"`
		BlkioWeight       int    `json:"BlkioWeight"`
		RestartPolicy     struct {
			Name string `json:"Name"`
		} `json:"RestartPolicy"`
	} `json:"HostConfig"`
	Mounts []struct {
		Name        string `json:"Name"`
		Type        string `json:"Type"`
		Source      string `json:"Source"`
		Destination string `json:"Destination"`
		RW          bool   `json:"RW"`
	} `json:"Mounts"`
	NetworkSettings struct {
		Ports map[string][]struct {
			HostIP   string `json:"HostIp"`
			HostPort string `json:"HostPort"`
		} `json:"Ports"`
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
			Gateway   string `json:"Gateway"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// dockerJSONImage is the JSON shape produced by
// `docker images --format '{{json .}}'`.
type dockerJSONImage struct {
	ID         string `json:"ID"`
	Repository string `json:"Repository"`
	Tag        string `json:"Tag"`
	Size       string `json:"Size"`
	CreatedAt  string `json:"CreatedAt"`
	Digest     string `json:"Digest"`
}

// collectDocker queries Docker version, containers, and images. It
// returns no fact when the docker command is not on the PATH. A failure
// of docker version is an error with no fact: a daemon that is down or
// refuses the caller, or a timeout. When docker version works and docker
// ps, docker inspect or docker images fails, or a line of their output
// does not parse, the facts read are kept with the error, so the status
// is partial. A cancelled context gives no fact.
func collectDocker(
	ctx context.Context,
	exec source.Runner,
) (*Info, error) {
	versionOut, err := exec.Execute(ctx, "docker", "version", "--format", "{{.Server.Version}}")
	if err != nil {
		if collector.Absent(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("docker version: %w", err)
	}
	version := strings.TrimSpace(string(versionOut))

	info := &Info{Version: version}
	var errs []error
	containers, err := collectContainers(ctx, exec)
	if err != nil {
		if collector.Cancelled(ctx, err) {
			return nil, fmt.Errorf("docker ps: %w", err)
		}
		errs = append(errs, fmt.Errorf("docker ps: %w", err))
	}
	if containers != nil {
		if err := inspectContainers(ctx, exec, containers); err != nil {
			if collector.Cancelled(ctx, err) {
				return nil, fmt.Errorf("docker inspect: %w", err)
			}
			errs = append(errs, fmt.Errorf("docker inspect: %w", err))
		}
		info.Containers = containers
	}
	images, err := collectImages(ctx, exec)
	if err != nil {
		if collector.Cancelled(ctx, err) {
			return nil, fmt.Errorf("docker images: %w", err)
		}
		errs = append(errs, fmt.Errorf("docker images: %w", err))
	}
	if images != nil {
		info.Images = images
	}
	return info, errors.Join(errs...)
}

// collectContainers runs `docker ps -a --format '{{json .}}'` and
// parses the NDJSON output (one JSON object per line). A line that does
// not parse is an error, and the containers of the other lines are kept
// with it.
func collectContainers(
	ctx context.Context,
	exec source.Runner,
) ([]Container, error) {
	out, err := exec.Execute(ctx, "docker", "ps", "-a", "--no-trunc", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	var errs []error
	result := []Container{}
	// One line for each object. A split has no line limit, and a container's
	// labels can make its line longer than a bufio.Scanner takes.
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var c dockerJSONContainer
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			errs = append(errs, fmt.Errorf("parse container line: %w", err))

			continue
		}
		result = append(result, Container{
			ID:     c.ID,
			Name:   strings.TrimPrefix(c.Names, "/"),
			Image:  c.Image,
			State:  c.State,
			Status: c.Status,
		})
	}
	return result, errors.Join(errs...)
}

// inspectContainers adds what docker inspect has to each container, in one
// call for all of them. A failed inspect with no output, or output that
// does not parse, is an error, and the containers stay as docker ps gave
// them. A container that went away after docker ps makes inspect exit
// non-zero with the others on stdout; that is not an error, and the
// container that went away has no details.
func inspectContainers(
	ctx context.Context,
	exec source.Runner,
	containers []Container,
) error {
	if len(containers) == 0 {
		return nil
	}
	args := []string{"inspect"}
	for _, c := range containers {
		args = append(args, c.ID)
	}
	// docker inspect exits non-zero when a container went away after docker
	// ps, and still gives the others on stdout.
	out, err := exec.Execute(ctx, "docker", args...)
	if err != nil && len(out) == 0 {
		return err
	}
	var details []dockerInspect
	if err := json.Unmarshal(out, &details); err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	byID := make(map[string]dockerInspect, len(details))
	for _, d := range details {
		byID[d.ID] = d
	}
	for i := range containers {
		d, ok := byID[containers[i].ID]
		if !ok {
			continue
		}
		applyInspect(&containers[i], d)
	}

	return nil
}

// applyInspect sets the fields of c that docker inspect has, sorted so that
// the facts of one host are the same from run to run.
func applyInspect(
	c *Container,
	d dockerInspect,
) {
	c.Created = d.Created
	c.StartedAt = d.State.StartedAt
	if d.Path != "" {
		c.Command = append([]string{d.Path}, d.Args...)
	}
	c.Labels = d.Config.Labels
	c.Privileged = &d.HostConfig.Privileged
	c.RestartPolicy = d.HostConfig.RestartPolicy.Name
	h := d.HostConfig
	c.Resources = &Resources{
		Memory:            h.Memory,
		MemoryReservation: h.MemoryReservation,
		NanoCPUs:          h.NanoCPUs,
		CPUShares:         h.CPUShares,
		BlkioWeight:       h.BlkioWeight,
	}
	// docker gives no limit of tasks as null, 0 or -1.
	if h.PidsLimit != nil && *h.PidsLimit > 0 {
		c.Resources.PidsLimit = *h.PidsLimit
	}
	c.OOMKilled = d.State.OOMKilled
	if d.State.Health != nil {
		c.Health = d.State.Health.Status
	}
	for _, e := range d.Config.Env {
		name, _, _ := strings.Cut(e, "=")
		c.EnvNames = append(c.EnvNames, name)
	}
	for _, m := range d.Mounts {
		c.Mounts = append(c.Mounts, Mount{
			Name: m.Name, Type: m.Type, Source: m.Source, Destination: m.Destination,
			ReadOnly: !m.RW,
		})
	}
	for _, port := range slices.Sorted(maps.Keys(d.NetworkSettings.Ports)) {
		bindings := d.NetworkSettings.Ports[port]
		if len(bindings) == 0 {
			c.Ports = append(c.Ports, Port{ContainerPort: port})

			continue
		}
		for _, b := range bindings {
			c.Ports = append(
				c.Ports,
				Port{ContainerPort: port, HostIP: b.HostIP, HostPort: b.HostPort},
			)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(d.NetworkSettings.Networks)) {
		n := d.NetworkSettings.Networks[name]
		c.Networks = append(
			c.Networks,
			Network{Name: name, IPAddress: n.IPAddress, Gateway: n.Gateway},
		)
	}
}

// collectImages runs `docker images --format '{{json .}}'` and parses
// the NDJSON output. A line that does not parse is an error, and the
// images of the other lines are kept with it.
func collectImages(
	ctx context.Context,
	exec source.Runner,
) ([]Image, error) {
	out, err := exec.Execute(ctx, "docker", "images", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	var errs []error
	result := []Image{}
	// One line for each object. A split has no line limit, and a container's
	// labels can make its line longer than a bufio.Scanner takes.
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var img dockerJSONImage
		if err := json.Unmarshal([]byte(line), &img); err != nil {
			errs = append(errs, fmt.Errorf("parse image line: %w", err))

			continue
		}
		result = append(result, Image(img))
	}
	return result, errors.Join(errs...)
}
