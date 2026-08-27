#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

PIDS=$(pgrep -x "finalpanel")

if [ -n "$PIDS" ]; then
    echo "=================================================="
    echo "🟢 FinalPanel 正在运行中 (PID: $PIDS):"
    ps -p $PIDS -o pid,user,%cpu,%mem,vsz,rss,stat,start,time,command
    echo "--------------------------------------------------"
    echo "监听端口:"
    ss -tlpn | grep finalpanel || true
    echo "=================================================="
else
    echo "🔴 FinalPanel 未在运行。"
    echo "启动命令: ./start.sh"
fi
