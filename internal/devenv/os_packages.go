package devenv

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// OSInfo stores parsed Linux distribution information
type OSInfo struct {
	ID            string // debian, ubuntu, centos, rocky, almalinux, alpine, arch
	Name          string // Debian GNU/Linux
	Version       string // 12 (bookworm)
	VersionID     string // 12
	Codename      string // bookworm
	PrettyName    string // Debian GNU/Linux 12 (bookworm)
	PkgManager    string // apt, dnf, yum, apk, pacman
	PkgManagerBin string
}

func getOSInfo() OSInfo {
	info := OSInfo{
		ID:         runtime.GOOS,
		Name:       "Linux",
		PrettyName: "Linux",
	}

	// Parse /etc/os-release or /usr/lib/os-release
	paths := []string{"/etc/os-release", "/usr/lib/os-release"}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()

		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) != 2 {
				continue
			}
			key := strings.TrimSpace(parts[0])
			val := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
			switch key {
			case "ID":
				info.ID = strings.ToLower(val)
			case "NAME":
				info.Name = val
			case "VERSION":
				info.Version = val
			case "VERSION_ID":
				info.VersionID = val
			case "VERSION_CODENAME":
				info.Codename = strings.ToLower(val)
			case "PRETTY_NAME":
				info.PrettyName = val
			}
		}
		break
	}

	// Detect available package manager binary
	for _, mgr := range []string{"apt-get", "dnf", "yum", "apk", "pacman"} {
		if p, err := exec.LookPath(mgr); err == nil {
			info.PkgManager = mgr
			info.PkgManagerBin = p
			break
		}
	}

	return info
}

// scanSystem scans the host OS information, package manager and system-level caches
func (m *DevEnvManager) scanSystem() (RuntimeEnv, []CacheItem) {
	osInfo := getOSInfo()

	pkgMgrDisplay := osInfo.PkgManager
	if pkgMgrDisplay == "apt-get" {
		pkgMgrDisplay = "apt"
	}
	if pkgMgrDisplay == "" {
		pkgMgrDisplay = "系统包管理"
	}

	kernel := runCmdFast("uname", "-r")

	tools := map[string]string{
		"内核":   kernel,
		"架构":   runtime.GOARCH,
		"包管理": pkgMgrDisplay,
	}

	// Scan common essentials and dev tools
	var globalPkgs []GlobalPackage
	for _, tool := range []string{"gcc", "make", "git", "curl", "docker", "systemd"} {
		if path, err := exec.LookPath(tool); err == nil {
			ver := ""
			switch tool {
			case "gcc":
				ver = runCmdFast("gcc", "-dumpversion")
			case "make":
				out := runCmdFast("make", "-v")
				if lines := strings.Split(out, "\n"); len(lines) > 0 {
					fields := strings.Fields(lines[0])
					if len(fields) >= 3 {
						ver = fields[2]
					}
				}
			case "git":
				ver = strings.TrimPrefix(runCmdFast("git", "--version"), "git version ")
			case "curl":
				out := runCmdFast("curl", "--version")
				if fields := strings.Fields(out); len(fields) >= 2 {
					ver = fields[1]
				}
			case "docker":
				ver = strings.TrimPrefix(runCmdFast("docker", "--version"), "Docker version ")
				if idx := strings.Index(ver, ","); idx > 0 {
					ver = ver[:idx]
				}
			case "systemd":
				out := runCmdFast("systemctl", "--version")
				if lines := strings.Split(out, "\n"); len(lines) > 0 {
					ver = lines[0]
				}
			}
			if ver == "" {
				ver = "已就绪"
			}
			globalPkgs = append(globalPkgs, GlobalPackage{
				Name:    tool,
				Version: ver,
				Manager: pkgMgrDisplay,
				Path:    path,
			})
		}
	}

	env := RuntimeEnv{
		ID:          "system",
		Name:        "系统",
		Installed:   true,
		MainVersion: osInfo.PrettyName,
		BinPath:     osInfo.PkgManagerBin,
		Tools:       tools,
		GlobalPkgs:  globalPkgs,
		Versions:    nil,
	}

	var caches []CacheItem

	// 1. Package manager cache
	switch osInfo.PkgManager {
	case "apt-get", "apt":
		// apt archives
		aptArchPath := "/var/cache/apt/archives"
		if sz, ok := fastDirSize(aptArchPath); ok && sz > 0 {
			caches = append(caches, CacheItem{
				ID:          "apt_archives_cache",
				Category:    "system",
				Name:        "APT 安装包缓存",
				Path:        aptArchPath,
				Exists:      true,
				Size:        sz,
				SizeMB:      float64(sz) / (1024 * 1024),
				Description: "已下载的系统 .deb 离线安装包",
				CleanCmd:    "apt-get clean",
				Reclaimable: true,
				CanInspect:  true,
			})
		}
		// apt lists
		aptListsPath := "/var/lib/apt/lists"
		if sz, ok := fastDirSize(aptListsPath); ok && sz > 0 {
			caches = append(caches, CacheItem{
				ID:          "apt_lists_cache",
				Category:    "system",
				Name:        "APT 软件源索引缓存",
				Path:        aptListsPath,
				Exists:      true,
				Size:        sz,
				SizeMB:      float64(sz) / (1024 * 1024),
				Description: "软件源包信息索引元数据",
				CleanCmd:    "rm -rf /var/lib/apt/lists/*",
				Reclaimable: true,
				CanInspect:  false,
			})
		}

	case "dnf", "yum":
		yumPath := "/var/cache/dnf"
		if _, err := os.Stat(yumPath); err != nil {
			yumPath = "/var/cache/yum"
		}
		if sz, ok := fastDirSize(yumPath); ok && sz > 0 {
			cleanCmd := "yum clean all"
			if osInfo.PkgManager == "dnf" {
				cleanCmd = "dnf clean all"
			}
			caches = append(caches, CacheItem{
				ID:          "yum_cache",
				Category:    "system",
				Name:        "YUM / DNF 包体缓存",
				Path:        yumPath,
				Exists:      true,
				Size:        sz,
				SizeMB:      float64(sz) / (1024 * 1024),
				Description: "已下载的 RPM 离线包与仓库元数据",
				CleanCmd:    cleanCmd,
				Reclaimable: true,
				CanInspect:  true,
			})
		}

	case "apk":
		apkPath := "/var/cache/apk"
		if sz, ok := fastDirSize(apkPath); ok && sz > 0 {
			caches = append(caches, CacheItem{
				ID:          "apk_cache",
				Category:    "system",
				Name:        "APK 离线包缓存",
				Path:        apkPath,
				Exists:      true,
				Size:        sz,
				SizeMB:      float64(sz) / (1024 * 1024),
				Description: "Alpine Linux 已下载的 apk 离线包",
				CleanCmd:    "apk cache clean",
				Reclaimable: true,
				CanInspect:  true,
			})
		}

	case "pacman":
		pacPath := "/var/cache/pacman/pkg"
		if sz, ok := fastDirSize(pacPath); ok && sz > 0 {
			caches = append(caches, CacheItem{
				ID:          "pacman_cache",
				Category:    "system",
				Name:        "Pacman 包体缓存",
				Path:        pacPath,
				Exists:      true,
				Size:        sz,
				SizeMB:      float64(sz) / (1024 * 1024),
				Description: "Arch Linux 软件包存档",
				CleanCmd:    "pacman -Sc --noconfirm",
				Reclaimable: true,
				CanInspect:  true,
			})
		}
	}

	// 2. Systemd journal cache (high value on Linux)
	journalPath := "/var/log/journal"
	if sz, ok := fastDirSize(journalPath); ok && sz > 10*1024*1024 {
		caches = append(caches, CacheItem{
			ID:          "systemd_journal_cache",
			Category:    "system",
			Name:        "Systemd 日志缓存",
			Path:        journalPath,
			Exists:      true,
			Size:        sz,
			SizeMB:      float64(sz) / (1024 * 1024),
			Description: "Linux 系统历史运行日志存档",
			CleanCmd:    "journalctl --vacuum-size=100M",
			Reclaimable: true,
			CanInspect:  false,
		})
	}

	return env, caches
}

// inspectAptArchives inspects cached deb packages in /var/cache/apt/archives
func (m *DevEnvManager) inspectAptArchives() []CachedPackageItem {
	var list []CachedPackageItem
	dir := "/var/cache/apt/archives"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return list
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".deb") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}

		raw := strings.TrimSuffix(e.Name(), ".deb")
		parts := strings.Split(raw, "_")
		pkgName := parts[0]
		ver := "-"
		if len(parts) >= 2 {
			ver = parts[1]
			ver = strings.ReplaceAll(ver, "%3a", ":")
		}

		list = append(list, CachedPackageItem{
			Name:      pkgName,
			Version:   ver,
			Size:      info.Size(),
			SizeMB:    float64(info.Size()) / (1024 * 1024),
			Path:      filepath.Join(dir, e.Name()),
			ModTime:   info.ModTime().Format("2006-01-02 15:04"),
			Removable: true,
		})

		if len(list) >= 500 {
			break
		}
	}
	return list
}

// isAptLocked detects if dpkg or apt locks are held by another process
func isAptLocked() (bool, string) {
	locks := []string{
		"/var/lib/dpkg/lock-frontend",
		"/var/lib/dpkg/lock",
		"/var/lib/apt/lists/lock",
	}

	for _, lockPath := range locks {
		if _, err := os.Stat(lockPath); err != nil {
			continue
		}
		out := runCmdFast("fuser", lockPath)
		if strings.TrimSpace(out) != "" {
			return true, fmt.Sprintf("系统包管理排他锁当前正被进程占用 (PID: %s)，请等待系统后台任务完成后重试", strings.TrimSpace(out))
		}
	}
	return false, ""
}

// cleanSystemCache cleans system level cache by ID with safety checks
func (m *DevEnvManager) cleanSystemCache(id string) (string, error) {
	switch id {
	case "apt_archives_cache":
		if locked, msg := isAptLocked(); locked {
			return "", fmt.Errorf("%s", msg)
		}
		out := runCmdTimeout(30*time.Second, "apt-get", "clean")
		return fmt.Sprintf("[apt] 已安全清理 APT 安装包缓存: %s", out), nil

	case "apt_lists_cache":
		if locked, msg := isAptLocked(); locked {
			return "", fmt.Errorf("%s", msg)
		}
		_ = os.RemoveAll("/var/lib/apt/lists")
		_ = os.MkdirAll("/var/lib/apt/lists/partial", 0755)
		return "[apt] 已清理 APT 软件源索引缓存 (下次 apt update 时将自动拉取最新索引)", nil

	case "yum_cache":
		osInfo := getOSInfo()
		cmd := "yum"
		if osInfo.PkgManager == "dnf" {
			cmd = "dnf"
		}
		out := runCmdTimeout(30*time.Second, cmd, "clean", "all")
		return fmt.Sprintf("[%s] 已清理 YUM/DNF 缓存: %s", cmd, out), nil

	case "apk_cache":
		out := runCmdTimeout(30*time.Second, "apk", "cache", "clean")
		return fmt.Sprintf("[apk] 已清理 APK 离线包缓存: %s", out), nil

	case "pacman_cache":
		out := runCmdTimeout(30*time.Second, "pacman", "-Sc", "--noconfirm")
		return fmt.Sprintf("[pacman] 已清理 Pacman 软件包缓存: %s", out), nil

	case "systemd_journal_cache":
		out := runCmdTimeout(20*time.Second, "journalctl", "--vacuum-size=100M")
		return fmt.Sprintf("[systemd] 已真空修剪系统运行日志至 100M: %s", out), nil
	}

	return "", fmt.Errorf("未知系统缓存项: %s", id)
}
