package terminal

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"

	"finalpanel/internal/docker"

	"github.com/creack/pty"
	"github.com/docker/docker/api/types/container"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for local intranet use
	},
}

type ResizeMessage struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// HandleHostTerminal establishes a PTY session with the host shell over WebSocket
func HandleHostTerminal(c *gin.Context) {
	ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer ws.Close()

	// Pick shell
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
		if _, err := os.Stat(shell); err != nil {
			shell = "/bin/sh"
		}
	}

	cmd := exec.Command(shell)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	ptmx, err := pty.Start(cmd)
	if err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\nFailed to spawn shell: "+err.Error()+"\r\n"))
		return
	}
	defer func() {
		_ = ptmx.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	var closeOnce sync.Once
	closeWs := func() {
		closeOnce.Do(func() {
			_ = ws.Close()
		})
	}

	// PTY -> WebSocket
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptmx.Read(buf)
			if err != nil {
				closeWs()
				return
			}
			if n > 0 {
				err = ws.WriteMessage(websocket.BinaryMessage, buf[:n])
				if err != nil {
					closeWs()
					return
				}
			}
		}
	}()

	// WebSocket -> PTY
	for {
		messageType, p, err := ws.ReadMessage()
		if err != nil {
			break
		}

		if messageType == websocket.TextMessage {
			// Check if resize message
			var resize ResizeMessage
			if err := json.Unmarshal(p, &resize); err == nil && resize.Type == "resize" && resize.Cols > 0 && resize.Rows > 0 {
				_ = pty.Setsize(ptmx, &pty.Winsize{
					Rows: resize.Rows,
					Cols: resize.Cols,
				})
				continue
			}
		}

		// Regular input
		if _, err := ptmx.Write(p); err != nil {
			break
		}
	}
}

// HandleContainerExec establishes an interactive Shell session inside a Docker Container
func HandleContainerExec(c *gin.Context) {
	containerID := c.Query("id")
	if containerID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing container id"})
		return
	}

	ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed for container exec: %v", err)
		return
	}
	defer ws.Close()

	cli := docker.DefaultManager.Client()
	if cli == nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\nDocker client unavailable\r\n"))
		return
	}

	ctx := context.Background()

	// Try bash first, fallback to sh
	execConfig := container.ExecOptions{
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          true,
		Cmd:          []string{"sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"},
		Env:          []string{"TERM=xterm-256color"},
	}

	execObj, err := cli.ContainerExecCreate(ctx, containerID, execConfig)
	if err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\nFailed to create exec in container: "+err.Error()+"\r\n"))
		return
	}

	resp, err := cli.ContainerExecAttach(ctx, execObj.ID, container.ExecAttachOptions{
		Tty: true,
	})
	if err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\nFailed to attach to container exec: "+err.Error()+"\r\n"))
		return
	}
	defer resp.Close()

	var closeOnce sync.Once
	closeWs := func() {
		closeOnce.Do(func() {
			_ = ws.Close()
		})
	}

	// Container Output -> WebSocket
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := resp.Reader.Read(buf)
			if err != nil {
				closeWs()
				return
			}
			if n > 0 {
				err = ws.WriteMessage(websocket.BinaryMessage, buf[:n])
				if err != nil {
					closeWs()
					return
				}
			}
		}
	}()

	// WebSocket -> Container Input
	for {
		messageType, p, err := ws.ReadMessage()
		if err != nil {
			break
		}

		if messageType == websocket.TextMessage {
			var resize ResizeMessage
			if err := json.Unmarshal(p, &resize); err == nil && resize.Type == "resize" && resize.Cols > 0 && resize.Rows > 0 {
				_ = cli.ContainerExecResize(ctx, execObj.ID, container.ResizeOptions{
					Height: uint(resize.Rows),
					Width:  uint(resize.Cols),
				})
				continue
			}
		}

		if _, err := resp.Conn.Write(p); err != nil {
			if err != io.EOF {
				log.Printf("Container write error: %v", err)
			}
			break
		}
	}
}
