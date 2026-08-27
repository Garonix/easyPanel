package collector

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v3/process"
)

type ProcessDetail struct {
	PID           int32    `json:"pid"`
	PPID          int32    `json:"ppid"`
	Name          string   `json:"name"`
	Username      string   `json:"username"`
	Status        string   `json:"status"`
	CPUPercent    float64  `json:"cpuPercent"`
	MemoryMB      float64  `json:"memoryMb"`
	MemoryPercent float32  `json:"memoryPercent"`
	Cmdline       string   `json:"cmdline"`
	CreateTime    int64    `json:"createTime"`
	Ports         []uint32 `json:"ports,omitempty"`
	Cwd           string   `json:"cwd,omitempty"`
	Exe           string   `json:"exe,omitempty"`
	NumThreads    int32    `json:"numThreads,omitempty"`
}

func GetProcessList(sortBy string, limit int) ([]ProcessDetail, error) {
	pids, err := process.Pids()
	if err != nil {
		return nil, err
	}

	// Pre-fetch listening ports mapping: PID -> []Port
	portsMap := make(map[int32][]uint32)
	if allPorts, err := GetListeningPorts(); err == nil {
		for _, p := range allPorts {
			if p.PID > 0 {
				portsMap[p.PID] = append(portsMap[p.PID], p.Port)
			}
		}
	}

	var list []ProcessDetail
	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		p, err := process.NewProcess(pid)
		if err != nil {
			continue
		}

		name, _ := p.Name()
		if name == "" {
			continue
		}

		ppid, _ := p.Ppid()
		username, _ := p.Username()
		statusList, _ := p.Status()
		status := ""
		if len(statusList) > 0 {
			status = statusList[0]
		}

		cpuPercent, _ := p.CPUPercent()
		memPercent, _ := p.MemoryPercent()
		var memMB float64
		if memInfo, err := p.MemoryInfo(); err == nil && memInfo != nil {
			memMB = float64(memInfo.RSS) / 1024 / 1024
		}

		cmdline, _ := p.Cmdline()
		createTime, _ := p.CreateTime()

		list = append(list, ProcessDetail{
			PID:           pid,
			PPID:          ppid,
			Name:          name,
			Username:      username,
			Status:        status,
			CPUPercent:    cpuPercent,
			MemoryMB:      memMB,
			MemoryPercent: memPercent,
			Cmdline:       cmdline,
			CreateTime:    createTime,
			Ports:         portsMap[pid],
		})
	}

	// Sort list
	switch strings.ToLower(sortBy) {
	case "cpu":
		sort.Slice(list, func(i, j int) bool {
			return list[i].CPUPercent > list[j].CPUPercent
		})
	case "mem", "memory":
		sort.Slice(list, func(i, j int) bool {
			return list[i].MemoryMB > list[j].MemoryMB
		})
	case "pid":
		sort.Slice(list, func(i, j int) bool {
			return list[i].PID < list[j].PID
		})
	default:
		// Default sort by memory
		sort.Slice(list, func(i, j int) bool {
			return list[i].MemoryMB > list[j].MemoryMB
		})
	}

	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}

	return list, nil
}

func GetProcessInspect(pid int32) (*ProcessDetail, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return nil, fmt.Errorf("process with PID %d not found", pid)
	}

	name, _ := p.Name()
	ppid, _ := p.Ppid()
	username, _ := p.Username()
	statusList, _ := p.Status()
	status := ""
	if len(statusList) > 0 {
		status = statusList[0]
	}

	cpuPercent, _ := p.CPUPercent()
	memPercent, _ := p.MemoryPercent()
	var memMB float64
	if memInfo, err := p.MemoryInfo(); err == nil && memInfo != nil {
		memMB = float64(memInfo.RSS) / 1024 / 1024
	}

	cmdline, _ := p.Cmdline()
	createTime, _ := p.CreateTime()
	cwd, _ := p.Cwd()
	exe, _ := p.Exe()
	threads, _ := p.NumThreads()

	// Ports
	var boundPorts []uint32
	if allPorts, err := GetListeningPorts(); err == nil {
		for _, portInfo := range allPorts {
			if portInfo.PID == pid {
				boundPorts = append(boundPorts, portInfo.Port)
			}
		}
	}

	return &ProcessDetail{
		PID:           pid,
		PPID:          ppid,
		Name:          name,
		Username:      username,
		Status:        status,
		CPUPercent:    cpuPercent,
		MemoryMB:      memMB,
		MemoryPercent: memPercent,
		Cmdline:       cmdline,
		CreateTime:    createTime,
		Ports:         boundPorts,
		Cwd:           cwd,
		Exe:           exe,
		NumThreads:    threads,
	}, nil
}

// Convert create time (ms timestamp) to human readable uptime
func FormatProcessUptime(createTime int64) string {
	if createTime <= 0 {
		return "-"
	}
	started := time.UnixMilli(createTime)
	d := time.Since(started)
	if d < time.Minute {
		return "< 1m"
	}
	if d < time.Hour {
		return strings.TrimSuffix(d.Truncate(time.Minute).String(), "0s")
	}
	return strings.TrimSuffix(d.Truncate(time.Minute).String(), "0s")
}
