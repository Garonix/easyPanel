#!/bin/bash
# ==============================================================================
# easyPanel 本地服务管理脚本
# ==============================================================================

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

ACTION="${1:-status}"
PORT="${2:-9999}"

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
BLUE='\033[0;34m'
PLAIN='\033[0m'

get_pid() {
    pgrep -x "easypanel" 2>/dev/null || pgrep -x "finalpanel" 2>/dev/null || true
}

start_panel() {
    local pid
    pid=$(get_pid)
    if [ -n "$pid" ]; then
        echo -e "${YELLOW}[WARN]${PLAIN} easyPanel 已经在运行中 (PID: $pid)"
        echo -e "如需重启请运行: $0 restart [端口]"
        return 0
    fi

    if [ ! -f "$DIR/easypanel" ]; then
        echo -e "${BLUE}[INFO]${PLAIN} 未找到编译程序，正在自动执行构建..."
        ./build.sh
    fi

    echo -e "${BLUE}[INFO]${PLAIN} 正在后台启动 easyPanel (端口: $PORT)..."
    setsid "$DIR/easypanel" -port "$PORT" </dev/null >> "$DIR/easypanel.log" 2>&1 &
    local new_pid=$!
    disown $new_pid 2>/dev/null || true

    sleep 1

    pid=$(get_pid)
    if [ -n "$pid" ]; then
        local lan_ip
        lan_ip=$(hostname -I 2>/dev/null | awk '{print $1}')
        echo "=================================================="
        echo -e "${GREEN}[SUCCESS]${PLAIN} easyPanel 启动成功 (PID: $pid)"
        echo "  本地访问: http://127.0.0.1:$PORT"
        if [ -n "$lan_ip" ]; then
            echo "  局域网访问: http://$lan_ip:$PORT"
        fi
        echo "  日志文件: $DIR/easypanel.log"
        echo "=================================================="
    else
        echo -e "${RED}[ERROR]${PLAIN} 启动失败，请查看日志:"
        tail -n 20 "$DIR/easypanel.log" 2>/dev/null || true
        return 1
    fi
}

stop_panel() {
    local pid
    pid=$(get_pid)
    if [ -z "$pid" ]; then
        echo -e "${BLUE}[INFO]${PLAIN} easyPanel 当前未在运行。"
        return 0
    fi

    echo -e "${BLUE}[INFO]${PLAIN} 正在停止 easyPanel (PID: $pid)..."
    pkill -x "easypanel" 2>/dev/null || true
    pkill -x "finalpanel" 2>/dev/null || true

    for i in {1..5}; do
        if [ -z "$(get_pid)" ]; then
            echo -e "${GREEN}[SUCCESS]${PLAIN} easyPanel 已成功停止。"
            return 0
        fi
        sleep 1
    done

    pkill -9 -x "easypanel" 2>/dev/null || true
    pkill -9 -x "finalpanel" 2>/dev/null || true
    echo -e "${YELLOW}[WARN]${PLAIN} 已强制终止进程。"
}

restart_panel() {
    stop_panel
    sleep 1
    start_panel
}

status_panel() {
    local pid
    pid=$(get_pid)
    if [ -n "$pid" ]; then
        echo "=================================================="
        echo -e "${GREEN}● easyPanel 正在运行中 (PID: $pid)${PLAIN}"
        ps -p $pid -o pid,user,%cpu,%mem,vsz,rss,stat,start,time,command
        echo "--------------------------------------------------"
        echo "监听端口状态:"
        ss -tlpn 2>/dev/null | grep -E "easypanel|finalpanel" || netstat -tlpn 2>/dev/null | grep -E "easypanel|finalpanel" || true
        echo "=================================================="
    else
        echo -e "${RED}○ easyPanel 当前未在运行${PLAIN}"
        echo "启动命令: $0 start [端口]"
    fi
}

logs_panel() {
    if [ -f "$DIR/easypanel.log" ]; then
        tail -f -n 50 "$DIR/easypanel.log"
    else
        echo -e "${YELLOW}[WARN]${PLAIN} 暂无日志文件: $DIR/easypanel.log"
    fi
}

case "$ACTION" in
    start)
        start_panel
        ;;
    stop)
        stop_panel
        ;;
    restart)
        restart_panel
        ;;
    status)
        status_panel
        ;;
    logs)
        logs_panel
        ;;
    *)
        echo "使用方法: $0 {start [port]|stop|restart [port]|status|logs}"
        exit 1
        ;;
esac
