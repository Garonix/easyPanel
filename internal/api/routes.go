package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"easypanel/internal/auth"
	"easypanel/internal/collector"
	"easypanel/internal/config"
	"easypanel/internal/devenv"
	"easypanel/internal/docker"
	"easypanel/internal/filemanager"
	"easypanel/internal/terminal"

	"github.com/gin-gonic/gin"
)

func SetupRouter(r *gin.Engine) {
	api := r.Group("/api")
	api.Use(auth.AuthMiddleware())
	{
		// Auth
		api.GET("/auth/status", handleAuthStatus)
		api.POST("/auth/login", handleAuthLogin)
		api.POST("/auth/logout", handleAuthLogout)
		api.POST("/auth/password", handleUpdatePassword)
		api.POST("/auth/toggle", handleToggleAuth)

		// System
		api.GET("/system/overview", handleSystemOverview)
		api.GET("/system/stats", handleSystemOverview)
		api.GET("/system/stream", handleSystemStream)
		api.GET("/system/settings", handleGetSettings)
		api.GET("/system/settings/check-port", handleCheckPort)
		api.POST("/system/settings/port", handleUpdatePort)

		// Ports
		api.GET("/ports", handleGetPorts)
		api.GET("/ports/find-available", handleFindAvailablePort)

		// Process
		api.GET("/processes", handleGetProcesses)
		api.GET("/process/inspect", handleInspectProcess)
		api.POST("/process/kill", handleKillProcess)

		// Docker
		api.GET("/docker/overview", handleDockerOverview)
		api.POST("/docker/container/action", handleContainerAction)
		api.POST("/docker/stack/action", handleStackAction)
		api.GET("/docker/container/logs", handleContainerLogs)
		api.GET("/docker/container/exec/ws", terminal.HandleContainerExec)
		api.GET("/docker/scan-paths", handleGetDockerScanPaths)
		api.POST("/docker/scan-paths", handleSetDockerScanPaths)
		api.GET("/docker/images", handleDockerImages)
		api.DELETE("/docker/image", handleDockerImageDelete)
		api.POST("/docker/image/pull", handleDockerImagePull)
		api.POST("/docker/images/prune", handleDockerImagesPrune)
		api.GET("/docker/volumes", handleDockerVolumes)
		api.DELETE("/docker/volume", handleDockerVolumeDelete)
		api.POST("/docker/volumes/prune", handleDockerVolumesPrune)
		api.GET("/docker/networks", handleDockerNetworks)
		api.DELETE("/docker/network", handleDockerNetworkDelete)
		api.POST("/docker/networks/prune", handleDockerNetworksPrune)
		api.GET("/docker/disk-usage", handleDockerDiskUsage)
		api.POST("/docker/system/prune", handleDockerSystemPrune)

		// File Manager
		api.GET("/files/list", handleListFiles)
		api.GET("/files/read", handleReadFile)
		api.GET("/files/raw", handleRawFile)
		api.GET("/files/archive/inspect", handleInspectArchive)
		api.POST("/files/save", handleSaveFile)
		api.POST("/files/create", handleCreateFile)
		api.POST("/files/rename", handleRenameFile)
		api.POST("/files/delete", handleDeleteFile)
		api.POST("/files/chmod", handleChmodFile)
		api.POST("/files/chown", handleChownFile)
		api.POST("/files/upload", handleUploadFile)

		// DevEnv & Package Hub
		api.GET("/devenv/runtimes", handleDevEnvRuntimes)
		api.GET("/devenv/ecosystem", handleDevEnvEcosystem)
		api.GET("/devenv/overview", handleDevEnvOverview)
		api.GET("/devenv/cache/packages", handleDevEnvInspectCachePackages)
		api.POST("/devenv/cache/package/delete", handleDevEnvDeleteCachedPackage)
		api.POST("/devenv/clean", handleDevEnvClean)
		api.POST("/devenv/version/remove", handleDevEnvRemoveVersion)
		api.POST("/devenv/version/use", handleDevEnvUseVersion)
		api.POST("/devenv/package/action", handleDevEnvPackageAction)
		api.GET("/devenv/registries", handleDevEnvRegistries)
		api.POST("/devenv/registry/set", handleDevEnvSetRegistry)
		api.POST("/devenv/registry/test", handleDevEnvTestRegistry)
		api.GET("/devenv/version/meta", handleDevEnvVersionMeta)
		api.POST("/devenv/version/install", handleDevEnvInstallVersion)
		api.POST("/devenv/toolchain/bootstrap", handleDevEnvBootstrapToolchain)

		// Terminal
		api.GET("/terminal/ws", terminal.HandleHostTerminal)
	}
}

func handleDevEnvRuntimes(c *gin.Context) {
	runtimes := devenv.DefaultManager.GetFastRuntimes()
	c.JSON(http.StatusOK, gin.H{"runtimes": runtimes, "total": len(runtimes)})
}

func handleDevEnvEcosystem(c *gin.Context) {
	id := c.Query("id")
	if id == "" {
		id = "nodejs"
	}
	forceRefresh := c.Query("refresh") == "true" || c.Query("refresh") == "1"
	detail, err := devenv.DefaultManager.GetEcosystemDetail(id, forceRefresh)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, detail)
}

func handleDevEnvInspectCachePackages(c *gin.Context) {
	cacheID := c.Query("id")
	if cacheID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供缓存 ID"})
		return
	}
	result, err := devenv.DefaultManager.InspectCachePackages(cacheID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func handleDevEnvDeleteCachedPackage(c *gin.Context) {
	var req struct {
		CacheID string `json:"cacheId"`
		Path    string `json:"path"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.CacheID == "" || req.Path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供缓存 ID 与目标路径"})
		return
	}

	if err := devenv.DefaultManager.DeleteCachedPackage(req.CacheID, req.Path); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "已成功删除指定包体缓存"})
}

func handleDevEnvOverview(c *gin.Context) {
	forceRefresh := c.Query("refresh") == "true" || c.Query("refresh") == "1"
	overview, err := devenv.DefaultManager.GetOverview(forceRefresh)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, overview)
}

func handleDevEnvClean(c *gin.Context) {
	var req struct {
		Targets []string `json:"targets"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Targets) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供待清理的缓存目标 IDs"})
		return
	}

	results, logs, err := devenv.DefaultManager.CleanCaches(req.Targets)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("已成功清理 %d 项包体与构建缓存", len(req.Targets)),
		"results": results,
		"logs":    logs,
	})
}

func handleDevEnvRemoveVersion(c *gin.Context) {
	var req struct {
		Category string `json:"category"`
		Version  string `json:"version"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Category == "" || req.Version == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供生态分类与版本名"})
		return
	}

	if err := devenv.DefaultManager.RemoveVersion(req.Category, req.Version); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("已成功卸载版本 %s", req.Version)})
}

func handleDevEnvUseVersion(c *gin.Context) {
	var req struct {
		Category string `json:"category"`
		Version  string `json:"version"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Category == "" || req.Version == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供生态分类与版本名"})
		return
	}

	if err := devenv.DefaultManager.UseVersion(req.Category, req.Version); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("已成功切换 %s 默认版本为 %s", req.Category, req.Version)})
}

func handleDevEnvPackageAction(c *gin.Context) {
	var req struct {
		Manager string `json:"manager"`
		Action  string `json:"action"`
		Name    string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Manager == "" || req.Action == "" || req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供包管理器、操作类型与包名"})
		return
	}

	output, err := devenv.DefaultManager.ActionPackage(req.Manager, req.Action, req.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error(), "output": output})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("操作成功: %s %s", req.Action, req.Name), "output": output})
}

func handleDevEnvRegistries(c *gin.Context) {
	regs := devenv.DefaultManager.GetAllRegistries()
	c.JSON(http.StatusOK, regs)
}

func handleDevEnvSetRegistry(c *gin.Context) {
	var req struct {
		Category string `json:"category"`
		URL      string `json:"url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Category == "" || req.URL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供生态类型与镜像源地址"})
		return
	}

	if err := devenv.DefaultManager.SetRegistry(req.Category, req.URL); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  fmt.Sprintf("已成功切换 %s 镜像源", req.Category),
		"category": req.Category,
		"url":      req.URL,
	})
}

func handleDevEnvTestRegistry(c *gin.Context) {
	var req struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.URL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供需要测速的镜像源地址"})
		return
	}

	latency, ok, err := devenv.TestRegistryLatency(req.URL)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"latencyMs": -1, "reachable": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"latencyMs": latency, "reachable": ok})
}

func handleSystemOverview(c *gin.Context) {
	overview, err := collector.GetSystemOverview()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, overview)
}

// SSE stream for real-time hardware metrics
func handleSystemStream(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Transfer-Encoding", "chunked")

	c.Writer.Flush()

	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	// Send initial immediate tick
	if overview, err := collector.GetSystemOverview(); err == nil {
		data, _ := json.Marshal(overview)
		fmt.Fprintf(c.Writer, "data: %s\n\n", data)
		c.Writer.Flush()
	}

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
			overview, err := collector.GetSystemOverview()
			if err != nil {
				continue
			}
			data, err := json.Marshal(overview)
			if err != nil {
				continue
			}
			_, writeErr := fmt.Fprintf(c.Writer, "data: %s\n\n", data)
			if writeErr != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}

func handleGetPorts(c *gin.Context) {
	ports, err := collector.GetListeningPorts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ports": ports, "total": len(ports)})
}

func handleFindAvailablePort(c *gin.Context) {
	startStr := c.DefaultQuery("start", "9000")
	endStr := c.DefaultQuery("end", "9100")

	startVal, _ := strconv.Atoi(startStr)
	endVal, _ := strconv.Atoi(endStr)

	if startVal <= 0 {
		startVal = 9000
	}
	if endVal <= 0 || endVal < startVal {
		endVal = startVal + 100
	}

	result, err := collector.FindAvailablePort(uint32(startVal), uint32(endVal))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func handleGetProcesses(c *gin.Context) {
	sortBy := c.DefaultQuery("sort", "mem")
	limitStr := c.DefaultQuery("limit", "50")
	limit, _ := strconv.Atoi(limitStr)
	if limit <= 0 {
		limit = 50
	}

	list, err := collector.GetProcessList(sortBy, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"processes": list, "total": len(list)})
}

func handleInspectProcess(c *gin.Context) {
	pidStr := c.Query("pid")
	pid, err := strconv.Atoi(pidStr)
	if err != nil || pid <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid PID"})
		return
	}

	detail, err := collector.GetProcessInspect(int32(pid))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, detail)
}

type KillRequest struct {
	PID   int32 `json:"pid" binding:"required"`
	Force bool  `json:"force"`
}

func handleKillProcess(c *gin.Context) {
	var req KillRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid PID"})
		return
	}

	err := collector.KillProcess(req.PID, req.Force)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to kill PID %d: %v", req.PID, err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("PID %d killed successfully", req.PID),
		"pid":     req.PID,
		"force":   req.Force,
	})
}

func handleDockerOverview(c *gin.Context) {
	overview, err := docker.DefaultManager.GetOverview()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, overview)
}

type ContainerActionRequest struct {
	ID     string `json:"id" binding:"required"`
	Action string `json:"action" binding:"required"` // start, stop, restart
}

func handleContainerAction(c *gin.Context) {
	var req ContainerActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	var err error
	switch req.Action {
	case "start":
		err = docker.DefaultManager.StartContainer(req.ID)
	case "stop":
		err = docker.DefaultManager.StopContainer(req.ID)
	case "restart":
		err = docker.DefaultManager.RestartContainer(req.ID)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown action (must be start, stop, restart)"})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Container %s %sed", req.ID, req.Action)})
}

type StackActionRequest struct {
	Name   string `json:"name" binding:"required"`
	Action string `json:"action" binding:"required"` // start, stop, restart
}

func handleStackAction(c *gin.Context) {
	var req StackActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	overview, err := docker.DefaultManager.GetOverview()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var targetStack *docker.ComposeStack
	normReqName := strings.ToLower(strings.TrimSpace(req.Name))
	for i := range overview.Stacks {
		if overview.Stacks[i].Name == req.Name || strings.ToLower(overview.Stacks[i].Name) == normReqName {
			targetStack = &overview.Stacks[i]
			break
		}
	}

	if targetStack == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("Stack %s not found", req.Name)})
		return
	}

	if req.Action == "up" {
		output, err := docker.DefaultManager.UpStack(targetStack.WorkingDir, targetStack.ConfigFile, targetStack.Name)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("启动上线失败: %v", err), "output": output})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Compose 栈 %s 启动上线完成", req.Name), "output": output})
		return
	}

	if req.Action == "restart" && len(targetStack.Containers) == 0 {
		output, err := docker.DefaultManager.UpStack(targetStack.WorkingDir, targetStack.ConfigFile, targetStack.Name)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("启动失败: %v", err), "output": output})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Compose 栈 %s 启动完成", req.Name), "output": output})
		return
	}

	if req.Action == "upgrade" {
		output, err := docker.DefaultManager.UpgradeStack(targetStack.WorkingDir, targetStack.ConfigFile, targetStack.Name)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("升级失败: %v", err), "output": output})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Compose 栈 %s 升级完成", req.Name), "output": output})
		return
	}

	if req.Action == "down" {
		output, err := docker.DefaultManager.DownStack(targetStack.WorkingDir, targetStack.ConfigFile, targetStack.Name)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("下线失败: %v", err), "output": output})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Compose 栈 %s 下线完成", req.Name), "output": output})
		return
	}

	if req.Action == "clear" {
		output, err := docker.DefaultManager.ClearStack(targetStack.WorkingDir, targetStack.ConfigFile, targetStack.Name)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("清除栈失败: %v", err), "output": output})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Compose 栈 %s 容器、虚拟卷及目录已彻底清除", req.Name), "output": output})
		return
	}

	var errors []string
	for _, cntr := range targetStack.Containers {
		var actionErr error
		switch req.Action {
		case "start":
			actionErr = docker.DefaultManager.StartContainer(cntr.ID)
		case "stop":
			actionErr = docker.DefaultManager.StopContainer(cntr.ID)
		case "restart":
			actionErr = docker.DefaultManager.RestartContainer(cntr.ID)
		}
		if actionErr != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", cntr.DisplayName, actionErr))
		}
	}

	if len(errors) > 0 {
		c.JSON(http.StatusPartialContent, gin.H{
			"message": "Some containers encountered errors",
			"errors":  errors,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Stack %s %sed successfully", req.Name, req.Action)})
}

func handleContainerLogs(c *gin.Context) {
	id := c.Query("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing container id"})
		return
	}
	tail := c.DefaultQuery("tail", "150")
	stream := c.DefaultQuery("stream", "false") == "true"

	reader, err := docker.DefaultManager.GetLogs(id, tail, stream)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer reader.Close()

	if stream {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")

		scanner := bufio.NewScanner(reader)
		// Strip docker multiplex header if present (8 bytes: [STREAM_TYPE, 0, 0, 0, SIZE1, SIZE2, SIZE3, SIZE4])
		for scanner.Scan() {
			select {
			case <-c.Request.Context().Done():
				return
			default:
				raw := scanner.Bytes()
				line := cleanDockerLogLine(raw)
				data, _ := json.Marshal(gin.H{"line": line})
				fmt.Fprintf(c.Writer, "data: %s\n\n", data)
				c.Writer.Flush()
			}
		}
		return
	}

	// Non-streaming snapshot
	var lines []string
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		lines = append(lines, cleanDockerLogLine(scanner.Bytes()))
	}
	c.JSON(http.StatusOK, gin.H{"lines": lines, "id": id})
}

func cleanDockerLogLine(raw []byte) string {
	if len(raw) > 8 && (raw[0] == 1 || raw[0] == 2) && raw[1] == 0 && raw[2] == 0 && raw[3] == 0 {
		return string(raw[8:])
	}
	return string(raw)
}

func handleGetDockerScanPaths(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"paths": docker.GetScanPaths()})
}

type SetScanPathsRequest struct {
	Paths []string `json:"paths" binding:"required"`
}

func handleSetDockerScanPaths(c *gin.Context) {
	var req SetScanPathsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body: paths array is required"})
		return
	}

	if err := docker.SetScanPaths(req.Paths); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "扫描路径已保存", "paths": docker.GetScanPaths()})
}

func handleDockerImages(c *gin.Context) {
	images, err := docker.DefaultManager.GetImages()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"images": images, "total": len(images)})
}

func handleDockerImageDelete(c *gin.Context) {
	id := c.Query("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing image id"})
		return
	}
	force := c.DefaultQuery("force", "false") == "true"
	if err := docker.DefaultManager.RemoveImage(id, force); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "镜像删除成功", "id": id})
}

type PullImageRequest struct {
	Image string `json:"image" binding:"required"`
}

func handleDockerImagePull(c *gin.Context) {
	var req PullImageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供镜像名称"})
		return
	}
	reader, err := docker.DefaultManager.PullImage(req.Image)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer reader.Close()

	buf := new(strings.Builder)
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		buf.WriteString(scanner.Text() + "\n")
	}
	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("镜像 %s 拉取成功", req.Image), "image": req.Image, "output": buf.String()})
}

func handleDockerImagesPrune(c *gin.Context) {
	all := c.DefaultQuery("all", "false") == "true"
	count, reclaimed, err := docker.DefaultManager.PruneImages(all)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("已清理 %d 个未使用的镜像", count), "deletedCount": count, "spaceReclaimed": reclaimed})
}

func handleDockerVolumes(c *gin.Context) {
	volumes, err := docker.DefaultManager.GetVolumes()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"volumes": volumes, "total": len(volumes)})
}

func handleDockerVolumeDelete(c *gin.Context) {
	name := c.Query("name")
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing volume name"})
		return
	}
	force := c.DefaultQuery("force", "false") == "true"
	if err := docker.DefaultManager.RemoveVolume(name, force); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "数据卷删除成功", "name": name})
}

func handleDockerVolumesPrune(c *gin.Context) {
	count, reclaimed, err := docker.DefaultManager.PruneVolumes()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("已清理 %d 个悬空卷", count), "deletedCount": count, "spaceReclaimed": reclaimed})
}

func handleDockerNetworks(c *gin.Context) {
	networks, err := docker.DefaultManager.GetNetworks()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"networks": networks, "total": len(networks)})
}

func handleDockerNetworkDelete(c *gin.Context) {
	id := c.Query("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing network id"})
		return
	}
	if err := docker.DefaultManager.RemoveNetwork(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "网络删除成功", "id": id})
}

func handleDockerNetworksPrune(c *gin.Context) {
	count, err := docker.DefaultManager.PruneNetworks()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("已清理 %d 个未使用的网络", count), "deletedCount": count})
}

func handleDockerDiskUsage(c *gin.Context) {
	du, err := docker.DefaultManager.GetDiskUsage()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, du)
}

func handleDockerSystemPrune(c *gin.Context) {
	allImages := c.DefaultQuery("all", "false") == "true"
	pruneVols := c.DefaultQuery("volumes", "false") == "true"
	result, err := docker.DefaultManager.SystemPrune(allImages, pruneVols)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Docker 系统瘦身完成", "result": result})
}

func handleAuthStatus(c *gin.Context) {
	enabled := auth.DefaultManager.IsEnabled()
	if !enabled {
		c.JSON(http.StatusOK, gin.H{
			"enabled":       false,
			"authenticated": true,
			"username":      auth.DefaultManager.GetUsername(),
		})
		return
	}

	token := extractTokenFromReq(c)
	var authenticated bool
	var username string
	if token != "" {
		if claims, err := auth.DefaultManager.VerifyToken(token); err == nil {
			authenticated = true
			username = claims.Subject
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"enabled":       true,
		"authenticated": authenticated,
		"username":      username,
	})
}

func extractTokenFromReq(c *gin.Context) string {
	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
		return strings.TrimSpace(authHeader)
	}
	if qToken := c.Query("token"); qToken != "" {
		return strings.TrimSpace(qToken)
	}
	if cookie, err := c.Cookie("easypanel_token"); err == nil {
		return strings.TrimSpace(cookie)
	}
	return ""
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password" binding:"required"`
	Remember bool   `json:"remember"`
}

func handleAuthLogin(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供访问密码"})
		return
	}

	if req.Username == "" {
		req.Username = auth.DefaultManager.GetUsername()
	}

	if !auth.DefaultManager.VerifyPassword(req.Username, req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "密码错误，请重新输入"})
		return
	}

	duration := 7 * 24 * time.Hour
	if req.Remember {
		duration = 30 * 24 * time.Hour
	}

	token, err := auth.DefaultManager.GenerateToken(req.Username, duration)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成凭据失败: " + err.Error()})
		return
	}

	maxAge := int(duration.Seconds())
	c.SetCookie("easypanel_token", token, maxAge, "/", "", false, true)

	c.JSON(http.StatusOK, gin.H{
		"token":     token,
		"username":  req.Username,
		"expiresIn": maxAge,
		"message":   "登录成功",
	})
}

func handleAuthLogout(c *gin.Context) {
	c.SetCookie("easypanel_token", "", -1, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"message": "已安全退出登录"})
}

type UpdatePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword" binding:"required"`
}

func handleUpdatePassword(c *gin.Context) {
	var req UpdatePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供新密码"})
		return
	}

	if err := auth.DefaultManager.UpdatePassword(req.OldPassword, req.NewPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Re-issue a fresh token
	username := auth.DefaultManager.GetUsername()
	token, _ := auth.DefaultManager.GenerateToken(username, 7*24*time.Hour)
	c.SetCookie("easypanel_token", token, int(7*24*3600), "/", "", false, true)

	c.JSON(http.StatusOK, gin.H{
		"message": "密码修改成功",
		"token":   token,
	})
}

type ToggleAuthRequest struct {
	Enabled  bool   `json:"enabled"`
	Password string `json:"password"`
}

func handleToggleAuth(c *gin.Context) {
	var req ToggleAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	if err := auth.DefaultManager.ToggleAuth(req.Enabled, req.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var token string
	if req.Enabled {
		username := auth.DefaultManager.GetUsername()
		token, _ = auth.DefaultManager.GenerateToken(username, 7*24*time.Hour)
		c.SetCookie("easypanel_token", token, int(7*24*3600), "/", "", false, true)
	} else {
		c.SetCookie("easypanel_token", "", -1, "/", "", false, true)
	}

	msg := "安全访问保护已开启"
	if !req.Enabled {
		msg = "安全访问保护已关闭"
	}

	c.JSON(http.StatusOK, gin.H{
		"message": msg,
		"enabled": req.Enabled,
		"token":   token,
	})
}

func handleGetSettings(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"port":        config.GetCurrentPort(),
		"authEnabled": auth.DefaultManager.IsEnabled(),
		"username":    auth.DefaultManager.GetUsername(),
	})
}

func handleCheckPort(c *gin.Context) {
	portStr := c.Query("port")
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		c.JSON(http.StatusBadRequest, gin.H{"available": false, "error": "无效的端口号 (必须在 1-65535 之间)"})
		return
	}

	if port == config.GetCurrentPort() {
		c.JSON(http.StatusOK, gin.H{"available": true, "message": "当前面板正在使用的端口"})
		return
	}

	if err := config.CheckPortAvailable(port); err != nil {
		c.JSON(http.StatusOK, gin.H{"available": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"available": true, "message": fmt.Sprintf("端口 %d 空闲可用", port)})
}

type UpdatePortRequest struct {
	Port int `json:"port" binding:"required"`
}

func handleUpdatePort(c *gin.Context) {
	var req UpdatePortRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供合法的端口号"})
		return
	}

	if req.Port <= 0 || req.Port > 65535 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "端口号必须在 1-65535 之间"})
		return
	}

	if err := config.UpdatePortAndRestart(req.Port); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": fmt.Sprintf("端口已成功更新为 %d，服务正在重启...", req.Port),
		"port":    req.Port,
	})
}

// File Manager Handlers

func handleListFiles(c *gin.Context) {
	path := c.DefaultQuery("path", "/")
	items, err := filemanager.ListDirectory(path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"path":  filemanager.CleanPath(path),
		"items": items,
	})
}

func handleReadFile(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定文件路径"})
		return
	}

	content, size, err := filemanager.ReadFile(path)
	if err != nil {
		if strings.HasPrefix(err.Error(), "FILE_TOO_LARGE:") {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error":   "FILE_TOO_LARGE",
				"size":    size,
				"message": fmt.Sprintf("文件过大 (%.2f MB)，超过在线编辑限制 (2MB)", float64(size)/(1024*1024)),
				"path":    path,
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"path":    filemanager.CleanPath(path),
		"size":    size,
		"content": content,
	})
}

func handleRawFile(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定文件路径"})
		return
	}

	cleanPath := filemanager.CleanPath(path)
	info, err := os.Stat(cleanPath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	if info.IsDir() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目标路径是一个目录"})
		return
	}

	c.File(cleanPath)
}

func handleInspectArchive(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定压缩包路径"})
		return
	}

	result, err := filemanager.InspectArchive(path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

type SaveFileRequest struct {
	Path    string `json:"path" binding:"required"`
	Content string `json:"content"`
}

func handleSaveFile(c *gin.Context) {
	var req SaveFileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的保存参数"})
		return
	}

	if err := filemanager.WriteFile(req.Path, req.Content); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "文件保存成功", "path": req.Path})
}

type CreateItemRequest struct {
	Path  string `json:"path" binding:"required"`
	IsDir bool   `json:"isDir"`
}

func handleCreateFile(c *gin.Context) {
	var req CreateItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的创建参数"})
		return
	}

	if err := filemanager.CreateItem(req.Path, req.IsDir); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "创建成功", "path": req.Path})
}

type RenameItemRequest struct {
	OldPath string `json:"oldPath" binding:"required"`
	NewPath string `json:"newPath" binding:"required"`
}

func handleRenameFile(c *gin.Context) {
	var req RenameItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的重命名参数"})
		return
	}

	if err := filemanager.RenameOrMove(req.OldPath, req.NewPath); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "重命名成功", "newPath": req.NewPath})
}

type DeleteItemRequest struct {
	Path  string   `json:"path"`
	Paths []string `json:"paths"`
}

func handleDeleteFile(c *gin.Context) {
	var req DeleteItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的删除请求"})
		return
	}

	targets := req.Paths
	if len(targets) == 0 && req.Path != "" {
		targets = []string{req.Path}
	}

	if len(targets) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供待删除的文件或目录路径"})
		return
	}

	for _, t := range targets {
		if err := filemanager.DeleteItem(t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("删除 %s 失败: %s", t, err.Error())})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "删除成功", "count": len(targets)})
}

type ChmodRequest struct {
	Path string `json:"path" binding:"required"`
	Mode string `json:"mode" binding:"required"`
}

func handleChmodFile(c *gin.Context) {
	var req ChmodRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的权限修改参数"})
		return
	}

	if err := filemanager.ChangePermissions(req.Path, req.Mode); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "权限修改成功", "mode": req.Mode})
}

type ChownRequest struct {
	Path string `json:"path" binding:"required"`
	UID  int    `json:"uid"`
	GID  int    `json:"gid"`
}

func handleChownFile(c *gin.Context) {
	var req ChownRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的所有者修改参数"})
		return
	}

	if err := filemanager.ChangeOwner(req.Path, req.UID, req.GID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "所有者修改成功"})
}

func handleUploadFile(c *gin.Context) {
	dir := c.DefaultPostForm("dir", "/")
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择上传文件"})
		return
	}

	destPath, err := filemanager.SaveUploadedFile(file, dir)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "文件上传成功", "path": destPath})
}

func handleDevEnvVersionMeta(c *gin.Context) {
	category := c.Query("category")
	if category == "" {
		category = "nodejs"
	}
	meta, err := devenv.DefaultManager.GetEcosystemVersionMeta(category)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, meta)
}

func handleDevEnvInstallVersion(c *gin.Context) {
	var req struct {
		Category string `json:"category"`
		Version  string `json:"version"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Category == "" || req.Version == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供生态分类与版本名"})
		return
	}

	out, err := devenv.DefaultManager.InstallVersion(req.Category, req.Version)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error(), "logs": out})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("已成功安装 %s 版本 %s", req.Category, req.Version),
		"logs":    out,
	})
}

func handleDevEnvBootstrapToolchain(c *gin.Context) {
	var req struct {
		Category string `json:"category"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Category == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供生态分类"})
		return
	}

	out, err := devenv.DefaultManager.BootstrapToolchain(req.Category)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error(), "logs": out})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("已成功完成 %s 核心管理器自举安装", req.Category),
		"logs":    out,
	})
}

