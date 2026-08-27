#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

PORT=${1:-9999}

./stop.sh
sleep 1
./start.sh "$PORT"
