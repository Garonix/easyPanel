package devenv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type CacheItem struct {
	ID          string  `json:"id"`
	Category    string  `json:"category"`
	Name        string  `json:"name"`
	Path        string  `json:"path"`
	Exists      bool    `json:"exists"`
	Size        int64   `json:"size"`
	SizeMB      float64 `json:"sizeMb"`
	Description string  `json:"description"`
	CleanCmd    string  `json:"cleanCmd"`
	Reclaimable bool    `json:"reclaimable"`
}

type GlobalPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Manager string `json:"manager"`
	Path    string `json:"path"`
}

type VersionItem struct {
	Version   string  `json:"version"`
	Path      string  `json:"path"`
	Size      int64   `json:"size"`
	SizeMB    float64 `json:"sizeMb"`
	IsCurrent bool    `json:"isCurrent"`
}

type RuntimeEnv struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Installed   bool              `json:"installed"`
	MainVersion string            `json:"mainVersion"`
	BinPath     string            `json:"binPath"`
	Tools       map[string]string `json:"tools"`
	CacheSize   int64             `json:"cacheSize"`
	CacheSizeMB float64           `json:"cacheSizeMb"`
	Versions    []VersionItem     `json:"versions"`
	GlobalPkgs  []GlobalPackage   `json:"globalPkgs"`
}

type RuntimeSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Installed   bool   `json:"installed"`
	MainVersion string `json:"mainVersion"`
	BinPath     string `json:"binPath"`
}

type EcosystemDetail struct {
	Environment RuntimeEnv  `json:"environment"`
	Caches      []CacheItem `json:"caches"`
}

type DevEnvOverview struct {
	Environments     []RuntimeEnv `json:"environments"`
	Caches           []CacheItem  `json:"caches"`
	TotalCacheSize   int64        `json:"totalCacheSize"`
	TotalCacheSizeMB float64      `json:"totalCacheSizeMb"`
	TotalReclaimable int64        `json:"totalReclaimable"`
	TotalReclaimMB   float64      `json:"totalReclaimMb"`
	DetectedCount    int          `json:"detectedCount"`
}

type DevEnvManager struct {
	userHome string
}

var DefaultManager = NewDevEnvManager()

func NewDevEnvManager() *DevEnvManager {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "/root"
	}
	return &DevEnvManager{userHome: home}
}

// GetFastRuntimes returns basic detected runtimes in milliseconds without heavy I/O
func (m *DevEnvManager) GetFastRuntimes() []RuntimeSummary {
	var list []RuntimeSummary

	// 1. Node.js
	if nodePath, err := exec.LookPath("node"); err == nil {
		ver := runCmdFast("node", "-v")
		list = append(list, RuntimeSummary{
			ID:          "nodejs",
			Name:        "Node.js",
			Installed:   true,
			MainVersion: ver,
			BinPath:     nodePath,
		})
	} else if _, err := os.Stat(filepath.Join(m.userHome, ".nvm", "versions", "node")); err == nil {
		list = append(list, RuntimeSummary{
			ID:          "nodejs",
			Name:        "Node.js",
			Installed:   true,
			MainVersion: "NVM",
			BinPath:     filepath.Join(m.userHome, ".nvm"),
		})
	}

	// 2. Python
	pyCmd := "python3"
	if pyPath, err := exec.LookPath("python3"); err == nil {
		ver := strings.TrimPrefix(runCmdFast("python3", "--version"), "Python ")
		list = append(list, RuntimeSummary{
			ID:          "python",
			Name:        "Python",
			Installed:   true,
			MainVersion: ver,
			BinPath:     pyPath,
		})
	} else if pyPath, err := exec.LookPath("python"); err == nil {
		pyCmd = "python"
		ver := strings.TrimPrefix(runCmdFast("python", "--version"), "Python ")
		list = append(list, RuntimeSummary{
			ID:          "python",
			Name:        "Python",
			Installed:   true,
			MainVersion: ver,
			BinPath:     pyPath,
		})
	} else if _, err := exec.LookPath("uv"); err == nil {
		list = append(list, RuntimeSummary{
			ID:          "python",
			Name:        "Python (uv)",
			Installed:   true,
			MainVersion: "uv 托管",
			BinPath:     "",
		})
	}
	_ = pyCmd

	// 3. Go
	if goPath, err := exec.LookPath("go"); err == nil {
		out := runCmdFast("go", "version")
		parts := strings.Split(out, " ")
		ver := out
		if len(parts) >= 3 {
			ver = parts[2]
		}
		list = append(list, RuntimeSummary{
			ID:          "golang",
			Name:        "Go",
			Installed:   true,
			MainVersion: ver,
			BinPath:     goPath,
		})
	}

	// 4. Rust
	if cargoPath, err := exec.LookPath("cargo"); err == nil {
		ver := strings.TrimPrefix(runCmdFast("cargo", "--version"), "cargo ")
		list = append(list, RuntimeSummary{
			ID:          "rust",
			Name:        "Rust",
			Installed:   true,
			MainVersion: ver,
			BinPath:     cargoPath,
		})
	}

	return list
}

// GetEcosystemDetail scans only the requested ecosystem on demand
func (m *DevEnvManager) GetEcosystemDetail(id string) (*EcosystemDetail, error) {
	var env RuntimeEnv
	var caches []CacheItem

	switch id {
	case "nodejs":
		env, caches = m.scanNodejs()
	case "python":
		env, caches = m.scanPython()
	case "golang":
		env, caches = m.scanGolang()
	case "rust":
		env, caches = m.scanRust()
	default:
		return nil, fmt.Errorf("未知生态环境 ID: %s", id)
	}

	var totalCache int64
	for _, c := range caches {
		totalCache += c.Size
	}
	env.CacheSize = totalCache
	env.CacheSizeMB = float64(totalCache) / (1024 * 1024)

	return &EcosystemDetail{
		Environment: env,
		Caches:      caches,
	}, nil
}

// GetOverview scans all supported runtimes, caches, packages and versions
func (m *DevEnvManager) GetOverview() (*DevEnvOverview, error) {
	overview := &DevEnvOverview{
		Environments: make([]RuntimeEnv, 0),
		Caches:       make([]CacheItem, 0),
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	var nodeEnv, pyEnv, goEnv, rustEnv RuntimeEnv
	var caches []CacheItem

	// 1. Scan Node.js
	wg.Add(1)
	go func() {
		defer wg.Done()
		env, cList := m.scanNodejs()
		mu.Lock()
		nodeEnv = env
		caches = append(caches, cList...)
		mu.Unlock()
	}()

	// 2. Scan Python
	wg.Add(1)
	go func() {
		defer wg.Done()
		env, cList := m.scanPython()
		mu.Lock()
		pyEnv = env
		caches = append(caches, cList...)
		mu.Unlock()
	}()

	// 3. Scan Go
	wg.Add(1)
	go func() {
		defer wg.Done()
		env, cList := m.scanGolang()
		mu.Lock()
		goEnv = env
		caches = append(caches, cList...)
		mu.Unlock()
	}()

	// 4. Scan Rust
	wg.Add(1)
	go func() {
		defer wg.Done()
		env, cList := m.scanRust()
		mu.Lock()
		rustEnv = env
		caches = append(caches, cList...)
		mu.Unlock()
	}()

	wg.Wait()

	rawEnvs := []RuntimeEnv{nodeEnv, pyEnv, goEnv, rustEnv}
	detected := 0
	var totalCache int64
	var totalReclaim int64

	var activeEnvs []RuntimeEnv

	for i := range rawEnvs {
		var envCache int64
		for _, c := range caches {
			if c.Category == rawEnvs[i].ID {
				envCache += c.Size
			}
		}
		rawEnvs[i].CacheSize = envCache
		rawEnvs[i].CacheSizeMB = float64(envCache) / (1024 * 1024)

		if rawEnvs[i].Installed || envCache > 0 || len(rawEnvs[i].Versions) > 0 {
			detected++
			activeEnvs = append(activeEnvs, rawEnvs[i])
		}
	}

	for _, c := range caches {
		totalCache += c.Size
		if c.Reclaimable {
			totalReclaim += c.Size
		}
	}

	overview.Environments = activeEnvs
	overview.Caches = caches
	overview.TotalCacheSize = totalCache
	overview.TotalCacheSizeMB = float64(totalCache) / (1024 * 1024)
	overview.TotalReclaimable = totalReclaim
	overview.TotalReclaimMB = float64(totalReclaim) / (1024 * 1024)
	overview.DetectedCount = detected

	return overview, nil
}

// Scan Node.js ecosystem
func (m *DevEnvManager) scanNodejs() (RuntimeEnv, []CacheItem) {
	env := RuntimeEnv{
		ID:         "nodejs",
		Name:       "Node.js",
		Tools:      make(map[string]string),
		Versions:   make([]VersionItem, 0),
		GlobalPkgs: make([]GlobalPackage, 0),
	}
	var caches []CacheItem

	// Check Node
	if nodePath, err := exec.LookPath("node"); err == nil {
		env.Installed = true
		env.BinPath = nodePath
		env.MainVersion = runCmdSimple("node", "-v")
	}

	// Check npm, pnpm, yarn, bun, nvm
	if _, err := exec.LookPath("npm"); err == nil {
		env.Installed = true
		env.Tools["npm"] = runCmdSimple("npm", "-v")
	}
	if _, err := exec.LookPath("pnpm"); err == nil {
		env.Installed = true
		env.Tools["pnpm"] = runCmdSimple("pnpm", "-v")
	}
	if _, err := exec.LookPath("yarn"); err == nil {
		env.Installed = true
		env.Tools["yarn"] = runCmdSimple("yarn", "-v")
	}
	if _, err := exec.LookPath("bun"); err == nil {
		env.Installed = true
		env.Tools["bun"] = runCmdSimple("bun", "-v")
	}

	// Scan NVM versions
	nvmDir := filepath.Join(m.userHome, ".nvm")
	nvmVersionsDir := filepath.Join(nvmDir, "versions", "node")
	if entries, err := os.ReadDir(nvmVersionsDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				vPath := filepath.Join(nvmVersionsDir, e.Name())
				vSize, _ := fastDirSize(vPath)
				isCurr := env.MainVersion != "" && (env.MainVersion == e.Name() || strings.TrimPrefix(env.MainVersion, "v") == strings.TrimPrefix(e.Name(), "v"))
				env.Versions = append(env.Versions, VersionItem{
					Version:   e.Name(),
					Path:      vPath,
					Size:      vSize,
					SizeMB:    float64(vSize) / (1024 * 1024),
					IsCurrent: isCurr,
				})
			}
		}
		if len(env.Versions) > 0 {
			env.Tools["nvm"] = fmt.Sprintf("%d 个版本", len(env.Versions))
			env.Installed = true
		}
	}

	// Scan global packages via npm
	if env.Installed {
		pkgs := m.scanNpmGlobalPackages()
		env.GlobalPkgs = append(env.GlobalPkgs, pkgs...)
	}

	// Caches:
	// 1. npm cache (~/.npm)
	npmCachePath := filepath.Join(m.userHome, ".npm")
	if sz, exists := fastDirSize(npmCachePath); exists {
		caches = append(caches, CacheItem{
			ID:          "npm_cache",
			Category:    "nodejs",
			Name:        "npm 缓存",
			Path:        npmCachePath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "npm 安装依赖时下载的 tarball 压缩包及 _cacache 索引文件",
			CleanCmd:    "npm cache clean --force",
			Reclaimable: true,
		})
	}

	// 2. pnpm store (~/.local/share/pnpm/store)
	pnpmStorePath := filepath.Join(m.userHome, ".local", "share", "pnpm", "store")
	if sz, exists := fastDirSize(pnpmStorePath); exists {
		caches = append(caches, CacheItem{
			ID:          "pnpm_store",
			Category:    "nodejs",
			Name:        "pnpm Store",
			Path:        pnpmStorePath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "pnpm 内容寻址全局存储池（Store），用于跨项目去重共享包体",
			CleanCmd:    "pnpm store prune",
			Reclaimable: true,
		})
	}

	// 3. yarn cache (~/.cache/yarn)
	yarnCachePath := filepath.Join(m.userHome, ".cache", "yarn")
	if sz, exists := fastDirSize(yarnCachePath); exists {
		caches = append(caches, CacheItem{
			ID:          "yarn_cache",
			Category:    "nodejs",
			Name:        "yarn 缓存",
			Path:        yarnCachePath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "yarn 下载的离线包体缓存",
			CleanCmd:    "yarn cache clean",
			Reclaimable: true,
		})
	}

	return env, caches
}

// Scan Python ecosystem
func (m *DevEnvManager) scanPython() (RuntimeEnv, []CacheItem) {
	env := RuntimeEnv{
		ID:         "python",
		Name:       "Python",
		Tools:      make(map[string]string),
		Versions:   make([]VersionItem, 0),
		GlobalPkgs: make([]GlobalPackage, 0),
	}
	var caches []CacheItem

	// Check python3 / python
	pyCmd := "python3"
	if pyPath, err := exec.LookPath("python3"); err == nil {
		env.Installed = true
		env.BinPath = pyPath
		out := runCmdSimple("python3", "--version")
		env.MainVersion = strings.TrimPrefix(out, "Python ")
	} else if pyPath, err := exec.LookPath("python"); err == nil {
		env.Installed = true
		env.BinPath = pyPath
		pyCmd = "python"
		out := runCmdSimple("python", "--version")
		env.MainVersion = strings.TrimPrefix(out, "Python ")
	}

	// Check pip, uv, conda
	if _, err := exec.LookPath("pip"); err == nil {
		env.Installed = true
		out := runCmdSimple("pip", "--version")
		parts := strings.Split(out, " ")
		if len(parts) >= 2 {
			env.Tools["pip"] = parts[1]
		} else {
			env.Tools["pip"] = out
		}
	} else if _, err := exec.LookPath("pip3"); err == nil {
		env.Installed = true
		out := runCmdSimple("pip3", "--version")
		parts := strings.Split(out, " ")
		if len(parts) >= 2 {
			env.Tools["pip"] = parts[1]
		}
	}

	if _, err := exec.LookPath("uv"); err == nil {
		env.Installed = true
		out := runCmdSimple("uv", "--version")
		env.Tools["uv"] = strings.TrimPrefix(out, "uv ")
	}

	if _, err := exec.LookPath("conda"); err == nil {
		env.Installed = true
		out := runCmdSimple("conda", "--version")
		env.Tools["conda"] = strings.TrimPrefix(out, "conda ")
	}

	// Scan uv python versions
	uvPythonDir := filepath.Join(m.userHome, ".local", "share", "uv", "python")
	if entries, err := os.ReadDir(uvPythonDir); err == nil {
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				vPath := filepath.Join(uvPythonDir, e.Name())
				vSize, _ := fastDirSize(vPath)
				env.Versions = append(env.Versions, VersionItem{
					Version:   e.Name(),
					Path:      vPath,
					Size:      vSize,
					SizeMB:    float64(vSize) / (1024 * 1024),
					IsCurrent: false,
				})
			}
		}
	}

	// Scan global packages (uv tool or pip list)
	if _, err := exec.LookPath("uv"); err == nil {
		if tools, err := m.scanUvTools(); err == nil && len(tools) > 0 {
			env.GlobalPkgs = append(env.GlobalPkgs, tools...)
		}
	}
	if len(env.GlobalPkgs) == 0 && env.Installed {
		pkgs := m.scanPipGlobalPackages(pyCmd)
		env.GlobalPkgs = append(env.GlobalPkgs, pkgs...)
	}

	// Caches:
	// 1. pip cache (~/.cache/pip)
	pipCachePath := filepath.Join(m.userHome, ".cache", "pip")
	if sz, exists := fastDirSize(pipCachePath); exists {
		caches = append(caches, CacheItem{
			ID:          "pip_cache",
			Category:    "python",
			Name:        "pip 缓存",
			Path:        pipCachePath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "pip 下载的 wheel 二进制包及源码构建缓存",
			CleanCmd:    "pip cache purge",
			Reclaimable: true,
		})
	}

	// 2. uv cache (~/.cache/uv)
	uvCachePath := filepath.Join(m.userHome, ".cache", "uv")
	if sz, exists := fastDirSize(uvCachePath); exists {
		caches = append(caches, CacheItem{
			ID:          "uv_cache",
			Category:    "python",
			Name:        "uv 缓存",
			Path:        uvCachePath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "uv 高性能包管理器下载的 wheels、源码归档与构建中间层",
			CleanCmd:    "uv cache clean",
			Reclaimable: true,
		})
	}

	// 3. conda pkgs (~/miniconda3/pkgs, ~/anaconda3/pkgs)
	for _, sub := range []string{"miniconda3", "anaconda3", "miniforge3"} {
		condaPkgsPath := filepath.Join(m.userHome, sub, "pkgs")
		if sz, exists := fastDirSize(condaPkgsPath); exists {
			caches = append(caches, CacheItem{
				ID:          "conda_pkgs",
				Category:    "python",
				Name:        fmt.Sprintf("Conda 缓存 (%s)", sub),
				Path:        condaPkgsPath,
				Exists:      true,
				Size:        sz,
				SizeMB:      float64(sz) / (1024 * 1024),
				Description: "Conda / Mamba 下载的 tar.bz2 / conda 离线包与解压缓存",
				CleanCmd:    "conda clean --all -y",
				Reclaimable: true,
			})
		}
	}

	return env, caches
}

// Scan Go ecosystem
func (m *DevEnvManager) scanGolang() (RuntimeEnv, []CacheItem) {
	env := RuntimeEnv{
		ID:         "golang",
		Name:       "Go",
		Tools:      make(map[string]string),
		Versions:   make([]VersionItem, 0),
		GlobalPkgs: make([]GlobalPackage, 0),
	}
	var caches []CacheItem

	if goPath, err := exec.LookPath("go"); err == nil {
		env.Installed = true
		env.BinPath = goPath
		out := runCmdSimple("go", "version")
		parts := strings.Split(out, " ")
		if len(parts) >= 3 {
			env.MainVersion = parts[2]
		} else {
			env.MainVersion = out
		}
		env.Tools["compiler"] = env.MainVersion
	}

	// Caches:
	// 1. Go Build Cache (~/.cache/go-build)
	goBuildPath := filepath.Join(m.userHome, ".cache", "go-build")
	if sz, exists := fastDirSize(goBuildPath); exists {
		caches = append(caches, CacheItem{
			ID:          "go_build_cache",
			Category:    "golang",
			Name:        "GOCACHE 构建缓存",
			Path:        goBuildPath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "Go 编译时产生的中间目标文件与测试缓存",
			CleanCmd:    "go clean -cache",
			Reclaimable: true,
		})
	}

	// 2. Go Mod Cache (~/go/pkg/mod)
	goModPath := filepath.Join(m.userHome, "go", "pkg", "mod")
	if sz, exists := fastDirSize(goModPath); exists {
		caches = append(caches, CacheItem{
			ID:          "go_mod_cache",
			Category:    "golang",
			Name:        "GOPATH 模块缓存",
			Path:        goModPath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "go get / go build 自动下载的第三方 module 源码只读缓存",
			CleanCmd:    "go clean -modcache",
			Reclaimable: false,
		})
	}

	return env, caches
}

// Scan Rust ecosystem
func (m *DevEnvManager) scanRust() (RuntimeEnv, []CacheItem) {
	env := RuntimeEnv{
		ID:         "rust",
		Name:       "Rust",
		Tools:      make(map[string]string),
		Versions:   make([]VersionItem, 0),
		GlobalPkgs: make([]GlobalPackage, 0),
	}
	var caches []CacheItem

	if cargoPath, err := exec.LookPath("cargo"); err == nil {
		env.Installed = true
		env.BinPath = cargoPath
		out := runCmdSimple("cargo", "--version")
		env.Tools["cargo"] = strings.TrimPrefix(out, "cargo ")
	}
	if rustcPath, err := exec.LookPath("rustc"); err == nil {
		env.Installed = true
		if env.BinPath == "" {
			env.BinPath = rustcPath
		}
		out := runCmdSimple("rustc", "--version")
		parts := strings.Split(out, " ")
		if len(parts) >= 2 {
			env.MainVersion = parts[1]
		}
	}

	// Caches:
	// 1. Cargo registry cache (~/.cargo/registry/cache)
	cargoCachePath := filepath.Join(m.userHome, ".cargo", "registry", "cache")
	if sz, exists := fastDirSize(cargoCachePath); exists {
		caches = append(caches, CacheItem{
			ID:          "cargo_registry_cache",
			Category:    "rust",
			Name:        "Cargo Registry 包体缓存",
			Path:        cargoCachePath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "crates.io 下载的 .crate 压缩包缓存",
			CleanCmd:    "内部安全清理",
			Reclaimable: true,
		})
	}

	// 2. Cargo git cache (~/.cargo/git)
	cargoGitPath := filepath.Join(m.userHome, ".cargo", "git")
	if sz, exists := fastDirSize(cargoGitPath); exists {
		caches = append(caches, CacheItem{
			ID:          "cargo_git_cache",
			Category:    "rust",
			Name:        "Cargo Git 依赖检出缓存",
			Path:        cargoGitPath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "通过 Git 引入的 Rust 依赖库源码克隆与检出缓存",
			CleanCmd:    "内部安全清理",
			Reclaimable: true,
		})
	}

	return env, caches
}

// RemoveVersion removes an installed runtime version
func (m *DevEnvManager) RemoveVersion(category, version string) error {
	version = filepath.Clean(version)
	if strings.Contains(version, "..") || version == "/" || version == "." {
		return fmt.Errorf("非法版本参数")
	}

	switch category {
	case "nodejs":
		targetPath := filepath.Join(m.userHome, ".nvm", "versions", "node", version)
		if _, err := os.Stat(targetPath); err == nil {
			return os.RemoveAll(targetPath)
		}
		return fmt.Errorf("未找到对应的 Node 版本目录: %s", version)

	case "python":
		targetPath := filepath.Join(m.userHome, ".local", "share", "uv", "python", version)
		if _, err := os.Stat(targetPath); err == nil {
			return os.RemoveAll(targetPath)
		}
		return fmt.Errorf("未找到对应的 Python 版本目录: %s", version)

	default:
		return fmt.Errorf("不支持卸载该生态的版本: %s", category)
	}
}

// Clean specific caches
func (m *DevEnvManager) CleanCaches(ids []string) (map[string]bool, []string, error) {
	results := make(map[string]bool)
	var logs []string

	for _, id := range ids {
		switch id {
		case "npm_cache":
			out := runCmdTimeout(30*time.Second, "npm", "cache", "clean", "--force")
			if strings.Contains(out, "ERR") {
				os.RemoveAll(filepath.Join(m.userHome, ".npm", "_cacache"))
			}
			results[id] = true
			logs = append(logs, "[npm] 已清理 npm 缓存目录")

		case "pnpm_store":
			out := runCmdTimeout(30*time.Second, "pnpm", "store", "prune")
			results[id] = true
			logs = append(logs, fmt.Sprintf("[pnpm] %s", strings.TrimSpace(out)))

		case "yarn_cache":
			out := runCmdTimeout(30*time.Second, "yarn", "cache", "clean")
			results[id] = true
			logs = append(logs, fmt.Sprintf("[yarn] %s", strings.TrimSpace(out)))

		case "pip_cache":
			if _, err := exec.LookPath("pip"); err == nil {
				runCmdTimeout(20*time.Second, "pip", "cache", "purge")
			} else if _, err := exec.LookPath("pip3"); err == nil {
				runCmdTimeout(20*time.Second, "pip3", "cache", "purge")
			} else {
				os.RemoveAll(filepath.Join(m.userHome, ".cache", "pip"))
			}
			results[id] = true
			logs = append(logs, "[pip] 已清理 pip 包体缓存")

		case "uv_cache":
			if _, err := exec.LookPath("uv"); err == nil {
				runCmdTimeout(20*time.Second, "uv", "cache", "clean")
			} else {
				os.RemoveAll(filepath.Join(m.userHome, ".cache", "uv"))
			}
			results[id] = true
			logs = append(logs, "[uv] 已清理 uv 缓存")

		case "conda_pkgs":
			for _, sub := range []string{"miniconda3", "anaconda3", "miniforge3"} {
				p := filepath.Join(m.userHome, sub, "pkgs")
				if _, err := os.Stat(p); err == nil {
					os.RemoveAll(p)
					os.MkdirAll(p, 0755)
				}
			}
			results[id] = true
			logs = append(logs, "[conda] 已清理 conda pkgs 离线包缓存")

		case "go_build_cache":
			if _, err := exec.LookPath("go"); err == nil {
				runCmdTimeout(20*time.Second, "go", "clean", "-cache")
			} else {
				os.RemoveAll(filepath.Join(m.userHome, ".cache", "go-build"))
			}
			results[id] = true
			logs = append(logs, "[Go] 已清理 GOCACHE 编译构建缓存")

		case "go_mod_cache":
			if _, err := exec.LookPath("go"); err == nil {
				runCmdTimeout(30*time.Second, "go", "clean", "-modcache")
			} else {
				os.RemoveAll(filepath.Join(m.userHome, "go", "pkg", "mod"))
			}
			results[id] = true
			logs = append(logs, "[Go] 已清理 GOPATH/pkg/mod 依赖模块缓存")

		case "cargo_registry_cache":
			os.RemoveAll(filepath.Join(m.userHome, ".cargo", "registry", "cache"))
			results[id] = true
			logs = append(logs, "[Cargo] 已清理 crates.io registry 包体缓存")

		case "cargo_git_cache":
			os.RemoveAll(filepath.Join(m.userHome, ".cargo", "git"))
			results[id] = true
			logs = append(logs, "[Cargo] 已清理 git 检出缓存")
		}
	}

	return results, logs, nil
}

// Helpers

func (m *DevEnvManager) scanNpmGlobalPackages() []GlobalPackage {
	var list []GlobalPackage
	out := runCmdTimeout(10*time.Second, "npm", "list", "-g", "--depth=0", "--json")
	if out == "" {
		return list
	}

	var data struct {
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}

	if err := json.Unmarshal([]byte(out), &data); err == nil {
		for name, dep := range data.Dependencies {
			list = append(list, GlobalPackage{
				Name:    name,
				Version: dep.Version,
				Manager: "npm (global)",
			})
		}
	}
	return list
}

func (m *DevEnvManager) scanPipGlobalPackages(pyCmd string) []GlobalPackage {
	var list []GlobalPackage
	out := runCmdTimeout(10*time.Second, pyCmd, "-m", "pip", "list", "--format=json")
	if out == "" {
		return list
	}

	var data []struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}

	if err := json.Unmarshal([]byte(out), &data); err == nil {
		for _, p := range data {
			list = append(list, GlobalPackage{
				Name:    p.Name,
				Version: p.Version,
				Manager: "pip",
			})
		}
	}
	return list
}

func (m *DevEnvManager) scanUvTools() ([]GlobalPackage, error) {
	var list []GlobalPackage
	out := runCmdTimeout(10*time.Second, "uv", "tool", "list")
	if out == "" {
		return list, nil
	}

	lines := strings.Split(out, "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "-") {
			continue
		}
		parts := strings.Fields(l)
		if len(parts) >= 1 {
			ver := "-"
			if len(parts) >= 2 {
				ver = parts[1]
			}
			list = append(list, GlobalPackage{
				Name:    parts[0],
				Version: ver,
				Manager: "uv tool",
			})
		}
	}
	return list, nil
}

func fastDirSize(path string) (int64, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return 0, false
	}

	cmd := exec.Command("du", "-sb", path)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err == nil {
		fields := strings.Fields(out.String())
		if len(fields) > 0 {
			if sz, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
				return sz, true
			}
		}
	}

	var size int64
	filepath.WalkDir(path, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				size += info.Size()
			}
		}
		return nil
	})

	return size, true
}

func runCmdFast(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func runCmdSimple(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func runCmdTimeout(timeout time.Duration, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out)
	}
	return strings.TrimSpace(string(out))
}
