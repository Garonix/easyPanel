#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

PORT=${1:-9999}

# Check if already running
if pgrep -x "easypanel" > /dev/null; then
    echo "⚠️ easyPanel 已经在运行中 (PID: $(pgrep -x "easypanel"))"
    echo "如需重启请运行: ./restart.sh"
    exit 0
fi

# Ensure binary exists
if [ ! -f "$DIR/easypanel" ]; then
    echo "🔨 未找到二进制文件，正在自动编译..."
    ./build.sh
fi

echo "🚀 正在后台启动 easyPanel (端口: $PORT)..."
setsid "$DIR/easypanel" -port "$PORT" </dev/null >> "$DIR/easypanel.log" 2>&1 &
PID=$!
disown $PID 2>/dev/null || true

sleep 1

if pgrep -x "easypanel" > /dev/null; then
    ACTIVE_PID=$(pgrep -x "easypanel")
    echo "=================================================="
    echo "✅ easyPanel 启动成功! (PID: $ACTIVE_PID)"
    echo "   👉 本机访问: http://127.0.0.1:$PORT"
    LAN_IP=$(hostname -I 2>/dev/null | awk '{print $1}')
    if [ -n "$LAN_IP" ]; then
        echo "   👉 局域网访问: http://$LAN_IP:$PORT"
    fi
    echo "   📄 日志文件: $DIR/easypanel.log"
    echo "=================================================="
else
    echo "❌ 启动失败，请检查日志:"
    cat "$DIR/easypanel.log"
fi
