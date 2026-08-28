package collector

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ProbeResult struct {
	IsWeb       bool
	ServiceType string // "web", "api", "db", "proxy", "tcp", "udp"
	Timestamp   time.Time
}

var (
	probeCache sync.Map
	probeClient = &http.Client{
		Timeout: 350 * time.Millisecond,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 2 {
				return http.ErrUseLastResponse
			}
			return nil
		},
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: (&net.Dialer{
				Timeout: 200 * time.Millisecond,
			}).DialContext,
		},
	}
)

// ProbePortService performs quick, cached detection of whether a port hosts a WebUI, HTTP API, DB, or raw TCP/UDP.
func ProbePortService(port uint32, proto string, hint string) (bool, string) {
	if port == 0 {
		return false, "tcp"
	}
	if strings.HasPrefix(proto, "udp") {
		return false, "udp"
	}

	// 1. Check TTL cache (60 seconds)
	if val, ok := probeCache.Load(port); ok {
		res := val.(ProbeResult)
		if time.Since(res.Timestamp) < 60*time.Second {
			return res.IsWeb, res.ServiceType
		}
	}

	hintLower := strings.ToLower(hint)

	// 2. Known database/proxy/system ports
	switch port {
	case 3306, 33060, 5432, 6379, 27017, 1433, 9042, 5672:
		res := ProbeResult{IsWeb: false, ServiceType: "db", Timestamp: time.Now()}
		probeCache.Store(port, res)
		return false, "db"
	case 15672: // RabbitMQ management UI
		res := ProbeResult{IsWeb: true, ServiceType: "web", Timestamp: time.Now()}
		probeCache.Store(port, res)
		return true, "web"
	case 21, 22, 23, 25, 53, 1080, 1194, 51820:
		res := ProbeResult{IsWeb: false, ServiceType: "tcp", Timestamp: time.Now()}
		probeCache.Store(port, res)
		return false, "tcp"
	case 7890, 7891, 8118:
		res := ProbeResult{IsWeb: false, ServiceType: "proxy", Timestamp: time.Now()}
		probeCache.Store(port, res)
		return false, "proxy"
	}

	if strings.Contains(hintLower, "mysql") || strings.Contains(hintLower, "postgres") || strings.Contains(hintLower, "redis") || strings.Contains(hintLower, "mongo") || strings.Contains(hintLower, "mariadb") {
		res := ProbeResult{IsWeb: false, ServiceType: "db", Timestamp: time.Now()}
		probeCache.Store(port, res)
		return false, "db"
	}

	// 3. Active probe via HTTP
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return false, "tcp"
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (FinalPanel-ServiceProbe/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json,*/*")

	resp, err := probeClient.Do(req)
	if err != nil {
		// Try fallback heuristics for well known web ports if connection refused (e.g. offline compose)
		if port == 80 || port == 443 || port == 3000 || port == 5000 || port == 8000 || port == 8080 || port == 8081 || port == 8088 || port == 8083 || port == 8648 || port == 8810 || port == 8890 || port == 9000 || port == 9001 || port == 9999 {
			return true, "web"
		}
		res := ProbeResult{IsWeb: false, ServiceType: "tcp", Timestamp: time.Now()}
		probeCache.Store(port, res)
		return false, "tcp"
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	isWeb := false
	serviceType := "api"

	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml") {
		isWeb = true
		serviceType = "web"
	} else if strings.Contains(ct, "json") || strings.Contains(ct, "xml") || strings.Contains(ct, "text/plain") || (resp.StatusCode >= 200 && resp.StatusCode < 500) {
		// Common UI ports
		if port == 80 || port == 443 || port == 3000 || port == 5000 || port == 8000 || port == 8080 || port == 8081 || port == 8088 || port == 8083 || port == 8648 || port == 8810 || port == 8890 || port == 9000 || port == 9001 || port == 9999 {
			isWeb = true
			serviceType = "web"
		} else {
			isWeb = true
			serviceType = "api"
		}
	} else {
		isWeb = true
		serviceType = "api"
	}

	res := ProbeResult{IsWeb: isWeb, ServiceType: serviceType, Timestamp: time.Now()}
	probeCache.Store(port, res)
	return isWeb, serviceType
}
