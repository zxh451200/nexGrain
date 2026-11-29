#!/usr/bin/env bash
# xc/install-kylin.sh — 麒麟 V10 / aarch64 部署脚本（与 docs-biz/12 §3、§5 一致）。
# 行为：建用户/组 → 建目录 → 拷产物 → 落样例配置 → 装 systemd 单元 → daemon-reload + enable。
# 约束：本脚本只创建/更新 /opt/nexgrain/** 与 /etc/systemd/system/nexgrain.service，
#       不修改系统其它文件；幂等（可重复执行）；不自动启动服务，仅提示。
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "请以 root 运行：sudo bash xc/install-kylin.sh" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

APP_USER="nexgrain"
APP_GROUP="nexgrain"
APP_ROOT="/opt/nexgrain"
UNIT_SRC="${SCRIPT_DIR}/nexgrain.service"
UNIT_DST="/etc/systemd/system/nexgrain.service"

echo "==> [1/6] 用户 / 组（幂等）"
if ! getent group "${APP_GROUP}" >/dev/null 2>&1; then
  groupadd --system "${APP_GROUP}"
  echo "    已创建组 ${APP_GROUP}"
fi
if ! id -u "${APP_USER}" >/dev/null 2>&1; then
  useradd --system --gid "${APP_GROUP}" --home-dir "${APP_ROOT}" --shell /usr/sbin/nologin "${APP_USER}"
  echo "    已创建用户 ${APP_USER}"
fi

echo "==> [2/6] 目录 ${APP_ROOT}/{bin,web/dist,config,data/uploads,logs,migrations}"
mkdir -p "${APP_ROOT}/bin" "${APP_ROOT}/web/dist" "${APP_ROOT}/config" \
         "${APP_ROOT}/data/uploads" "${APP_ROOT}/logs" "${APP_ROOT}/migrations"

echo "==> [3/6] 拷贝产物"
if [ -f "${SCRIPT_DIR}/dist/nexadmin-server" ]; then
  install -m 0755 "${SCRIPT_DIR}/dist/nexadmin-server" "${APP_ROOT}/bin/nexadmin-server"
  echo "    后端 -> ${APP_ROOT}/bin/nexadmin-server"
else
  echo "    !! 未找到 ${SCRIPT_DIR}/dist/nexadmin-server；请先构建（xc/build-arm64.sh）或手工放入 ${APP_ROOT}/bin/" >&2
fi

if [ -d "${SCRIPT_DIR}/dist/web-dist" ]; then
  cp -a "${SCRIPT_DIR}/dist/web-dist/." "${APP_ROOT}/web/dist/"
  echo "    前端 -> ${APP_ROOT}/web/dist/"
fi

# 迁移目录（framework + business）：服务在 WorkingDirectory(=APP_ROOT) 下找 migrations/framework
if [ -d "${REPO_ROOT}/migrations" ]; then
  cp -a "${REPO_ROOT}/migrations/." "${APP_ROOT}/migrations/"
  echo "    迁移 -> ${APP_ROOT}/migrations/"
else
  echo "    !! 未找到 ${REPO_ROOT}/migrations；migrate 将无法运行，请随包拷入" >&2
fi

# 样例配置仅在不存在时落地，避免覆盖现场配置（幂等）
if [ ! -f "${APP_ROOT}/config/config.yaml" ] && [ -f "${SCRIPT_DIR}/config.config.sample.yaml" ]; then
  install -m 0640 "${SCRIPT_DIR}/config.config.sample.yaml" "${APP_ROOT}/config/config.yaml"
  echo "    样例配置 -> ${APP_ROOT}/config/config.yaml（请按现场修改）"
fi

echo "==> [4/6] 权限"
chown -R "${APP_USER}:${APP_GROUP}" "${APP_ROOT}"
if [ -f "${APP_ROOT}/config/config.yaml" ]; then
  chmod 0640 "${APP_ROOT}/config/config.yaml"
fi

echo "==> [5/6] systemd 单元"
if [ ! -f "${UNIT_SRC}" ]; then
  echo "    !! 未找到单元文件 ${UNIT_SRC}" >&2
  exit 1
fi
if cmp -s "${UNIT_SRC}" "${UNIT_DST}"; then
  echo "    单元已是最新，跳过"
else
  install -m 0644 "${UNIT_SRC}" "${UNIT_DST}"
  echo "    已安装 ${UNIT_DST}"
fi

echo "==> [6/6] daemon-reload + enable（不启动）"
systemctl daemon-reload
systemctl enable nexgrain.service

echo
echo "==> 完成。服务未自动启动，请自行执行："
echo "    systemctl start nexgrain"
echo "    journalctl -u nexgrain -f"
echo "    迁移：${APP_ROOT}/bin/nexadmin-server migrate --status"