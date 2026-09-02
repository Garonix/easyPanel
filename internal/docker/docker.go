package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"

	"easypanel/internal/collector"
)

var (
	scanPathsLock sync.RWMutex
	scanPaths     = []string{"/home/docker", "/root/projects"}
)

func getConfigPath() string {
	if p := os.Getenv("EASYPANEL_SCAN_PATHS_FILE"); p != "" {
		return p
	}
	if _, err := os.Stat("/etc/easypanel"); err == nil {
		return "/etc/easypanel/docker_scan_paths.json"
	}
	return "docker_scan_paths.json"
}

func init() {
	loadScanPaths()
}

func loadScanPaths() {
	data, err := os.ReadFile(getConfigPath())
	if err == nil {
		var paths []string
		if err := json.Unmarshal(data, &paths); err == nil && len(paths) > 0 {
			scanPaths = paths
		}
	}
}

func GetScanPaths() []string {
	scanPathsLock.RLock()
	defer scanPathsLock.RUnlock()
	res := make([]string, len(scanPaths))
	copy(res, scanPaths)
	return res
}

func SetScanPaths(paths []string) error {
	scanPathsLock.Lock()
	defer scanPathsLock.Unlock()

	var cleaned []string
	seen := make(map[string]bool)
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			cleaned = append(cleaned, p)
		}
	}

	scanPaths = cleaned
	data, err := json.MarshalIndent(cleaned, "", "  ")
	if err == nil {
		_ = os.WriteFile(getConfigPath(), data, 0644)
	}
	return nil
}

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
	IsWeb       bool   `json:"isWeb"`
	ServiceType string `json:"serviceType"` // "web", "api", "db", "proxy", "tcp", "udp"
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
			isWeb, sType := collector.ProbePortService(uint32(p.PublicPort), p.Type, c.Image+" "+name)
			portMaps = append(portMaps, PortMapping{
				IP:          p.IP,
				PrivatePort: p.PrivatePort,
				PublicPort:  p.PublicPort,
				Type:        p.Type,
				IsWeb:       isWeb,
				ServiceType: sType,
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
					ports := parseComposeHostPorts(configFile)
					var containers []ContainerInfo
					if len(ports) > 0 {
						containers = append(containers, ContainerInfo{
							DisplayName: item.Name,
							Status:      "未启动",
							Ports:       ports,
						})
					}
					stacksMap[item.Name] = &ComposeStack{
						Name:       item.Name,
						WorkingDir: workDir,
						ConfigFile: configFile,
						Containers: containers,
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

	// 3. Scan user configured directories (e.g. /home/docker, /root/projects)
	for _, dir := range GetScanPaths() {
		discovered := scanDirectoryForCompose(dir, 2)
		for _, disc := range discovered {
			stack, exists := stacksMap[disc.Name]
			if !exists {
				stacksMap[disc.Name] = &ComposeStack{
					Name:       disc.Name,
					WorkingDir: disc.WorkingDir,
					ConfigFile: disc.ConfigFile,
					Containers: disc.Containers,
					Total:      0,
					Running:    0,
				}
			} else {
				if stack.WorkingDir == "" && disc.WorkingDir != "" {
					stack.WorkingDir = disc.WorkingDir
				}
				if stack.ConfigFile == "" && disc.ConfigFile != "" {
					stack.ConfigFile = disc.ConfigFile
				}
				if len(stack.Containers) == 0 && len(disc.Containers) > 0 {
					stack.Containers = disc.Containers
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

func normalizeProjectName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	reg := regexp.MustCompile(`[^a-z0-9_\-]`)
	s = reg.ReplaceAllString(s, "_")
	s = strings.TrimLeft(s, "_-")
	return s
}

func parseComposeProjectName(filePath string) string {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`(?m)^name:\s*["']?([a-zA-Z0-9_\-]+)["']?`)
	m := re.FindStringSubmatch(string(data))
	if len(m) >= 2 {
		return m[1]
	}
	return ""
}

func parseComposeHostPorts(filePath string) []PortMapping {
	if filePath == "" {
		return nil
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}

	var res []PortMapping
	seen := make(map[uint16]bool)

	re := regexp.MustCompile(`(?m)^\s*-\s*["']?(?:[0-9a-zA-Z\.\-]+:)?([0-9]{2,5}):[0-9]{1,5}(?:/(tcp|udp))?["']?`)
	matches := re.FindAllStringSubmatch(string(data), -1)
	for _, m := range matches {
		if len(m) >= 2 {
			p, err := strconv.Atoi(m[1])
			if err == nil && p > 0 && p <= 65535 {
				portU16 := uint16(p)
				if !seen[portU16] {
					seen[portU16] = true
					proto := "tcp"
					if len(m) >= 3 && m[2] != "" {
						proto = m[2]
					}
					// For offline Compose projects, do NOT probe service type
					res = append(res, PortMapping{
						PublicPort:  portU16,
						Type:        proto,
						IsWeb:       false,
						ServiceType: "",
					})
				}
			}
		}
	}
	return res
}

func scanDirectoryForCompose(baseDir string, maxDepth int) []ComposeStack {
	var found []ComposeStack
	if baseDir == "" {
		return found
	}

	fi, err := os.Stat(baseDir)
	if err != nil || !fi.IsDir() {
		return found
	}

	validComposeNames := map[string]bool{
		"docker-compose.yml":         true,
		"docker-compose.yaml":        true,
		"compose.yml":                true,
		"compose.yaml":               true,
		"docker-compose.custom.yml":  true,
		"docker-compose.custom.yaml": true,
	}

	_ = filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		rel, err := filepath.Rel(baseDir, path)
		if err != nil {
			return nil
		}
		depth := strings.Count(rel, string(filepath.Separator))
		if depth > maxDepth {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			baseName := d.Name()
			if strings.HasPrefix(baseName, ".") || baseName == "node_modules" || baseName == "vendor" || baseName == "dist" {
				return filepath.SkipDir
			}
			return nil
		}

		fileName := strings.ToLower(d.Name())
		if validComposeNames[fileName] {
			dirPath := filepath.Dir(path)
			projName := normalizeProjectName(filepath.Base(dirPath))

			customName := parseComposeProjectName(path)
			if customName != "" {
				projName = normalizeProjectName(customName)
			}

			ports := parseComposeHostPorts(path)
			var containers []ContainerInfo
			if len(ports) > 0 {
				containers = append(containers, ContainerInfo{
					DisplayName: projName,
					Status:      "未启动",
					Ports:       ports,
				})
			}

			found = append(found, ComposeStack{
				Name:       projName,
				WorkingDir: dirPath,
				ConfigFile: path,
				Containers: containers,
				Total:      0,
				Running:    0,
			})
		}
		return nil
	})

	return found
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

func resolveComposeArgs(workingDir, configFile, projectName string) (actualWorkingDir string, baseArgs []string, hasValidFile bool) {
	actualWorkingDir = workingDir
	validConfigFile := ""

	// 1. 如果传入的 configFile 真实存在，直接使用
	if configFile != "" {
		if fi, err := os.Stat(configFile); err == nil && !fi.IsDir() {
			validConfigFile = configFile
			if actualWorkingDir == "" {
				actualWorkingDir = filepath.Dir(configFile)
			}
		}
	}

	// 2. 如果传入的 configFile 不存在，尝试在 workingDir 中自动寻找合法的 compose 配置文件
	if validConfigFile == "" && actualWorkingDir != "" {
		candidates := []string{
			"compose.yaml",
			"compose.yml",
			"docker-compose.yml",
			"docker-compose.yaml",
			"docker-compose.custom.yml",
			"docker-compose.custom.yaml",
		}
		for _, name := range candidates {
			p := filepath.Join(actualWorkingDir, name)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				validConfigFile = p
				break
			}
		}
	}

	// 3. 构建参数：仅当配置文件真实存在时才添加 -f 参数，避免传失效路径导致 docker compose 报错
	if validConfigFile != "" {
		baseArgs = append(baseArgs, "-f", validConfigFile)
		hasValidFile = true
	}
	if projectName != "" {
		normProj := normalizeProjectName(projectName)
		if normProj != "" {
			baseArgs = append(baseArgs, "-p", normProj)
		}
	}

	return actualWorkingDir, baseArgs, hasValidFile
}

func (m *DockerManager) getContainersByProject(projectName string) ([]ContainerInfo, error) {
	if projectName == "" || m.cli == nil {
		return nil, nil
	}
	normTarget := normalizeProjectName(projectName)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	containers, err := m.cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, err
	}
	var res []ContainerInfo
	for _, c := range containers {
		cProj := normalizeProjectName(c.Labels["com.docker.compose.project"])
		if cProj != "" && cProj == normTarget {
			name := ""
			if len(c.Names) > 0 {
				name = strings.TrimPrefix(c.Names[0], "/")
			}
			res = append(res, ContainerInfo{
				ID:          c.ID,
				DisplayName: name,
				State:       c.State,
				Status:      c.Status,
			})
		}
	}
	return res, nil
}

func (m *DockerManager) UpgradeStack(workingDir, configFile, projectName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	workDir, baseArgs, hasValidFile := resolveComposeArgs(workingDir, configFile, projectName)
	if !hasValidFile {
		return "", fmt.Errorf("在工作目录中未找到有效的 Compose 配置文件（如 docker-compose.yml / compose.yaml），无法执行升级")
	}

	// 1. Pull
	pullCmdArgs := append(append([]string{"compose"}, baseArgs...), "pull")
	cmdPull := exec.CommandContext(ctx, "docker", pullCmdArgs...)
	if workDir != "" {
		cmdPull.Dir = workDir
	}
	outPull, errPull := cmdPull.CombinedOutput()
	if errPull != nil {
		// Fallback to docker-compose
		pullCmdArgsOld := append(baseArgs, "pull")
		cmdPullOld := exec.CommandContext(ctx, "docker-compose", pullCmdArgsOld...)
		if workDir != "" {
			cmdPullOld.Dir = workDir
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
	if workDir != "" {
		cmdUp.Dir = workDir
	}
	outUp, errUp := cmdUp.CombinedOutput()
	if errUp != nil {
		// Fallback to docker-compose
		upCmdArgsOld := append(baseArgs, "up", "-d")
		cmdUpOld := exec.CommandContext(ctx, "docker-compose", upCmdArgsOld...)
		if workDir != "" {
			cmdUpOld.Dir = workDir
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

	workDir, baseArgs, hasValidFile := resolveComposeArgs(workingDir, configFile, projectName)

	if hasValidFile || projectName != "" {
		downCmdArgs := append(append([]string{"compose"}, baseArgs...), "down")
		cmdDown := exec.CommandContext(ctx, "docker", downCmdArgs...)
		if workDir != "" {
			cmdDown.Dir = workDir
		}
		outDown, errDown := cmdDown.CombinedOutput()
		if errDown == nil {
			return string(outDown), nil
		}

		// Fallback to docker-compose
		downCmdArgsOld := append(baseArgs, "down")
		cmdDownOld := exec.CommandContext(ctx, "docker-compose", downCmdArgsOld...)
		if workDir != "" {
			cmdDownOld.Dir = workDir
		}
		outDownOld, errDownOld := cmdDownOld.CombinedOutput()
		if errDownOld == nil {
			return string(outDownOld), nil
		}
	}

	// 降级策略：如果 compose 命令执行失败，直接通过 Docker API 停止属于该 project 的所有容器
	containers, _ := m.getContainersByProject(projectName)
	if len(containers) > 0 {
		for _, c := range containers {
			_ = m.StopContainer(c.ID)
		}
		return fmt.Sprintf("已通过 Docker API 成功下线属于 %s 的 %d 个容器", projectName, len(containers)), nil
	}

	return "", fmt.Errorf("下线失败：未找到有效配置文件或运行中容器")
}

func (m *DockerManager) ClearStack(workingDir, configFile, projectName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	workDir, baseArgs, hasValidFile := resolveComposeArgs(workingDir, configFile, projectName)

	var outputLog strings.Builder

	// 1. 尝试执行 docker compose down -v --remove-orphans
	if hasValidFile || projectName != "" {
		downCmdArgs := append(append([]string{"compose"}, baseArgs...), "down", "-v", "--remove-orphans")
		cmdDown := exec.CommandContext(ctx, "docker", downCmdArgs...)
		if workDir != "" {
			cmdDown.Dir = workDir
		}
		outDown, errDown := cmdDown.CombinedOutput()
		if errDown == nil {
			outputLog.WriteString(string(outDown))
		} else {
			// Fallback to docker-compose
			downCmdArgsOld := append(baseArgs, "down", "-v", "--remove-orphans")
			cmdDownOld := exec.CommandContext(ctx, "docker-compose", downCmdArgsOld...)
			if workDir != "" {
				cmdDownOld.Dir = workDir
			}
			outDownOld, errDownOld := cmdDownOld.CombinedOutput()
			if errDownOld == nil {
				outputLog.WriteString(string(outDownOld))
			}
		}
	}

	// 2. 强力兜底清理：无论是否有 compose 文件，直接通过 Docker API 清理属于该 project 的残留容器
	containers, _ := m.getContainersByProject(projectName)
	for _, c := range containers {
		_ = m.cli.ContainerStop(ctx, c.ID, container.StopOptions{})
		_ = m.cli.ContainerRemove(ctx, c.ID, container.RemoveOptions{
			RemoveVolumes: true,
			Force:         true,
		})
		outputLog.WriteString(fmt.Sprintf("\n已强制移除容器: %s", c.DisplayName))
	}

	// 3. 删除栈工作目录（安全校验保护）
	cleanDir := filepath.Clean(workDir)
	if cleanDir != "" && cleanDir != "." {
		protectedDirs := map[string]bool{
			"/":              true,
			"/root":          true,
			"/home":          true,
			"/etc":           true,
			"/var":           true,
			"/usr":           true,
			"/bin":           true,
			"/sbin":          true,
			"/tmp":           true,
			"/opt":           true,
			"/home/docker":   true,
			"/root/projects": true,
		}

		if protectedDirs[cleanDir] {
			return outputLog.String(), fmt.Errorf("受保护的系统/根目录拒绝删除: %s", cleanDir)
		}

		if fi, err := os.Stat(cleanDir); err == nil && fi.IsDir() {
			if err := os.RemoveAll(cleanDir); err != nil {
				return outputLog.String(), fmt.Errorf("容器已清除，但删除栈目录 %s 失败: %v", cleanDir, err)
			}
			outputLog.WriteString(fmt.Sprintf("\n已彻底删除栈目录: %s", cleanDir))
		}
	}

	return outputLog.String(), nil
}

func (m *DockerManager) UpStack(workingDir, configFile, projectName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	workDir, baseArgs, hasValidFile := resolveComposeArgs(workingDir, configFile, projectName)

	// 如果没有找到有效的 compose 配置文件
	if !hasValidFile {
		// 降级尝试：如果已有属于该 project 的停止容器，尝试直接使用 Docker API 启动
		containers, _ := m.getContainersByProject(projectName)
		if len(containers) > 0 {
			var started []string
			var errs []string
			for _, c := range containers {
				if err := m.StartContainer(c.ID); err == nil {
					started = append(started, c.DisplayName)
				} else {
					errs = append(errs, fmt.Sprintf("%s: %v", c.DisplayName, err))
				}
			}
			if len(started) > 0 && len(errs) == 0 {
				return fmt.Sprintf("已成功拉起该栈已有容器: %s (未找到 compose 配置文件，已通过 Docker 原生接口启动)", strings.Join(started, ", ")), nil
			}
			if len(errs) > 0 {
				return "", fmt.Errorf("未找到 Compose 配置文件，且启动已有容器失败: %s", strings.Join(errs, "; "))
			}
		}
		return "", fmt.Errorf("工作目录 %s 中未找到有效的 Compose 配置文件（如 compose.yaml 或 docker-compose.yml），无法上线", workDir)
	}

	upCmdArgs := append(append([]string{"compose"}, baseArgs...), "up", "-d")
	cmdUp := exec.CommandContext(ctx, "docker", upCmdArgs...)
	if workDir != "" {
		cmdUp.Dir = workDir
	}
	outUp, errUp := cmdUp.CombinedOutput()
	if errUp != nil {
		// Fallback to docker-compose
		upCmdArgsOld := append(baseArgs, "up", "-d")
		cmdUpOld := exec.CommandContext(ctx, "docker-compose", upCmdArgsOld...)
		if workDir != "" {
			cmdUpOld.Dir = workDir
		}
		outUpOld, errUpOld := cmdUpOld.CombinedOutput()
		if errUpOld != nil {
			return string(outUp), fmt.Errorf("启动上线失败: %v (输出: %s)", errUp, string(outUp))
		}
		outUp = outUpOld
	}

	return string(outUp), nil
}



