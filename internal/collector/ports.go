package collector

import (
	"fmt"
	"os"
	"sort"
	"syscall"

	netUtil "github.com/shirou/gopsutil/v3/net"
	"github.com/shirou/gopsutil/v3/process"
)

type PortInfo struct {
	Protocol    string  `json:"protocol"` // tcp, tcp6, udp, udp6
	LocalIP     string  `json:"localIp"`
	Port        uint32  `json:"port"`
	PID         int32   `json:"pid"`
	ProcessName string  `json:"processName"`
	Cmdline     string  `json:"cmdline"`
	Username    string  `json:"username"`
	MemoryMB    float64 `json:"memoryMb"`
	CPUPercent  float64 `json:"cpuPercent"`
	IsWeb       bool    `json:"isWeb"`
	ServiceType string  `json:"serviceType"` // "web", "api", "db", "proxy", "tcp", "udp"
}

func GetListeningPorts() ([]PortInfo, error) {
	// Get all listening connections
	conns, err := netUtil.Connections("all")
	if err != nil {
		return nil, err
	}

	procCache := make(map[int32]*process.Process)
	var ports []PortInfo
	seen := make(map[string]bool)

	for _, conn := range conns {
		isListening := false
		proto := "tcp"

		if conn.Type == syscall.SOCK_STREAM {
			if conn.Status == "LISTEN" {
				isListening = true
				if conn.Family == syscall.AF_INET6 {
					proto = "tcp6"
				} else {
					proto = "tcp"
				}
			}
		} else if conn.Type == syscall.SOCK_DGRAM {
			// UDP is connectionless; treat 0.0.0.0 / bound addresses as listening
			isListening = true
			if conn.Family == syscall.AF_INET6 {
				proto = "udp6"
			} else {
				proto = "udp"
			}
		}

		if !isListening || conn.Laddr.Port == 0 {
			continue
		}

		key := fmt.Sprintf("%s:%s:%d", proto, conn.Laddr.IP, conn.Laddr.Port)
		if seen[key] {
			continue
		}
		seen[key] = true

		pInfo := PortInfo{
			Protocol: proto,
			LocalIP:  conn.Laddr.IP,
			Port:     conn.Laddr.Port,
			PID:      conn.Pid,
		}

		if conn.Pid > 0 {
			proc, ok := procCache[conn.Pid]
			if !ok {
				proc, _ = process.NewProcess(conn.Pid)
				procCache[conn.Pid] = proc
			}

			if proc != nil {
				if name, err := proc.Name(); err == nil {
					pInfo.ProcessName = name
				}
				if cmd, err := proc.Cmdline(); err == nil {
					pInfo.Cmdline = cmd
				}
				if user, err := proc.Username(); err == nil {
					pInfo.Username = user
				}
				if memInfo, err := proc.MemoryInfo(); err == nil && memInfo != nil {
					pInfo.MemoryMB = float64(memInfo.RSS) / 1024 / 1024
				}
				if cpuP, err := proc.CPUPercent(); err == nil {
					pInfo.CPUPercent = cpuP
				}
			}
		}

		pInfo.IsWeb, pInfo.ServiceType = ProbePortService(conn.Laddr.Port, proto, pInfo.ProcessName+" "+pInfo.Cmdline)

		ports = append(ports, pInfo)
	}

	// Sort by Port ascending
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].Port == ports[j].Port {
			return ports[i].Protocol < ports[j].Protocol
		}
		return ports[i].Port < ports[j].Port
	})

	return ports, nil
}

type OccupiedPortItem struct {
	Port        uint32 `json:"port"`
	Protocol    string `json:"protocol"`
	ProcessName string `json:"processName"`
	PID         int32  `json:"pid"`
}

type AvailablePortResult struct {
	Start           uint32             `json:"start"`
	End             uint32             `json:"end"`
	RecommendedPort uint32             `json:"recommendedPort"`
	Occupied        []OccupiedPortItem `json:"occupied"`
	TotalScanned    int                `json:"totalScanned"`
	TotalOccupied   int                `json:"totalOccupied"`
	TotalAvailable  int                `json:"totalAvailable"`
}

// FindAvailablePort scans a given port range (e.g. 9000~9100) and returns the smallest free port
func FindAvailablePort(start, end uint32) (*AvailablePortResult, error) {
	if start == 0 {
		start = 9000
	}
	if end == 0 || end < start {
		end = start + 100
	}
	if end > 65535 {
		end = 65535
	}
	if end-start > 1000 {
		end = start + 1000 // Cap search range
	}

	allPorts, err := GetListeningPorts()
	if err != nil {
		return nil, err
	}

	occupiedMap := make(map[uint32]PortInfo)
	for _, p := range allPorts {
		occupiedMap[p.Port] = p
	}

	var occupiedList []OccupiedPortItem
	var recommended uint32 = 0

	for p := start; p <= end; p++ {
		if info, isOccupied := occupiedMap[p]; isOccupied {
			occupiedList = append(occupiedList, OccupiedPortItem{
				Port:        p,
				Protocol:    info.Protocol,
				ProcessName: info.ProcessName,
				PID:         info.PID,
			})
		} else {
			if recommended == 0 {
				recommended = p
			}
		}
	}

	totalScanned := int(end - start + 1)
	totalOccupied := len(occupiedList)
	totalAvailable := totalScanned - totalOccupied

	return &AvailablePortResult{
		Start:           start,
		End:             end,
		RecommendedPort: recommended,
		Occupied:        occupiedList,
		TotalScanned:    totalScanned,
		TotalOccupied:   totalOccupied,
		TotalAvailable:  totalAvailable,
	}, nil
}

func KillProcess(pid int32, force bool) error {
	if pid <= 1 {
		return fmt.Errorf("refusing to kill system root process (PID %d)", pid)
	}

	p, err := os.FindProcess(int(pid))
	if err != nil {
		return err
	}

	if force {
		return p.Signal(syscall.SIGKILL)
	}
	return p.Signal(syscall.SIGTERM)
}
