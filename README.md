# easyPanel

easyPanel 是一款面向 Linux 服务器与 Docker 容器的极简、轻量级自包含单二进制运维管理面板。

基于 Go + Vue 3 构建，前端资源完全内嵌于二进制程序中。无需安装 Node.js、Python、Nginx 或数据库，单文件即可直接运行。

---

## 核心特性

- 单二进制自包含：体积仅约 12MB，运行时内存占用低于 20MB，零外部运行时依赖。
- 硬件与系统监控：实时采集 CPU 各核心负荷、内存用量、磁盘各分区读写、实时网络带宽吞吐（采用 SSE 毫秒级流式推流）。
- 进程与端口管理：全量扫描系统监听端口，精准识别 Web 应用与数据库服务；提供进程树深度查看与进程信号终止能力。
- Docker 与 Compose 全生命周期：支持容器状态启停、实时日志流式查看、在线 Exec 终端交互；支持多目录 Compose 栈自动扫描与一键编排管理。
- 宿主机原生终端：基于 Linux PTY 伪终端与 WebSocket 直连，提供与控制台完全对齐的高性能 Web Shell。
- 服务器矩阵大屏：支持通过浏览器直连并发探测多台 easyPanel 实例，统一呈现存活状态、网络延迟、资源消耗与容器概况，无需复杂的 Master-Agent 跨机通信架构。

---

## 快速安装

### 一键安装脚本 (推荐)

在 Linux 服务器（支持 x86_64、ARM64、ARMv7 等主流架构）上以 root 身份执行以下命令：

```bash
curl -fsSL https://raw.githubusercontent.com/Garonix/easyPanel/main/install.sh | bash
```

安装脚本将自动完成以下操作：
1. 识别当前服务器 CPU 架构并下载匹配的编译二进制文件；
2. 安装程序至 `/usr/local/bin/easypanel`；
3. 创建并配置 Systemd 服务文件 `/etc/systemd/system/easypanel.service`；
4. 注册开机自启并立即启动 easyPanel 服务（默认监听 9999 端口）。

安装完成后，在浏览器中访问：`http://<服务器IP>:9999` 即可开始使用。

---

## 服务管理命令

使用 Systemd 标准指令进行管理：

```bash
# 启动服务
systemctl start easypanel

# 停止服务
systemctl stop easypanel

# 重启服务
systemctl restart easypanel

# 查看运行状态
systemctl status easypanel

# 查看实时运行日志
journalctl -u easypanel -f
```

亦可使用安装脚本提供的快捷管理工具：

```bash
easypanel-ctl start      # 启动
easypanel-ctl stop       # 停止
easypanel-ctl restart    # 重启
easypanel-ctl status     # 状态
easypanel-ctl logs       # 实时日志
```

如需完全卸载，请执行：

```bash
curl -fsSL https://raw.githubusercontent.com/Garonix/easyPanel/main/install.sh | bash -s -- uninstall
```

---

## 本地开发调试 (热重载)

本项目提供全栈双向热重载脚本，杜绝每次修改代码重复编译：

```bash
# 一键启动全栈热重载开发环境 (前端 Vite HMR + 后端 Go Air)
./dev.sh
```

- **前端热更新**：访问 `http://localhost:5173`，修改 `web/src` 源码毫秒级免刷新生效；
- **后端热重启**：修改 `cmd/` 或 `internal/` 的 Go 源码自动重新编译并平滑重启；
- **单端调试**：支持 `./dev.sh backend`（仅后端）或 `./dev.sh frontend`（仅前端）。

---

## 手动编译与运行

如需从源码编译构建 easyPanel，需提前准备 Node.js (>= 18) 与 Go (>= 1.22) 环境：

```bash
# 1. 克隆代码仓库
git clone https://github.com/Garonix/easyPanel.git
cd easyPanel

# 2. 编译前端静态资源
cd web
npm install
npm run build
cd ..

# 3. 编译 Go 单二进制文件
go build -ldflags="-s -w" -o easypanel ./cmd/server

# 4. 使用综合管理脚本启动运行 (支持自定义端口)
./easypanel.sh start 9999

# 或直接运行二进制
./easypanel -port 9999
```

### 跨平台交叉编译

通过设置 Go 环境变量，可在单一构建机上编译各目标平台产物：

```bash
# Linux x86_64 / AMD64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o easypanel-linux-amd64 ./cmd/server

# Linux ARM64 (aarch64)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o easypanel-linux-arm64 ./cmd/server

# Linux ARMv7
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -ldflags="-s -w" -o easypanel-linux-armv7 ./cmd/server
```

---

## 多服务器矩阵使用说明

easyPanel 采用基于第一性原理设计的浏览器端联邦直连方案：
1. 每台目标服务器上独立运行一个标准的 `easypanel` 单二进制；
2. 打开任意一台 easyPanel 控制台，切换至「服务器矩阵」页面；
3. 点击「添加服务器」，填入其他服务器的访问地址（如 `http://192.168.1.100:9999` 或绑定的域名）；
4. 浏览器将并发直接向所有节点发起轻量探针请求，并在同一界面中集中呈现各服务器的运行负荷与容器指标；
5. 点击任意节点名称即可秒级穿透直达目标机器管理控制台。

配置列表存储于浏览器本地（LocalStorage），并支持一键导出/导入 JSON 配置以便跨设备同步。

---

## 反向代理与安全建议

若需要将 easyPanel 暴露于公网环境，建议配合 Nginx 配置 SSL 证书与访问限制：

```nginx
server {
    listen 443 ssl http2;
    server_name panel.example.com;

    ssl_certificate /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:9999;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # WebSocket 支持 (宿主机终端与容器终端必须)
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";

        # SSE 流式推流支持 (系统监控必须)
        proxy_set_header Cache-Control "no-cache";
        proxy_buffering off;
        proxy_read_timeout 86400s;
    }
}
```

---

## 开源协议

本项目采用 MIT 开源许可协议。
