package devenv

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RegistryPreset represents a well-known mirror registry preset
type RegistryPreset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// EcosystemRegistryInfo represents the current registry state and available presets for an ecosystem
type EcosystemRegistryInfo struct {
	Category        string           `json:"category"`        // "nodejs", "python", "golang", "rust"
	Name            string           `json:"name"`            // Display name
	Installed       bool             `json:"installed"`       // Whether the runtime/tool is installed
	CurrentRegistry string           `json:"currentRegistry"` // Active registry URL
	IsCustom        bool             `json:"isCustom"`        // Whether current registry is non-preset
	Presets         []RegistryPreset `json:"presets"`         // Preset registry list
}

// Default Registry Presets
var NodePresets = []RegistryPreset{
	{ID: "npmmirror", Name: "npmmirror 淘宝源 (推荐)", URL: "https://registry.npmmirror.com/"},
	{ID: "tencent", Name: "腾讯云镜像", URL: "https://mirrors.cloud.tencent.com/npm/"},
	{ID: "huawei", Name: "华为云镜像", URL: "https://repo.huaweicloud.com/repository/npm/"},
	{ID: "official", Name: "NPM 官方源", URL: "https://registry.npmjs.org/"},
}

var PythonPresets = []RegistryPreset{
	{ID: "tuna", Name: "清华大学 TUNA (推荐)", URL: "https://pypi.tuna.tsinghua.edu.cn/simple"},
	{ID: "aliyun", Name: "阿里云镜像", URL: "https://mirrors.aliyun.com/pypi/simple/"},
	{ID: "tencent", Name: "腾讯云镜像", URL: "https://mirrors.cloud.tencent.com/pypi/simple/"},
	{ID: "huawei", Name: "华为云镜像", URL: "https://repo.huaweicloud.com/repository/pypi/simple/"},
	{ID: "ustc", Name: "中科大 USTC", URL: "https://pypi.mirrors.ustc.edu.cn/simple/"},
	{ID: "official", Name: "PyPI 官方源", URL: "https://pypi.org/simple"},
}

var GoPresets = []RegistryPreset{
	{ID: "goproxy_cn", Name: "Goproxy.cn 七牛云 (推荐)", URL: "https://goproxy.cn,direct"},
	{ID: "aliyun", Name: "阿里云镜像", URL: "https://mirrors.aliyun.com/goproxy/,direct"},
	{ID: "tencent", Name: "腾讯云镜像", URL: "https://mirrors.cloud.tencent.com/go/,direct"},
	{ID: "official", Name: "Go 官方源", URL: "https://proxy.golang.org,direct"},
}

var RustPresets = []RegistryPreset{
	{ID: "ustc", Name: "中科大 USTC 稀疏源 (推荐)", URL: "sparse+https://mirrors.ustc.edu.cn/crates.io-index/"},
	{ID: "tuna", Name: "清华大学 TUNA 稀疏源", URL: "sparse+https://mirrors.tuna.tsinghua.edu.cn/crates.io-index/"},
	{ID: "aliyun", Name: "阿里云稀疏源", URL: "sparse+https://mirrors.aliyun.com/crates.io-index/"},
	{ID: "rsproxy", Name: "字节跳动 rsproxy", URL: "sparse+https://rsproxy.cn/index/"},
	{ID: "official", Name: "crates.io 官方源 (无代理)", URL: "crates.io"},
}

// GetAllRegistries returns registry info for all ecosystems
func (m *DevEnvManager) GetAllRegistries() map[string]EcosystemRegistryInfo {
	res := make(map[string]EcosystemRegistryInfo)
	res["nodejs"] = m.GetNodeRegistry()
	res["python"] = m.GetPythonRegistry()
	res["golang"] = m.GetGoRegistry()
	res["rust"] = m.GetRustRegistry()
	res["system"] = m.GetOSRegistry()
	return res
}

// GetNodeRegistry inspects current npm registry
func (m *DevEnvManager) GetNodeRegistry() EcosystemRegistryInfo {
	info := EcosystemRegistryInfo{
		Category: "nodejs",
		Name:     "Node.js (npm / pnpm / yarn)",
		Presets:  NodePresets,
	}

	_, errNpm := exec.LookPath("npm")
	_, errNode := exec.LookPath("node")
	info.Installed = (errNpm == nil) || (errNode == nil)

	current := ""
	if errNpm == nil {
		out, err := exec.Command("npm", "config", "get", "registry").Output()
		if err == nil {
			current = strings.TrimSpace(string(out))
		}
	}

	if current == "" || strings.HasPrefix(current, "undefined") {
		// Fallback to ~/.npmrc
		npmrc := filepath.Join(m.userHome, ".npmrc")
		if data, err := os.ReadFile(npmrc); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "registry=") {
					current = strings.TrimPrefix(line, "registry=")
					break
				}
			}
		}
	}

	if current == "" {
		current = "https://registry.npmjs.org/"
	}

	// Normalize trailing slash
	if !strings.HasSuffix(current, "/") {
		current += "/"
	}

	info.CurrentRegistry = current
	info.IsCustom = isCustomRegistry(current, NodePresets)
	return info
}

// GetPythonRegistry inspects current pip index-url
func (m *DevEnvManager) GetPythonRegistry() EcosystemRegistryInfo {
	info := EcosystemRegistryInfo{
		Category: "python",
		Name:     "Python (pip / uv)",
		Presets:  PythonPresets,
	}

	pyCmd := "python3"
	if _, err := exec.LookPath("python3"); err != nil {
		pyCmd = "python"
	}
	_, errPy := exec.LookPath(pyCmd)
	_, errPip := exec.LookPath("pip")
	_, errPip3 := exec.LookPath("pip3")
	info.Installed = (errPy == nil) || (errPip == nil) || (errPip3 == nil)

	current := ""
	for _, pCmd := range []string{"pip", "pip3"} {
		if _, err := exec.LookPath(pCmd); err == nil {
			out, err := exec.Command(pCmd, "config", "get", "global.index-url").Output()
			if err == nil {
				txt := strings.TrimSpace(string(out))
				if txt != "" && !strings.Contains(txt, "ERROR") {
					current = txt
					break
				}
			}
		}
	}

	if current == "" {
		// Read ~/.config/pip/pip.conf or ~/.pip/pip.conf
		for _, confPath := range []string{
			filepath.Join(m.userHome, ".config", "pip", "pip.conf"),
			filepath.Join(m.userHome, ".pip", "pip.conf"),
		} {
			if data, err := os.ReadFile(confPath); err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "index-url") {
						parts := strings.SplitN(line, "=", 2)
						if len(parts) == 2 {
							current = strings.TrimSpace(parts[1])
							break
						}
					}
				}
				if current != "" {
					break
				}
			}
		}
	}

	if current == "" {
		current = "https://pypi.org/simple"
	}

	info.CurrentRegistry = strings.TrimRight(current, "/")
	info.IsCustom = isCustomRegistry(info.CurrentRegistry, PythonPresets)
	return info
}

// GetGoRegistry inspects GOPROXY
func (m *DevEnvManager) GetGoRegistry() EcosystemRegistryInfo {
	info := EcosystemRegistryInfo{
		Category: "golang",
		Name:     "Go (GOPROXY)",
		Presets:  GoPresets,
	}

	_, errGo := exec.LookPath("go")
	info.Installed = (errGo == nil)

	current := ""
	if errGo == nil {
		out, err := exec.Command("go", "env", "GOPROXY").Output()
		if err == nil {
			current = strings.TrimSpace(string(out))
		}
	}

	if current == "" {
		current = "https://proxy.golang.org,direct"
	}

	info.CurrentRegistry = current
	info.IsCustom = isCustomRegistry(current, GoPresets)
	return info
}

// GetRustRegistry inspects Cargo crates.io source replacement
func (m *DevEnvManager) GetRustRegistry() EcosystemRegistryInfo {
	info := EcosystemRegistryInfo{
		Category: "rust",
		Name:     "Rust (Cargo crates.io)",
		Presets:  RustPresets,
	}

	_, errCargo := exec.LookPath("cargo")
	info.Installed = (errCargo == nil)

	current := "crates.io"
	for _, confPath := range []string{
		filepath.Join(m.userHome, ".cargo", "config.toml"),
		filepath.Join(m.userHome, ".cargo", "config"),
	} {
		if data, err := os.ReadFile(confPath); err == nil {
			content := string(data)
			replaceWith := ""
			for _, line := range strings.Split(content, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "replace-with") {
					parts := strings.SplitN(line, "=", 2)
					if len(parts) == 2 {
						replaceWith = strings.Trim(strings.TrimSpace(parts[1]), `"'`)
					}
				}
			}

			if replaceWith != "" {
				// Find [source.<replaceWith>] section registry
				inSection := false
				sectionHeader := fmt.Sprintf("[source.%s]", replaceWith)
				for _, line := range strings.Split(content, "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "[") {
						inSection = (line == sectionHeader)
						continue
					}
					if inSection && strings.HasPrefix(line, "registry") {
						parts := strings.SplitN(line, "=", 2)
						if len(parts) == 2 {
							current = strings.Trim(strings.TrimSpace(parts[1]), `"'`)
							break
						}
					}
				}
				if current == "crates.io" {
					current = replaceWith
				}
			}
			break
		}
	}

	info.CurrentRegistry = current
	info.IsCustom = isCustomRegistry(current, RustPresets)
	return info
}

// SetRegistry updates the mirror registry for the given category
func (m *DevEnvManager) SetRegistry(category, rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("镜像源地址不能为空")
	}

	var err error
	switch category {
	case "nodejs":
		err = m.setNodeRegistry(rawURL)
	case "python":
		err = m.setPythonRegistry(rawURL)
	case "golang":
		err = m.setGoRegistry(rawURL)
	case "rust":
		err = m.setRustRegistry(rawURL)
	case "system":
		err = m.setOSRegistry(rawURL)
	default:
		return fmt.Errorf("不支持设置该生态的镜像源: %s", category)
	}

	if err == nil {
		m.InvalidateDevEnvCache()
	}
	return err
}

func (m *DevEnvManager) setNodeRegistry(targetURL string) error {
	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		return fmt.Errorf("非法的 URL 协议，必须以 http:// 或 https:// 开头")
	}
	if !strings.HasSuffix(targetURL, "/") {
		targetURL += "/"
	}

	// 1. npm config set registry
	if _, err := exec.LookPath("npm"); err == nil {
		_ = exec.Command("npm", "config", "set", "registry", targetURL).Run()
	}

	// 2. yarn config set registry
	if _, err := exec.LookPath("yarn"); err == nil {
		_ = exec.Command("yarn", "config", "set", "registry", targetURL).Run()
	}

	// 3. pnpm config set registry
	if _, err := exec.LookPath("pnpm"); err == nil {
		_ = exec.Command("pnpm", "config", "set", "registry", targetURL).Run()
	}

	// 4. Update ~/.npmrc directly to ensure permanence
	npmrcPath := filepath.Join(m.userHome, ".npmrc")
	lines := []string{}
	found := false
	if data, err := os.ReadFile(npmrcPath); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			lTrim := strings.TrimSpace(l)
			if strings.HasPrefix(lTrim, "registry=") {
				lines = append(lines, "registry="+targetURL)
				found = true
			} else if l != "" {
				lines = append(lines, l)
			}
		}
	}
	if !found {
		lines = append(lines, "registry="+targetURL)
	}
	return os.WriteFile(npmrcPath, []byte(strings.Join(lines, "\n")+"\n"), 0644)
}

func (m *DevEnvManager) setPythonRegistry(targetURL string) error {
	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		return fmt.Errorf("非法的 URL 协议，必须以 http:// 或 https:// 开头")
	}
	targetURL = strings.TrimRight(targetURL, "/")

	parsed, err := url.Parse(targetURL)
	if err != nil || parsed.Host == "" {
		return fmt.Errorf("非法的 URL 格式: %v", err)
	}
	host := parsed.Hostname()

	// 1. Try pip config command
	for _, pCmd := range []string{"pip", "pip3"} {
		if _, err := exec.LookPath(pCmd); err == nil {
			_ = exec.Command(pCmd, "config", "set", "global.index-url", targetURL).Run()
			if host != "" {
				_ = exec.Command(pCmd, "config", "set", "global.trusted-host", host).Run()
			}
		}
	}

	// 2. Ensure ~/.config/pip/pip.conf is written
	confDir := filepath.Join(m.userHome, ".config", "pip")
	_ = os.MkdirAll(confDir, 0755)
	confFile := filepath.Join(confDir, "pip.conf")

	content := fmt.Sprintf("[global]\nindex-url = %s\ntrusted-host = %s\n", targetURL, host)
	return os.WriteFile(confFile, []byte(content), 0644)
}

func (m *DevEnvManager) setGoRegistry(targetURL string) error {
	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		return fmt.Errorf("非法的 URL 协议，必须以 http:// 或 https:// 开头")
	}
	if !strings.Contains(targetURL, ",direct") && !strings.Contains(targetURL, "off") {
		targetURL = strings.TrimRight(targetURL, "/") + ",direct"
	}

	if _, err := exec.LookPath("go"); err == nil {
		out, err := exec.Command("go", "env", "-w", "GOPROXY="+targetURL).CombinedOutput()
		if err != nil {
			return fmt.Errorf("设置 GOPROXY 失败: %s", string(out))
		}
		return nil
	}

	return fmt.Errorf("系统未安装 go 命令行工具，无法配置 GOPROXY")
}

func (m *DevEnvManager) setRustRegistry(targetURL string) error {
	cargoDir := filepath.Join(m.userHome, ".cargo")
	_ = os.MkdirAll(cargoDir, 0755)
	configPath := filepath.Join(cargoDir, "config.toml")

	// If restoring official crates.io
	if targetURL == "crates.io" || targetURL == "" {
		if data, err := os.ReadFile(configPath); err == nil {
			// Filter out replace-with and [source.mirror]
			lines := strings.Split(string(data), "\n")
			newLines := []string{}
			skipSection := false
			for _, l := range lines {
				lTrim := strings.TrimSpace(l)
				if strings.HasPrefix(lTrim, "replace-with") {
					continue
				}
				if lTrim == "[source.mirror]" {
					skipSection = true
					continue
				}
				if skipSection && strings.HasPrefix(lTrim, "[") {
					skipSection = false
				}
				if !skipSection {
					newLines = append(newLines, l)
				}
			}
			return os.WriteFile(configPath, []byte(strings.Join(newLines, "\n")), 0644)
		}
		return nil
	}

	// Configure mirror source
	content := fmt.Sprintf(`[source.crates-io]
replace-with = 'mirror'

[source.mirror]
registry = "%s"
`, targetURL)

	return os.WriteFile(configPath, []byte(content), 0644)
}

// TestRegistryLatency performs a quick latency probe to a registry URL
func TestRegistryLatency(targetURL string) (int64, bool, error) {
	cleanURL := targetURL
	if strings.HasPrefix(cleanURL, "sparse+") {
		cleanURL = strings.TrimPrefix(cleanURL, "sparse+")
	}
	if strings.Contains(cleanURL, ",direct") {
		cleanURL = strings.Split(cleanURL, ",")[0]
	}
	if !strings.HasPrefix(cleanURL, "http://") && !strings.HasPrefix(cleanURL, "https://") {
		return 0, false, fmt.Errorf("非 HTTP/HTTPS 地址，无法测速")
	}

	client := &http.Client{
		Timeout: 3 * time.Second,
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodHead, cleanURL, nil)
	if err != nil {
		return 0, false, err
	}
	req.Header.Set("User-Agent", "EasyPanel-SpeedTest/1.0")

	resp, err := client.Do(req)
	duration := time.Since(start).Milliseconds()

	if err != nil {
		// Fallback to GET with small range
		startGet := time.Now()
		reqGet, errGet := http.NewRequestWithContext(context.Background(), http.MethodGet, cleanURL, nil)
		if errGet != nil {
			return 0, false, err
		}
		reqGet.Header.Set("Range", "bytes=0-10")
		respGet, errGet := client.Do(reqGet)
		duration = time.Since(startGet).Milliseconds()
		if errGet != nil {
			return 0, false, errGet
		}
		_ = respGet.Body.Close()
		return duration, true, nil
	}
	_ = resp.Body.Close()

	return duration, true, nil
}

func isCustomRegistry(curr string, presets []RegistryPreset) bool {
	cleanCurr := strings.TrimRight(strings.ToLower(curr), "/")
	for _, p := range presets {
		cleanP := strings.TrimRight(strings.ToLower(p.URL), "/")
		if cleanCurr == cleanP {
			return false
		}
	}
	return true
}

// getOSPresets returns well-known mirror presets for current Linux distribution
func getOSPresets(osInfo OSInfo) []RegistryPreset {
	switch osInfo.ID {
	case "debian":
		return []RegistryPreset{
			{ID: "tuna", Name: "清华大学 TUNA (推荐)", URL: "https://mirrors.tuna.tsinghua.edu.cn/debian"},
			{ID: "aliyun", Name: "阿里云镜像", URL: "https://mirrors.aliyun.com/debian"},
			{ID: "tencent", Name: "腾讯云镜像", URL: "https://mirrors.cloud.tencent.com/debian"},
			{ID: "huawei", Name: "华为云镜像", URL: "https://repo.huaweicloud.com/debian"},
			{ID: "ustc", Name: "中科大 USTC", URL: "https://mirrors.ustc.edu.cn/debian"},
			{ID: "official", Name: "Debian 官方源", URL: "http://deb.debian.org/debian"},
		}
	case "ubuntu":
		return []RegistryPreset{
			{ID: "tuna", Name: "清华大学 TUNA (推荐)", URL: "https://mirrors.tuna.tsinghua.edu.cn/ubuntu"},
			{ID: "aliyun", Name: "阿里云镜像", URL: "https://mirrors.aliyun.com/ubuntu"},
			{ID: "tencent", Name: "腾讯云镜像", URL: "https://mirrors.cloud.tencent.com/ubuntu"},
			{ID: "huawei", Name: "华为云镜像", URL: "https://repo.huaweicloud.com/ubuntu"},
			{ID: "ustc", Name: "中科大 USTC", URL: "https://mirrors.ustc.edu.cn/ubuntu"},
			{ID: "official", Name: "Ubuntu 官方源", URL: "http://archive.ubuntu.com/ubuntu"},
		}
	case "centos", "rocky", "almalinux", "rhel", "fedora":
		return []RegistryPreset{
			{ID: "aliyun", Name: "阿里云镜像 (推荐)", URL: "https://mirrors.aliyun.com"},
			{ID: "tuna", Name: "清华大学 TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn"},
			{ID: "tencent", Name: "腾讯云镜像", URL: "https://mirrors.cloud.tencent.com"},
		}
	case "alpine":
		return []RegistryPreset{
			{ID: "tuna", Name: "清华大学 TUNA (推荐)", URL: "https://mirrors.tuna.tsinghua.edu.cn/alpine"},
			{ID: "aliyun", Name: "阿里云镜像", URL: "https://mirrors.aliyun.com/alpine"},
			{ID: "tencent", Name: "腾讯云镜像", URL: "https://mirrors.cloud.tencent.com/alpine"},
		}
	default:
		return []RegistryPreset{
			{ID: "tuna", Name: "清华大学 TUNA (通用)", URL: "https://mirrors.tuna.tsinghua.edu.cn"},
			{ID: "aliyun", Name: "阿里云镜像 (通用)", URL: "https://mirrors.aliyun.com"},
		}
	}
}

// GetOSRegistry inspects current host OS software source
func (m *DevEnvManager) GetOSRegistry() EcosystemRegistryInfo {
	osInfo := getOSInfo()
	presets := getOSPresets(osInfo)

	pkgMgrDisplay := strings.ToUpper(osInfo.PkgManager)
	if pkgMgrDisplay == "APT-GET" {
		pkgMgrDisplay = "APT"
	}
	if pkgMgrDisplay == "" {
		pkgMgrDisplay = "系统源"
	}

	info := EcosystemRegistryInfo{
		Category:  "system",
		Name:      fmt.Sprintf("%s 软件源 (%s)", osInfo.Name, pkgMgrDisplay),
		Installed: osInfo.PkgManagerBin != "",
		Presets:   presets,
	}

	current := ""
	switch osInfo.PkgManager {
	case "apt-get", "apt":
		if data, err := os.ReadFile("/etc/apt/sources.list"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "deb ") {
					fields := strings.Fields(line)
					if len(fields) >= 2 {
						current = strings.TrimRight(fields[1], "/")
						break
					}
				}
			}
		}
		if current == "" {
			if data, err := os.ReadFile("/etc/apt/sources.list.d/ubuntu.sources"); err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "URIs:") {
						parts := strings.SplitN(line, ":", 2)
						if len(parts) == 2 {
							fields := strings.Fields(parts[1])
							if len(fields) > 0 {
								current = strings.TrimRight(fields[0], "/")
								break
							}
						}
					}
				}
			}
		}

	case "apk":
		if data, err := os.ReadFile("/etc/apk/repositories"); err == nil {
			lines := strings.Split(string(data), "\n")
			for _, l := range lines {
				l = strings.TrimSpace(l)
				if l != "" && !strings.HasPrefix(l, "#") {
					current = l
					break
				}
			}
		}

	case "dnf", "yum":
		if entries, err := os.ReadDir("/etc/yum.repos.d"); err == nil {
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".repo") {
					if data, err := os.ReadFile(filepath.Join("/etc/yum.repos.d", e.Name())); err == nil {
						for _, line := range strings.Split(string(data), "\n") {
							line = strings.TrimSpace(line)
							if strings.HasPrefix(line, "baseurl=") {
								parts := strings.SplitN(line, "=", 2)
								if len(parts) == 2 {
									current = strings.TrimSpace(parts[1])
									break
								}
							}
						}
					}
				}
				if current != "" {
					break
				}
			}
		}
	}

	if current == "" {
		if len(presets) > 0 {
			current = presets[0].URL
		} else {
			current = "官方默认源"
		}
	}

	info.CurrentRegistry = current
	info.IsCustom = isCustomRegistry(current, presets)
	return info
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

func (m *DevEnvManager) setOSRegistry(targetURL string) error {
	osInfo := getOSInfo()
	targetURL = strings.TrimRight(strings.TrimSpace(targetURL), "/")

	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		return fmt.Errorf("非法的软件源 URL，必须以 http:// 或 https:// 开头")
	}

	switch osInfo.PkgManager {
	case "apt-get", "apt":
		sourcesFile := "/etc/apt/sources.list"
		ubuntuSources := "/etc/apt/sources.list.d/ubuntu.sources"

		// 1. If Ubuntu 24.04+ deb822 format exists
		if _, err := os.Stat(ubuntuSources); err == nil {
			_ = copyFile(ubuntuSources, ubuntuSources+".easypanel.bak")
			if data, err := os.ReadFile(ubuntuSources); err == nil {
				lines := strings.Split(string(data), "\n")
				for i, l := range lines {
					if strings.HasPrefix(strings.TrimSpace(l), "URIs:") {
						lines[i] = fmt.Sprintf("URIs: %s", targetURL)
					}
				}
				if err := os.WriteFile(ubuntuSources, []byte(strings.Join(lines, "\n")), 0644); err != nil {
					return fmt.Errorf("写入 %s 失败: %w", ubuntuSources, err)
				}
			}
		}

		// 2. Standard /etc/apt/sources.list
		if _, err := os.Stat(sourcesFile); err == nil {
			_ = copyFile(sourcesFile, sourcesFile+".easypanel.bak")
			codename := osInfo.Codename
			if codename == "" {
				codename = "bookworm"
			}

			var newContent string
			if osInfo.ID == "debian" {
				secURL := targetURL + "-security"
				if strings.Contains(targetURL, "aliyun.com") || strings.Contains(targetURL, "tencent.com") {
					secURL = targetURL + "/debian-security"
				}
				newContent = fmt.Sprintf(`# Configured by easyPanel
deb %s/ %s main contrib non-free non-free-firmware
deb-src %s/ %s main contrib non-free non-free-firmware

deb %s/ %s-updates main contrib non-free non-free-firmware
deb-src %s/ %s-updates main contrib non-free non-free-firmware

deb %s %s-security main contrib non-free non-free-firmware
deb-src %s %s-security main contrib non-free non-free-firmware
`, targetURL, codename, targetURL, codename, targetURL, codename, targetURL, codename, secURL, codename, secURL, codename)
			} else if osInfo.ID == "ubuntu" {
				newContent = fmt.Sprintf(`# Configured by easyPanel
deb %s/ %s main restricted universe multiverse
deb-src %s/ %s main restricted universe multiverse

deb %s/ %s-updates main restricted universe multiverse
deb-src %s/ %s-updates main restricted universe multiverse

deb %s/ %s-backports main restricted universe multiverse
deb-src %s/ %s-backports main restricted universe multiverse

deb %s/ %s-security main restricted universe multiverse
deb-src %s/ %s-security main restricted universe multiverse
`, targetURL, codename, targetURL, codename, targetURL, codename, targetURL, codename, targetURL, codename, targetURL, codename, targetURL, codename, targetURL, codename)
			} else {
				if data, err := os.ReadFile(sourcesFile); err == nil {
					lines := strings.Split(string(data), "\n")
					for i, line := range lines {
						trimmed := strings.TrimSpace(line)
						if strings.HasPrefix(trimmed, "deb ") || strings.HasPrefix(trimmed, "deb-src ") {
							fields := strings.Fields(trimmed)
							if len(fields) >= 2 {
								fields[1] = targetURL
								lines[i] = strings.Join(fields, " ")
							}
						}
					}
					newContent = strings.Join(lines, "\n")
				}
			}

			if err := os.WriteFile(sourcesFile, []byte(newContent), 0644); err != nil {
				return fmt.Errorf("写入 sources.list 失败 (请确认 root 权限): %w", err)
			}
		}

	case "apk":
		apkFile := "/etc/apk/repositories"
		if _, err := os.Stat(apkFile); err == nil {
			_ = copyFile(apkFile, apkFile+".easypanel.bak")
			alpineVer := "latest-stable"
			if osInfo.VersionID != "" {
				alpineVer = "v" + osInfo.VersionID
			}
			newContent := fmt.Sprintf("%s/%s/main\n%s/%s/community\n", targetURL, alpineVer, targetURL, alpineVer)
			if err := os.WriteFile(apkFile, []byte(newContent), 0644); err != nil {
				return fmt.Errorf("写入 repositories 失败: %w", err)
			}
		}

	default:
		return fmt.Errorf("当前系统 (%s) 暂不支持自动配置镜像源", osInfo.Name)
	}

	return nil
}
