#!/usr/bin/env bash
# 端到端验证：订阅 → 解析 → 端口 → 内核 → 出口实测
#
# 用法：SUB="你的订阅地址" ./scripts/e2e.sh
# 注意：订阅地址不会写入仓库，也不会被上传；只在本机使用。
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -z "${SUB:-}" ]; then
  echo "用法：SUB=\"你的订阅地址\" ./scripts/e2e.sh" >&2
  echo "示例：SUB=\"https://example.com/api/v1/client/subscribe?token=xxx\" ./scripts/e2e.sh" >&2
  exit 2
fi

BASE="${BASE:-20000}"
OUT="${OUT:-/tmp/mps-e2e-state.json}"
export MPS_RESULT_FILE="$OUT"
go run ./cmd/mps-cli -sub "$SUB" -base "$BASE" -timeout "${TIMEOUT:-240}" -probe
python3 - "$OUT" <<'PY'
import json, sys
s = json.load(open(sys.argv[1]))
ports = s.get("ports") or []
online = [p for p in ports if p.get("state") == "online"]
assert ports, "没有端口"
ratio = len(online) / len(ports)
assert ratio >= 0.8, f"在线率过低: {len(online)}/{len(ports)}"
print(f"E2E OK ports={len(ports)} online={len(online)} countries={s.get('countryCount')}")
PY
