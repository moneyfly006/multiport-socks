#!/usr/bin/env bash
# 开发模式：热重载前端 + 后端
set -euo pipefail
cd "$(dirname "$0")/.."
exec wails dev
