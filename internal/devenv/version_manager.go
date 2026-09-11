package devenv

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type AvailableVersionItem struct {
	Version     string  `json:"version"`     // e.g. "v22.14.0", "3.12", "stable"
	Name        string  `json:"name"`        // Display name: e.g. "Node.js 22 (LTS Jod)"
	Tag         string  `json:"tag"`         // "LTS", "Latest", "Recommended", "Stable"
	ReleaseDate string  `json:"releaseDate"` // "2025-02-11"
	Installed   bool    `json:"installed"`   // whether installed locally
	IsCurrent   bool    `json:"isCurrent"`   // whether active default
	SizeMB      float64 `json:"sizeMb"`
}

type EcosystemVersionMeta struct {
	Category          string                 `json:"category"`
	ManagerName       string                 `json:"managerName"`      // "NVM", "uv", "rustup", "Go"
	ManagerInstalled  bool                   `json:"managerInstalled"` // whether core toolchain manager is ready
	CanBootstrap      bool                   `json:"canBootstrap"`
	BootstrapTip      string                 `json:"bootstrapTip"`
	CurrentVersion    string                 `json:"currentVersion"`
	InstalledVersions []VersionItem          `json:"installedVersions"`
	AvailableVersions []AvailableVersionItem `json:"availableVersions"`
}

// Memory caches for remote version lists
var (
	remoteCacheMtx sync.RWMutex
	cachedNodeList []AvailableVersionItem
	nodeCacheTime  time.Time

	cachedPythonList []AvailableVersionItem
	pyCacheTime      time.Time

	cachedGoLatest string
	goCacheTime    time.Time
)

const remoteListCacheTTL = 30 * time.Minute

// GetEcosystemVersionMeta aggregates installed & installable remote versions
func (m *DevEnvManager) GetEcosystemVersionMeta(category string) (*EcosystemVersionMeta, error) {
	meta := &EcosystemVersionMeta{
		Category:          category,
		InstalledVersions: make([]VersionItem, 0),
		AvailableVersions: make([]AvailableVersionItem, 0),
	}

	switch category {
	case "nodejs":
		return m.getNodeVersionMeta()
	case "python":
		return m.getPythonVersionMeta()
	case "rust":
		return m.getRustVersionMeta()
	case "golang":
		return m.getGoVersionMeta()
	default:
		return meta, fmt.Errorf("暂不支持该生态的多版本管理: %s", category)
	}
}

// -------------------------------------------------------------
// 1. Node.js (NVM)
// -------------------------------------------------------------

func (m *DevEnvManager) getNodeVersionMeta() (*EcosystemVersionMeta, error) {
	nvmDir := filepath.Join(m.userHome, ".nvm")
	nvmSh := filepath.Join(nvmDir, "nvm.sh")
	hasNVM := false
	if _, err := os.Stat(nvmSh); err == nil {
		hasNVM = true
	}

	meta := &EcosystemVersionMeta{
		Category:         "nodejs",
		ManagerName:      "NVM",
		ManagerInstalled: hasNVM,
		CanBootstrap:     !hasNVM,
		BootstrapTip:     "未检测到 NVM。一键安装 NVM 可解锁 Node.js 多版本秒级切换与安装能力。",
	}

	// 1. Scan installed local versions
	detail, _ := m.GetEcosystemDetail("nodejs", false)
	if detail != nil {
		meta.CurrentVersion = detail.Environment.MainVersion
		meta.InstalledVersions = detail.Environment.Versions
	}

	// 2. Fetch remote available versions (LTS & Latest)
	avail, err := m.fetchRemoteNodeVersions(meta.InstalledVersions, meta.CurrentVersion)
	if err == nil {
		meta.AvailableVersions = avail
	}

	return meta, nil
}

type npmmirrorNodeItem struct {
	Version  string      `json:"version"`
	Date     string      `json:"date"`
	Lts      interface{} `json:"lts"` // string or false
	Security bool        `json:"security"`
}

func (m *DevEnvManager) fetchRemoteNodeVersions(installed []VersionItem, current string) ([]AvailableVersionItem, error) {
	remoteCacheMtx.RLock()
	if len(cachedNodeList) > 0 && time.Since(nodeCacheTime) < remoteListCacheTTL {
		list := make([]AvailableVersionItem, len(cachedNodeList))
		copy(list, cachedNodeList)
		remoteCacheMtx.RUnlock()
		markNodeVersions(list, installed, current)
		return list, nil
	}
	remoteCacheMtx.RUnlock()

	client := &http.Client{
		Timeout: 6 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return nil // follow redirects
		},
	}

	resp, err := client.Get("https://npmmirror.com/mirrors/node/index.json")
	if err != nil {
		// Fallback to aliyun
		resp, err = client.Get("https://mirrors.aliyun.com/nodejs-release/index.json")
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rawList []npmmirrorNodeItem
	if err := json.NewDecoder(resp.Body).Decode(&rawList); err != nil {
		return nil, err
	}

	// Group and pick:
	// 1. Latest Current
	// 2. Major LTS (one latest for each LTS name, e.g. Jod, Iron, Hydrogen)
	var result []AvailableVersionItem
	seenLTS := make(map[string]bool)
	pickedCurrent := false

	for _, item := range rawList {
		ltsName := ""
		if str, ok := item.Lts.(string); ok && str != "" && str != "false" {
			ltsName = str
		}

		if ltsName == "" && !pickedCurrent {
			result = append(result, AvailableVersionItem{
				Version:     item.Version,
				Name:        fmt.Sprintf("Node.js %s (最新前沿版)", item.Version),
				Tag:         "Latest",
				ReleaseDate: item.Date,
			})
			pickedCurrent = true
		} else if ltsName != "" && !seenLTS[ltsName] {
			seenLTS[ltsName] = true
			tag := "LTS"
			if len(result) <= 2 {
				tag = "推荐 (LTS)"
			}
			result = append(result, AvailableVersionItem{
				Version:     item.Version,
				Name:        fmt.Sprintf("Node.js %s (%s LTS)", item.Version, ltsName),
				Tag:         tag,
				ReleaseDate: item.Date,
			})
			if len(seenLTS) >= 5 {
				break
			}
		}
	}

	remoteCacheMtx.Lock()
	cachedNodeList = result
	nodeCacheTime = time.Now()
	remoteCacheMtx.Unlock()

	list := make([]AvailableVersionItem, len(result))
	copy(list, result)
	markNodeVersions(list, installed, current)
	return list, nil
}

func markNodeVersions(list []AvailableVersionItem, installed []VersionItem, current string) {
	instMap := make(map[string]bool)
	for _, v := range installed {
		clean := strings.TrimPrefix(v.Version, "v")
		instMap[clean] = true
		instMap[v.Version] = true
	}

	for i := range list {
		clean := strings.TrimPrefix(list[i].Version, "v")
		list[i].Installed = instMap[clean] || instMap[list[i].Version]
		list[i].IsCurrent = current != "" && (current == list[i].Version || strings.TrimPrefix(current, "v") == clean)
	}
}

// -------------------------------------------------------------
// 2. Python (uv)
// -------------------------------------------------------------

func (m *DevEnvManager) getPythonVersionMeta() (*EcosystemVersionMeta, error) {
	uvPath, err := exec.LookPath("uv")
	if err != nil {
		uvLocal := filepath.Join(m.userHome, ".local", "bin", "uv")
		if _, statErr := os.Stat(uvLocal); statErr == nil {
			uvPath = uvLocal
		}
	}

	hasUV := uvPath != ""
	meta := &EcosystemVersionMeta{
		Category:         "python",
		ManagerName:      "uv",
		ManagerInstalled: hasUV,
		CanBootstrap:     !hasUV,
		BootstrapTip:     "未检测到 uv 工具链。一键安装 uv 可获得 3 秒免编译下载 Python 3.10~3.14 及环境隔离运行能力。",
	}

	detail, _ := m.GetEcosystemDetail("python", false)
	if detail != nil {
		meta.CurrentVersion = detail.Environment.MainVersion
		meta.InstalledVersions = detail.Environment.Versions
	}

	if hasUV {
		meta.AvailableVersions = m.fetchRemotePythonVersions(uvPath, meta.InstalledVersions, meta.CurrentVersion)
	}

	return meta, nil
}

func (m *DevEnvManager) fetchRemotePythonVersions(uvPath string, installed []VersionItem, current string) []AvailableVersionItem {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, uvPath, "python", "list")
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Fallback static list of standard modern CPython versions
		return []AvailableVersionItem{
			{Version: "3.13", Name: "Python 3.13 (最新版)", Tag: "Latest"},
			{Version: "3.12", Name: "Python 3.12 (主流推荐)", Tag: "推荐"},
			{Version: "3.11", Name: "Python 3.11 (长期稳定)", Tag: "Stable"},
			{Version: "3.10", Name: "Python 3.10 (向后兼容)", Tag: "LTS"},
		}
	}

	lines := strings.Split(string(out), "\n")
	seenMajor := make(map[string]bool)
	var res []AvailableVersionItem

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "cpython-3.") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}

		rawName := parts[0] // e.g. cpython-3.13.5-linux-x86_64-gnu
		verSeg := strings.TrimPrefix(rawName, "cpython-")
		verTokens := strings.Split(verSeg, "-")
		fullVer := verTokens[0] // 3.13.5

		dotParts := strings.Split(fullVer, ".")
		if len(dotParts) < 2 {
			continue
		}
		majorMinor := fmt.Sprintf("%s.%s", dotParts[0], dotParts[1]) // 3.13

		if strings.Contains(rawName, "freethreaded") || strings.Contains(rawName, "b") {
			continue // skip experimental beta or freethreaded
		}

		if !seenMajor[majorMinor] {
			seenMajor[majorMinor] = true
			isInstalled := !strings.Contains(line, "<download available>")
			tag := "Stable"
			if majorMinor == "3.12" {
				tag = "推荐"
			} else if majorMinor == "3.13" {
				tag = "Latest"
			} else if majorMinor == "3.10" {
				tag = "LTS"
			}

			res = append(res, AvailableVersionItem{
				Version:   majorMinor,
				Name:      fmt.Sprintf("Python %s (%s)", fullVer, majorMinor),
				Tag:       tag,
				Installed: isInstalled,
				IsCurrent: strings.HasPrefix(current, majorMinor),
			})

			if len(res) >= 6 {
				break
			}
		}
	}

	return res
}

// -------------------------------------------------------------
// 3. Rust (rustup)
// -------------------------------------------------------------

func (m *DevEnvManager) getRustVersionMeta() (*EcosystemVersionMeta, error) {
	rustupPath, _ := exec.LookPath("rustup")
	if rustupPath == "" {
		cPath := filepath.Join(m.userHome, ".cargo", "bin", "rustup")
		if _, statErr := os.Stat(cPath); statErr == nil {
			rustupPath = cPath
		}
	}

	hasRustup := rustupPath != ""
	meta := &EcosystemVersionMeta{
		Category:         "rust",
		ManagerName:      "rustup",
		ManagerInstalled: hasRustup,
		CanBootstrap:     !hasRustup,
		BootstrapTip:     "未检测到 rustup。一键安装 rustup 可自由安装与切换 stable / nightly / beta 工具链。",
	}

	detail, _ := m.GetEcosystemDetail("rust", false)
	if detail != nil {
		meta.CurrentVersion = detail.Environment.MainVersion
	}

	// Toolchain presets
	toolchains := []AvailableVersionItem{
		{
			Version: "stable",
			Name:    "Rust Stable (官方稳定版)",
			Tag:     "推荐",
		},
		{
			Version: "nightly",
			Name:    "Rust Nightly (前沿尝鲜版)",
			Tag:     "Nightly",
		},
		{
			Version: "beta",
			Name:    "Rust Beta (下一代测试版)",
			Tag:     "Beta",
		},
	}

	if hasRustup {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, rustupPath, "toolchain", "list")
		out, err := cmd.CombinedOutput()
		if err == nil {
			lines := strings.Split(string(out), "\n")
			for _, l := range lines {
				l = strings.TrimSpace(l)
				if l == "" {
					continue
				}
				isActive := strings.Contains(l, "active") || strings.Contains(l, "default")
				tokens := strings.Fields(l)
				if len(tokens) > 0 {
					tcName := tokens[0]
					meta.InstalledVersions = append(meta.InstalledVersions, VersionItem{
						Version:   tcName,
						Path:      filepath.Join(m.userHome, ".rustup", "toolchains", tcName),
						IsCurrent: isActive,
					})
					for i := range toolchains {
						if strings.HasPrefix(tcName, toolchains[i].Version) {
							toolchains[i].Installed = true
							toolchains[i].IsCurrent = isActive
						}
					}
				}
			}
		}
	}

	meta.AvailableVersions = toolchains
	return meta, nil
}

// -------------------------------------------------------------
// 4. Go (Latest Check)
// -------------------------------------------------------------

func (m *DevEnvManager) getGoVersionMeta() (*EcosystemVersionMeta, error) {
	goPath, _ := exec.LookPath("go")
	meta := &EcosystemVersionMeta{
		Category:         "golang",
		ManagerName:      "Go",
		ManagerInstalled: goPath != "",
		CanBootstrap:     false,
	}

	detail, _ := m.GetEcosystemDetail("golang", false)
	if detail != nil {
		meta.CurrentVersion = detail.Environment.MainVersion
	}

	// Fetch latest stable Go from google.cn
	latest := m.fetchLatestGoVersion()
	meta.AvailableVersions = append(meta.AvailableVersions, AvailableVersionItem{
		Version:   latest,
		Name:      fmt.Sprintf("Go %s (官方最新稳定版)", latest),
		Tag:       "最新版",
		Installed: meta.CurrentVersion == latest,
		IsCurrent: meta.CurrentVersion == latest,
	})

	return meta, nil
}

func (m *DevEnvManager) fetchLatestGoVersion() string {
	remoteCacheMtx.RLock()
	if cachedGoLatest != "" && time.Since(goCacheTime) < remoteListCacheTTL {
		res := cachedGoLatest
		remoteCacheMtx.RUnlock()
		return res
	}
	remoteCacheMtx.RUnlock()

	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get("https://golang.google.cn/dl/?mode=json")
	if err != nil {
		resp, err = client.Get("https://go.dev/dl/?mode=json")
	}
	if err == nil {
		defer resp.Body.Close()
		var list []struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&list); err == nil && len(list) > 0 {
			for _, item := range list {
				if item.Stable {
					remoteCacheMtx.Lock()
					cachedGoLatest = item.Version
					goCacheTime = time.Now()
					remoteCacheMtx.Unlock()
					return item.Version
				}
			}
		}
	}
	return "go1.25.0"
}

// -------------------------------------------------------------
// Execution & Installation Engine
// -------------------------------------------------------------

// BootstrapToolchain installs uv, nvm or rustup
func (m *DevEnvManager) BootstrapToolchain(category string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	switch category {
	case "python":
		// Bootstrap uv using official script
		cmd := exec.CommandContext(ctx, "bash", "-c", "curl -LsSf https://astral.sh/uv/install.sh | sh")
		cmd.Env = append(os.Environ(), "HOME="+m.userHome)
		out, err := cmd.CombinedOutput()
		if err != nil {
			// Fallback: try pip
			if _, pipErr := exec.LookPath("pip3"); pipErr == nil {
				cmdPip := exec.CommandContext(ctx, "pip3", "install", "uv")
				outPip, errPip := cmdPip.CombinedOutput()
				if errPip == nil {
					m.InvalidateDevEnvCache()
					return string(outPip), nil
				}
			}
			return string(out), fmt.Errorf("安装 uv 失败: %w, 日志: %s", err, string(out))
		}
		m.InvalidateDevEnvCache()
		return string(out), nil

	case "nodejs":
		// Bootstrap nvm using install.sh
		cmd := exec.CommandContext(ctx, "bash", "-c", "curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/v0.39.7/install.sh | bash")
		cmd.Env = append(os.Environ(), "HOME="+m.userHome)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return string(out), fmt.Errorf("安装 NVM 失败: %w, 日志: %s", err, string(out))
		}
		m.InvalidateDevEnvCache()
		return string(out), nil

	case "rust":
		// Bootstrap rustup
		cmd := exec.CommandContext(ctx, "bash", "-c", "curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y --no-modify-path")
		cmd.Env = append(os.Environ(),
			"HOME="+m.userHome,
			"RUSTUP_DIST_SERVER=https://mirrors.ustc.edu.cn/rust-static",
			"RUSTUP_UPDATE_ROOT=https://mirrors.ustc.edu.cn/rust-static/rustup",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return string(out), fmt.Errorf("安装 rustup 失败: %w, 日志: %s", err, string(out))
		}
		m.InvalidateDevEnvCache()
		return string(out), nil

	default:
		return "", fmt.Errorf("暂不支持自举该生态管理器: %s", category)
	}
}

// InstallVersion installs a specific version via NVM, uv, rustup
func (m *DevEnvManager) InstallVersion(category, targetVersion string) (string, error) {
	targetVersion = strings.TrimSpace(targetVersion)
	if targetVersion == "" || strings.ContainsAny(targetVersion, ";&|`$><\\") {
		return "", fmt.Errorf("非法版本参数")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	switch category {
	case "nodejs":
		nvmSh := filepath.Join(m.userHome, ".nvm", "nvm.sh")
		if _, err := os.Stat(nvmSh); err != nil {
			return "", fmt.Errorf("未检测到 NVM 环境，请先点击安装 NVM")
		}
		// Install using npmmirror acceleration
		installScript := fmt.Sprintf("export NVM_DIR=\"%s/.nvm\" && [ -s \"$NVM_DIR/nvm.sh\" ] && . \"$NVM_DIR/nvm.sh\" && NVM_NODEJS_ORG_MIRROR=https://npmmirror.com/mirrors/node nvm install %s", m.userHome, targetVersion)
		cmd := exec.CommandContext(ctx, "bash", "-c", installScript)
		cmd.Env = append(os.Environ(), "HOME="+m.userHome)
		out, err := cmd.CombinedOutput()
		m.InvalidateDevEnvCache()
		if err != nil {
			return string(out), fmt.Errorf("NVM 安装版本 %s 失败: %w, 输出: %s", targetVersion, err, string(out))
		}
		return string(out), nil

	case "python":
		uvPath, err := exec.LookPath("uv")
		if err != nil {
			uvLocal := filepath.Join(m.userHome, ".local", "bin", "uv")
			if _, statErr := os.Stat(uvLocal); statErr == nil {
				uvPath = uvLocal
			} else {
				return "", fmt.Errorf("未检测到 uv 环境，请先点击安装 uv")
			}
		}
		cmd := exec.CommandContext(ctx, uvPath, "python", "install", targetVersion)
		cmd.Env = append(os.Environ(), "HOME="+m.userHome)
		out, err := cmd.CombinedOutput()
		m.InvalidateDevEnvCache()
		if err != nil {
			return string(out), fmt.Errorf("uv 安装 Python %s 失败: %w, 输出: %s", targetVersion, err, string(out))
		}
		return string(out), nil

	case "rust":
		rustupPath, err := exec.LookPath("rustup")
		if err != nil {
			cPath := filepath.Join(m.userHome, ".cargo", "bin", "rustup")
			if _, statErr := os.Stat(cPath); statErr == nil {
				rustupPath = cPath
			} else {
				return "", fmt.Errorf("未检测到 rustup 环境，请先点击安装 rustup")
			}
		}
		cmd := exec.CommandContext(ctx, rustupPath, "toolchain", "install", targetVersion)
		cmd.Env = append(os.Environ(),
			"HOME="+m.userHome,
			"RUSTUP_DIST_SERVER=https://mirrors.ustc.edu.cn/rust-static",
			"RUSTUP_UPDATE_ROOT=https://mirrors.ustc.edu.cn/rust-static/rustup",
		)
		out, err := cmd.CombinedOutput()
		m.InvalidateDevEnvCache()
		if err != nil {
			return string(out), fmt.Errorf("rustup 安装工具链 %s 失败: %w, 输出: %s", targetVersion, err, string(out))
		}
		return string(out), nil

	case "golang":
		// Go upgrade: download official tarball and replace /usr/local/go
		return m.upgradeGo(targetVersion)

	default:
		return "", fmt.Errorf("暂不支持安装该生态版本: %s", category)
	}
}

func (m *DevEnvManager) upgradeGo(targetVersion string) (string, error) {
	if !strings.HasPrefix(targetVersion, "go") {
		targetVersion = "go" + targetVersion
	}
	arch := runtime.GOARCH
	goOS := runtime.GOOS
	tarName := fmt.Sprintf("%s.%s-%s.tar.gz", targetVersion, goOS, arch)
	downloadURL := fmt.Sprintf("https://golang.google.cn/dl/%s", tarName)

	script := fmt.Sprintf(`set -e
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT
cd "$TMP_DIR"
curl -sSL -o %s %s
rm -rf /usr/local/go.easypanel.bak
if [ -d /usr/local/go ]; then
  mv /usr/local/go /usr/local/go.easypanel.bak
fi
tar -C /usr/local -xzf %s
`, tarName, downloadURL, tarName)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", "-c", script)
	out, err := cmd.CombinedOutput()
	m.InvalidateDevEnvCache()
	if err != nil {
		return string(out), fmt.Errorf("升级 Go 失败 (需 root 权限): %w, 输出: %s", err, string(out))
	}
	return fmt.Sprintf("已成功升级 Go 至 %s", targetVersion), nil
}
