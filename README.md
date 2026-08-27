# FinalPanel 🚀

极简、现代化、低占用的本地服务器快速运维面板（单二进制分发）。

借鉴了 Linear、Raycast、Vercel 等工程化美学（暗黑/明亮自适应、排版优先层次、等宽标识、150ms 平滑微交互），专注于本地运维的高频痛点。

---

## 🌟 核心特性

- **单二进制极简部署**：Go 单二进制（内嵌 Tailwind CSS 前端），内存占用仅 ~25MB，零外部数据库依赖。
- **硬件资源毫秒级监控**：CPU 利用率、核心分布、内存与 Swap 占用、磁盘挂载点使用、实时上下行网速（SSE 毫秒级流式推送）。
- **端口快杀看板 (Port Ops)**：一览全量监听端口（TCP/UDP）、绑定 PID、进程名与命令行；支持一键 **SIGTERM (优雅退出)** 与 **SIGKILL (强制强杀 -9)**。
- **进程管理 (Process Explorer)**：Top 进程排行，支持按物理内存 (RSS)、CPU 利用率、PID 排序与快杀。
- **Docker & Compose 栈管理**：直连宿主机 `/var/run/docker.sock`，自动聚合 Docker Compose 项目组，支持项目/容器一键启停重启，内置暗黑终端风格的**实时日志流 (Streaming Logs)**。
- **暗黑/明亮双模式**：内置零闪烁主题切换，支持系统跟随与偏好持久化。
- **快捷键支持**：`[1]` 概览 · `[2]` 端口 · `[3]` 进程 · `[4]` Docker。

---

## 🛠️ 构建与运行

### 1. 一键全量编译（前端 + 后端）
```bash
chmod +x build.sh
./build.sh
```

### 2. 直接运行
```bash
# 默认监听 0.0.0.0:8080
./finalpanel

# 指定端口和绑定地址
./finalpanel -port 9090 -host 127.0.0.1
```

在浏览器打开 `http://localhost:8080` 即可使用。

---

## 💻 本地开发模式

```bash
# 终端 1：启动 Go 后端 API
go run ./cmd/server -mode debug -port 8080

# 终端 2：启动前端 Vite 开发服务器（带热重载与 API 代理）
cd web
npm run dev
```
前端开发地址：`http://localhost:5173`
