#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

PIDS=$(pgrep -x "easypanel" || pgrep -x "finalpanel" || true)

if [ -n "$PIDS" ]; then
    echo "=================================================="
    echo "🟢 easyPanel 正在运行中 (PID: $PIDS):"
    ps -p $PIDS -o pid,user,%cpu,%mem,vsz,rss,stat,start,time,command
    echo "--------------------------------------------------"
    echo "监听端口:"
    ss -tlpn | grep -E "easypanel|finalpanel" || true
    echo "=================================================="
else
    echo "🔴 easyPanel 未在运行。"
    echo "启动命令: ./start.sh"
fi
