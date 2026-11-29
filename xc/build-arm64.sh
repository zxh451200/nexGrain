#!/usr/bin/env bash
# xc/build-arm64.sh — 在 Linux / 麒麟上构建信创产物，汇总到 xc/dist/。
# 与 docs-biz/12 §2 一致；不带 -tags embedweb（前端静态产物单独交付）。
set -euo pipefail

# 本脚本位于 xc/，其上级即仓库根
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
DIST_DIR="${SCRIPT_DIR}/dist"

mkdir -p "${DIST_DIR}"
cd "${REPO_ROOT}"

echo "==> [1/4] 交叉编译后端 (GOOS=linux GOARCH=arm64 CGO_ENABLED=0)"
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o "${DIST_DIR}/nexadmin-server" ./cmd/server

echo "==> [2/4] 构建前端 (web/dist)"
( cd web && npm ci && npm run build )

echo "==> [3/4] 汇总前端产物到 xc/dist/web-dist/"
mkdir -p "${DIST_DIR}/web-dist"
cp -a web/dist/. "${DIST_DIR}/web-dist/"

echo "==> [4/4] 校验产物"
if command -v file >/dev/null 2>&1; then
  file "${DIST_DIR}/nexadmin-server"
else
  echo "(未安装 file 命令，跳过 file 校验；可执行 uname -m 确认目标机架构)"
fi
ls -lh "${DIST_DIR}/nexadmin-server"

echo "==> 完成，产物目录: ${DIST_DIR}"