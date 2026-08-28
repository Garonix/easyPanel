package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"easypanel/internal/collector"
	"easypanel/internal/config"
	"easypanel/internal/docker"
	"easypanel/internal/terminal"

	"github.com/gin-gonic/gin"
)

func SetupRouter(r *gin.Engine) {
	api := r.Group("/api")
	{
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

		// Terminal
		api.GET("/terminal/ws", terminal.HandleHostTerminal)
	}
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
	for i := range overview.Stacks {
		if overview.Stacks[i].Name == req.Name {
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

func handleGetSettings(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"port": config.GetCurrentPort(),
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

