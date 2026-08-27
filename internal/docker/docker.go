package docker

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

type ContainerInfo struct {
	ID          string            `json:"id"`
	ShortID     string            `json:"shortId"`
	Names       []string          `json:"names"`
	DisplayName string            `json:"displayName"`
	Image       string            `json:"image"`
	ImageID     string            `json:"imageId"`
	Command     string            `json:"command"`
	Created     int64             `json:"created"`
	State       string            `json:"state"`   // running, exited, paused, etc.
	Status      string            `json:"status"`  // e.g. "Up 2 hours"
	Ports       []PortMapping     `json:"ports"`
	Labels      map[string]string `json:"labels"`
	Project     string            `json:"project"` // Compose project name if any
	Service     string            `json:"service"` // Compose service name if any
}

type PortMapping struct {
	IP          string `json:"ip"`
	PrivatePort uint16 `json:"privatePort"`
	PublicPort  uint16 `json:"publicPort"`
	Type        string `json:"type"`
}

type ComposeStack struct {
	Name       string          `json:"name"`
	WorkingDir string          `json:"workingDir"`
	ConfigFile string          `json:"configFile"`
	Containers []ContainerInfo `json:"containers"`
	Running    int             `json:"running"`
	Total      int             `json:"total"`
}

type DockerOverview struct {
	Available      bool            `json:"available"`
	Error          string          `json:"error,omitempty"`
	Stacks         []ComposeStack  `json:"stacks"`
	Standalone     []ContainerInfo `json:"standalone"`
	TotalCount     int             `json:"totalCount"`
	RunningCount   int             `json:"runningCount"`
	StoppedCount   int             `json:"stoppedCount"`
}

type DockerManager struct {
	cli  *client.Client
	mu   sync.RWMutex
	err  error
}

var DefaultManager = NewDockerManager()

func NewDockerManager() *DockerManager {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	return &DockerManager{
		cli: cli,
		err: err,
	}
}

func (m *DockerManager) Client() *client.Client {
	return m.cli
}

func (m *DockerManager) CheckAvailable() (bool, error) {
	if m.cli == nil {
		return false, fmt.Errorf("docker client not initialized: %v", m.err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := m.cli.Ping(ctx)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (m *DockerManager) GetOverview() (*DockerOverview, error) {
	avail, err := m.CheckAvailable()
	if !avail || err != nil {
		errMsg := "Docker daemon not reachable or /var/run/docker.sock not accessible"
		if err != nil {
			errMsg = err.Error()
		}
		return &DockerOverview{
			Available: false,
			Error:     errMsg,
			Stacks:    []ComposeStack{},
			Standalone: []ContainerInfo{},
		}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, err
	}

	stacksMap := make(map[string]*ComposeStack)
	var standalone []ContainerInfo
	total := len(containers)
	running := 0
	stopped := 0

	for _, c := range containers {
		shortID := c.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}

		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}

		var portMaps []PortMapping
		for _, p := range c.Ports {
			portMaps = append(portMaps, PortMapping{
				IP:          p.IP,
				PrivatePort: p.PrivatePort,
				PublicPort:  p.PublicPort,
				Type:        p.Type,
			})
		}

		proj := c.Labels["com.docker.compose.project"]
		service := c.Labels["com.docker.compose.service"]
		workDir := c.Labels["com.docker.compose.project.working_dir"]
		configFile := c.Labels["com.docker.compose.project.config_files"]

		cInfo := ContainerInfo{
			ID:          c.ID,
			ShortID:     shortID,
			Names:       c.Names,
			DisplayName: name,
			Image:       c.Image,
			ImageID:     c.ImageID,
			Command:     c.Command,
			Created:     c.Created,
			State:       c.State,
			Status:      c.Status,
			Ports:       portMaps,
			Labels:      c.Labels,
			Project:     proj,
			Service:     service,
		}

		if c.State == "running" {
			running++
		} else {
			stopped++
		}

		if proj != "" {
			stack, exists := stacksMap[proj]
			if !exists {
				stack = &ComposeStack{
					Name:       proj,
					WorkingDir: workDir,
					ConfigFile: configFile,
					Containers: []ContainerInfo{},
				}
				stacksMap[proj] = stack
			}
			stack.Containers = append(stack.Containers, cInfo)
			stack.Total++
			if c.State == "running" {
				stack.Running++
			}
		} else {
			standalone = append(standalone, cInfo)
		}
	}

	var stacks []ComposeStack
	for _, s := range stacksMap {
		stacks = append(stacks, *s)
	}

	return &DockerOverview{
		Available:    true,
		Stacks:       stacks,
		Standalone:   standalone,
		TotalCount:   total,
		RunningCount: running,
		StoppedCount: stopped,
	}, nil
}

func (m *DockerManager) StartContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return m.cli.ContainerStart(ctx, id, container.StartOptions{})
}

func (m *DockerManager) StopContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	timeout := 10
	return m.cli.ContainerStop(ctx, id, container.StopOptions{Timeout: &timeout})
}

func (m *DockerManager) RestartContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	timeout := 10
	return m.cli.ContainerRestart(ctx, id, container.StopOptions{Timeout: &timeout})
}

func (m *DockerManager) GetLogs(id string, tail string, follow bool) (io.ReadCloser, error) {
	ctx := context.Background()
	opts := container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: true,
		Follow:     follow,
		Tail:       tail,
	}
	return m.cli.ContainerLogs(ctx, id, opts)
}
