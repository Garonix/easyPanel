package collector

import (
	"strings"
)

// ProbePortService determines the service nature of a listening port purely based on
// protocol, well-known port registries, and process/container context (Zero Network I/O, 0ms latency).
func ProbePortService(port uint32, proto string, hint string) (bool, string) {
	if port == 0 {
		return false, "tcp"
	}

	protoLower := strings.ToLower(proto)
	if strings.HasPrefix(protoLower, "udp") {
		return false, "udp"
	}

	hintLower := strings.ToLower(hint)

	// 1. Explicit Offline Stack / unstarted container indicator
	if strings.Contains(hintLower, "offline") {
		return false, "offline"
	}

	// 2. Binary Database Protocols (MySQL, Redis, PostgreSQL, Mongo, MSSQL, Oracle, RabbitMQ AMQP, Cassandra, etc.)
	switch port {
	case 3306, 33060, 5432, 6379, 6380, 27017, 27018, 1433, 1521, 9042, 5672:
		return false, "db"
	case 15672: // RabbitMQ Management WebUI
		return true, "web"
	}

	if strings.Contains(hintLower, "mysql") ||
		strings.Contains(hintLower, "mariadb") ||
		strings.Contains(hintLower, "postgres") ||
		strings.Contains(hintLower, "redis") ||
		strings.Contains(hintLower, "mongo") ||
		strings.Contains(hintLower, "clickhouse") ||
		strings.Contains(hintLower, "cassandra") {
		return false, "db"
	}

	// 3. Raw Network / Infrastructure / Tunnel / Proxy Protocols
	switch port {
	case 21, 22, 23, 25, 53, 110, 143, 993, 995, 1080, 1194, 51820, 11451:
		return false, "tcp"
	case 7890, 7891, 8118, 10808, 10809:
		return false, "proxy"
	}

	if strings.Contains(hintLower, "sshd") ||
		strings.Contains(hintLower, "wireguard") ||
		strings.Contains(hintLower, "dnsmasq") ||
		strings.Contains(hintLower, "named") ||
		strings.Contains(hintLower, "shadowsocks") ||
		strings.Contains(hintLower, "v2ray") ||
		strings.Contains(hintLower, "xray") {
		return false, "tcp"
	}

	// 4. All other exposed TCP listening ports are Application/Web/API services
	// User can directly click and open in browser (http://<ip>:<port>)
	return true, "web"
}
