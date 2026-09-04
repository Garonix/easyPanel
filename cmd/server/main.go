package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"easypanel/internal/api"
	"easypanel/internal/auth"
	"easypanel/internal/config"
	"easypanel/web"

	"github.com/gin-gonic/gin"
)

func main() {
	flagPort := flag.Int("port", 9999, "Web server port")
	flagAuth := flag.String("auth", "", "Auth credentials in format username:password")
	flagPassword := flag.String("password", "", "Admin password (username defaults to admin)")
	host := flag.String("host", "0.0.0.0", "Web server bind address (0.0.0.0 for LAN access)")
	mode := flag.String("mode", "release", "Gin mode (debug or release)")
	flag.Parse()

	// Environment variable fallback
	if *flagAuth == "" {
		*flagAuth = os.Getenv("EASYPANEL_AUTH")
	}
	if *flagPassword == "" {
		*flagPassword = os.Getenv("EASYPANEL_PASSWORD")
	}

	actualPort := config.LoadConfig(*flagPort)
	auth.Init(*flagAuth, *flagPassword)

	if *mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())
	r.Use(gin.LoggerWithConfig(gin.LoggerConfig{
		SkipPaths: []string{"/api/system/stream"},
	}))

	// Register API endpoints
	api.SetupRouter(r)

	// Serve Frontend
	setupFrontend(r)

	addr := fmt.Sprintf("%s:%d", *host, actualPort)
	ips := getLocalIPs()

	log.Printf("==================================================")
	log.Printf("easyPanel 服务已就绪:")
	log.Printf("本机访问: http://127.0.0.1:%d", actualPort)
	for _, ip := range ips {
		log.Printf("局域网访问: http://%s:%d", ip, actualPort)
	}
	if auth.DefaultManager.IsEnabled() {
		log.Printf("安全保护: 已开启 (管理员账号: %s)", auth.DefaultManager.GetUsername())
	} else {
		log.Printf("安全保护: 未开启 (如需保护请在设置中设置密码或启动参数指定 -password)")
	}
	log.Printf("==================================================")

	if err := r.Run(addr); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

func getLocalIPs() []string {
	var ips []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ips
	}
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
			if ipNet.IP.To4() != nil {
				ipStr := ipNet.IP.String()
				// Filter out docker bridge network default prefixes if possible, put real LAN first
				if strings.HasPrefix(ipStr, "192.168.") || strings.HasPrefix(ipStr, "10.") {
					ips = append([]string{ipStr}, ips...)
				} else if !strings.HasPrefix(ipStr, "172.17.") && !strings.HasPrefix(ipStr, "172.18.") {
					ips = append(ips, ipStr)
				}
			}
		}
	}
	return ips
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func setupFrontend(r *gin.Engine) {
	distFS, err := fs.Sub(web.DistFS, "dist")
	if err != nil {
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.JSON(http.StatusNotFound, gin.H{"error": "API route not found"})
				return
			}
			c.String(http.StatusOK, "easyPanel: Frontend dist not available.")
		})
		return
	}

	fileServer := http.FileServer(http.FS(distFS))

	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "API route not found"})
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if cleanPath == "index.html" {
			c.Writer.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			c.Writer.Header().Set("Pragma", "no-cache")
			c.Writer.Header().Set("Expires", "0")
		}

		if f, err := distFS.Open(cleanPath); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(c.Writer, c.Request)
			return
		}

		// SPA Fallback to index.html
		if indexFile, err := distFS.Open("index.html"); err == nil {
			_ = indexFile.Close()
			c.Writer.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			c.Writer.Header().Set("Pragma", "no-cache")
			c.Writer.Header().Set("Expires", "0")
			c.Request.URL.Path = "/"
			fileServer.ServeHTTP(c.Writer, c.Request)
			return
		}

		c.String(http.StatusOK, "easyPanel API is running.")
	})
}
