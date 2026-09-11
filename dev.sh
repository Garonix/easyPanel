#!/bin/bash
# ==============================================================================
# easyPanel 开发热重载脚本 (前端 Vite HMR + 后端 Go Air)
# ==============================================================================

set -e

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

# 自动补充 Go 相关 bin 目录至 PATH
GOPATH_BIN="$(go env GOPATH 2>/dev/null)/bin"
export PATH="$GOPATH_BIN:$HOME/go/bin:/usr/local/go/bin:$PATH"

# 终端色彩
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[0;33m'
CYAN='\033[0;36m'
RED='\033[0;31m'
BOLD='\033[1m'
NC='\033[0m'

TARGET_MODE="${1:-all}"
BACKEND_PORT="${2:-9999}"

# 运行状态标记与子进程追踪
IS_RUNNING=0
CHILD_PIDS=()

cleanup() {
    trap - INT TERM EXIT
    if [ "$IS_RUNNING" -eq 1 ]; then
        echo -e "\n${YELLOW}[开发模式] 正在关闭所有服务进程...${NC}"
        for pid in "${CHILD_PIDS[@]}"; do
            if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
                kill -TERM "$pid" 2>/dev/null || true
            fi
        done
        # 兜底清理子进程与临时文件
        pkill -P $$ 2>/dev/null || true
        pkill -f "$ROOT_DIR/tmp/main" 2>/dev/null || true
        rm -rf "$ROOT_DIR/tmp" 2>/dev/null || true
        echo -e "${GREEN}[开发模式] 所有服务已安全退出。${NC}"
    fi
}
trap cleanup INT TERM EXIT

# 检查并释放后端端口冲突
check_and_free_port() {
    local port="$1"
    local pid=""
    
    if command -v lsof >/dev/null 2>&1; then
        pid=$(lsof -ti :"$port" 2>/dev/null | head -n1 || true)
    elif command -v ss >/dev/null 2>&1; then
        pid=$(ss -tlpn 2>/dev/null | grep ":${port} " | grep -o 'pid=[0-9]*' | cut -d= -f2 | head -n1 || true)
    fi

    if [ -n "$pid" ]; then
        local proc_name
        proc_name=$(ps -p "$pid" -o comm= 2>/dev/null || echo "unknown")
        if [[ "$proc_name" == *"easypanel"* ]] || [[ "$proc_name" == *"main"* ]]; then
            echo -e "${YELLOW}[提示] 检测到已在运行的 easyPanel 进程 (PID: $pid) 占用了端口 $port${NC}"
            echo -e "${BLUE}[提示] 正在释放端口以供开发调试...${NC}"
            kill -15 "$pid" 2>/dev/null || true
            sleep 1
            if kill -0 "$pid" 2>/dev/null; then
                kill -9 "$pid" 2>/dev/null || true
            fi
            echo -e "${GREEN}[提示] 端口 $port 已释放。${NC}"
        else
            echo -e "${RED}[错误] 端口 $port 被其他进程 (PID: $pid, $proc_name) 占用，请更换端口或停止该进程。${NC}"
            exit 1
        fi
    fi
}

# 确保前端依赖
ensure_frontend_deps() {
    if [ ! -d "$ROOT_DIR/web/node_modules" ]; then
        echo -e "${BLUE}[前端] 未检测到依赖，正在安装 (npm install)...${NC}"
        (cd "$ROOT_DIR/web" && npm install)
    fi
}

# 确保 Go 热重载工具 air 就绪
ensure_air_tool() {
    if command -v air >/dev/null 2>&1; then
        return 0
    fi

    echo -e "${YELLOW}[后端] 未检测到 air，正在执行安装 (go install github.com/air-verse/air@latest)...${NC}"
    if go install github.com/air-verse/air@latest; then
        export PATH="$(go env GOPATH 2>/dev/null)/bin:$PATH"
        if command -v air >/dev/null 2>&1; then
            echo -e "${GREEN}[后端] air 安装完成。${NC}"
            return 0
        fi
    fi
    echo -e "${YELLOW}[警告] 未能安装 air，启用轻量文件轮询备选方案。${NC}"
    return 1
}

# 备选后端文件监听（无需第三方依赖）
run_fallback_backend() {
    local port="$1"
    mkdir -p "$ROOT_DIR/tmp"
    echo -e "${CYAN}[后端热重载(Fallback)] 启动源码监听...${NC}"

    local current_pid=""
    build_and_run() {
        echo -e "${BLUE}[后端] 正在重新编译 Go 二进制...${NC}"
        if go build -o "$ROOT_DIR/tmp/main" ./cmd/server; then
            echo -e "${GREEN}[后端] 编译成功，启动服务 (端口: $port)...${NC}"
            "$ROOT_DIR/tmp/main" -port "$port" -mode debug &
            current_pid=$!
        else
            echo -e "${RED}[后端] 编译失败，请检查语法错误。${NC}"
        fi
    }

    build_and_run

    local last_hash=""
    while true; do
        sleep 1
        local new_hash
        new_hash=$(find "$ROOT_DIR/cmd" "$ROOT_DIR/internal" -name "*.go" -type f -exec stat -c "%Y %n" {} + 2>/dev/null | md5sum | awk '{print $1}')
        if [ -n "$last_hash" ] && [ "$new_hash" != "$last_hash" ]; then
            echo -e "\n${YELLOW}[后端] 检测到 Go 源码变动，自动重新构建...${NC}"
            if [ -n "$current_pid" ] && kill -0 "$current_pid" 2>/dev/null; then
                kill "$current_pid" 2>/dev/null || true
                wait "$current_pid" 2>/dev/null || true
            fi
            build_and_run
        fi
        last_hash="$new_hash"
    done
}

start_backend() {
    check_and_free_port "$BACKEND_PORT"
    mkdir -p "$ROOT_DIR/tmp"

    if ensure_air_tool; then
        echo -e "${CYAN}[后端] 启动 Air 热重载监听 (端口: $BACKEND_PORT)...${NC}"
        air -c "$ROOT_DIR/.air.toml" &
        CHILD_PIDS+=($!)
    else
        run_fallback_backend "$BACKEND_PORT" &
        CHILD_PIDS+=($!)
    fi
}

start_frontend() {
    ensure_frontend_deps
    echo -e "${CYAN}[前端] 启动 Vite 开发服务器 (HMR)...${NC}"
    (cd "$ROOT_DIR/web" && npm run dev) &
    CHILD_PIDS+=($!)
}

print_guide() {
    local lan_ip
    lan_ip=$(hostname -I 2>/dev/null | awk '{print $1}')
    sleep 1
    echo ""
    echo -e "${GREEN}======================================================${NC}"
    echo -e "${BOLD}  easyPanel 开发热重载环境已启动${NC}"
    echo -e "${GREEN}======================================================${NC}"
    if [[ "$TARGET_MODE" == "all" || "$TARGET_MODE" == "frontend" || "$TARGET_MODE" == "web" ]]; then
        echo -e "  ${BOLD}前端界面 (Vite HMR):${NC}  http://localhost:5173"
        if [ -n "$lan_ip" ]; then
            echo -e "  ${BOLD}局域网访问:${NC}            http://$lan_ip:5173"
        fi
    fi
    if [[ "$TARGET_MODE" == "all" || "$TARGET_MODE" == "backend" || "$TARGET_MODE" == "server" ]]; then
        echo -e "  ${BOLD}后端接口 (Go API):${NC}    http://127.0.0.1:$BACKEND_PORT"
    fi
    echo -e "  ${BOLD}开发特性:${NC}"
    echo -e "    • 修改前端 (web/src): 毫秒级免刷新热替换 (Vite HMR)"
    echo -e "    • 修改后端 (cmd/internal): 自动重新编译并平滑重启服务"
    echo -e "  ${BOLD}操作提示:${NC} 终端按下 ${YELLOW}Ctrl+C${NC} 退出开发环境"
    echo -e "${GREEN}======================================================${NC}"
    echo ""
}

case "$TARGET_MODE" in
    all|"")
        IS_RUNNING=1
        start_backend
        start_frontend
        print_guide
        wait
        ;;
    backend|server|go|api)
        IS_RUNNING=1
        start_backend
        print_guide
        wait
        ;;
    frontend|web|ui)
        IS_RUNNING=1
        start_frontend
        print_guide
        wait
        ;;
    help|-h|--help)
        echo "easyPanel 开发热重载脚本"
        echo ""
        echo "使用方式:"
        echo "  ./dev.sh              # 启动全栈热重载 (前端 Vite HMR + 后端 Go Air，推荐)"
        echo "  ./dev.sh backend      # 仅启动后端 Go 热重载"
        echo "  ./dev.sh frontend     # 仅启动前端 Vite 热更新"
        echo "  ./dev.sh all [端口]   # 指定后端端口启动全栈 (默认 9999)"
        echo "  ./dev.sh help         # 查看本帮助"
        exit 0
        ;;
    *)
        echo -e "${RED}[错误] 未知模式: $TARGET_MODE${NC}"
        echo "使用 ./dev.sh help 查看支持的模式"
        exit 1
        ;;
esac
