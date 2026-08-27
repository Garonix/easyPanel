#!/bin/bash
set -e

echo "==> 1. Building Frontend (Vue 3 + Tailwind CSS)..."
cd web
npm run build
cd ..

echo "==> 2. Compiling Single Go Binary (finalpanel)..."
go build -ldflags="-s -w" -o finalpanel ./cmd/server

echo "==> Done! Binary created at ./finalpanel"
ls -lh finalpanel
