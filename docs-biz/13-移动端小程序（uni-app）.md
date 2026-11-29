# 13 · 移动端小程序（uni-app 独立工程）

> 终端形态之一：规划里「响应式 Web + 大屏 + **小程序（独立工程）**」的第三项，落地在仓库根目录 `miniapp/`。
> 本工程**不在框架清单 `framework_paths` 内**，`nexadmin upgrade` 不会覆盖；升级时也无需改动本目录之外的任何文件。

## 1. 定位与边界
- 覆盖现场移动端主链路：**概览 / 粮情 / 报警处置 / 巡仓任务 / 审批待办 / 我的 / 登录**。
- 独立工程、独立依赖树；主工程 Web（`web/`，React 响应式 + 大屏）与后端（`internal/`）不变。
- 先 mock 跑通（`src/api/request.ts` 的 `USE_MOCK=true`），接口路径与主工程 `/api/v1` 契约一致，联调时置 `false` 即可。

## 2. 技术栈决策
| 维度 | 结论 |
|---|---|
| 框架 | **uni-app（Vue3 + TypeScript + Vite）** |
| 覆盖端 | 微信小程序（主）+ H5（联调/兜底）+ App（按需开启） |
| 授权 | uni-app **Apache-2.0**、Vue3/Vite **MIT**，无商业授权与合规风险（见 `11-开源选型与授权台账.md`） |
| 生态 | 国内文档/社区活跃，政企落地案例多，招人与维护成本低 |

否决的替代方案：**原生小程序（WXML/WXSS）** 无法复用 H5/App、多端重写成本高；**Taro（React）** 可行但本项目以轻交互列表/表单为主，uni-app 更开箱即用；**Flutter / RN** 需独立发布 App 包且小程序端仍需另做，投入产出比低。

## 3. 页面（tabBar 4 个 + 二级页，共 11 个）
| 页面 | 路径 | 说明 |
|---|---|---|
| 概览 | `pages/index/index` | 库区/仓房数、设备在线率、今日报警与分级、在库数量、平均粮温、健康评分卡 |
| 粮情 | `pages/grain/grain` | 仓房列表（可搜索）+ 温/湿/气体/水分摘要与状态色 |
| 粮情详情 | `pages/grain/detail` | 指标卡 + 近 24h 趋势（纯 CSS 柱状，无外部图表依赖）+ 六维评分 |
| 报警 | `pages/alarm/alarm` | 级别/状态筛选、列表 |
| 报警详情 | `pages/alarm/detail` | 详情 + 处置（意见必填，`POST /alarms/:id/status`） |
| 巡仓 | `pages/patrol/patrol` | 巡仓任务（待执行/进行中/已完成） |
| 巡仓上报 | `pages/patrol/report` | 选仓房 / 检查项勾选 / 异常描述 / 拍照占位 / 提交 |
| 审批 | `pages/approve/approve` | 审批待办（`GET /wf-insts`） |
| 审批详情 | `pages/approve/detail` | 通过 / 驳回（`POST /wf-insts/:id/{approve,reject}`） |
| 我的 | `pages/mine/mine` | 用户/角色、切换账号、关于 |
| 登录 | `pages/login/login` | 账号/密码/验证码占位，mock 登录写本地 token |

## 4. 目录与关键文件
```
miniapp/
├── package.json      依赖与脚本（精确版本，无 ^ / ~ / latest）
├── vite.config.ts    Vite + @dcloudio/vite-plugin-uni
├── tsconfig.json     TS 配置（@/* → src/*）
└── src/
    ├── pages.json    tabBar + 页面注册 + 导航标题
    ├── manifest.json name=nexGrain 粮情检测；mp-weixin appid=touristappid（占位）；h5 配置
    ├── theme.scss    语义色令牌（主色/成功/警告/危险/文字/背景/边框）
    ├── api/          request.ts（统一封装）· mock.ts · types.ts · auth/grain/alarm/patrol/approve/overview
    ├── store/user.ts 极简登录态（storage 持久化，不引 pinia）
    ├── utils/        storage / format / labels
    ├── components/   StateView / MetricCard / StatusTag / BarChart / ScoreBar
    └── pages/        index · grain(×2) · alarm(×2) · patrol(×2) · approve(×2) · mine · login
```

## 5. 与主工程对接
- `BASE_URL` 默认 `http://localhost:8080/api/v1`（生产按部署域名替换）；`Authorization: Bearer <token>`。
- 统一响应 `{code,data,message}`，`code===0` 视为成功；`401` 清态并跳登录。
- 仅复用既有契约：`/auth/login`、`/grainconds`（含 `ingest`）、`/alarms`（含 `:id/status`、`health-score`）、`/patrols`（含 `templates`/`items`/`start`/`finish`/`report`）、`/wf-insts`（含 `approve`/`reject`）。**不新增后端接口**。

## 6. 构建与验收（本机实测）
```bash
cd miniapp
npm install                # 542 packages
npm run type-check         # vue-tsc --noEmit → 通过
npm run build:mp-weixin    # → dist/build/mp-weixin（app.json：4 tabBar / 11 页面）
npm run build:h5           # 额外验证通过
```

## 7. 上线注意
- `src/manifest.json` 的 `mp-weixin.appid` 现为占位 `touristappid`，**上线前替换为自有小程序 appid**。
- 小程序需在微信公众平台配置 **HTTPS 请求域名白名单**（`BASE_URL` 必须为已备案 HTTPS 域名）。
- 需按实际业务完成小程序**服务类目**选择与**隐私协议**配置。
- **真机未验证**（本机无微信开发者工具）：需导入 `dist/build/mp-weixin` 在开发者工具中联调。

## 8. 已知缺口与后续
- 粮情历史序列与概览汇总**已补齐**：后端新增只读接口 `GET /grainconds/series`（历史序列，支持 warehouse/metric/from/to/limit）与 `GET /reports/overview`（概览聚合：仓房/设备/在线/今日报警分级/在库/平均粮温）；移动端 `src/api/grain.ts`、`src/api/overview.ts` 在非 mock 模式直接消费（此前以 mock 兜底）。
- 巡仓「拍照」为占位（本地假路径），待接主工程文件上传接口。
- `@dcloudio/uni-app` 的 peer 要求 `@dcloudio/types@3.4.31`，本工程锁定 `3.4.8`（模板实测值），用 `miniapp/.npmrc` 的 `legacy-peer-deps=true` 放行；如需严格对齐 peer，可改用 `3.4.31` 并移除该行。