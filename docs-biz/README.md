# docs-biz · 业务文档索引（nexGrain 粮情检测系统二次开发）

> 本目录为**用户区**业务文档，`nexadmin upgrade` 不会覆盖。框架自带的《二次开发指南》在 `docs/`（框架区）。
> 系统形态：NexAdmin 单体框架 + 粮情检测业务模块（**27 个**，另有 `monitor` / `scheduler` / `workbench` 三个宿主 / 工作台模块：`monitor` 托管 `screen` / `thermal3d` / `extensions` 三个纯前端页，`scheduler` 托管定时调度，`workbench` 为角色工作台）+ 能力层 `internal/x/`（audit / edoc / exportx / driver / point / ruleengine / aimodel / bpmn / aigate / airflow / scheduler / sip / dataqa / gm），只做「储」，只做粮食。
> 除主工程外另有 `miniapp/` 独立工程（uni-app 移动端小程序，H5 + 微信小程序双端）、应用内 `extensions`（技术选型与授权台账）页，以及 `xc/` 信创交付包（麒麟 V10 + 飞腾 ARM64 的构建脚本 / systemd 单元 / 国密 Nginx / 部署脚本 / 等保+密评清单，详见 `docs-biz/12`）；达梦 DM8 **本轮暂缓**（甲方未授权，不引入驱动依赖；42 份 SQL 迁移与接入方案见 `docs-biz/15`）。

| 文档 | 内容 |
|---|---|
| 00-评审结论与缺口总览.md | **先看这篇**：规划合理性、开源/授权、信创达标矩阵、竞品差距、功能缺口逐条结论 |
| 01-权限矩阵.md | 各模块 `core.Perm` 权限码、审计动作、动作接口、角色建议 |
| 02-数据模型.md | 公共列、逐表字段、`biz_doc_seal` 哈希链、三引擎迁移清单 |
| 03-接口契约.md | 统一响应、通用 CRUD、Form 字段、动作接口、regreport 报文、videolink 范围 |
| 04-报警规则明细.md | 分级与阈值/趋势/模型三类规则示例 |
| 05-点表模板.md | 点表字段、metric 枚举、协议寻址、P0 模拟器 |
| 06-部署与信创.md | 部署拓扑、信创责任划分、授权白/黑名单 |
| 07-里程碑.md | P0/P1/P2 分期与完成状态、信创独立里程碑、出口标准 |
| 08-竞品对标与标准缺口.md | 行业厂商功能矩阵、强制标准清单、缺口分级 |
| 09-待办与依赖清单.md | 未闭环项、需甲方/框架方交付、验收门禁 |
| 10-监管上报与编码规范（官方摘录）.md | 「一意见/一规范」、视频互联互通、LS/T 编码规则的官方原文摘录与对齐建议 |
| 11-开源选型与授权台账.md | 每个依赖的仓库/License/star/可商用结论 + 禁选清单（GitHub API 实测） |
| 12-信创部署交付包（麒麟+ARM64+达梦）.md | 可照抄的构建命令、systemd 单元、国密 TLS 配置、等保/密评材料 |
| 13-移动端小程序（uni-app）.md | 技术栈决策、页面结构、构建命令、与主工程接口对接、上线注意 |
| 14-需求追溯矩阵.md | 规划 v4 逐条 → 落地证据（模块/接口/迁移/页面/测试/文档）+ 原始评审问题结论索引 |
| 15-达梦DM8接入与框架改造需求单.md | 达梦 DM8 **暂缓（甲方未授权，本轮不启用）**；存档方言方案、DSN、框架侧接入点与标识符大小写约定，授权后启用 |
| 16-定时调度（用户区自研）.md | 框架无定时器 → 用户区自研 `internal/x/scheduler/`（DB 租约 + 宿主模块 `scheduler`）：`control.dispatch-due` / `regreport.retry` 由调度器按间隔自动执行，界面保留手动补跑 |
| 17-视频GB28181信令（用户区自研）.md | 用户区自研 GB/T 28181 信令（注册/心跳/目录〔多分片〕/状态/**历史回放 RecordInfo**，**不含媒体转发**）：配置字段、`POST /videolinks/:id/{probe,record-info}`、Digest 鉴权、与甲方平台边界、失败与重试语义 |
| 18-官方表样与取数口径（2020数据规范）.md | 25 张官方表样（覆盖 2020 规范 §7.1 全部上传接口）逐字段列定义与取数口径：后端 `internal/modules/report/official_templates.go` 内置只读、`GET /report-templates/official`、前端只读弹窗、跨语言门禁 |
| 19-甲方待确认清单（一意见·统一编码·正式件）.md | 「一意见」依申请公开表 + 省级实施方案候选（本地归档）、「全国储粮统一编码」三套候选逐段对照与 `base` 映射建议、官方表样正式件逐字段空白核对表 |

> 官方文件归档：`docs-biz/references/`（**79 个**官方原文 / 省级转发全文 / 国标信息公开页 + `README.md` 清单 + `_downloads.csv` 含 SHA256；另有 `_extract/` 官方 PDF 文本/渲染抽取与 `_hunt/` 联网检索报告），为 `10` 的原文底稿。

## 快速上手

```
go run ./cmd/server          # 后端（首次重启自动执行 migrations/business 并补菜单）
cd web && npm install && npm run dev   # 前端
```

门禁：`go build ./... && go vet ./... && go test ./internal/...`（含 `internal/selfcheck` 的 **28 条**资产一致性门禁与 `internal/i18n` 的 zh/en 键集合校验）；前端 `cd web && npx tsc --noEmit && npx eslint src/pages --max-warnings 0 && npm run build`；UI 冒烟 `node e2e/smoke.mjs`（37 项断言，含全站 32 个业务页面逐页冒烟）；小程序 H5 冒烟 `node e2e/miniapp-smoke.mjs`（10 项断言，登录 → 四 tabBar 页 → 报警详情）。

> 新增业务模块：`go run ./cmd/nexadmin add module <名称> --fields "..."`（自动生成后端骨架/迁移/前端页/菜单），再补逻辑；**不要改框架区**，详见 `AGENTS.md`。
