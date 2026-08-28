#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

PIDS=$(pgrep -x "easypanel" || pgrep -x "finalpanel" || true)

if [ -z "$PIDS" ]; then
    echo "ℹ️ easyPanel 当前未在运行。"
    exit 0
fi

echo "🛑 正在停止 easyPanel (PID: $PIDS)..."
pkill -x "easypanel" 2>/dev/null || true
pkill -x "finalpanel" 2>/dev/null || true

for i in {1..5}; do
    if ! pgrep -x "easypanel" > /dev/null && ! pgrep -x "finalpanel" > /dev/null; then
        echo "✅ easyPanel 已成功停止。"
        exit 0
    fi
    sleep 1
done

pkill -9 -x "easypanel" 2>/dev/null || true
pkill -9 -x "finalpanel" 2>/dev/null || true
echo "⚠️ 已强制终止 easyPanel。"
