package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"
)

type AuthConfig struct {
	Enabled      bool   `json:"enabled"`
	Username     string `json:"username"`
	PasswordHash string `json:"passwordHash"`
	JwtSecret    string `json:"jwtSecret"`
}

type Settings struct {
	Port int        `json:"port"`
	Auth AuthConfig `json:"auth"`
}

var (
	settingsLock sync.RWMutex
	currentPort  = 9999
	currentAuth  AuthConfig
)

func GetConfigFilePath() string {
	if p := os.Getenv("EASYPANEL_CONFIG_FILE"); p != "" {
		return p
	}
	// If /etc/easypanel exists or root user
	if _, err := os.Stat("/etc/easypanel"); err == nil {
		return "/etc/easypanel/config.json"
	}
	return "easypanel_config.json"
}

func LoadConfig(flagPort int) int {
	settingsLock.Lock()
	defer settingsLock.Unlock()

	currentPort = flagPort

	path := GetConfigFilePath()
	if data, err := os.ReadFile(path); err == nil {
		var s Settings
		if err := json.Unmarshal(data, &s); err == nil {
			if s.Port > 0 && s.Port <= 65535 {
				if flagPort == 9999 || flagPort == 0 {
					currentPort = s.Port
				}
			}
			currentAuth = s.Auth
		}
	}
	return currentPort
}

func GetCurrentPort() int {
	settingsLock.RLock()
	defer settingsLock.RUnlock()
	return currentPort
}

func GetAuthConfig() AuthConfig {
	settingsLock.RLock()
	defer settingsLock.RUnlock()
	return currentAuth
}

func SaveAuthConfig(auth AuthConfig) error {
	settingsLock.Lock()
	currentAuth = auth
	p := currentPort
	settingsLock.Unlock()

	s := Settings{
		Port: p,
		Auth: auth,
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	path := GetConfigFilePath()
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	return os.WriteFile(path, data, 0600)
}

func CheckPortAvailable(port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("端口号必须在 1 到 65535 之间")
	}
	// Check if already bound
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return fmt.Errorf("端口 %d 已被其他服务占用或无权限绑定", port)
	}
	_ = ln.Close()
	return nil
}

func UpdatePortAndRestart(newPort int) error {
	if newPort <= 0 || newPort > 65535 {
		return fmt.Errorf("端口号必须在 1 到 65535 之间")
	}

	if newPort != GetCurrentPort() {
		if err := CheckPortAvailable(newPort); err != nil {
			return err
		}
	}

	settingsLock.Lock()
	currentPort = newPort
	auth := currentAuth
	settingsLock.Unlock()

	// 1. Save to JSON config file
	s := Settings{Port: newPort, Auth: auth}
	data, _ := json.MarshalIndent(s, "", "  ")
	path := GetConfigFilePath()
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	_ = os.WriteFile(path, data, 0644)

	// 2. Update Systemd service if it exists
	updateSystemdServicePort(newPort)

	// 3. Trigger restart in background
	go func() {
		time.Sleep(800 * time.Millisecond)
		exe, err := os.Executable()
		if err == nil {
			// In Linux, syscall.Exec replaces the process image in-place
			_ = syscall.Exec(exe, []string{exe, "-port", fmt.Sprintf("%d", newPort)}, os.Environ())
		}
		// Fallback
		os.Exit(0)
	}()

	return nil
}

func updateSystemdServicePort(port int) {
	servicePaths := []string{
		"/etc/systemd/system/easypanel.service",
		"/etc/systemd/system/finalpanel.service",
		"easypanel.service",
	}

	re := regexp.MustCompile(`-port\s+\d+`)
	for _, p := range servicePaths {
		if content, err := os.ReadFile(p); err == nil {
			newContent := re.ReplaceAll(content, []byte(fmt.Sprintf("-port %d", port)))
			_ = os.WriteFile(p, newContent, 0644)
			_ = exec.Command("systemctl", "daemon-reload").Run()
		}
	}
}
