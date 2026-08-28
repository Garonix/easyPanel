#!/bin/bash
set -e

echo "==> 1. Building Frontend (Vue 3 + Tailwind CSS)..."
cd web
npm run build
cd ..

echo "==> 2. Compiling Single Go Binary (easypanel)..."
go build -ldflags="-s -w" -o easypanel ./cmd/server

echo "==> Done! Binary created at ./easypanel"
ls -lh easypanel
