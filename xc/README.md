# xc/ · 信创交付包（麒麟 V10 + 飞腾 ARM64 + 达梦 DM8）

> **范围状态（第 29 轮）**：按用户决定，**达梦 DM8 / 麒麟 V10 + 飞腾 ARM64 实机验证、等保三级与密评实机** 本轮 **暂缓**（不进 P0/P1 排期）。本目录脚本、单元与清单 **留档**，待授权 / 环境就绪后可直接启用；不影响其余业务模块。

本目录是 `docs-biz/12-信创部署交付包（麒麟+ARM64+达梦）.md` 的**可执行文件版本**：把「照抄文档」变成「可直接跑 / 可照拷」的脚本、单元与清单。内容与 doc12 保持一致。

## 1. 用途
- 在 x86 开发机交叉编译出麒麟（aarch64）可运行的产物，并汇总到 `xc/dist/`。
- 在麒麟部署机上安装 systemd 服务、落配置、跑迁移、挂国密 TLS、做验收。
- 提供等保三级 / 密评（GB/T 39786）与国产浏览器验证的交付清单。

## 2. 适用环境
| 项 | 值 |
|---|---|
| OS | 麒麟 V10 SP3（aarch64） |
| CPU | 飞腾 FT-2000+/S2500 系列 |
| 数据库 | 达梦 DM8（**暂缓**：甲方未授权；方案与 33 份 SQL 见 `docs-biz/15`。当前以 PostgreSQL 预演） |
| 中间件 | Nginx + 铜锁 Tongsuo（国密 TLS 终止）；缓存 Valkey（非 RSALv2 版） |
| 浏览器 | 奇安信可信 / 360 安全（须实测，见 `browser-check.md`） |

## 3. 目录说明
| 文件 | 作用 |
|---|---|
| `build-arm64.sh` | Linux / 麒麟上构建：后端交叉编译 + 前端构建，汇总产物到 `xc/dist/` |
| `build-arm64.ps1` | Windows 开发机等价脚本（默认只做后端交叉编译；加 `-WithWeb` 再构建前端） |
| `nexgrain.service` | systemd 单元（写到部署机 `/etc/systemd/system/nexgrain.service`） |
| `nginx-gm.conf` | 国密 TLS 反代（Nginx + Tongsuo）配置 |
| `config.config.sample.yaml` | 部署样例配置（落到 `/opt/nexgrain/config/config.yaml`） |
| `install-kylin.sh` | 麒麟部署脚本：建用户 / 目录、拷产物、装单元、`enable`（幂等，不自动启动） |
| `compliance-checklist.md` | 等保三级 + 密评材料清单 |
| `browser-check.md` | 国产浏览器验证清单 |
| `dist/` | 构建产物输出目录（已 gitignore） |

## 4. 使用步骤
1. **构建**：开发机执行 `xc/build-arm64.sh`（Linux）或 `xc/build-arm64.ps1 -WithWeb`（Windows），产物在 `xc/dist/`。
2. **拷机**：把 `xc/dist/`、`migrations/`、必要时 `web/dist` 拷到麒麟部署机（与 `xc/` 同级）。
3. **装 service**：在麒麟上以 root 执行 `sudo bash xc/install-kylin.sh`（建用户、目录、装单元、`daemon-reload` + `enable`），随后按提示启动。
4. **迁移**：`/opt/nexgrain/bin/nexadmin-server migrate --status | --dry-run | migrate`（见 doc12 §6）。
5. **国密 TLS**：按 `xc/nginx-gm.conf` 挂 SM2 双证书 + TLSv1.3，验收命令见 doc12 §7。
6. **验收**：`file bin/nexadmin-server && uname -m`；迁移 `--status`；`openssl s_client ...`；关键业务链路（登录 → 粮情采集 → 报警 → 处置 → 上报），见 doc12 §9。

## 5. 边界声明
- 本包是**独立交付产物**，位于仓库根 `xc/`；不在 `nexadmin upgrade` 的 `framework_paths` 清单内，升级不会覆盖。
- **不动框架区 `deploy/`**：`deploy/` 自带 alpine 系基线与示例单元，信创环境不能用它，但也不得手改（如需改走「向框架方提需求」）。
- **达梦 DM8 本轮暂缓**（甲方未授权 → 不启用，且不引入达梦驱动依赖）；**国密 SM2/SM3/SM4** 依赖**框架方交付**。两者就绪前只以 PostgreSQL + 标准 TLS 预演，不得手改框架区绕过。
- 构建脚本默认**不**带 `-tags embedweb`：前端静态产物单独交付，由 Nginx 或服务托管。

## 6. 达梦 DM8（本轮暂缓）
- **状态**：甲方未采购 DM8 授权 → 本轮**不启用**，且**不引入达梦驱动依赖**（`go.mod` / `go.sum` 与改动前一致）。
- **已备资产**：`migrations/business/dm/`（`001`–`033`，与 `mysql`/`mariadb`/`postgres` 一一对应；标识符统一双引号小写）。
- **接入方案（存档备查）**：见 `docs-biz/15-达梦DM8接入与框架改造需求单.md`——方言封装、DSN（`dm://user:password@host:port?schema=NAME`）、框架侧接入点（`core/database` 增 `dm` 分支、`core/migrate.DetectEngine` 认 `dm`、补 `migrations/framework/dm/*`）。
- **配置**：授权后 `config/config.yaml` 用框架真实字段 `type: dm` + `host`/`port`/`user`/`password`/`name`/`node_id`（样例见 `config.config.sample.yaml`）。

## 7. 与 docs-biz/12 的对应关系
| 本包文件 | doc12 章节 |
|---|---|
| `build-arm64.sh` / `build-arm64.ps1` | §2 构建 |
| `config.config.sample.yaml` | §4 config.yaml 要点 |
| `nexgrain.service` | §5 systemd 单元 |
| `install-kylin.sh` | §3 目录布局 + §5 安装 / 启用 |
| `nginx-gm.conf` | §7 国密 TLS |
| `compliance-checklist.md` | §8 等保三级 / 密评材料清单 |
| `browser-check.md` | §1 浏览器（奇安信可信 / 360 安全）实测项 |
| （验收口径） | §9 验收命令 |
