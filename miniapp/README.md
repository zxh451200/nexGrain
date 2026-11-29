# nexGrain 粮情检测 · 移动端小程序（miniapp）

粮情检测系统的移动端终端，覆盖 **巡仓任务 / 粮情 / 报警处置 / 审批待办 / 概览** 主链路。
本工程是 NexAdmin 仓库下新增的**独立工程**（目录 `miniapp/`），不在框架清单 `framework_paths` 内，
`nexadmin upgrade` 不会覆盖它；升级时也无需改动本目录之外的任何文件。

## 1. 技术栈决策与理由

| 维度 | 结论 |
|---|---|
| 框架 | **uni-app（Vue3 + TypeScript + Vite）** |
| 覆盖端 | 微信小程序（主）+ H5 + App，一套代码多端产出 |
| 生态/授权 | uni-app 采用 Apache-2.0，Vue3/Vite 为 MIT，**无商业授权与合规风险** |
| 社区与资料 | 国内文档/社区活跃，政企项目落地案例多，招人与维护成本低 |
| 与主工程关系 | 独立工程、独立依赖树，主工程前端（`web/`）继续用 React 响应式 Web + 大屏，互不影响 |

为什么不用其它方案：

- **原生小程序（WXML/WXSS）**：无法复用 H5/App，多端要重写，长期维护成本高。
- **Taro（React）**：可行，但本项目终端以“轻交互、多页面表单/列表”为主，uni-app 在移动端组件与
  小程序能力封装上更贴近开箱即用；且小团队更易上手。
- **Flutter / React Native**：需独立发布 App 包，微信小程序端仍需另做一套，投入产出比低。

> 结论：先用 uni-app 落地微信小程序（政企现场实际使用终端），H5 作为联调/兜底形态，App 包后续按需开启。

## 2. 目录说明

```
miniapp/
├── package.json          依赖与脚本（精确版本，无 ^ / ~ / latest）
├── .npmrc                legacy-peer-deps 说明（见 §6 已知问题）
├── vite.config.ts        Vite + @dcloudio/vite-plugin-uni
├── tsconfig.json         TS 配置（@/* → src/*）
├── index.html            H5 入口
├── src/
│   ├── App.vue           全局样式与设计令牌出口（.card/.btn/.tag 等语义类）
│   ├── main.ts           应用入口（createSSRApp）
│   ├── pages.json        tabBar（概览/粮情/报警/我的）+ 全部页面注册 + 导航栏标题
│   ├── manifest.json     name=nexGrain 粮情检测；mp-weixin appid=touristappid（占位）；h5 配置
│   ├── theme.scss        语义色令牌（主色/成功/警告/危险/文字/背景/边框）+ 尺寸令牌 + CSS 变量 mixin
│   ├── uni.scss          自动注入各 scss 块，仅 @import theme.scss
│   ├── api/
│   │   ├── request.ts    统一请求封装（baseURL / Bearer token / {code,data,message} 解析 / USE_MOCK）
│   │   ├── mock.ts       确定性 mock 数据（200~500ms 延时，结构与真实接口一致）
│   │   ├── types.ts      与主工程对齐的数据契约类型
│   │   ├── auth.ts       /auth/login、/auth/captcha、/auth/me、/auth/logout
│   │   ├── grain.ts      /grainconds（列表/明细）、/grainconds/ingest
│   │   ├── alarm.ts      /alarms、/alarms/:id、/alarms/:id/status、/alarms/health-score
│   │   ├── patrol.ts     /patrols（含 templates/items/start/finish/report）
│   │   ├── approve.ts    /wf-insts（含 approve/reject）
│   │   └── overview.ts   概览聚合（bases/devices/alarms）
│   ├── store/user.ts     极简登录态（reactive + storage 持久化，不引 pinia）
│   ├── utils/            storage / format / labels（业务码→中文标签与语义色类名）
│   ├── components/       StateView（加载/空/错误）、MetricCard、StatusTag、BarChart、ScoreBar
│   ├── pages/
│   │   ├── index/index       概览
│   │   ├── grain/grain       粮情-仓房列表（可搜索）
│   │   ├── grain/detail      仓房详情（指标卡 + 近 24h 趋势 + 六维评分）
│   │   ├── alarm/alarm       报警中心（级别/状态筛选）
│   │   ├── alarm/detail      报警详情 + 处置（意见必填，状态机推进）
│   │   ├── patrol/patrol     巡仓任务（待执行/进行中/已完成）
│   │   ├── patrol/report     巡仓上报（选仓房/检查项勾选/异常描述/拍照占位/提交）
│   │   ├── approve/approve   审批待办
│   │   ├── approve/detail    审批详情（通过/驳回）
│   │   ├── mine/mine         我的（用户/角色、切换账号、关于）
│   │   └── login/login       登录（账号/密码/验证码占位）
│   └── static/logo.png
└── dist/                 构建产物（build:* 输出，已 gitignore）
```

## 3. 命令

```bash
cd miniapp
npm install                 # 安装依赖（见 §6 说明）

npm run dev:h5              # H5 开发（默认 http://localhost:5174）
npm run build:h5            # H5 构建
npm run dev:mp-weixin       # 微信小程序开发（产物 dist/dev/mp-weixin，用微信开发者工具导入）
npm run build:mp-weixin     # 微信小程序构建（产物 dist/build/mp-weixin）
npm run type-check          # vue-tsc --noEmit 类型检查
```

## 4. 与主工程对接

**统一响应**：`{ code, message, data }`，`code === 0` 为成功；分页数据为 `{ list, total, page, pageSize }`。
ID 一律字符串（雪花主键），前端不做数值运算。

**baseURL**：`src/api/request.ts` 的 `BASE_URL`，默认 `http://localhost:8080/api/v1`（主工程 `/api/v1`）。
接入真实环境时改为实际域名（小程序需 HTTPS 并配置域名白名单）。

**token**：登录成功后 `accessToken` 写入本地存储（key `nexgrain_access_token`），请求统一注入
`Authorization: Bearer <accessToken>`；401 自动清理登录态并跳转登录页。

**mock 开关**：`src/api/request.ts` 的 `USE_MOCK`（默认 `true`）。置为 `false` 后所有 `src/api/*.ts`
自动切到真实接口，页面代码无需改动。

**接口口径来源**：`docs-biz/03-接口契约.md`（统一 CRUD、额外动作、BPMN 审批）与 patrol 模块契约。
已对齐的路径示例：`GET /grainconds`、`POST /alarms/:id/status`、`GET /wf-insts`、`GET /patrols`、
`POST /patrols/:id/finish`、`POST /auth/login`（见 `core/auth/handler.go`）。

> 注意：契约中报警处置接口是 `POST /alarms/:id/status`（状态机 open→acked→resolved），
> **没有** `/alarms/:id/handle`；处置意见随请求体一并提交。

## 5. 上线注意（微信小程序）

- **类目**：需选择与“粮食仓储/工业物联网”相符的服务类目，部分类目需资质材料。
- **appid**：`src/manifest.json` 的 `mp-weixin.appid` 现为占位 `touristappid`，**上线前必须替换**为自有 appid。
- **域名白名单**：小程序只允许 HTTPS 请求，需在微信公众平台配置 `request 合法域名`（主工程 API 域名）。
- **隐私协议**：涉及“拍照/相册”等能力需在小程序后台完成用户隐私保护指引配置；本工程当前为拍照**占位**。
- **登录**：当前为账号密码 + 验证码占位；如需微信一键登录，后续在主工程按 `auth.Provider` 扩展点接入 `code2session`。
- **发布流程**：`npm run build:mp-weixin` → 微信开发者工具导入 `dist/build/mp-weixin` → 上传/提交审核。

## 6. 已知问题 / 待办

- **peer 依赖冲突**：`@dcloudio/uni-app@3.0.0-5020420260813003` 声明 peer `@dcloudio/types@3.4.31`，
  而本工程按模板实测版本锁定 `@dcloudio/types@3.4.8`（精确版本、无 caret）。为不擅自改版本，
  在 `miniapp/.npmrc` 中开启 `legacy-peer-deps=true` 放行；如需清理该提示，可将 `@dcloudio/types`
  升到 `3.4.31`。
- **趋势数据**：已接后端只读接口 `GET /grainconds/series`（历史序列）；概览汇总走 `GET /reports/overview`（两者见 `docs-biz/03` §3）。mock 模式仍为确定性生成；
  真实模式下由 `/grainconds` 当前值兜底，待主工程补历史接口后替换 `src/api/grain.ts` 的 `getWarehouseDetail`。
- **概览聚合**：主工程无专用汇总接口，`src/api/overview.ts` 以 `bases/devices/alarms` 列表聚合；
  库存量/平均粮温在真实模式下暂置 0，待补汇总接口。
- **拍照上传**：当前为占位（本地假路径），需接主工程文件上传接口后替换。
- **i18n**：政企单语言（zh-CN），按需求**不引入** vue-i18n。

## 7. 边界说明（为什么放在这里不受升级影响）

- 本工程位于 `miniapp/`，不在 NexAdmin 的框架清单（`core/ modules/ pkg/ cmd/ web/ migrations/framework/ docs/ deploy/ scripts/ config/default.yaml`）内，
  `nexadmin upgrade` 不会覆盖、也不校验本目录。
- 本工程**不修改**主工程任何文件（`web/**`、`internal/**`、`go.mod`、`web/package.json` 等），
  依赖与构建完全自包含；对接只通过 HTTP 接口与契约。
## 8. 验收记录（本机实测）

| 命令 | 结果 |
|---|---|
| `npx --yes degit dcloudio/uni-preset-vue#vite-ts miniapp` | ✅ 成功（落了官方 vite-ts 模板起步） |
| `npm install` | ✅ 成功：`added 542 packages in 4m` |
| `npm run type-check`（`vue-tsc --noEmit`） | ✅ 通过（无输出、退出码 0） |
| `npm run build:mp-weixin` | ✅ `DONE Build complete.` 产物 `dist/build/mp-weixin/` |
| `npm run build:h5` | ✅ `DONE Build complete.`（额外验证 H5 端） |

环境：Windows / PowerShell，Node `v26.11.1`，npm `11.20.0`。

安装时出现一次 peer 冲突（`@dcloudio/uni-app` 要求 `@dcloudio/types@3.4.31`，本工程锁定 `3.4.8`），
已按 §6 说明用 `.npmrc` 的 `legacy-peer-deps=true` 放行，未擅自改动锁定版本。

> 小程序端真机/开发者工具运行需自行在微信开发者工具导入 `dist/build/mp-weixin`（本机未安装开发者工具，未做真机验证）。