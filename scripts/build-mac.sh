#!/usr/bin/env bash
# macOS 本机构建：输出 build/bin/<应用名>.app（当前为 SOCKS矩阵.app）
set -euo pipefail
cd "$(dirname "$0")/.."
TAGS="${TAGS:-no_tailscale,no_zerotier,no_easytier}"
wails build -platform darwin/arm64 -tags "$TAGS" -ldflags "-s -w"
echo "产物: build/bin/"
ls -lh build/bin/ 2>/dev/null || true
