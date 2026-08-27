#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

PIDS=$(pgrep -x "finalpanel")

if [ -z "$PIDS" ]; then
    echo "ℹ️ FinalPanel 当前未在运行。"
    exit 0
fi

echo "🛑 正在停止 FinalPanel (PID: $PIDS)..."
pkill -x "finalpanel" 2>/dev/null || true

for i in {1..5}; do
    if ! pgrep -x "finalpanel" > /dev/null; then
        echo "✅ FinalPanel 已成功停止。"
        exit 0
    fi
    sleep 1
done

pkill -9 -x "finalpanel" 2>/dev/null || true
echo "⚠️ 已强制终止 FinalPanel。"
