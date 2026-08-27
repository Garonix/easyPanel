package collector

import (
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/load"
	"github.com/shirou/gopsutil/v3/mem"
	netUtil "github.com/shirou/gopsutil/v3/net"
)

type HostInfo struct {
	Hostname        string  `json:"hostname"`
	OS              string  `json:"os"`
	Platform        string  `json:"platform"`
	PlatformVersion string  `json:"platformVersion"`
	KernelVersion   string  `json:"kernelVersion"`
	Uptime          uint64  `json:"uptime"`
	CPUCores        int     `json:"cpuCores"`
	CPUModel        string  `json:"cpuModel"`
	Load1           float64 `json:"load1"`
	Load5           float64 `json:"load5"`
	Load15          float64 `json:"load15"`
}

type CPUStats struct {
	TotalPercent float64   `json:"totalPercent"`
	CoresPercent []float64 `json:"coresPercent"`
}

type MemStats struct {
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Available   uint64  `json:"available"`
	UsedPercent float64 `json:"usedPercent"`
	SwapTotal   uint64  `json:"swapTotal"`
	SwapUsed    uint64  `json:"swapUsed"`
	SwapPercent float64 `json:"swapPercent"`
}

type DiskStats struct {
	Path        string  `json:"path"`
	Device      string  `json:"device"`
	FSType      string  `json:"fsType"`
	Total       uint64  `json:"total"`
	Free        uint64  `json:"free"`
	Used        uint64  `json:"used"`
	UsedPercent float64 `json:"usedPercent"`
}

type NetStats struct {
	BytesRecv uint64  `json:"bytesRecv"`
	BytesSent uint64  `json:"bytesSent"`
	RateRecv  float64 `json:"rateRecv"` // Bytes per second
	RateSent  float64 `json:"rateSent"` // Bytes per second
}

type SystemOverview struct {
	Host      HostInfo    `json:"host"`
	CPU       CPUStats    `json:"cpu"`
	Memory    MemStats    `json:"memory"`
	Disks     []DiskStats `json:"disks"`
	Network   NetStats    `json:"network"`
	Timestamp int64       `json:"timestamp"`
}

type SystemCollector struct {
	mu           sync.Mutex
	lastNetRecv  uint64
	lastNetSent  uint64
	lastNetTime  time.Time
	lastRateRecv float64
	lastRateSent float64
}

var defaultCollector = &SystemCollector{
	lastNetTime: time.Now(),
}

func GetSystemOverview() (*SystemOverview, error) {
	return defaultCollector.Collect()
}

func (c *SystemCollector) Collect() (*SystemOverview, error) {
	now := time.Now()

	// Host Info
	hInfo, err := host.Info()
	var h HostInfo
	if err == nil {
		h.Hostname = hInfo.Hostname
		h.OS = hInfo.OS
		h.Platform = hInfo.Platform
		h.PlatformVersion = hInfo.PlatformVersion
		h.KernelVersion = hInfo.KernelVersion
		h.Uptime = hInfo.Uptime
	}

	cpuInfos, err := cpu.Info()
	if err == nil && len(cpuInfos) > 0 {
		h.CPUModel = cpuInfos[0].ModelName
		h.CPUCores = len(cpuInfos)
	}

	loadStat, err := load.Avg()
	if err == nil {
		h.Load1 = loadStat.Load1
		h.Load5 = loadStat.Load5
		h.Load15 = loadStat.Load15
	}

	// CPU percent
	var cpuStats CPUStats
	totalP, err := cpu.Percent(0, false)
	if err == nil && len(totalP) > 0 {
		cpuStats.TotalPercent = totalP[0]
	}
	coresP, err := cpu.Percent(0, true)
	if err == nil {
		cpuStats.CoresPercent = coresP
	}

	// Memory
	var memStats MemStats
	vMem, err := mem.VirtualMemory()
	if err == nil {
		memStats.Total = vMem.Total
		memStats.Used = vMem.Used
		memStats.Available = vMem.Available
		memStats.UsedPercent = vMem.UsedPercent
	}
	sMem, err := mem.SwapMemory()
	if err == nil {
		memStats.SwapTotal = sMem.Total
		memStats.SwapUsed = sMem.Used
		memStats.SwapPercent = sMem.UsedPercent
	}

	// Disks
	var diskStatsList []DiskStats
	partitions, err := disk.Partitions(false)
	if err == nil {
		seen := make(map[string]bool)
		for _, part := range partitions {
			// Filter common virtual filesystems
			if part.Fstype == "squashfs" || part.Fstype == "iso9660" || seen[part.Mountpoint] {
				continue
			}
			seen[part.Mountpoint] = true
			usage, err := disk.Usage(part.Mountpoint)
			if err == nil && usage.Total > 0 {
				diskStatsList = append(diskStatsList, DiskStats{
					Path:        part.Mountpoint,
					Device:      part.Device,
					FSType:      part.Fstype,
					Total:       usage.Total,
					Free:        usage.Free,
					Used:        usage.Used,
					UsedPercent: usage.UsedPercent,
				})
			}
		}
	}

	// Network
	c.mu.Lock()
	netIOCounters, err := netUtil.IOCounters(false)
	var netStats NetStats
	if err == nil && len(netIOCounters) > 0 {
		currentRecv := netIOCounters[0].BytesRecv
		currentSent := netIOCounters[0].BytesSent
		netStats.BytesRecv = currentRecv
		netStats.BytesSent = currentSent

		elapsed := now.Sub(c.lastNetTime).Seconds()
		if elapsed > 0 && c.lastNetRecv > 0 {
			if currentRecv >= c.lastNetRecv {
				c.lastRateRecv = float64(currentRecv-c.lastNetRecv) / elapsed
			}
			if currentSent >= c.lastNetSent {
				c.lastRateSent = float64(currentSent-c.lastNetSent) / elapsed
			}
		}
		c.lastNetRecv = currentRecv
		c.lastNetSent = currentSent
		c.lastNetTime = now
		netStats.RateRecv = c.lastRateRecv
		netStats.RateSent = c.lastRateSent
	}
	c.mu.Unlock()

	return &SystemOverview{
		Host:      h,
		CPU:       cpuStats,
		Memory:    memStats,
		Disks:     diskStatsList,
		Network:   netStats,
		Timestamp: now.UnixMilli(),
	}, nil
}
