package devenv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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
	CanInspect  bool    `json:"canInspect"`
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

type CachedPackageItem struct {
	Name      string   `json:"name"`      // Package/Module name, e.g. "github.com/gin-gonic/gin"
	Version   string   `json:"version"`   // e.g. "v1.9.1"
	Size      int64    `json:"size"`      // bytes
	SizeMB    float64  `json:"sizeMb"`    // MB
	Path      string   `json:"path"`      // primary path
	Paths     []string `json:"paths"`     // all paths if merged
	Copies    int      `json:"copies"`    // copies/instances count
	ModTime   string   `json:"modTime"`   // last modified
	Removable bool     `json:"removable"` // can be deleted individually
}

type CacheInspectionResult struct {
	CacheID    string              `json:"cacheId"`
	CacheName  string              `json:"cacheName"`
	Category   string              `json:"category"`
	Path       string              `json:"path"`
	TotalCount int                 `json:"totalCount"`
	TotalSize  int64               `json:"totalSize"`
	Packages   []CachedPackageItem `json:"packages"`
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

	// 1. System OS Package Manager (Base Infrastructure)
	osInfo := getOSInfo()
	if osInfo.PkgManagerBin != "" {
		list = append(list, RuntimeSummary{
			ID:          "system",
			Name:        "系统",
			Installed:   true,
			MainVersion: osInfo.PrettyName,
			BinPath:     osInfo.PkgManagerBin,
		})
	}

	// 2. Node.js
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

	// 3. Python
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
		ver := strings.TrimPrefix(runCmdFast("python", "--version"), "Python ")
		list = append(list, RuntimeSummary{
			ID:          "python",
			Name:        "Python",
			Installed:   true,
			MainVersion: ver,
			BinPath:     pyPath,
		})
	}

	// 4. Go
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

	// 5. Rust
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

type overviewCacheEntry struct {
	data      *DevEnvOverview
	timestamp time.Time
}

type ecosystemCacheEntry struct {
	data      *EcosystemDetail
	timestamp time.Time
}

var (
	devEnvCacheMtx   sync.RWMutex
	cachedOverview   *overviewCacheEntry
	cachedEcosystems = make(map[string]*ecosystemCacheEntry)
	devEnvCacheTTL   = 3 * time.Minute
)

// InvalidateDevEnvCache clears all cached overview, ecosystems, and directory sizes
func (m *DevEnvManager) InvalidateDevEnvCache() {
	devEnvCacheMtx.Lock()
	cachedOverview = nil
	cachedEcosystems = make(map[string]*ecosystemCacheEntry)
	devEnvCacheMtx.Unlock()

	InvalidateSizeCache("")
}

func (m *DevEnvManager) scanEcosystemInternal(id string) (*EcosystemDetail, error) {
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
	case "system":
		env, caches = m.scanSystem()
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

// GetEcosystemDetail scans only the requested ecosystem on demand (with memory caching)
func (m *DevEnvManager) GetEcosystemDetail(id string, forceRefresh ...bool) (*EcosystemDetail, error) {
	refresh := len(forceRefresh) > 0 && forceRefresh[0]
	if !refresh {
		devEnvCacheMtx.RLock()
		if entry, ok := cachedEcosystems[id]; ok && entry != nil && time.Since(entry.timestamp) < devEnvCacheTTL {
			data := entry.data
			devEnvCacheMtx.RUnlock()
			return data, nil
		}
		devEnvCacheMtx.RUnlock()
	}

	detail, err := m.scanEcosystemInternal(id)
	if err != nil {
		return nil, err
	}

	devEnvCacheMtx.Lock()
	cachedEcosystems[id] = &ecosystemCacheEntry{
		data:      detail,
		timestamp: time.Now(),
	}
	devEnvCacheMtx.Unlock()

	return detail, nil
}

// GetOverview scans all supported runtimes, caches, packages and versions concurrently
func (m *DevEnvManager) GetOverview(forceRefresh ...bool) (*DevEnvOverview, error) {
	refresh := len(forceRefresh) > 0 && forceRefresh[0]
	if !refresh {
		devEnvCacheMtx.RLock()
		if cachedOverview != nil && time.Since(cachedOverview.timestamp) < devEnvCacheTTL {
			data := cachedOverview.data
			devEnvCacheMtx.RUnlock()
			return data, nil
		}
		devEnvCacheMtx.RUnlock()
	}

	overview := &DevEnvOverview{
		Environments: make([]RuntimeEnv, 0),
		Caches:       make([]CacheItem, 0),
	}

	rawIds := []string{"system", "nodejs", "python", "golang", "rust"}
	type resItem struct {
		id     string
		detail *EcosystemDetail
		err    error
	}

	ch := make(chan resItem, len(rawIds))
	var wg sync.WaitGroup

	for _, id := range rawIds {
		wg.Add(1)
		go func(eid string) {
			defer wg.Done()
			detail, err := m.scanEcosystemInternal(eid)
			ch <- resItem{id: eid, detail: detail, err: err}
		}(id)
	}

	wg.Wait()
	close(ch)

	resMap := make(map[string]*EcosystemDetail)
	for item := range ch {
		if item.err == nil && item.detail != nil {
			resMap[item.id] = item.detail
		}
	}

	// Update cachedEcosystems with freshly scanned details
	devEnvCacheMtx.Lock()
	for id, detail := range resMap {
		cachedEcosystems[id] = &ecosystemCacheEntry{
			data:      detail,
			timestamp: time.Now(),
		}
	}
	devEnvCacheMtx.Unlock()

	// Maintain deterministic order: nodejs, python, golang, rust
	for _, id := range rawIds {
		detail := resMap[id]
		if detail != nil && (detail.Environment.Installed || detail.Environment.CacheSize > 0) {
			overview.Environments = append(overview.Environments, detail.Environment)
			overview.Caches = append(overview.Caches, detail.Caches...)
			overview.TotalCacheSize += detail.Environment.CacheSize
			for _, c := range detail.Caches {
				if c.Reclaimable {
					overview.TotalReclaimable += c.Size
				}
			}
		}
	}

	overview.TotalCacheSizeMB = float64(overview.TotalCacheSize) / (1024 * 1024)
	overview.TotalReclaimMB = float64(overview.TotalReclaimable) / (1024 * 1024)
	overview.DetectedCount = len(overview.Environments)

	devEnvCacheMtx.Lock()
	cachedOverview = &overviewCacheEntry{
		data:      overview,
		timestamp: time.Now(),
	}
	devEnvCacheMtx.Unlock()

	return overview, nil
}

// InspectCachePackages scans and returns individual cached packages inside a specific cache directory
func (m *DevEnvManager) InspectCachePackages(cacheID string) (*CacheInspectionResult, error) {
	result := &CacheInspectionResult{
		CacheID:  cacheID,
		Packages: make([]CachedPackageItem, 0),
	}

	switch cacheID {
	case "go_mod_cache":
		result.CacheName = "GOPATH 模块缓存"
		result.Category = "golang"
		result.Path = filepath.Join(m.userHome, "go", "pkg", "mod")
		result.Packages = m.inspectGoModPackages()

	case "go_build_cache":
		result.CacheName = "GOCACHE 构建缓存"
		result.Category = "golang"
		result.Path = filepath.Join(m.userHome, ".cache", "go-build")
		result.Packages = m.inspectDirectoryFiles(result.Path, 50)

	case "pip_cache":
		result.CacheName = "pip 缓存"
		result.Category = "python"
		result.Path = filepath.Join(m.userHome, ".cache", "pip")
		result.Packages = m.inspectPipWheels()

	case "uv_cache":
		result.CacheName = "uv 缓存"
		result.Category = "python"
		result.Path = filepath.Join(m.userHome, ".cache", "uv")
		result.Packages = m.inspectUvPackages()

	case "npm_cache":
		result.CacheName = "npm 缓存"
		result.Category = "nodejs"
		result.Path = filepath.Join(m.userHome, ".npm")
		result.Packages = m.inspectNpmCache()

	case "yarn_cache":
		result.CacheName = "yarn 缓存"
		result.Category = "nodejs"
		result.Path = filepath.Join(m.userHome, ".cache", "yarn")
		result.Packages = m.inspectYarnCache()

	case "pnpm_store":
		result.CacheName = "pnpm Store"
		result.Category = "nodejs"
		result.Path = filepath.Join(m.userHome, ".local", "share", "pnpm", "store")
		result.Packages = m.inspectPnpmStore()

	case "conda_pkgs":
		result.CacheName = "Conda 离线包缓存"
		result.Category = "python"
		for _, sub := range []string{"miniconda3", "anaconda3", "miniforge3"} {
			p := filepath.Join(m.userHome, sub, "pkgs")
			if _, err := os.Stat(p); err == nil {
				result.Path = p
				break
			}
		}
		result.Packages = m.inspectCondaPackages()

	case "cargo_registry_cache":
		result.CacheName = "Cargo Registry 缓存"
		result.Category = "rust"
		result.Path = filepath.Join(m.userHome, ".cargo", "registry", "cache")
		result.Packages = m.inspectCargoCrates()

	case "cargo_src_cache":
		result.CacheName = "Cargo 源码解压缓存"
		result.Category = "rust"
		result.Path = filepath.Join(m.userHome, ".cargo", "registry", "src")
		result.Packages = m.inspectCargoSrc()

	case "cargo_git_cache":
		result.CacheName = "Cargo Git 缓存"
		result.Category = "rust"
		result.Path = filepath.Join(m.userHome, ".cargo", "git", "checkouts")
		result.Packages = m.inspectDirectoryDirs(result.Path, 50)

	case "apt_archives_cache":
		result.CacheName = "APT 安装包缓存"
		result.Category = "system"
		result.Path = "/var/cache/apt/archives"
		result.Packages = m.inspectAptArchives()

	default:
		return nil, fmt.Errorf("不支持深度透视该缓存目录: %s", cacheID)
	}

	// Merge same-named packages (deduplicate copies/versions)
	result.Packages = mergePackageItems(result.Packages)

	var total int64
	for _, p := range result.Packages {
		total += p.Size
	}
	result.TotalCount = len(result.Packages)
	result.TotalSize = total

	return result, nil
}

// mergePackageItems groups same-named package items and aggregates their sizes and versions
func mergePackageItems(raw []CachedPackageItem) []CachedPackageItem {
	grouped := make(map[string]*CachedPackageItem)
	order := make([]string, 0)
	versionMap := make(map[string]map[string]bool)

	for _, item := range raw {
		if item.Name == "" {
			continue
		}
		if existing, ok := grouped[item.Name]; ok {
			existing.Size += item.Size
			existing.Paths = append(existing.Paths, item.Path)
			existing.Copies++
			if !item.Removable {
				existing.Removable = false
			}
			if item.Version != "" && item.Version != "-" {
				versionMap[item.Name][item.Version] = true
			}
		} else {
			clone := item
			clone.Paths = []string{item.Path}
			clone.Copies = 1
			grouped[item.Name] = &clone
			order = append(order, item.Name)
			versionMap[item.Name] = make(map[string]bool)
			if item.Version != "" && item.Version != "-" {
				versionMap[item.Name][item.Version] = true
			}
		}
	}

	var result []CachedPackageItem
	for _, name := range order {
		item := grouped[name]
		item.SizeMB = float64(item.Size) / (1024 * 1024)

		// Aggregate versions
		vers := make([]string, 0, len(versionMap[name]))
		for v := range versionMap[name] {
			vers = append(vers, v)
		}
		sort.Strings(vers)
		if len(vers) > 0 {
			if len(vers) == 1 {
				if item.Copies > 1 {
					item.Version = fmt.Sprintf("%s (%d 副本)", vers[0], item.Copies)
				} else {
					item.Version = vers[0]
				}
			} else {
				item.Version = fmt.Sprintf("%s (%d 版本)", strings.Join(vers, ", "), len(vers))
			}
		} else if item.Copies > 1 {
			item.Version = fmt.Sprintf("%d 副本", item.Copies)
		}

		result = append(result, *item)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Size > result[j].Size
	})

	return result
}

// DeleteCachedPackage safely removes a single cached package directory or file (or comma-separated list of paths)
func (m *DevEnvManager) DeleteCachedPackage(cacheID, rawPaths string) error {
	paths := strings.Split(rawPaths, ",")
	validRoots := []string{
		filepath.Join(m.userHome, "go", "pkg", "mod"),
		filepath.Join(m.userHome, ".cache"),
		filepath.Join(m.userHome, ".npm"),
		filepath.Join(m.userHome, ".local", "share", "pnpm"),
		filepath.Join(m.userHome, ".cargo"),
		filepath.Join(m.userHome, "miniconda3", "pkgs"),
		filepath.Join(m.userHome, "anaconda3", "pkgs"),
		filepath.Join(m.userHome, "miniforge3", "pkgs"),
		"/var/cache/apt/archives",
		"/var/cache/dnf",
		"/var/cache/yum",
		"/var/cache/apk",
		"/var/cache/pacman/pkg",
	}

	for _, p := range paths {
		targetPath := filepath.Clean(strings.TrimSpace(p))
		if targetPath == "" || targetPath == "/" || targetPath == "." || strings.Contains(targetPath, "..") {
			continue
		}

		isSafe := false
		for _, root := range validRoots {
			if strings.HasPrefix(targetPath, root) && len(targetPath) > len(root) {
				// If deleting from system cache root, only allow safe package files
				if strings.HasPrefix(targetPath, "/var/cache/") {
					ext := strings.ToLower(filepath.Ext(targetPath))
					if ext == ".deb" || ext == ".rpm" || ext == ".apk" || strings.HasSuffix(targetPath, ".pkg.tar.zst") {
						isSafe = true
						break
					}
				} else {
					isSafe = true
					break
				}
			}
		}
		if !isSafe {
			return fmt.Errorf("禁止删除白名单范围之外的系统目录或非安全包文件: %s", targetPath)
		}

		// If go mod package (which are often read-only), chmod first before remove
		if strings.Contains(targetPath, filepath.Join("go", "pkg", "mod")) {
			_ = exec.Command("chmod", "-R", "u+w", targetPath).Run()
		}

		if err := os.RemoveAll(targetPath); err != nil {
			return err
		}
	}

	m.InvalidateDevEnvCache()
	return nil
}

// Concrete inspectors

func (m *DevEnvManager) inspectGoModPackages() []CachedPackageItem {
	var list []CachedPackageItem
	modRoot := filepath.Join(m.userHome, "go", "pkg", "mod")

	// Walk up to find downloaded module roots with @version
	_ = filepath.WalkDir(modRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if path == modRoot || strings.Contains(path, "cache/download") {
			return nil
		}

		// A module directory usually ends with @version, e.g. github.com/gin-gonic/gin@v1.9.1
		if strings.Contains(d.Name(), "@") {
			parts := strings.Split(d.Name(), "@")
			rel, _ := filepath.Rel(modRoot, filepath.Dir(path))
			pkgName := filepath.Join(rel, parts[0])
			version := parts[1]

			sz, _ := fastDirSize(path)
			info, _ := d.Info()
			modTime := ""
			if info != nil {
				modTime = info.ModTime().Format("2006-01-02 15:04")
			}

			list = append(list, CachedPackageItem{
				Name:      pkgName,
				Version:   version,
				Size:      sz,
				SizeMB:    float64(sz) / (1024 * 1024),
				Path:      path,
				ModTime:   modTime,
				Removable: true,
			})
			return filepath.SkipDir
		}
		return nil
	})

	return list
}

func (m *DevEnvManager) inspectPipWheels() []CachedPackageItem {
	var list []CachedPackageItem
	pipWheels := filepath.Join(m.userHome, ".cache", "pip", "wheels")
	if _, err := os.Stat(pipWheels); err != nil {
		return list
	}

	_ = filepath.WalkDir(pipWheels, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".whl") {
			info, _ := d.Info()
			sz := int64(0)
			modTime := ""
			if info != nil {
				sz = info.Size()
				modTime = info.ModTime().Format("2006-01-02 15:04")
			}

			// parse wheel filename: {distribution}-{version}(-{build tag})?-{python tag}-{abi tag}-{platform tag}.whl
			nameParts := strings.Split(d.Name(), "-")
			pkgName := nameParts[0]
			version := ""
			if len(nameParts) > 1 {
				version = nameParts[1]
			}

			list = append(list, CachedPackageItem{
				Name:      pkgName,
				Version:   version,
				Size:      sz,
				SizeMB:    float64(sz) / (1024 * 1024),
				Path:      path,
				ModTime:   modTime,
				Removable: true,
			})
		}
		return nil
	})

	return list
}

func (m *DevEnvManager) inspectUvPackages() []CachedPackageItem {
	var list []CachedPackageItem
	seenPaths := make(map[string]bool)

	// 1. Scan archive-v0 unpacked packages
	uvArchive := filepath.Join(m.userHome, ".cache", "uv", "archive-v0")
	if entries, err := os.ReadDir(uvArchive); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				dirPath := filepath.Join(uvArchive, e.Name())
				sz, _ := fastDirSize(dirPath)
				info, _ := e.Info()
				modTime := ""
				if info != nil {
					modTime = info.ModTime().Format("2006-01-02 15:04")
				}

				pkgName := ""
				pkgVer := ""

				// 1. Recursively find *.dist-info inside dirPath
				_ = filepath.WalkDir(dirPath, func(subPath string, sd os.DirEntry, sErr error) error {
					if sErr != nil {
						return nil
					}
					if sd.IsDir() && strings.HasSuffix(sd.Name(), ".dist-info") {
						base := strings.TrimSuffix(sd.Name(), ".dist-info")
						parts := strings.Split(base, "-")
						pkgName = parts[0]
						if len(parts) > 1 {
							pkgVer = parts[1]
						}
						return filepath.SkipAll
					}
					return nil
				})

				// 2. If no dist-info, check bin/ folder for main CLI entrypoint
				if pkgName == "" {
					binDir := filepath.Join(dirPath, "bin")
					if binEntries, err := os.ReadDir(binDir); err == nil {
						for _, be := range binEntries {
							if !be.IsDir() && !strings.HasPrefix(be.Name(), ".") && !strings.HasSuffix(be.Name(), ".bat") {
								pkgName = be.Name()
								break
							}
						}
					}
				}

				// 3. Fallback: check top-level module folders
				if pkgName == "" {
					if subEntries, err := os.ReadDir(dirPath); err == nil {
						for _, s := range subEntries {
							if s.IsDir() && !strings.HasPrefix(s.Name(), ".") && s.Name() != "bin" && s.Name() != "lib" && s.Name() != "include" {
								pkgName = s.Name()
								break
							}
						}
					}
				}

				if pkgName != "" && pkgName != "bin" && pkgName != "lib" {
					seenPaths[dirPath] = true
					list = append(list, CachedPackageItem{
						Name:      pkgName,
						Version:   pkgVer,
						Size:      sz,
						SizeMB:    float64(sz) / (1024 * 1024),
						Path:      dirPath,
						ModTime:   modTime,
						Removable: true,
					})
				}
			}
		}
	}

	// 2. Scan built wheels / wheels
	for _, sub := range []string{"wheels-v1", "built-wheels-v0", "wheels"} {
		wDir := filepath.Join(m.userHome, ".cache", "uv", sub)
		_ = filepath.WalkDir(wDir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(d.Name(), ".whl") && !seenPaths[path] {
				seenPaths[path] = true
				parts := strings.Split(d.Name(), "-")
				pkgName := parts[0]
				pkgVer := ""
				if len(parts) > 1 {
					pkgVer = parts[1]
				}
				info, _ := d.Info()
				sz := int64(0)
				modTime := ""
				if info != nil {
					sz = info.Size()
					modTime = info.ModTime().Format("2006-01-02 15:04")
				}
				list = append(list, CachedPackageItem{
					Name:      pkgName,
					Version:   pkgVer,
					Size:      sz,
					SizeMB:    float64(sz) / (1024 * 1024),
					Path:      path,
					ModTime:   modTime,
					Removable: true,
				})
			}
			return nil
		})
	}

	return list
}

func (m *DevEnvManager) inspectCargoCrates() []CachedPackageItem {
	var list []CachedPackageItem
	cargoCache := filepath.Join(m.userHome, ".cargo", "registry", "cache")

	_ = filepath.WalkDir(cargoCache, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".crate") {
			info, _ := d.Info()
			sz := int64(0)
			modTime := ""
			if info != nil {
				sz = info.Size()
				modTime = info.ModTime().Format("2006-01-02 15:04")
			}

			raw := strings.TrimSuffix(d.Name(), ".crate")
			idx := strings.LastIndex(raw, "-")
			pkgName := raw
			ver := ""
			if idx > 0 {
				pkgName = raw[:idx]
				ver = raw[idx+1:]
			}

			list = append(list, CachedPackageItem{
				Name:      pkgName,
				Version:   ver,
				Size:      sz,
				SizeMB:    float64(sz) / (1024 * 1024),
				Path:      path,
				ModTime:   modTime,
				Removable: true,
			})
		}
		return nil
	})

	return list
}

func (m *DevEnvManager) inspectNpmCache() []CachedPackageItem {
	var list []CachedPackageItem
	npxDir := filepath.Join(m.userHome, ".npm", "_npx")
	if entries, err := os.ReadDir(npxDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				p := filepath.Join(npxDir, e.Name())
				sz, _ := fastDirSize(p)
				info, _ := e.Info()
				modTime := ""
				if info != nil {
					modTime = info.ModTime().Format("2006-01-02 15:04")
				}

				// Extract human-readable package name from package.json inside npx dir
				pkgName := ""
				pkgVer := ""
				pkgJsonPath := filepath.Join(p, "package.json")
				if data, err := os.ReadFile(pkgJsonPath); err == nil {
					var pj struct {
						Name         string            `json:"name"`
						Version      string            `json:"version"`
						Dependencies map[string]string `json:"dependencies"`
					}
					if err := json.Unmarshal(data, &pj); err == nil {
						if len(pj.Dependencies) > 0 {
							for depName, depVer := range pj.Dependencies {
								pkgName = depName
								pkgVer = depVer
								break
							}
						} else if pj.Name != "" {
							pkgName = pj.Name
							pkgVer = pj.Version
						}
					}
				}

				if pkgName == "" {
					// Check node_modules inside
					nmDir := filepath.Join(p, "node_modules")
					if nmEntries, err := os.ReadDir(nmDir); err == nil {
						for _, n := range nmEntries {
							if n.IsDir() && !strings.HasPrefix(n.Name(), ".") {
								pkgName = n.Name()
								break
							}
						}
					}
				}

				if pkgName == "" {
					pkgName = "npx-tool"
				}

				list = append(list, CachedPackageItem{
					Name:      pkgName,
					Version:   pkgVer,
					Size:      sz,
					SizeMB:    float64(sz) / (1024 * 1024),
					Path:      p,
					ModTime:   modTime,
					Removable: true,
				})
			}
		}
	}
	return list
}

func (m *DevEnvManager) inspectDirectoryFiles(root string, limit int) []CachedPackageItem {
	var list []CachedPackageItem
	if _, err := os.Stat(root); err != nil {
		return list
	}

	count := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, _ := d.Info()
		if info != nil && info.Size() > 1024*100 { // > 100KB
			rel, _ := filepath.Rel(root, path)
			list = append(list, CachedPackageItem{
				Name:      rel,
				Version:   "-",
				Size:      info.Size(),
				SizeMB:    float64(info.Size()) / (1024 * 1024),
				Path:      path,
				ModTime:   info.ModTime().Format("2006-01-02 15:04"),
				Removable: true,
			})
			count++
			if count >= limit {
				return filepath.SkipAll
			}
		}
		return nil
	})
	return list
}

func (m *DevEnvManager) inspectDirectoryDirs(root string, limit int) []CachedPackageItem {
	var list []CachedPackageItem
	entries, err := os.ReadDir(root)
	if err != nil {
		return list
	}

	for _, e := range entries {
		if e.IsDir() {
			p := filepath.Join(root, e.Name())
			sz, _ := fastDirSize(p)
			info, _ := e.Info()
			modTime := ""
			if info != nil {
				modTime = info.ModTime().Format("2006-01-02 15:04")
			}
			list = append(list, CachedPackageItem{
				Name:      e.Name(),
				Version:   "Git Clone",
				Size:      sz,
				SizeMB:    float64(sz) / (1024 * 1024),
				Path:      p,
				ModTime:   modTime,
				Removable: true,
			})
		}
	}
	return list
}

func (m *DevEnvManager) inspectYarnCache() []CachedPackageItem {
	var list []CachedPackageItem
	yarnRoot := filepath.Join(m.userHome, ".cache", "yarn")
	if _, err := os.Stat(yarnRoot); err != nil {
		return list
	}

	_ = filepath.WalkDir(yarnRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, "npm-") {
			parts := strings.Split(strings.TrimPrefix(name, "npm-"), "-")
			pkgName := name
			pkgVer := ""
			if len(parts) >= 2 {
				pkgVer = parts[len(parts)-2]
				pkgName = strings.Join(parts[:len(parts)-2], "-")
			}
			sz, _ := fastDirSize(path)
			info, _ := d.Info()
			modTime := ""
			if info != nil {
				modTime = info.ModTime().Format("2006-01-02 15:04")
			}
			list = append(list, CachedPackageItem{
				Name:      pkgName,
				Version:   pkgVer,
				Size:      sz,
				SizeMB:    float64(sz) / (1024 * 1024),
				Path:      path,
				ModTime:   modTime,
				Removable: true,
			})
			return filepath.SkipDir
		}
		return nil
	})
	return list
}

func (m *DevEnvManager) inspectPnpmStore() []CachedPackageItem {
	var list []CachedPackageItem
	baseStore := filepath.Join(m.userHome, ".local", "share", "pnpm", "store")
	if _, err := os.Stat(baseStore); err != nil {
		return list
	}

	// 1. Locate store version roots (e.g. ~/.local/share/pnpm/store/v10, ~/.local/share/pnpm/store/v3, etc.)
	var storeRoots []string
	if entries, err := os.ReadDir(baseStore); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				sub := filepath.Join(baseStore, e.Name())
				if fi, err := os.Stat(filepath.Join(sub, "index")); err == nil && fi.IsDir() {
					storeRoots = append(storeRoots, sub)
				}
			}
		}
	}
	if fi, err := os.Stat(filepath.Join(baseStore, "index")); err == nil && fi.IsDir() {
		storeRoots = append(storeRoots, baseStore)
	}

	seenPaths := make(map[string]bool)

	for _, sDir := range storeRoots {
		idxDir := filepath.Join(sDir, "index")
		// Read hash bucket subdirectories (00 to ff)
		if buckets, err := os.ReadDir(idxDir); err == nil {
			for _, b := range buckets {
				if !b.IsDir() {
					continue
				}
				bPath := filepath.Join(idxDir, b.Name())
				files, err := os.ReadDir(bPath)
				if err != nil {
					continue
				}
				for _, f := range files {
					if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
						continue
					}
					fPath := filepath.Join(bPath, f.Name())
					if seenPaths[fPath] {
						continue
					}
					seenPaths[fPath] = true

					info, _ := f.Info()
					modTime := ""
					if info != nil {
						modTime = info.ModTime().Format("2006-01-02 15:04")
					}

					pkgName, pkgVer, pkgSize := parsePnpmIndexFile(fPath, f.Name(), info)
					if pkgName != "" {
						list = append(list, CachedPackageItem{
							Name:      pkgName,
							Version:   pkgVer,
							Size:      pkgSize,
							SizeMB:    float64(pkgSize) / (1024 * 1024),
							Path:      fPath,
							ModTime:   modTime,
							Removable: false, // CAS content-addressable storage; pruned via `pnpm store prune`
						})
					}
				}
			}
		}

		// Also check unpacked non-index package directories (e.g. tarballs/git deps)
		if entries, err := os.ReadDir(sDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() || e.Name() == "index" || e.Name() == "files" || e.Name() == "tmp" {
					continue
				}
				tarballDir := filepath.Join(sDir, e.Name())
				integrityPath := filepath.Join(tarballDir, "integrity.json")
				if info, err := os.Stat(integrityPath); err == nil {
					if seenPaths[tarballDir] {
						continue
					}
					seenPaths[tarballDir] = true
					pkgName, pkgVer, pkgSize := parsePnpmIndexFile(integrityPath, e.Name(), info)
					if pkgName == "" {
						pkgName = e.Name()
					}
					modTime := ""
					if info != nil {
						modTime = info.ModTime().Format("2006-01-02 15:04")
					}
					list = append(list, CachedPackageItem{
						Name:      pkgName,
						Version:   pkgVer,
						Size:      pkgSize,
						SizeMB:    float64(pkgSize) / (1024 * 1024),
						Path:      tarballDir,
						ModTime:   modTime,
						Removable: false,
					})
				}
			}
		}
	}

	return list
}

func parsePnpmIndexFile(filePath, fileName string, info os.FileInfo) (string, string, int64) {
	var pkgName, pkgVer string
	var totalSize int64

	data, err := os.ReadFile(filePath)
	if err == nil {
		var idx struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Files   map[string]struct {
				Size int64 `json:"size"`
			} `json:"files"`
		}
		if err := json.Unmarshal(data, &idx); err == nil {
			pkgName = idx.Name
			pkgVer = idx.Version
			for _, f := range idx.Files {
				totalSize += f.Size
			}
		}
	}

	// Fallback to filename parsing if Name is empty
	if pkgName == "" {
		bn := strings.TrimSuffix(fileName, ".json")
		// Format: <hash>-<name>@<version>
		if idx := strings.Index(bn, "-"); idx != -1 && idx+1 < len(bn) {
			raw := bn[idx+1:]
			lastAt := strings.LastIndex(raw, "@")
			if lastAt > 0 {
				rawName := raw[:lastAt]
				if strings.HasPrefix(rawName, "@") {
					pkgName = strings.Replace(rawName, "+", "/", 1)
				} else {
					pkgName = rawName
				}
				pkgVer = raw[lastAt+1:]
			} else {
				if strings.HasPrefix(raw, "@") {
					pkgName = strings.Replace(raw, "+", "/", 1)
				} else {
					pkgName = raw
				}
			}
		} else {
			pkgName = bn
		}
	}

	if totalSize == 0 && info != nil {
		totalSize = info.Size()
	}

	return pkgName, pkgVer, totalSize
}

func (m *DevEnvManager) inspectCondaPackages() []CachedPackageItem {
	var list []CachedPackageItem
	for _, sub := range []string{"miniconda3", "anaconda3", "miniforge3"} {
		condaRoot := filepath.Join(m.userHome, sub, "pkgs")
		entries, err := os.ReadDir(condaRoot)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasSuffix(name, ".conda") || strings.HasSuffix(name, ".tar.bz2") {
				raw := strings.TrimSuffix(strings.TrimSuffix(name, ".conda"), ".tar.bz2")
				parts := strings.Split(raw, "-")
				pkgName := raw
				pkgVer := ""
				if len(parts) >= 3 {
					pkgVer = parts[len(parts)-2]
					pkgName = strings.Join(parts[:len(parts)-2], "-")
				} else if len(parts) == 2 {
					pkgName = parts[0]
					pkgVer = parts[1]
				}
				info, _ := e.Info()
				sz := int64(0)
				modTime := ""
				if info != nil {
					sz = info.Size()
					modTime = info.ModTime().Format("2006-01-02 15:04")
				}
				p := filepath.Join(condaRoot, name)
				list = append(list, CachedPackageItem{
					Name:      pkgName,
					Version:   pkgVer,
					Size:      sz,
					SizeMB:    float64(sz) / (1024 * 1024),
					Path:      p,
					ModTime:   modTime,
					Removable: true,
				})
			}
		}
	}
	return list
}

func (m *DevEnvManager) inspectCargoSrc() []CachedPackageItem {
	var list []CachedPackageItem
	srcRoot := filepath.Join(m.userHome, ".cargo", "registry", "src")
	idxEntries, err := os.ReadDir(srcRoot)
	if err != nil {
		return list
	}

	for _, idx := range idxEntries {
		if idx.IsDir() {
			idxDir := filepath.Join(srcRoot, idx.Name())
			crateEntries, err := os.ReadDir(idxDir)
			if err != nil {
				continue
			}
			for _, c := range crateEntries {
				if c.IsDir() {
					cPath := filepath.Join(idxDir, c.Name())
					sz, _ := fastDirSize(cPath)
					info, _ := c.Info()
					modTime := ""
					if info != nil {
						modTime = info.ModTime().Format("2006-01-02 15:04")
					}
					lastDash := strings.LastIndex(c.Name(), "-")
					pkgName := c.Name()
					pkgVer := ""
					if lastDash > 0 {
						pkgName = c.Name()[:lastDash]
						pkgVer = c.Name()[lastDash+1:]
					}
					list = append(list, CachedPackageItem{
						Name:      pkgName,
						Version:   pkgVer,
						Size:      sz,
						SizeMB:    float64(sz) / (1024 * 1024),
						Path:      cPath,
						ModTime:   modTime,
						Removable: true,
					})
				}
			}
		}
	}
	return list
}

// Scan ecosystems (Node.js, Python, Go, Rust)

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

	// Scan NVM versions concurrently
	nvmDir := filepath.Join(m.userHome, ".nvm")
	nvmVersionsDir := filepath.Join(nvmDir, "versions", "node")
	if entries, err := os.ReadDir(nvmVersionsDir); err == nil {
		type vResult struct {
			item VersionItem
		}
		var wg sync.WaitGroup
		vCh := make(chan vResult, len(entries))

		for _, e := range entries {
			if e.IsDir() {
				wg.Add(1)
				go func(vName string) {
					defer wg.Done()
					vPath := filepath.Join(nvmVersionsDir, vName)
					vSize, _ := fastDirSize(vPath)
					isCurr := env.MainVersion != "" && (env.MainVersion == vName || strings.TrimPrefix(env.MainVersion, "v") == strings.TrimPrefix(vName, "v"))
					vCh <- vResult{
						item: VersionItem{
							Version:   vName,
							Path:      vPath,
							Size:      vSize,
							SizeMB:    float64(vSize) / (1024 * 1024),
							IsCurrent: isCurr,
						},
					}
				}(e.Name())
			}
		}
		wg.Wait()
		close(vCh)

		for r := range vCh {
			env.Versions = append(env.Versions, r.item)
		}
		sort.Slice(env.Versions, func(i, j int) bool {
			return env.Versions[i].Version > env.Versions[j].Version
		})

		if len(env.Versions) > 0 {
			env.Tools["nvm"] = fmt.Sprintf("%d 个版本", len(env.Versions))
			env.Installed = true
		}
	}

	// Scan global packages via npm (fast direct file system read with fallback)
	if env.Installed {
		pkgs := m.scanNpmGlobalPackages()
		env.GlobalPkgs = append(env.GlobalPkgs, pkgs...)
	}

	// Node caches (concurrent sizing)
	cacheCandidates := []struct {
		id       string
		name     string
		path     string
		cleanCmd string
	}{
		{id: "npm_cache", name: "npm 缓存", path: filepath.Join(m.userHome, ".npm"), cleanCmd: "npm cache clean --force"},
		{id: "pnpm_store", name: "pnpm Store", path: filepath.Join(m.userHome, ".local", "share", "pnpm", "store"), cleanCmd: "pnpm store prune"},
		{id: "yarn_cache", name: "yarn 缓存", path: filepath.Join(m.userHome, ".cache", "yarn"), cleanCmd: "yarn cache clean"},
	}

	var cacheWg sync.WaitGroup
	cacheCh := make(chan CacheItem, len(cacheCandidates))

	for _, cc := range cacheCandidates {
		cacheWg.Add(1)
		go func(c struct{ id, name, path, cleanCmd string }) {
			defer cacheWg.Done()
			if sz, exists := fastDirSize(c.path); exists {
				cacheCh <- CacheItem{
					ID:          c.id,
					Category:    "nodejs",
					Name:        c.name,
					Path:        c.path,
					Exists:      true,
					Size:        sz,
					SizeMB:      float64(sz) / (1024 * 1024),
					CleanCmd:    c.cleanCmd,
					Reclaimable: true,
					CanInspect:  true,
				}
			}
		}(cc)
	}
	cacheWg.Wait()
	close(cacheCh)

	for c := range cacheCh {
		caches = append(caches, c)
	}
	sort.Slice(caches, func(i, j int) bool {
		return caches[i].ID < caches[j].ID
	})

	return env, caches
}

func (m *DevEnvManager) scanPython() (RuntimeEnv, []CacheItem) {
	env := RuntimeEnv{
		ID:         "python",
		Name:       "Python",
		Tools:      make(map[string]string),
		Versions:   make([]VersionItem, 0),
		GlobalPkgs: make([]GlobalPackage, 0),
	}
	var caches []CacheItem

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

	if _, err := exec.LookPath("pip"); err == nil {
		env.Installed = true
		out := runCmdSimple("pip", "--version")
		parts := strings.Split(out, " ")
		if len(parts) >= 2 {
			env.Tools["pip"] = parts[1]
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

	uvPythonDir := filepath.Join(m.userHome, ".local", "share", "uv", "python")
	pinnedVer := ""
	if pinData, pinErr := os.ReadFile(filepath.Join(m.userHome, ".config", "uv", ".python-version")); pinErr == nil {
		pinnedVer = strings.TrimSpace(string(pinData))
	}

	if entries, err := os.ReadDir(uvPythonDir); err == nil {
		type vResult struct {
			item VersionItem
		}
		var uvWg sync.WaitGroup
		uvCh := make(chan vResult, len(entries))
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				uvWg.Add(1)
				go func(vName string) {
					defer uvWg.Done()
					vPath := filepath.Join(uvPythonDir, vName)
					vSize, _ := fastDirSize(vPath)
					isCurr := false
					if pinnedVer != "" {
						isCurr = (pinnedVer == vName || strings.Contains(vName, pinnedVer) || strings.HasPrefix(vName, "cpython-"+pinnedVer))
					}
					uvCh <- vResult{
						item: VersionItem{
							Version:   vName,
							Path:      vPath,
							Size:      vSize,
							SizeMB:    float64(vSize) / (1024 * 1024),
							IsCurrent: isCurr,
						},
					}
				}(e.Name())
			}
		}
		uvWg.Wait()
		close(uvCh)

		for r := range uvCh {
			env.Versions = append(env.Versions, r.item)
			if r.item.IsCurrent {
				clean := strings.TrimPrefix(r.item.Version, "cpython-")
				if idx := strings.Index(clean, "-"); idx > 0 {
					clean = clean[:idx]
				}
				env.MainVersion = clean
			}
		}
		sort.Slice(env.Versions, func(i, j int) bool {
			return env.Versions[i].Version > env.Versions[j].Version
		})
	}

	if _, err := exec.LookPath("uv"); err == nil {
		if tools, err := m.scanUvTools(); err == nil && len(tools) > 0 {
			env.GlobalPkgs = append(env.GlobalPkgs, tools...)
		}
	}
	if len(env.GlobalPkgs) == 0 && env.Installed {
		pkgs := m.scanPipGlobalPackages(pyCmd)
		env.GlobalPkgs = append(env.GlobalPkgs, pkgs...)
	}

	// Python caches (concurrent sizing)
	type pCacheCandidate struct {
		id       string
		name     string
		path     string
		cleanCmd string
	}
	var pyCandidates []pCacheCandidate

	pipCachePath := filepath.Join(m.userHome, ".cache", "pip")
	pyCandidates = append(pyCandidates, pCacheCandidate{
		id: "pip_cache", name: "pip 缓存", path: pipCachePath, cleanCmd: "pip cache purge",
	})
	uvCachePath := filepath.Join(m.userHome, ".cache", "uv")
	pyCandidates = append(pyCandidates, pCacheCandidate{
		id: "uv_cache", name: "uv 缓存", path: uvCachePath, cleanCmd: "uv cache clean",
	})
	for _, sub := range []string{"miniconda3", "anaconda3", "miniforge3"} {
		pyCandidates = append(pyCandidates, pCacheCandidate{
			id: "conda_pkgs", name: fmt.Sprintf("Conda 缓存 (%s)", sub), path: filepath.Join(m.userHome, sub, "pkgs"), cleanCmd: "conda clean --all -y",
		})
	}

	var pyCacheWg sync.WaitGroup
	pyCacheCh := make(chan CacheItem, len(pyCandidates))
	for _, cc := range pyCandidates {
		pyCacheWg.Add(1)
		go func(c pCacheCandidate) {
			defer pyCacheWg.Done()
			if sz, exists := fastDirSize(c.path); exists {
				pyCacheCh <- CacheItem{
					ID:          c.id,
					Category:    "python",
					Name:        c.name,
					Path:        c.path,
					Exists:      true,
					Size:        sz,
					SizeMB:      float64(sz) / (1024 * 1024),
					CleanCmd:    c.cleanCmd,
					Reclaimable: true,
					CanInspect:  true,
				}
			}
		}(cc)
	}
	pyCacheWg.Wait()
	close(pyCacheCh)

	for c := range pyCacheCh {
		caches = append(caches, c)
	}
	sort.Slice(caches, func(i, j int) bool {
		return caches[i].ID < caches[j].ID
	})

	return env, caches
}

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

	type goCacheCandidate struct {
		id          string
		name        string
		path        string
		cleanCmd    string
		reclaimable bool
		canInspect  bool
	}
	candidates := []goCacheCandidate{
		{
			id:          "go_build_cache",
			name:        "GOCACHE 构建缓存",
			path:        filepath.Join(m.userHome, ".cache", "go-build"),
			cleanCmd:    "go clean -cache",
			reclaimable: true,
			canInspect:  false,
		},
		{
			id:          "go_mod_cache",
			name:        "GOPATH 模块缓存",
			path:        filepath.Join(m.userHome, "go", "pkg", "mod"),
			cleanCmd:    "go clean -modcache",
			reclaimable: false,
			canInspect:  true,
		},
	}

	var goWg sync.WaitGroup
	goCh := make(chan CacheItem, len(candidates))
	for _, cc := range candidates {
		goWg.Add(1)
		go func(c goCacheCandidate) {
			defer goWg.Done()
			if sz, exists := fastDirSize(c.path); exists {
				goCh <- CacheItem{
					ID:          c.id,
					Category:    "golang",
					Name:        c.name,
					Path:        c.path,
					Exists:      true,
					Size:        sz,
					SizeMB:      float64(sz) / (1024 * 1024),
					CleanCmd:    c.cleanCmd,
					Reclaimable: c.reclaimable,
					CanInspect:  c.canInspect,
				}
			}
		}(cc)
	}
	goWg.Wait()
	close(goCh)

	for c := range goCh {
		caches = append(caches, c)
	}
	sort.Slice(caches, func(i, j int) bool {
		return caches[i].ID < caches[j].ID
	})

	return env, caches
}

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

	type rustCandidate struct {
		id          string
		name        string
		path        string
		cleanCmd    string
		reclaimable bool
		canInspect  bool
	}
	candidates := []rustCandidate{
		{
			id:          "cargo_registry_cache",
			name:        "Cargo Registry 缓存",
			path:        filepath.Join(m.userHome, ".cargo", "registry", "cache"),
			cleanCmd:    "rm -rf ~/.cargo/registry/cache/*",
			reclaimable: true,
			canInspect:  true,
		},
		{
			id:          "cargo_src_cache",
			name:        "Cargo 源码解压缓存",
			path:        filepath.Join(m.userHome, ".cargo", "registry", "src"),
			cleanCmd:    "rm -rf ~/.cargo/registry/src/*",
			reclaimable: true,
			canInspect:  true,
		},
		{
			id:          "cargo_git_cache",
			name:        "Cargo Git 缓存",
			path:        filepath.Join(m.userHome, ".cargo", "git"),
			cleanCmd:    "rm -rf ~/.cargo/git/*",
			reclaimable: true,
			canInspect:  true,
		},
	}

	var rWg sync.WaitGroup
	rCh := make(chan CacheItem, len(candidates))
	for _, cc := range candidates {
		rWg.Add(1)
		go func(c rustCandidate) {
			defer rWg.Done()
			if sz, exists := fastDirSize(c.path); exists {
				rCh <- CacheItem{
					ID:          c.id,
					Category:    "rust",
					Name:        c.name,
					Path:        c.path,
					Exists:      true,
					Size:        sz,
					SizeMB:      float64(sz) / (1024 * 1024),
					CleanCmd:    c.cleanCmd,
					Reclaimable: c.reclaimable,
					CanInspect:  c.canInspect,
				}
			}
		}(cc)
	}
	rWg.Wait()
	close(rCh)

	for c := range rCh {
		caches = append(caches, c)
	}
	sort.Slice(caches, func(i, j int) bool {
		return caches[i].ID < caches[j].ID
	})

	return env, caches
}

func (m *DevEnvManager) RemoveVersion(category, version string) error {
	version = filepath.Clean(version)
	if strings.Contains(version, "..") || version == "/" || version == "." {
		return fmt.Errorf("非法版本参数")
	}

	var err error
	switch category {
	case "nodejs":
		targetPath := filepath.Join(m.userHome, ".nvm", "versions", "node", version)
		if _, statErr := os.Stat(targetPath); statErr == nil {
			err = os.RemoveAll(targetPath)
		} else {
			return fmt.Errorf("未找到对应的 Node 版本目录: %s", version)
		}

	case "python":
		targetPath := filepath.Join(m.userHome, ".local", "share", "uv", "python", version)
		if _, statErr := os.Stat(targetPath); statErr == nil {
			err = os.RemoveAll(targetPath)
		} else {
			return fmt.Errorf("未找到对应的 Python 版本目录: %s", version)
		}

	case "rust":
		rustupPath, _ := exec.LookPath("rustup")
		if rustupPath == "" {
			rustupPath = filepath.Join(m.userHome, ".cargo", "bin", "rustup")
		}
		cmd := exec.Command(rustupPath, "toolchain", "uninstall", version)
		out, runErr := cmd.CombinedOutput()
		if runErr != nil {
			return fmt.Errorf("卸载 Rust 工具链失败: %s", string(out))
		}

	default:
		return fmt.Errorf("不支持卸载该生态的版本: %s", category)
	}

	if err == nil {
		m.InvalidateDevEnvCache()
	}
	return err
}

func (m *DevEnvManager) UseVersion(category, version string) error {
	version = filepath.Clean(version)
	if strings.Contains(version, "..") || version == "/" || version == "." {
		return fmt.Errorf("非法版本参数")
	}

	switch category {
	case "nodejs":
		nvmSh := filepath.Join(m.userHome, ".nvm", "nvm.sh")
		if _, err := os.Stat(nvmSh); err == nil {
			cmd := exec.Command("bash", "-c", fmt.Sprintf("source %s && nvm alias default %s", nvmSh, version))
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("设置默认 Node 版本失败: %s", string(out))
			}
			aliasDir := filepath.Join(m.userHome, ".nvm", "alias")
			_ = os.MkdirAll(aliasDir, 0755)
			_ = os.WriteFile(filepath.Join(aliasDir, "default"), []byte(version), 0644)
			m.InvalidateDevEnvCache()
			return nil
		}
		return fmt.Errorf("未检测到 NVM 环境，无法自动切换默认版本")

	case "rust":
		rustupPath, _ := exec.LookPath("rustup")
		if rustupPath == "" {
			rustupPath = filepath.Join(m.userHome, ".cargo", "bin", "rustup")
		}
		cmd := exec.Command(rustupPath, "default", version)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("切换 Rust 默认工具链失败: %s", string(out))
		}
		m.InvalidateDevEnvCache()
		return nil

	case "python":
		uvPath, err := exec.LookPath("uv")
		if err != nil {
			uvLocal := filepath.Join(m.userHome, ".local", "bin", "uv")
			if _, statErr := os.Stat(uvLocal); statErr == nil {
				uvPath = uvLocal
			}
		}
		if uvPath != "" {
			cmd := exec.Command(uvPath, "python", "pin", "--global", version)
			cmd.Env = append(os.Environ(), "HOME="+m.userHome)
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("设置 uv 全局默认 Python 版本失败: %s", string(out))
			}
			m.InvalidateDevEnvCache()
			return nil
		}
		return fmt.Errorf("未检测到 uv 工具链，无法切换全局 Python 版本")

	default:
		return fmt.Errorf("暂不支持切换该生态的版本: %s", category)
	}
}

func (m *DevEnvManager) ActionPackage(manager, action, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, ";&|`$><") {
		return "", fmt.Errorf("非法包名参数")
	}

	var cmd *exec.Cmd
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	switch manager {
	case "npm":
		switch action {
		case "update":
			cmd = exec.CommandContext(ctx, "npm", "install", "-g", name+"@latest")
		case "uninstall":
			cmd = exec.CommandContext(ctx, "npm", "uninstall", "-g", name)
		case "install":
			cmd = exec.CommandContext(ctx, "npm", "install", "-g", name)
		default:
			return "", fmt.Errorf("不支持的包操作: %s", action)
		}

	case "pip":
		pyCmd := "python3"
		if _, err := exec.LookPath("python3"); err != nil {
			pyCmd = "python"
		}
		switch action {
		case "update":
			cmd = exec.CommandContext(ctx, pyCmd, "-m", "pip", "install", "--upgrade", name)
		case "uninstall":
			cmd = exec.CommandContext(ctx, pyCmd, "-m", "pip", "uninstall", "-y", name)
		case "install":
			cmd = exec.CommandContext(ctx, pyCmd, "-m", "pip", "install", name)
		default:
			return "", fmt.Errorf("不支持的包操作: %s", action)
		}

	case "uv":
		switch action {
		case "update":
			cmd = exec.CommandContext(ctx, "uv", "tool", "upgrade", name)
		case "uninstall":
			cmd = exec.CommandContext(ctx, "uv", "tool", "uninstall", name)
		case "install":
			cmd = exec.CommandContext(ctx, "uv", "tool", "install", name)
		default:
			return "", fmt.Errorf("不支持的包操作: %s", action)
		}

	default:
		return "", fmt.Errorf("不支持该包管理器: %s", manager)
	}

	out, err := cmd.CombinedOutput()
	outputStr := strings.TrimSpace(string(out))
	if err != nil {
		if outputStr != "" {
			return outputStr, fmt.Errorf("%s", outputStr)
		}
		return "", err
	}
	m.InvalidateDevEnvCache()
	return outputStr, nil
}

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

		case "cargo_src_cache":
			os.RemoveAll(filepath.Join(m.userHome, ".cargo", "registry", "src"))
			results[id] = true
			logs = append(logs, "[Cargo] 已清理 crates.io 源码解压缓存")

		case "cargo_git_cache":
			os.RemoveAll(filepath.Join(m.userHome, ".cargo", "git"))
			results[id] = true
			logs = append(logs, "[Cargo] 已清理 git 检出缓存")

		case "apt_archives_cache", "apt_lists_cache", "yum_cache", "apk_cache", "pacman_cache", "systemd_journal_cache":
			msg, cleanErr := m.cleanSystemCache(id)
			if cleanErr == nil {
				results[id] = true
				logs = append(logs, msg)
			} else {
				results[id] = false
				logs = append(logs, fmt.Sprintf("清理失败 [%s]: %v", id, cleanErr))
			}
		}
	}

	m.InvalidateDevEnvCache()
	return results, logs, nil
}

// Helpers

func (m *DevEnvManager) scanNpmGlobalPackages() []GlobalPackage {
	// 1. Fast direct file system scan (1~5ms)
	if pkgs := m.scanNpmGlobalPackagesFast(); len(pkgs) > 0 {
		return pkgs
	}

	// 2. Fallback to CLI command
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

func (m *DevEnvManager) scanNpmGlobalPackagesFast() []GlobalPackage {
	var candidates []string

	// 1. Active Node bin sibling: /path/to/bin/node -> /path/to/lib/node_modules
	if nodePath, err := exec.LookPath("node"); err == nil {
		if resolved, err := filepath.EvalSymlinks(nodePath); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(filepath.Dir(resolved)), "lib", "node_modules"))
		}
		candidates = append(candidates, filepath.Join(filepath.Dir(filepath.Dir(nodePath)), "lib", "node_modules"))
	}

	// 2. NVM node versions
	nvmNodeDir := filepath.Join(m.userHome, ".nvm", "versions", "node")
	if entries, err := os.ReadDir(nvmNodeDir); err == nil {
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].IsDir() {
				candidates = append(candidates, filepath.Join(nvmNodeDir, entries[i].Name(), "lib", "node_modules"))
			}
		}
	}

	// 3. System and pnpm global paths
	candidates = append(candidates,
		"/usr/local/lib/node_modules",
		"/usr/lib/node_modules",
		filepath.Join(m.userHome, ".local", "share", "pnpm", "global", "5", "node_modules"),
	)

	seenRoot := make(map[string]bool)
	pkgMap := make(map[string]string)

	for _, root := range candidates {
		root = filepath.Clean(root)
		if seenRoot[root] {
			continue
		}
		seenRoot[root] = true

		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}

			// Scoped package e.g. @vue/cli
			if strings.HasPrefix(name, "@") && entry.IsDir() {
				scopeDir := filepath.Join(root, name)
				if scopeEntries, err := os.ReadDir(scopeDir); err == nil {
					for _, se := range scopeEntries {
						if se.IsDir() {
							pkgName := name + "/" + se.Name()
							pkgJson := filepath.Join(scopeDir, se.Name(), "package.json")
							if ver := readPkgVersion(pkgJson); ver != "" {
								if _, ok := pkgMap[pkgName]; !ok {
									pkgMap[pkgName] = ver
								}
							}
						}
					}
				}
				continue
			}

			// Regular package
			if entry.IsDir() {
				pkgJson := filepath.Join(root, name, "package.json")
				if ver := readPkgVersion(pkgJson); ver != "" {
					if _, ok := pkgMap[name]; !ok {
						pkgMap[name] = ver
					}
				}
			}
		}

		if len(pkgMap) > 0 {
			break
		}
	}

	if len(pkgMap) == 0 {
		return nil
	}

	var list []GlobalPackage
	for name, ver := range pkgMap {
		list = append(list, GlobalPackage{
			Name:    name,
			Version: ver,
			Manager: "npm (global)",
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].Name < list[j].Name
	})
	return list
}

func readPkgVersion(jsonPath string) string {
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return ""
	}
	var meta struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &meta); err == nil && meta.Version != "" {
		return meta.Version
	}
	return ""
}

func (m *DevEnvManager) scanPipGlobalPackages(pyCmd string) []GlobalPackage {
	// 1. Fast direct file system scan (1~5ms)
	if pkgs := m.scanPipGlobalPackagesFast(); len(pkgs) > 0 {
		return pkgs
	}

	// 2. Fallback to CLI command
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

func (m *DevEnvManager) scanPipGlobalPackagesFast() []GlobalPackage {
	var candidateDirs []string

	matches, _ := filepath.Glob("/usr/local/lib/python*/dist-packages")
	candidateDirs = append(candidateDirs, matches...)
	matches, _ = filepath.Glob("/usr/lib/python*/dist-packages")
	candidateDirs = append(candidateDirs, matches...)
	matches, _ = filepath.Glob(filepath.Join(m.userHome, ".local", "lib", "python*", "site-packages"))
	candidateDirs = append(candidateDirs, matches...)

	for _, sub := range []string{"miniconda3", "anaconda3", "miniforge3"} {
		matches, _ = filepath.Glob(filepath.Join(m.userHome, sub, "lib", "python*", "site-packages"))
		candidateDirs = append(candidateDirs, matches...)
	}

	pkgMap := make(map[string]string)
	seenDir := make(map[string]bool)

	for _, dir := range candidateDirs {
		dir = filepath.Clean(dir)
		if seenDir[dir] {
			continue
		}
		seenDir[dir] = true

		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, e := range entries {
			ename := e.Name()
			if strings.HasSuffix(ename, ".dist-info") {
				base := strings.TrimSuffix(ename, ".dist-info")
				idx := strings.LastIndex(base, "-")
				if idx > 0 && idx < len(base)-1 {
					pkgName := base[:idx]
					ver := base[idx+1:]
					if _, ok := pkgMap[pkgName]; !ok {
						pkgMap[pkgName] = ver
					}
				}
			} else if strings.HasSuffix(ename, ".egg-info") {
				base := strings.TrimSuffix(ename, ".egg-info")
				idx := strings.LastIndex(base, "-")
				if idx > 0 && idx < len(base)-1 {
					pkgName := base[:idx]
					ver := base[idx+1:]
					if _, ok := pkgMap[pkgName]; !ok {
						pkgMap[pkgName] = ver
					}
				} else {
					pkgInfoPath := filepath.Join(dir, ename)
					if e.IsDir() {
						pkgInfoPath = filepath.Join(dir, ename, "PKG-INFO")
					}
					if name, ver := readPkgInfo(pkgInfoPath); name != "" {
						if _, ok := pkgMap[name]; !ok {
							pkgMap[name] = ver
						}
					}
				}
			}
		}
	}

	if len(pkgMap) == 0 {
		return nil
	}

	var list []GlobalPackage
	for name, ver := range pkgMap {
		list = append(list, GlobalPackage{
			Name:    name,
			Version: ver,
			Manager: "pip",
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	return list
}

func readPkgInfo(path string) (string, string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	lines := strings.Split(string(data), "\n")
	name, ver := "", ""
	for _, l := range lines {
		if strings.HasPrefix(l, "Name:") {
			name = strings.TrimSpace(strings.TrimPrefix(l, "Name:"))
		} else if strings.HasPrefix(l, "Version:") {
			ver = strings.TrimSpace(strings.TrimPrefix(l, "Version:"))
		}
		if name != "" && ver != "" {
			break
		}
	}
	return name, ver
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

type sizeCacheEntry struct {
	size      int64
	timestamp time.Time
}

var (
	sizeCacheMap = make(map[string]sizeCacheEntry)
	sizeCacheMtx sync.RWMutex
)

func InvalidateSizeCache(pathPrefix string) {
	sizeCacheMtx.Lock()
	defer sizeCacheMtx.Unlock()
	if pathPrefix == "" {
		sizeCacheMap = make(map[string]sizeCacheEntry)
		return
	}
	for k := range sizeCacheMap {
		if strings.HasPrefix(k, pathPrefix) {
			delete(sizeCacheMap, k)
		}
	}
}

func fastDirSize(path string) (int64, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return 0, false
	}

	sizeCacheMtx.RLock()
	if entry, ok := sizeCacheMap[path]; ok {
		if time.Since(entry.timestamp) < 5*time.Minute {
			sizeCacheMtx.RUnlock()
			return entry.size, true
		}
	}
	sizeCacheMtx.RUnlock()

	var size int64
	hasSize := false

	cmd := exec.Command("du", "-sb", path)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err == nil {
		fields := strings.Fields(out.String())
		if len(fields) > 0 {
			if sz, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
				size = sz
				hasSize = true
			}
		}
	}

	if !hasSize {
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
		hasSize = true
	}

	sizeCacheMtx.Lock()
	sizeCacheMap[path] = sizeCacheEntry{size: size, timestamp: time.Now()}
	sizeCacheMtx.Unlock()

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
