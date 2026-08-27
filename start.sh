#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

PORT=${1:-9999}

# Check if already running
if pgrep -x "finalpanel" > /dev/null; then
    echo "⚠️ FinalPanel 已经在运行中 (PID: $(pgrep -x "finalpanel"))"
    echo "如需重启请运行: ./restart.sh"
    exit 0
fi

# Ensure binary exists
if [ ! -f "$DIR/finalpanel" ]; then
    echo "🔨 未找到二进制文件，正在自动编译..."
    ./build.sh
fi

echo "🚀 正在后台启动 FinalPanel (端口: $PORT)..."
setsid "$DIR/finalpanel" -port "$PORT" </dev/null >> "$DIR/finalpanel.log" 2>&1 &
PID=$!
disown $PID 2>/dev/null || true

sleep 1

if pgrep -x "finalpanel" > /dev/null; then
    ACTIVE_PID=$(pgrep -x "finalpanel")
    echo "=================================================="
    echo "✅ FinalPanel 启动成功! (PID: $ACTIVE_PID)"
    echo "   👉 本机访问: http://127.0.0.1:$PORT"
    LAN_IP=$(hostname -I 2>/dev/null | awk '{print $1}')
    if [ -n "$LAN_IP" ]; then
        echo "   👉 局域网访问: http://$LAN_IP:$PORT"
    fi
    echo "   📄 日志文件: $DIR/finalpanel.log"
    echo "=================================================="
else
    echo "❌ 启动失败，请检查日志:"
    cat "$DIR/finalpanel.log"
fi
