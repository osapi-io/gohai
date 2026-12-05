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
	// Health is the status of the container's health check, such as
	// healthy, or empty when it has none.
	Health   string    `json:"health,omitempty"`
	Ports    []Port    `json:"ports,omitempty"`
	Mounts   []Mount   `json:"mounts,omitempty"`
	Networks []Network `json:"networks,omitempty"`
	// EnvNames are the names of the container's environment variables. The
	// values are left out: they often hold secrets, such as a password.
	EnvNames []string `json:"env_names,omitempty"`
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
}

// Info holds Docker server version and resource lists.
type Info struct {
	Version    string      `json:"version"`
	Containers []Container `json:"containers"`
	Images     []Image     `json:"images"`
}

// base holds fields shared by every OS variant.
type base struct{}

// Name returns "docker".
func (base) Name() string { return "docker" }

// Category returns "software".
func (base) Category() collector.Category { return collector.CategorySoftware }

// DefaultEnabled returns false, because docker may not be on the host.
func (base) DefaultEnabled() bool { return false }

// Privilege says what docker reads that only root can read, and what a run
// that is not root gives.
func (base) Privilege() collector.Privilege {
	return collector.NeedsPrivilege(
		"the socket of the Docker daemon, which root and the docker group can open",
		"no fact and an error",
		collector.StatusFailed,
	)
}

// Dependencies returns no dependencies.
func (base) Dependencies() []string { return nil }

// New returns the docker collector variant for the detected host OS.
func New() collector.Collector {
	return NewWith(source.Sources{})
}

// NewWith returns the variant for src's family, reading the host through
// src: its filesystem, its commands and its clock.
func NewWith(
	src source.Sources,
) collector.Collector {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src)
	}

	return wire.Wire(newLinux(), src)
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
	ID      string `json:"Id"`
	Created string `json:"Created"`
	State   struct {
		Health *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
	Config struct {
		Env []string `json:"Env"`
	} `json:"Config"`
	Mounts []struct {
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
	if d.State.Health != nil {
		c.Health = d.State.Health.Status
	}
	for _, e := range d.Config.Env {
		name, _, _ := strings.Cut(e, "=")
		c.EnvNames = append(c.EnvNames, name)
	}
	for _, m := range d.Mounts {
		c.Mounts = append(c.Mounts, Mount{
			Type: m.Type, Source: m.Source, Destination: m.Destination, ReadOnly: !m.RW,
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
