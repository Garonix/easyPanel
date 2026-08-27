package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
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

	// Discover all compose projects (including offline/down ones) via docker compose ls -a
	ctxLs, cancelLs := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelLs()
	cmdLs := exec.CommandContext(ctxLs, "docker", "compose", "ls", "-a", "--format", "json")
	outLs, errLs := cmdLs.Output()
	if errLs == nil && len(outLs) > 0 {
		type composeLsItem struct {
			Name        string `json:"Name"`
			Status      string `json:"Status"`
			ConfigFiles string `json:"ConfigFiles"`
		}
		var lsItems []composeLsItem
		if err := json.Unmarshal(outLs, &lsItems); err == nil {
			for _, item := range lsItems {
				if item.Name == "" {
					continue
				}
				configFile := item.ConfigFiles
				if strings.Contains(configFile, ",") {
					configFile = strings.TrimSpace(strings.Split(configFile, ",")[0])
				}
				workDir := ""
				if configFile != "" {
					workDir = filepath.Dir(configFile)
				}

				stack, exists := stacksMap[item.Name]
				if !exists {
					stacksMap[item.Name] = &ComposeStack{
						Name:       item.Name,
						WorkingDir: workDir,
						ConfigFile: configFile,
						Containers: []ContainerInfo{},
						Total:      0,
						Running:    0,
					}
				} else {
					if stack.WorkingDir == "" && workDir != "" {
						stack.WorkingDir = workDir
					}
					if stack.ConfigFile == "" && configFile != "" {
						stack.ConfigFile = configFile
					}
				}
			}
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

func (m *DockerManager) UpgradeStack(workingDir, configFile, projectName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var baseArgs []string
	if configFile != "" {
		baseArgs = append(baseArgs, "-f", configFile)
	}
	if projectName != "" {
		baseArgs = append(baseArgs, "-p", projectName)
	}

	// 1. Pull
	pullCmdArgs := append(append([]string{"compose"}, baseArgs...), "pull")
	cmdPull := exec.CommandContext(ctx, "docker", pullCmdArgs...)
	if workingDir != "" {
		cmdPull.Dir = workingDir
	}
	outPull, errPull := cmdPull.CombinedOutput()
	if errPull != nil {
		// Fallback to docker-compose
		pullCmdArgsOld := append(baseArgs, "pull")
		cmdPullOld := exec.CommandContext(ctx, "docker-compose", pullCmdArgsOld...)
		if workingDir != "" {
			cmdPullOld.Dir = workingDir
		}
		outPullOld, errPullOld := cmdPullOld.CombinedOutput()
		if errPullOld != nil {
			return string(outPull), fmt.Errorf("拉取镜像失败: %v (输出: %s)", errPull, string(outPull))
		}
		outPull = outPullOld
	}

	// 2. Up -d
	upCmdArgs := append(append([]string{"compose"}, baseArgs...), "up", "-d")
	cmdUp := exec.CommandContext(ctx, "docker", upCmdArgs...)
	if workingDir != "" {
		cmdUp.Dir = workingDir
	}
	outUp, errUp := cmdUp.CombinedOutput()
	if errUp != nil {
		// Fallback to docker-compose
		upCmdArgsOld := append(baseArgs, "up", "-d")
		cmdUpOld := exec.CommandContext(ctx, "docker-compose", upCmdArgsOld...)
		if workingDir != "" {
			cmdUpOld.Dir = workingDir
		}
		outUpOld, errUpOld := cmdUpOld.CombinedOutput()
		if errUpOld != nil {
			return string(outUp), fmt.Errorf("启动容器失败: %v (输出: %s)", errUp, string(outUp))
		}
		outUp = outUpOld
	}

	return fmt.Sprintf("Pull:\n%s\nUp:\n%s", string(outPull), string(outUp)), nil
}

func (m *DockerManager) DownStack(workingDir, configFile, projectName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	var baseArgs []string
	if configFile != "" {
		baseArgs = append(baseArgs, "-f", configFile)
	}
	if projectName != "" {
		baseArgs = append(baseArgs, "-p", projectName)
	}

	downCmdArgs := append(append([]string{"compose"}, baseArgs...), "down")
	cmdDown := exec.CommandContext(ctx, "docker", downCmdArgs...)
	if workingDir != "" {
		cmdDown.Dir = workingDir
	}
	outDown, errDown := cmdDown.CombinedOutput()
	if errDown != nil {
		// Fallback to docker-compose
		downCmdArgsOld := append(baseArgs, "down")
		cmdDownOld := exec.CommandContext(ctx, "docker-compose", downCmdArgsOld...)
		if workingDir != "" {
			cmdDownOld.Dir = workingDir
		}
		outDownOld, errDownOld := cmdDownOld.CombinedOutput()
		if errDownOld != nil {
			return string(outDown), fmt.Errorf("执行 docker compose down 失败: %v (输出: %s)", errDown, string(outDown))
		}
		outDown = outDownOld
	}

	return string(outDown), nil
}

func (m *DockerManager) UpStack(workingDir, configFile, projectName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var baseArgs []string
	if configFile != "" {
		baseArgs = append(baseArgs, "-f", configFile)
	}
	if projectName != "" {
		baseArgs = append(baseArgs, "-p", projectName)
	}

	upCmdArgs := append(append([]string{"compose"}, baseArgs...), "up", "-d")
	cmdUp := exec.CommandContext(ctx, "docker", upCmdArgs...)
	if workingDir != "" {
		cmdUp.Dir = workingDir
	}
	outUp, errUp := cmdUp.CombinedOutput()
	if errUp != nil {
		// Fallback to docker-compose
		upCmdArgsOld := append(baseArgs, "up", "-d")
		cmdUpOld := exec.CommandContext(ctx, "docker-compose", upCmdArgsOld...)
		if workingDir != "" {
			cmdUpOld.Dir = workingDir
		}
		outUpOld, errUpOld := cmdUpOld.CombinedOutput()
		if errUpOld != nil {
			return string(outUp), fmt.Errorf("启动上线失败: %v (输出: %s)", errUp, string(outUp))
		}
		outUp = outUpOld
	}

	return string(outUp), nil
}



