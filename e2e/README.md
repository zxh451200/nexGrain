# e2e 冒烟测试（用户区）

粮情大屏（四场景）+ 表样「字段映射」表格的端到端 UI 冒烟，覆盖两类历史真 bug：

1. **mock 路由遮蔽**：`web/src/pages/report/report.mock.ts` 的 `GET /reports/:id` 若排在 `/reports/overview` 之前，会把大屏/工作台的只读聚合桩吞掉
   → 断言「概览 KPI 有真实数据（无「—」）」。
2. **ECharts `setOption` 默认 merge**：大屏多场景复用图表实例，容易出现上一场景 series / 坐标轴残留
   → 断言各场景 `[data-echart]` 容器的 `series` 数量（如 概览 `[3,1]`、粮情 `[4,1]`、驾驶舱 `[1,3]`、预警处置 无图表）。

## 运行

```bash
# 依赖：web 下已声明 playwright-core（精确版本），浏览器用系统已有的 ms-playwright 缓存
cd web && npm install

# 自起 dev server（默认 5199），跑完自动关闭
node e2e/smoke.mjs

# 或复用已在跑的 dev server
node e2e/smoke.mjs --base-url http://localhost:5173

# 指定截图目录 / 保留浏览器不退出
node e2e/smoke.mjs --out e2e/out --keep-open
```

若本机没有 Chromium 缓存：先 `npx playwright install chromium`，或设 `PLAYWRIGHT_EXECUTABLE` 指向 chrome 可执行文件（脚本也会读 `CHROME_PATH`）。

## 说明

- 脚本走 **mock 模式**（`VITE_MOCK` 默认开启），登录用 `admin / admin123`；会先把 `localStorage['mock-initialized']` 置为 `true` 跳过初始化向导。
- 断言 `series` 数量依赖 `web/src/pages/screen/EChart.tsx` 里 **仅 DEV 生效** 的测试钩子（`data-echart` 属性 + `__echart` 实例），生产构建不挂。
- 退出码：`0` 全通过、`1` 有断言失败、`2` 脚本异常（未找到浏览器 / dev server 起不来等）。
- 稳定性：浏览器用 `chromium.launchServer + connect` 启动（拿到真实 PID，结束时按进程树强杀）；`close()` 有超时兜底、脚本有 8 分钟看门狗、Windows 下用 `taskkill /T` 结束 vite 进程树 —— 无人值守复跑不会挂住或残留进程。
- 截图默认落在 `e2e/out/`，属本地调试产物，无需纳入版本管理。

## 覆盖范围（37 项断言）

- 大屏四场景 Tab + 各场景图表 `series` 结构（概览 / 粮情 / 驾驶舱各 2 个图且都有 series，预警处置 0 图）；**切回概览与首次进入逐项一致**（防 ECharts `setOption` merge 残留回归）——断言只看结构与一致性，不写死条数，避免随 mock 数据变化而脆断。
- 概览 KPI 非「—」+ **趋势曲线走真数据分支**（页脚显示「取自粮情采集记录」，防 mock 路由遮蔽 404 回归）；回落演示分支由 `buildTrend` 直测覆盖。
- `buildTrend` **两条分支**：单点/空数据 → 回落演示序列；同仓房 ≥2 个温度点 → 真序列（含仓房名 / 标签 / 湿度对齐）。经 `ScreenPage.tsx` 的**仅 DEV** 接缝 `globalThis.__buildTrend` 直接单测，无需真实后端。
- 表样「字段映射」表格 ↔ JSON 双向同步、非标量映射保留提示、非法 JSON 标红且不丢表格行。
- **官方表样（内置只读）**：表样模板页「官方表样」弹窗列出 8 张官方表样（`1207/1208/1301/1302/1303/1304/1305/1501`）且含逐字段口径列（字段标识 / 取数口径），对应 `docs-biz/18` 与后端 `GET /report-templates/official`。
- **监管上报令牌签名**：`/regreport` 页展示上报通道与令牌签名（`access_token`：`plain` 明文 2020 兼容 / `sm2` 国密 2022 待框架方），对应 `GET /regreports/uploaders` 的 `uploaders` + `signers`。
- **视频联网历史回放**：`/videolink` 页出现「历史回放」入口 → 点开弹窗展示回放记录（`POST /videolinks/:id/record-info` 的 mock 桩；GB/T 28181 RecordInfo 信令，只做信令、不落库）与「最近 24 小时」时间窗提示，对应后端 `internal/x/sip`、`internal/modules/videolink/recordinfo.go` 与 `docs-biz/17`。
- **全站 32 个业务页面**逐页冒烟：非 404、非空白、无未捕获 JS 错误；页面清单从各 `route.tsx` 读取，随代码自动同步（新增页面会自动纳入）。为规避 vite dev「整页重载重下整套未打包模块」导致的 `ERR_INSUFFICIENT_RESOURCES` 空白页，遍历改用 **SPA 内跳转**（点侧边栏链接，回退 `pushState + popstate`），仅在整页加载失败时才回落 `goto`。
- **告警处置闭环**（`/alarm`）：列表存在「未处置」行 → 点「接单」后未处置数 -1、已接单数 +1 → 点「处置完成」并在确认弹窗确认后该行不再有推进入口（`open → acked → resolved` 逐级推进，与后端 `internal/modules/alarm/rule.go` 状态机一致），且列表出现「已处置」归档态。
- **药剂流转 + 双人复核**（`/pesticide`）：在库药剂点「流转」→ 复核人填当前登录账号（与提交人相同）被判非法并提示后端原因 → 改成复核人 `liqiang` 且选「通过」后流转成功（在库 → 已领用）→ 「台账」里新增一条「领用」记录且带复核人（关键环节双人复核，见 docs-biz/01、reference 17 国粮仓〔2026〕197 号）。
- 全局：无未捕获的页面 JS 错误。

## 聚焦脚本：损溢核算（stock）

```bash
node e2e/losssurplus.mjs --base-url http://localhost:5199
```

登录后打开 `/stock` 页 → 「损溢核算」弹窗，验证 mock 桩链路：`GET /stocks/loss-surplus/spec`（口径）→ 填 1 条货位（入库 1,000,000 / 出库 970,000，入库水分 14 / 平仓 12.5 / 出库 11.5）→ 「试算」返回口径字段且结论为「损耗（情形一：水杂减量内）」→ 「生成损溢单」后最近列表出现记录 → 无未捕获 JS 错误。对应后端 `internal/modules/stock/loss.go`（国粮仓规〔2025〕296 号）与 `docs-biz/10` §7。
## 聚焦脚本：采集数据质量校验（graincond）

```bash
node e2e/dataqa.mjs --base-url http://localhost:5199
```

登录后打开 `/graincond` 页 → 「数据质量」弹窗（打开即对样例点集体检），验证 mock 桩链路：`GET /grainconds/quality/spec`（口径）+ `POST /grainconds/quality`（体检，只读）→ 展示 6 类问题编码（缺失 / 超量程 / 冻结 / 跳变 / 时钟偏移 / 乱序重复）与汇总计数 → 「体检当前页」切换数据源 → 无未捕获 JS 错误。对应后端 `internal/x/dataqa` 与 `internal/modules/graincond/quality.go`，及 `docs-biz/09` §22。
## 聚焦脚本：电子单证存证（docseal）

```bash
node e2e/docseal.mjs --base-url http://localhost:5199
```

登录后打开 `/docseal` 页 → 单证存证台账（`GET /docseals`）+ 「查看留痕链」弹窗（`GET /docseals/chain`、`GET /docseals/spec`），验证哈希链版本列表与「校验通过」结论、留痕口径展示 → 无未捕获 JS 错误。对应后端 `internal/modules/docseal`（只读 `biz_doc_seal`）与 `internal/x/edoc`，及 `docs-biz/03` 接口表。
## 聚焦脚本：应急演练与培训（emergency）

```bash
node e2e/emergency.mjs --base-url http://localhost:5199
```

登录后打开 `/emergency` 页 → 演练 / 培训台账（`GET /emergencies`）→ 对未完成记录点「完成登记」（`POST /emergencies/:id/complete`，含确认弹窗）→ 断言成功提示、完成登记入口数由 2 → 1、无未捕获 JS 错误。对应后端 `internal/modules/emergency`，及 `docs-biz/08` §3.2、`docs-biz/03` §12。\n\n## 聚焦脚本：出入库与轮换作业（stockio）\n\n```bash\nnode e2e/stockio.mjs --base-url http://localhost:5199\n```\n\n登录后打开 `/stockio` 页 → 出入库 / 轮换单据台账（`GET /stockios`）→ 对草稿单据依次点「作废」（`POST /stockios/:id/cancel`）与「确认」（`POST /stockios/:id/confirm`，均含确认弹窗）→ 断言成功提示、草稿入口数递减、列表出现「已作废 / 已完成」徽标、无未捕获 JS 错误。对应后端 `internal/modules/stockio`（`GET /stockios/spec` 口径 + 状态机 draft→done/canceled），及 `docs-biz/00` §35、`docs-biz/03` §14。

## 聚焦脚本：主数据与编码变更（masterdata）

```bash
node e2e/masterdata.mjs --base-url http://localhost:5199
```

登录后打开 `/masterdata` 页 → 主数据变更台账（`GET /masterdatas`）→ 对草稿记录点「审批通过」（`POST /masterdatas/:id/approve`，含确认弹窗）→ 断言成功提示、「生效应用」入口数由 2 → 3（draft → approved）、无未捕获 JS 错误。对应后端 `internal/modules/masterdata`，及 `docs-biz/03` §12。
## 聚焦脚本：细粒度动作权限码（graincond / regreport / quantity）

```bash
node e2e/actions.mjs --base-url http://localhost:5199
```

登录后依次打开 `/graincond`（「模拟采集」→ `graincond:collect`）、`/regreport`（行内「上报」→ `regreport:send`）、`/quantity`（行内「账实比对」→ 弹窗填容差并提交 → `quantity:check`）、`/workflow` 单据页（行内「提交 / 同意 / 驳回」→ `workflow:submit` / `workflow:approve` / `workflow:reject`，含提交流转 `draft → pending`），断言这些**按钮码**对应的入口「可见且可用」（成功提示 / 弹窗实时预览 / 提交结果 / 状态流转），覆盖本轮 **7 个**权限码拆分（详见 `docs-biz/01` §3、`docs-biz/03` §3）。共 **11 项断言**。

## 已知覆盖缺口

- 大屏「真数据分支」的**页面级**路径已在 mock 下覆盖：`web/src/pages/graincond/graincond.mock.ts` 提供「1 号仓同一仓房 ≥2 个温度点」的一组记录，页面底部因此显示「取自粮情采集记录」而非演示数据（e2e 即断言这一点）。
  真实后端走**同一条** `buildTrend` 路径（数据源同为 `GET /grainconds`），差别仅在数据本身；接入甲方点表后无需改页面逻辑。纯函数两条分支另有直测（`__buildTrend` DEV 接缝）。
- 图表断言只校验 `series` 数量与坐标轴不再残留，不做像素级比对。
- 页面冒烟只断言「能打开、非 404、无 JS 错误」；**页面级**业务动作交互已覆盖「告警处置闭环」（`smoke`）、「药剂流转 + 双人复核」（`smoke`）、以及细粒度按钮码动作「模拟采集 / 上报 / 账实比对 / 审批提交」（`e2e/actions.mjs`），另有 `calib`/`dataqa`/`docseal`/`emergency`/`losssurplus`/`masterdata` 六个聚焦脚本；`duty`（值班交接）另由 `e2e/duty.mjs` 覆盖；第 39 轮三项新功能（标准点表库 / GB28181 参数清单 / 官方表样比对）由 `e2e/p39.mjs` 覆盖；不合格处置由 `e2e/quality.mjs` 覆盖，审批会签 / 加签 / 回退由 `e2e/workflow.mjs` 覆盖（见下文聚焦脚本）；安全生产审批 / 闭环与隐患整治由 `e2e/safety.mjs` 覆盖，智能巡仓状态流转由 `e2e/patrol.mjs` 覆盖，智能控制下发 / 任务（含「下达指令」确认弹窗与「已入队一条下发任务」提示）由 `e2e/control.mjs` 覆盖（见下文聚焦脚本）；监管上报 / 库存保管生命周期 / 设备点表亦分别由 `e2e/regreport.mjs` / `e2e/stock.mjs` / `e2e/device.mjs` 覆盖（见下文聚焦脚本）；`regreport` 上报失败 / 断点续传分支与设备点表行级编辑亦已纳入运行期覆盖；框架区导出中心（`/jobs` 任务列表 / 下载 / 重试 / 删除）由 `e2e/exportcenter.mjs` 覆盖，能耗碳排（列表 / 筛选 / 增删改闭环）由 `e2e/energy.mjs` 覆盖；领域知识库（文档台账 CRUD + 智能问答）、门禁「仓门异动」（处置状态机 `open → acked → closed`）分别由 `e2e/kb.mjs` / `e2e/door.mjs` 覆盖；消防安防处置状态机（`normal → alarm → acked → closed`）与 AI 视频分析处置（`pending → confirmed / ignored`）分别由 `e2e/security.mjs` / `e2e/videoai.mjs` 覆盖；报表中心台账 / 表样模板 CRUD、数量监测台账与账实核对、基础数据（含字典编码两代口径）分别由 `e2e/report.mjs` / `e2e/quantity.mjs` / `e2e/base.mjs` 覆盖；报警中心（规则干跑 / AI 预警评估 / 粮情健康评分，另含规则 CRUD）由 `e2e/alarm.mjs` 覆盖；药剂台账 CRUD / 流转台账只读弹窗 / 异步导出由 `e2e/pesticide.mjs` 覆盖；粮情质量答疑（台账 CRUD + `/grainqa/ask` + `/grainqa/report-advice`）、视频联网对接（CRUD + 在线率巡检 / 信令探测）、三维温度场与通风气流仿真（`POST /grainconds/airflow-sim`）分别由 `e2e/grainqa.mjs` / `e2e/videolink.mjs` / `e2e/thermal3d.mjs` 流程设计器（`/wf-defs` 定义 CRUD + 校验 + 图预览、实例列表 / 详情弹窗）由 `e2e/wfdesign.mjs` 覆盖，粮情大屏四场景（KPI / 轮播 / 告警列表 / 在线率 / 趋势真数据分支）由 `e2e/screen.mjs` 覆盖，业务工作台（概览指标 / 待办看板 / 快捷入口跳转）由 `e2e/workbench.mjs` 覆盖，技术选型与授权台账（三 Tab 表头 + 行数 + 徽标 + 关键词即时过滤，纯静态数据页）由 `e2e/extensions.mjs` 覆盖（均见下文聚焦脚本）。其余（告警非法流转、`patrol` 待执行直接 finish 补录等）仍只由后端单测覆盖（均已核实有专门单测）。
- 「药剂台账复核人」断言依赖弹窗宽度：台账弹窗已由 `lg` 改 `xl`，否则会落进 `DataTable` 640px 紧凑阈值、退化为只显示「时间 + 动作」两列。
- 告警处置闭环的「跳级 / 回退」被拒分支只在后端 `checkTransition` 单测覆盖：mock 拦截的是 axios 适配层，浏览器里无法直接用 `fetch` 打到 mock，UI 也不提供非法流转入口。
## 聚焦脚本：计量标定 / 防雷 参考项目与周期（calib）

```bash
node e2e/calib.mjs --base-url http://localhost:5199
```

登录后打开 `/calib` 页 → 点工具栏「参考项目与周期」按钮 → 只读弹窗（`GET /calibs/templates`）：断言列出 8 条参考项目（温度仪表 / 水分仪表 / 衡器 / 容重仪表 / 安全检测 / 防雷接地〔电阻检测、等电位连接〕/ 计量溯源）、均标注「待确认」、展示参考依据（GB/T 26882、JJG 539、JJF 1033 等）→ 无未捕获 JS 错误。对应后端 `internal/modules/calib/templates.go`（纯函数内置、`confirmed=false`），及 `docs-biz/09` §25、`docs-biz/03` 只读派生接口表。

## 聚焦脚本：小程序 H5（miniapp）

```bash
node e2e/miniapp-smoke.mjs            # 用已有 H5 产物（miniapp/dist/build/h5）
node e2e/miniapp-smoke.mjs --build    # 先 `uni build` 重建产物再跑
```

把 `miniapp/` 的 H5 构建产物当真实 SPA 跑一遍：纯 Node 静态服务器（SPA 回退 index.html）拉起产物 → mock 登录（点 `.btn` 登录按钮，默认 `keeper/123456`，hash 路由由 `/pages/login/login` 跳到概览）→ 断言概览 KPI / 健康评分、四个 tabBar 页（概览 / 粮情 / 报警 / 我的）各自的 mock 数据渲染、点击首条告警进入 `/pages/alarm/detail` 且详情渲染处置入口、运行期无未捕获 JS 错误。共 **10 项断言**；截图落 `e2e/out-miniapp/`。依赖：`miniapp/` 已 `npm install`（含 `@dcloudio/vite-plugin-uni`）与 `web` 的 `playwright-core`。
## 聚焦脚本：值班交接（duty）

```bash
node e2e/duty.mjs --base-url http://localhost:5199
```

登录后打开 `/duty` 页 → 值班交接台账（`GET /duties`）→ 对「待交接」行点「交接班」→ 确认弹窗（「确认记录本次交接班时间？」）→ `POST /duties/:id/handover` → 断言成功提示、该行「交接时间」由空 → 写入年份、无未捕获 JS 错误。共 **7 项断言**。对应后端 `internal/modules/duty`，及 `docs-biz/03`。
## 聚焦脚本：第 39 轮三项新功能（p39）

```bash
node e2e/p39.mjs                      # 自起 dev server（默认 5210，避开常被占用的 5199）
node e2e/p39.mjs --base-url http://localhost:5173
```

登录后依次验证：① 设备页「设备点表」Tab → 工具栏「标准点表库」→ 弹窗出现标题「标准点表库（样例）」、**4 组**样例点表（粮情测温 / 气体检测 / 虫害在线监测 / 在线水分）、样例测点（`TC-01-A-01`）与「下载全库 CSV」；② 视频联网页「对接参数清单」→ 弹窗标题「GB/T 28181 平台对接参数清单」、**4 组**参数（平台信息 / 注册与鉴权 / 媒体传输 / 目录与订阅）与「待甲方确认」徽标；③ 报表页「表样模板」Tab →「官方表样」→ 弹窗内「比对盖章件」区块 → 粘贴 `1101,dwdm,单位代码` → 点「比对」→ 出现汇总「参与比对的表样 N 张」与分组差异「一致」。共 **11 项断言**。对应后端 `internal/x/point/library.go`、`internal/modules/videolink/params.go`、`internal/modules/report/official_compare.go`。
## 聚焦脚本：质检不合格处置（quality）

```bash
node e2e/quality.mjs                       # 自起 dev server（默认 5211，避开 5199/5200/5210）
node e2e/quality.mjs --base-url http://localhost:5173
```

登录后打开 `/quality` 页 → 质检台账（`GET /qualities`）→ 对未处置行（样例 `QY-2026-0002`，结论为自由文本）点「不合格处置」→ 弹窗选择处置结论（`qualified|degraded|rejected`，脚本取「拒收退货」以免与原文重名）→ 提交 → 断言成功提示「处置完成，留痕版本 v1」、该行结论徽标变为所选结论、该行「不合格处置」入口消失（已处置不可重复处置）、无未捕获 JS 错误。共 **9 项断言**。对应后端 `internal/modules/quality`（`POST /qualities/:id/dispose`，经 `internal/x/edoc` 落一条防篡改留痕）与 `docs-biz/01`、`docs-biz/03`。

## 聚焦脚本：审批会签 / 加签 / 回退（workflow）

```bash
node e2e/workflow.mjs                      # 自起 dev server（默认 5212）
node e2e/workflow.mjs --base-url http://localhost:5173
```

登录后打开 `/workflow` 审批中心（`/wf-defs*` / `/wf-templates` / `/wf-insts*`，四个页签）→ ①「会签待办单」停在「双人复核（会签）」节点，点「同意」→ 断言当前节点推进到「库主任审批」、审批轨迹 3→4；②「磷化铝 2t」会签节点点「加签」（`countersign`）→ 断言轨迹新增「加签」记录；③「防护面具 20 套」当前「库主任审批」点「回退」（`rollback`）→ 断言节点回到「保管员初审」、下游表决记录被清空、轨迹新增「回退」；全程无未捕获 JS 错误。共 **20 项断言**。对应后端 `internal/x/bpmn`（会签 `mode:"all"`、加签、回退按可达集清空 votes）与 `docs-biz/03`。演示数据：`workflow.mock.ts` 仅加 1 条会签待办实例（不改 mock 路由）。
## 聚焦脚本：智能巡仓状态流转（patrol）

```bash
node e2e/patrol.mjs                        # 自起 dev server（默认 5214）
node e2e/patrol.mjs --base-url http://localhost:5173
```

登录后打开 `/patrol` 页 → 巡仓任务 / 检查项模板双 Tab → 「待执行」行「开始巡仓」→ 断言推进为「进行中」→ 打开「任务详情」看检查项明细 → 「异常上报」一条 → 断言明细 2→3 条 → 「完成巡仓」填结论 → 断言推进为「已完成」→ 无未捕获 JS 错误。共 **13 项断言**。对应后端 `internal/modules/patrol`（`POST /patrols/:id/{start,finish,report}`、`GET /patrols/:id/items`、`GET /patrols/templates`，状态机 `pending→in_progress→done`）与 `docs-biz/07`。注：状态机「待执行直接 finish 补录」分支仅由后端 / mock 覆盖（UI 未暴露该入口）。

## 聚焦脚本：安全生产审批 / 闭环 / 隐患整治（safety）

```bash
node e2e/safety.mjs                        # 自起 dev server（默认 5213）
node e2e/safety.mjs --base-url http://localhost:5173
```

登录后打开 `/safety` 页 → 安全生产台账（表头 + 真实数据）→ 对「待处理」行点「审批」→ 确认弹窗「确认审批通过该安全事项？」→ 断言成功提示、状态推进为「已审批」、审批入口消失 → 对另一行点「闭环」→「确认闭环该安全事项？」→ 断言状态「已闭环」且闭环入口消失（不可逆）→ 打开「隐患台账」弹窗并推进一条隐患（「整改」→ 断言动作变「验收」）→ 无未捕获 JS 错误。共 **18 项断言**。对应后端 `internal/modules/safety`（`POST /safeties/:id/{approve,close}`、`POST /safeties/:id/hazards/:hid/status`，隐患状态机 `open→rectified→verified→closed`）与 `docs-biz/01`、`docs-biz/03`。

## 聚焦脚本：智能控制下发与任务（control）

```bash
node e2e/control.mjs                       # 自起 dev server（默认 5215）
node e2e/control.mjs --base-url http://localhost:5173
```

登录后打开 `/control` 页 → 「控制台账 / 下发任务」双 Tab → 台账「下达指令」（先弹确认弹窗「确认下达该控制指令？… 入队一条…」→ 成功提示「已入队一条下发任务」，`POST /controls/:id/issue`，P0 仅登记 + 入队 `pending`，**绝不真下发**）→ 任务面板「下发」（dispatch，成功 toast）、失败任务「重试」（非严格模式 200 + `status=failed`，toast「已受理；下发失败将自动重试（断点续传）」，不误报成功）、「手动补跑下发」（`POST /controls/tasks/dispatch-due`）→ 断言任务列表计数变化 → 无未捕获 JS 错误。共 **17 项断言**。对应后端 `internal/modules/control`（`control_task` 表、`Dispatcher` / `MockDispatcher` 接缝、退避 1/5/15/60 分钟）与 `docs-biz/03`、`docs-biz/16`。
## 聚焦脚本：监管上报（regreport）

```bash
node e2e/regreport.mjs                      # 自起 dev server（默认 5216）
node e2e/regreport.mjs --base-url http://localhost:5173
```

登录后打开 `/regreport` 页 → 监管上报台账（标题 + 上传通道 + 「最近反馈」列 + 6 条样例）→ 断言「最近反馈」渲染 `last_code` / `last_message` / `next_retry_at`（如 `4001 · 报文校验不通过：期次格式错误 · 2026/03/15 09:30`）→ 行内「上报」→ 断言「上报成功」→ 对 failed 行「重试」→ 断言「重试成功」且状态 `failed → sent`（幂等、不误报）→ 打开「上报接口目录」弹窗断言内置接口编号与接口名（`1101` 单位信息 / `1207` 粮食库存数据 等 42 个）；另对 mock 的**确定性失败**记录「重试」断言提示「已受理；上报失败将自动重试（断点续传）」且该行仍为「失败」（不误报）→ 无未捕获 JS 错误。共 **12 项断言**。对应后端 `internal/modules/regreport`（`POST /regreports/:id/{send,retry}`、`GET /regreports/interfaces*`）与 `docs-biz/03`、`docs-biz/10`。注：已通过 `regreport.mock.ts` 内一条**确定性失败**记录（「仓储设施年报」`5001 · 省平台连接超时`，写未来 `next_retry_at`），把「上报失败 / 200 + `status=failed` / 断点续传」分支纳入运行期覆盖，与真实后端非严格模式语义一致。

## 聚焦脚本：库存保管生命周期（stock）

```bash
node e2e/stock.mjs                          # 自起 dev server（默认 5217）
node e2e/stock.mjs --base-url http://localhost:5173
```

登录后打开 `/stock` 页 → 库存台账（表头 + 真实数据）→ 断言「损溢核算」入口存在（不重复跑 `losssurplus` 用例）→ 打开「保管账卡生命周期」弹窗（`GET /stocks/:id/lifecycle`，只读）→ 断言展示 `储存年限` 与 `轮换状态`（如 `已储存 6 年` / `已超期，需轮换`）且**只读**（0 输入框、无写操作按钮，仅「关闭」）→ 台账导出入口点击后提示「已提交到导出中心」→ 无未捕获 JS 错误。共 **9 项断言**。对应后端 `internal/modules/stock`（`GET /stocks/:id/lifecycle`、`POST /stocks/export-async`）与 `docs-biz/03`。

## 聚焦脚本：设备点表与设备状态（device）

```bash
node e2e/device.mjs                         # 自起 dev server（默认 5218）
node e2e/device.mjs --base-url http://localhost:5173
```

登录后打开 `/device` 页 → 设备台账（表头 + 真实数据）→ 切「设备点表」Tab → 断言点表列表（表头 + 样例测点 `TC-101`）与工具栏（导入点表 / 下载模板 / 导出 CSV）→ 模板下载（捕获下载，文件名 `device-points-template.csv`，含固定表头 `device_code`）、导出 CSV（`device-points.csv`）→ 通过 `#device-points-csv` 粘贴 CSV 导入新增 1 条（toast「导入完成：新增 1 条，更新 0 条」）并断言列表出现 → 勾选该行批量「删除」（确认弹窗「此操作不可恢复」）并断言消失 → 行级「编辑点表」→ 改 `address` → 断言成功提示且列表该行寻址变化 → 回设备台账对离线行执行「上线」（`POST /devices/:id/status`，确认弹窗「确认上线该设备？」）→ 断言徽标 `离线 → 在线` → 无未捕获 JS 错误。共 **22 项断言**。对应后端 `internal/modules/device`（`/devices/points*`、`POST /devices/:id/status`）与 `docs-biz/05`。注：点表**行级「编辑」已补齐**（`PointFormDialog`，走 `POST /devices/points/import` 按 `device_code` 幂等 upsert，编码只读）；「新增」仍走导入（后端无 `PUT /devices/points/:id`，点表更新契约即 import upsert）。

## 聚焦脚本：导出中心（exportcenter）

```bash
node e2e/exportcenter.mjs                                   # 自起 dev server（默认 5219）
node e2e/exportcenter.mjs --base-url http://localhost:5173  # 复用已在跑的服务
```

登录后打开 `/jobs` 页（框架区导出中心）→ 断言表头（任务类型/状态/进度）与 mock 基线 2 行（「已完成」「失败」各一，失败行展示原因「没有符合条件的数据」）→ 「已完成」行点「下载」用 `waitForEvent('download')` 捕获浏览器下载并校验文件名 `users-20260116.csv` → 状态下拉切「失败」后仅剩 1 行（重置后类型下拉切「用户导出」仍为 2 行）→ 「失败」行点「重试」，出现 toast「已重新提交」并轮询至该行推进为「已完成」→ 「已完成」行点「删除」，确认弹窗命中「确定删除该任务及其结果文件？此操作不可恢复。」，确认后出现 toast「已删除」且列表行数 -1 → 无未捕获 JS 错误。共 **14 项断言**。对应框架模块 `web/src/framework/modules/exportcenter`（`/jobs*` 契约）。注：筛选栏是「先改下拉、再点『搜索』才生效」；重试的 mock 为 queued→running→success（600ms/步、约 4s），故断言「已完成行数 == 2」而非「失败行消失」。

## 聚焦脚本：能耗碳排（energy）

```bash
node e2e/energy.mjs                        # 自起 dev server（默认 5220）
node e2e/energy.mjs --base-url http://localhost:5173
```

登录后打开 `/energy` 页 → 断言标题 / 统计卡 / 月度趋势图与表格表头、mock 基线数据（共 17 条、当页 10 行）→ 关键字筛选（`3号立筒仓` → 共 3 条）与「重置」→ 仓房筛选（`2号浅圆仓` → 共 6 条）与「重置」→ 新增（空必填出现校验文案「请填写仓房/库区」→ 保存后总数 17→18）→ 编辑（改仓房后该行变化）→ 删除（确认弹窗命中「确定要删除吗？此操作不可恢复。」→ 确认后总数 18→17）→ 无未捕获 JS 错误。共 **14 项断言**。对应页面 `web/src/pages/energy` 与后端 `internal/modules/energy`。注：新增行 `id` 比种子数据小、按 id 倒序会落末页，故「列表 +1」以分页总数「共 N 条」断言；筛选须限定在 `FilterBar` 表单作用域内点「搜索」，否则会误点顶栏同名「全局搜索」。

## 聚焦脚本：领域知识库（kb）

```bash
node e2e/kb.mjs                             # 自起 dev server（默认 5225）
node e2e/kb.mjs --base-url http://localhost:5173
```

登录后打开 `/kb` 页 → 「文档台账」基线 3 条 → 关键词填「政策」并在 `FilterBar` 内点「搜索」后命中、点「重置」恢复全量 → 「新增文档」空标题保存提示必填「标题不能为空」，填写后保存列表 3 → 4 → 行内「查看」打开详情弹窗（分类 / 标签 / 正文）→ 「编辑」改标题保存后列表标题更新 → 「删除」确认弹窗命中「确定要删除吗？此操作不可恢复。」后列表 4 → 3 → 切「智能问答」Tab 提问「粮情测控」命中 N>0 片段且含评分 → 无未捕获 JS 错误。共 **16 项断言**。对应页面 `web/src/pages/kb`（路由 `/kb`，perm `kb:list`）与后端 `internal/modules/kb`（接口契约见 `docs-biz/03`）。

## 聚焦脚本：门禁管理 / 仓门异动（door）

```bash
node e2e/door.mjs                           # 自起 dev server（默认 5226）
node e2e/door.mjs --base-url http://localhost:5173
```

登录后打开 `/door` 页 → 标题「仓门异动」与表头关键列、基线 6 行 → 新增（表单 → 保存 → 列表 +1）→ 编辑（改「所在仓房」→ 该行变化）→ 处置状态推进（「确认」待处置 → 已确认 → 「闭环」→ 已闭环，终态无行动入口）→ 删除（确认弹窗 → 列表 -1）→ `FilterBar` 关键词筛选（「搜索」生效、「重置」恢复）→ 无未捕获 JS 错误。共 **14 项断言**。对应页面 `web/src/pages/door`（路由 `/door`，perm `door:list`）与后端 `internal/modules/door`（`/doors` 系列、迁移 `migrations/business/*/009_door.sql`）。注：该页无「远程开门 / 常开常闭」，真实动作是处置状态机 `open → acked → closed`。

## 聚焦脚本：消防安防台账与处置状态机（security）

```bash
node e2e/security.mjs                       # 自起 dev server（默认 5227）
node e2e/security.mjs --base-url http://localhost:5173
```

登录后打开 `/security` 页 → 标题「消防安防」与说明、表头 `设施名称 / 设施类型 / 安装位置 / 状态`、mock 基线 6 条且四种状态徽标齐全（正常 / 报警 / 已确认 / 已闭环）→ 新增（弹窗「新增设施」→ 保存 → toast「操作成功」，列表 6→7）→ 编辑（改名称 → toast「操作成功」→ 该行更新）→ 处置状态机推进（`POST /securities/:id/status`，对「库区周界声光警报器」：点「触发报警」（确认「确认该安防事件触发报警？」→ 正常→报警）→ 「确认」（报警→已确认）→ 「闭环」（已确认→已闭环，终态推进入口消失））→ 删除（确认弹窗命中「确定要删除吗？此操作不可恢复。」→ toast「操作成功」→ 列表 7→6）→ 关键字筛选「中控室」（限定 `FilterBar` 表单作用域内点「搜索」才生效）仅剩 1 行 → 无未捕获 JS 错误。共 **14 项断言**。对应页面 `web/src/pages/security`（路由 `/security`，perm `security:list`）与后端 `internal/modules/security`（`GET /securities`、`POST/PUT/DELETE /securities[/:id]`、`POST /securities/:id/status`，状态机 `normal→alarm→acked→closed`）。

## 聚焦脚本：AI 视频分析（videoai）

```bash
node e2e/videoai.mjs                        # 自起 dev server（默认 5228）
node e2e/videoai.mjs --base-url http://localhost:5173
```

登录后打开 `/videoai` 页 → 视频智能分析台账（`GET /videoais`）：表头 5 列 + 基线 6 行（待处置 2 / 已确认 2 / 已忽略 2）→ 在 `FilterBar` 表单内填「烟火」并点「搜索」命中 1 行、重置回到 6 行 → 「新增分析记录」先空表单校验「视频通道不能为空」，填表保存后列表 7 行且新行「待处置」→ 「编辑」改「识别行为」保存后行内容更新 → 行内「确认为真实事件」/「忽略」经确认弹窗推进 `POST /videoais/:id/status`（pending → confirmed / ignored）→ 「删除」确认后该行移除回到 6 行 → 无未捕获 JS 错误。共 **14 项断言**。对应页面 `web/src/pages/videoai`（路由 `/videoai`，perm `videoai:list`）与后端 `internal/modules/videoai`。注：登录后公告类遮罩弹窗会在整页加载后 1~3s 才出现，脚本按「连续 2.5s 无 dialog」等稳后再操作。

## 聚焦脚本：数量监测 / 账实核对（quantity）

```bash
node e2e/quantity.mjs                        # 自起 dev server（默认 5262）
node e2e/quantity.mjs --base-url http://localhost:5173
```

登录后打开 `/quantity` 页 → 页头标题 / 描述 + 表头 5 列 + 「共 6 条」基线 → 关键词筛选（先改条件再点「搜索」，重置复原）→ 新增（弹窗标题 + 「所在仓房不能为空」必填校验 + 保存后总数 7）→ 编辑（预填 + 保存后可见）→ 删除（确认弹窗文案 + 确认后总数回落 6）→ 「账实比对」弹窗完整闭环（容差默认 2% → 2% 容差内 1.51% / 改 1% 超容差实时预览 → 提交「异常」+ 预警提示 → 列表该行状态「正常 → 异常」）→ 无未捕获 JS 错误。共 **18 项断言**。对应页面 `web/src/pages/quantity`（路由 `/quantity`，perm `quantity:list`）与后端 `internal/modules/quantity`（`GET /quantities`、`POST/PUT/DELETE /quantities[/:id]`、`POST /quantities/:id/check`）。注：与 `e2e/actions.mjs` 分工——后者只验证「账实比对」按钮存在与弹窗基本可用，本脚本改为断言容差取值、偏差率预览、结论徽标与状态推进。

## 聚焦脚本：报表中心台账与表样模板 CRUD（report）

```bash
node e2e/report.mjs                          # 自起 dev server（默认 5261）
node e2e/report.mjs --base-url http://localhost:5173
```

登录后打开 `/report` 页 →「报表台账 / 表样模板」双 Tab → 台账基线 6 条与行操作（生成报表 / 编辑 / 删除）→ 新增（弹窗「新增报表」→ toast「操作成功」→ 合计 +1）→ 补数至 12 条覆盖分页（第 1 页 10 行、可翻页、第 2 页 2 行）→ 关键词筛「粮情」命中 1 条、重置恢复 → 编辑（弹窗「编辑报表」→ 新标题可检索）→ 生成（`POST /reports/:id/generate`，toast「报表已生成」、状态 `pending → generated`）→ 异步导出（`POST /reports/export-async`，toast「已提交到导出中心」）→ 切「表样模板」Tab（基线 3 条）→ 按「适用报表类型=quarterly」命中「仓储安全季报」→ 新增 / 编辑 / 删除表样（删除走确认弹窗）→ 官方表样弹窗轻量存在性 → 无未捕获 JS 错误。共 **17 项断言**。对应页面 `web/src/pages/report` 与后端 `internal/modules/report`（`/reports`、`/reports/:id/generate`、`/reports/export-async`、`/report-templates`）。注：表样 JSON ↔ 表格双向同步 / 官方表样 25 张（`e2e/smoke.mjs`）与官方表样 ↔ 甲方盖章件比对（`e2e/p39.mjs`）仍归原脚本，本脚本只做轻量存在性断言。

## 聚焦脚本：基础数据 / 字典编码（base）

```bash
node e2e/base.mjs                            # 自起 dev server（默认 5263）
node e2e/base.mjs --base-url http://localhost:5173
```

登录后打开 `/base` 页 → 列表与表头基线 → 关键词筛选「东库区」并重置 → 新增（空名称必填校验 + 保存后分页总数 +1 且新行可见）→ 编辑（行名更新、总数不变）→ 停用（`alertdialog` 确认「确认停用该库房？」→ 状态徽标「停用」）→ 删除（确认「确定要删除吗？」→ 总数 -1、行消失）→ 打开编码生成只读弹窗（空态文案 + 生成四级标识，切 `LS/T 1714-2018` / 2020 上报接口两代口径仓房段 24→25 位）→ 无未捕获 JS 错误。共 **18 项断言**。对应页面 `web/src/pages/base`（路由 `/base`，perm `base:list`）与后端 `internal/modules/base`（业务表 `biz_base*`）。

## 聚焦脚本：报警中心（alarm）

```bash
node e2e/alarm.mjs                           # 自起 dev server（默认 5260）
node e2e/alarm.mjs --base-url http://localhost:5173
```

登录后打开 `/alarm` 页 → 断言告警台账渲染与分页总数 → 关键词筛选（先改条件再点「搜索」）与重置 → 新增告警规则（总数 +1）→ 编辑阈值（25 → 26）→ 删除（确认弹窗）→ **规则干跑**弹窗（命中 / 未命中）→ **AI 预警评估**（必填校验 + 霉变 / 虫害风险结果）→ **粮情健康评分**（综合健康分 / 维度明细 / 处置建议）→ 无未捕获 JS 错误。共 **18 项断言**。对应页面 `web/src/pages/alarm`（路由 `/alarm`，perm `alarm:list`）与后端 `internal/modules/alarm`。注：告警**处置闭环**（接单 → 已处置）已由 `e2e/smoke.mjs` 覆盖，本脚本不重复；`DataTable` 多选批量删除亦未覆盖（只走单行删除）。

## 聚焦脚本：药剂管理（pesticide）

```bash
node e2e/pesticide.mjs                       # 自起 dev server（默认 5265）
node e2e/pesticide.mjs --base-url http://localhost:5173
```

登录后打开 `/pesticide` 页 → 台账表头与基线数据（`GET /pesticides`）→ 筛选（先改条件、再点「搜索」）与「重置」→ 新增必填校验 + 列表 +1（`POST /pesticides`）→ 编辑（`PUT /pesticides/:id`）→ 删除确认后 -1（`DELETE /pesticides/:id`）→ **流转台账只读弹窗**（`GET /pesticides/:id/ledger`，校验表头 / 记录且无提交按钮）→ 异步导出（`POST /pesticides/export-async`，toast「已提交到导出中心」）→ 无未捕获 JS 错误。共 **17 项断言**。对应页面 `web/src/pages/pesticide`（路由 `/pesticide`，perm `pesticide:list`）与后端 `internal/modules/pesticide`。注：**流转动作本身**（领用 / 归还 + 双人复核的「同人复核被拒 / 不同人通过」）由 `e2e/smoke.mjs` 覆盖，本脚本不重复（仅保留「行内存在流转入口」的轻量存在性）；异步导出后的轮询 / 下载归 `e2e/exportcenter.mjs`。

## 聚焦脚本：粮情质量答疑（grainqa）

```bash
node e2e/grainqa.mjs                         # 自起 dev server（默认 5264）
node e2e/grainqa.mjs --base-url http://localhost:5173
```

登录后打开 `/grainqa` 页 → 台账渲染（表头 + 3 条基线 + 分页「共 3 条」）→ 关键词 / 状态筛选（先改条件、再点「搜索」才生效）+ 重置 → 新增（必填校验 + 列表 +1）→ 编辑 → 详情弹窗 → **智能问答** `POST /grainqa/ask` → **周期报告建议** `POST /grainqa/report-advice` → 删除（确认后 -1）→ 无未捕获 JS 错误。共 **18 项断言**。对应页面 `web/src/pages/grainqa`（路由 `/grainqa`，perm `grainqa:list`）与后端 `internal/modules/grainqa`（`/grainqas` CRUD、`GET /grainqa/status`、`POST /grainqa/ask`、`POST /grainqa/report-advice`）。注：与 `e2e/kb.mjs`（知识库 `/kb/ask`，命中片段 + 评分）端点与文案不同、互不替代；`e2e/dataqa.mjs` 覆盖的是 graincond 页「数据质量」弹窗，与本页无关。

## 聚焦脚本：视频联网对接（videolink）

```bash
node e2e/videolink.mjs                       # 自起 dev server（默认 5266）
node e2e/videolink.mjs --base-url http://localhost:5173
```

登录后打开 `/videolink` 页 → 台账表头（对接平台 / 通道号 / 在线率 / 状态）与基线 5 行、「共 5 条」→ 关键字筛选「库内」命中 2 行（先改条件、再点「搜索」才生效）与重置恢复 5 行 → 新增必填校验（空「对接平台」→ 提示「对接平台不能为空」，不新增）→ 新增成功（列表 +1 至 6 条）→ **在线率巡检** `POST /videolinks/:id/check`（状态由「正常」回写「异常」）→ **信令探测** `POST /videolinks/:id/probe`（缺参记录 502 失败提示「未配置平台 IP / 设备编码，无法发起信令探测」；基线行成功提示「探测成功：通道 6 路 / 在线 6 路」）→ 编辑 `PUT /videolinks/:id` → 删除（确认弹窗「确定要删除吗？此操作不可恢复。」→ 列表 -1 回 5 条）→ 「对接参数清单」弹窗（`GET /videolinks/params`）与「历史回放」弹窗（`POST /videolinks/:id/record-info`）轻量存在性 → 无未捕获 JS 错误。共 **18 项断言**。对应页面 `web/src/pages/videolink`（路由 `/videolink`，perm `videolink:list`）与后端 `internal/modules/videolink`（`/videolinks` CRUD、`/:id/check`、`/:id/probe`、`/:id/record-info`、`/params`）。注：参数清单分组明细归 `e2e/p39.mjs`、回放记录明细归 `e2e/smoke.mjs`，本脚本只做轻量存在性断言；探测 502 会双 toast（全局 notify + 页面 catch），断言取「包含」。

## 聚焦脚本：三维粮情 / 通风模拟（thermal3d）

```bash
node e2e/thermal3d.mjs                       # 自起 dev server（默认 5267）
node e2e/thermal3d.mjs --base-url http://localhost:5173
```

登录后打开 `/thermal3d` 页 →「三维温度场 / 通风气流仿真」双 Tab → 三维温度场断言 KPI 四卡（最高 / 最低 / 平均 / 高温点）、温度色阶图例（温度分布 / 低温 / 高温 / 过热，`--chart-1..5` 五段色块）与 three.js 点云挂载容器（断言策略为「canvas ≥ 1 或挂载容器存在」，不做像素比对）→ 切「通风气流仿真」填 / 选参数（11 个数字输入 + 粮种 / 风道下拉）→「开始仿真」调只读接口 `POST /grainconds/airflow-sim` → 断言「仿真结果」11 项指标（平均风速 / 最大风速 / 可达风量 / 床层阻力 / 可达风量比 / 气流效率 / 预计冷却时长 / 预测粮温 / 冷却前沿高度 / 死角单元 / 网格）与单位，切换风道后结果随变，进风温度 ≥ 粮温时返回「提示」告警区块，「重置」回到空态 → 无未捕获 JS 错误。共 **16 项断言**。对应页面 `web/src/pages/thermal3d`（路由 `/thermal3d`，perm `monitor:screen`）与后端接口 `POST /grainconds/airflow-sim`。注：该页**没有**「仓房选择」控件（只有 KPI + 图例 + 点云 + 通风面板），故以「粮种 / 风道类型切换后的数据变化」替代；公告遮罩在**每次整页导航**都会重新挂载并弹一次，脚本用常驻后台关窗器 + 可重试点击兜底。

## 聚焦脚本：流程设计器（wfdesign）

```bash
node e2e/wfdesign.mjs                       # 自起 dev server（默认 5268）
node e2e/wfdesign.mjs --base-url http://localhost:5173
```

登录后打开 `/wfdesign` 页 →「流程定义 / 流程实例」双 Tab → 流程定义表头（key / name / status / version / updatedAt）与基线（`共 4 条`：3 已发布 + 1 草稿）→ 关键词筛选（先改条件、再点「搜索」才生效）+ 重置 → 「新增」打开表单填 key / name / definition → **流程校验** `POST /wf-defs/validate`（返回「校验通过」）→ 保存 `POST /wf-defs`（总数 +1）→ 行内「预览」打开 `WfGraphPreview`（节点 / 边）→ 删除走 `useConfirm` 确认弹窗（**只断言描述文案**，确认按钮为弹窗最后一个按钮）→ 总数 -1 → 切「流程实例」Tab：状态下拉筛选（`all/running/approved/rejected/cancelled`，先改条件再「搜索」）+ 重置 → 行内「预览」打开 `WfInstDetailDialog`（实例标题 / 当前节点 / 审批轨迹）→ 无未捕获 JS 错误。共 **19 项断言**。对应页面 `web/src/pages/wfdesign`（路由 `/wfdesign`，perm `workflow:def:list`）与后端接口 `GET/POST/PUT/DELETE /wf-defs`、`POST /wf-defs/validate`、`GET/POST /wf-insts`（与审批中心 `web/src/pages/workflow` 共用同一批接口，mock 源同 `web/src/pages/workflow/workflow.mock.ts`）。注：① 新增行 `id` 由 `genId()` 生成、比种子小，按 id 倒序会落末页 → 「+1/-1」用分页总数（`共 N 条`）+ `table tbody tr` 行数断言；② 实例详情弹窗「当前节点」中文节点名来自第二次 `/wf-defs/:id` 请求、分区标题先渲染，脚本断言前等待该文本出现；③ 实例表格「当前节点」列显示原始 key（如 `dual`），本地化节点名只在详情弹窗出现；④ 关窗器只匹配公告类弹窗，不误关本页表单 / 预览 / 确认弹窗。审批中心的会签 / 加签 / 回退动作另由 `e2e/workflow.mjs` 覆盖。

## 聚焦脚本：粮情大屏（screen）

```bash
node e2e/screen.mjs                         # 自起 dev server（默认 5269）
node e2e/screen.mjs --base-url http://localhost:5173
```

登录后打开 `/screen` 页（整页沉浸 `fixed inset-0 z-40`）→ 标题 / 描述 → 四场景 Tab（库区总览 / 粮情监测 / 预警处置 / 领导驾驶舱）→ 「暂停轮播 ⇄ 开始轮播」按钮切换文案 → 概览 4 个 KPI 磁贴取 `GET /reports/overview`（如 `52,400 t / 18 / 5 / 97.4%`，非「—」）→ 图表容器挂载（`[data-echart] ≥1 且 canvas ≥1`，**不做像素比对**）→ 趋势 series 数 = `buildTrend` 温度序列条数 → 页脚说明文案（走真数据时 `screen.liveNote`「曲线取自粮情采集记录（最近 10 条）…」）→ 粮情监测场景含「温湿度趋势（近7日）」「气体浓度」→ 预警处置场景含「未处置报警」列表（`GET /alarms` 9 行）+ 四档等级磁贴（低 3 / 中 2 / 高 1 / 严重 0）+ 等级徽标文案（高 / 中 / 严重）+ 处置状态文案（未处置 / 已确认 / 已处置）→ 领导驾驶舱含 KPI + 在线率 `97.4%` + 「409 / 420」提示 → 「退出大屏」返回上一页 → 无未捕获 JS 错误。共 **18 项断言**。对应页面 `web/src/pages/screen`（路由 `/screen`，perm `monitor:screen`）与数据源 `GET /reports/overview`（与工作台同接口，mock 在 `web/src/pages/report/report.mock.ts`）、`GET /alarms`、`GET /grainconds`。注：① 页面每 12s 自动轮播切场景，断言正文前先点「暂停」或直接点 Tab 固定场景；② `graincond` mock 里「1 号仓」有 2 个温度点 → `buildTrend` 走**真数据分支**（`real=true`、`rows=10`），故页脚显示 `liveNote`；湿度因无仓房 ≥2 个湿度点而回落演示序列，属设计内行为；③ `buildTrend` 两条分支另有 `e2e/smoke.mjs` 直测（DEV 接缝 `__buildTrend`）。

## 聚焦脚本：业务工作台（workbench）

```bash
node e2e/workbench.mjs                      # 自起 dev server（默认 5270）
node e2e/workbench.mjs --base-url http://localhost:5173
```

登录后打开 `/workbench` 页 → 标题「业务工作台」/ 描述 → 问候语（按时段变化：夜深了 / 早上好 / 中午好 / 下午好 / 晚上好，含登录人昵称）与角色徽标 → 概览 6 张 `StatCard`（仓房 / 设备 / 在线设备 / 今日告警 / 库存总量 / 平均粮温）数值取 `GET /reports/overview`（非「—」）→ 待办看板卡片数 = 当前账号**有权限**的模块数（`checkPerm`；`admin` 权限为 `*` → 9 张）+ 各卡片计数取自对应列表接口 `total`（`/alarms` 9、`/patrols?status=pending|in_progress` 2|2、`/workflows` 5、`/regreports` 6、`/qualities` 6、`/quantities` 6、`/pesticides` 5、`/doors` 6）→ 快捷入口按菜单组呈现（≥1 个链接）→ 点击待办卡片「告警记录」跳 `/alarm`、点击快捷入口「智能巡仓」跳 `/patrol`（断言 URL + 目标页标题）→ 无未捕获 JS 错误。共 **13 项断言**。对应页面 `web/src/pages/workbench`（路由 `/workbench`，无 perm 限制）与接口 `GET /reports/overview` + 各业务列表接口（复用 `total`）。注：卡片集合**随登录角色权限变化**（e2e 以 `admin` 登录、权限 `*`，故 9 张全出；`demo` / `operator` 会相应减少），脚本按实际渲染断言而非写死数量。

## 聚焦脚本：技术选型与授权台账（extensions）

```bash
node e2e/extensions.mjs                     # 自起 dev server（默认 5271）
node e2e/extensions.mjs --base-url http://localhost:5173
```

登录后打开 `/extensions` 页（**纯前端静态数据页，无后端接口**）→ 标题 / 描述 / 说明卡 / 来源说明 → 汇总行计数与 `data.ts` 一致（`components=27`、`banned=12`、`xc=7`，**运行时从 data.ts 读出、不写死**）→「已采用组件 / 禁选清单 / 信创与授权结论」三 Tab 各自表头与行数（components 表头 name / kind / purpose / license / commercial / stars / status / repo；banned 表头 name / license / reason / alternative；xc 表头 item / target / responsibility / current）→ 徽标语义（`commercial=yes→可商用`、`caution→需注意`；`status=adopted→已采用`、`evaluating→评估中`；`responsibility=framework→框架方`、`user→用户区`）→ `repo` 列为 http 的渲染为外链（`<a target="_blank">`，26 条）→ 关键词即时过滤（输入「Three.js」27→1 且目标行可见）+ 清空恢复 27 → 无未捕获 JS 错误。共 **19 项断言**。对应页面 `web/src/pages/extensions`（路由 `/extensions`，perm `monitor:extensions`），数据源 `web/src/pages/extensions/data.ts`（来源 `docs-biz/11`、`docs-biz/06`，文档更新需同步）。注：① 数据里 `commercial` 只有 `yes`(24)/`caution`(3)（无 `no`）、`status` 只有 `adopted`(17)/`evaluating`(10)（无 `banned`），故徽标断言只覆盖存在的档位；② `repo` 有 1 行为非 http（「其余 npm 直接依赖」→ 纯文本），其余 26 行为外链；③ 断言用 `[role="tabpanel"][data-state="active"]` 限定激活面板（Radix Tabs 非激活面板默认卸载），且桌面 `1440×900` 视口避免响应式列被吞。
## 聚焦脚本：SSO 应用管理（sso）

```bash
node e2e/sso.mjs --base-url http://localhost:5199
```

登录后打开 `/system/sso-apps` 页（框架内置 SSO「应用管理」，页面只读、脚本不改框架区）→ 断言标题「应用管理」与副标题含「统一登录」→ 3 条种子应用（企业邮箱 / OA 办公 / BI 报表）且每行 Client ID 以 `app_` 开头 → 点「新增应用」断言表单标题 → 填应用名称与回调地址保存 → 断言「操作成功」、列表 3 → 4，并关闭只显示一次的「应用密钥」弹窗 → 打开「密钥轮换」并断言弹窗标题「签名密钥」→ 无未捕获 JS 错误。共 **12 项断言**。对应框架页面 `web/src/framework/modules/sso/`（`SsoAppsPage.tsx` / `SsoAppFormDialog.tsx` / `KeyRotationDialog.tsx`）与 mock 桩 `sso.mock.ts`。

## 一键串跑全部聚焦脚本（run-all）

```bash
node e2e/run-all.mjs                        # 只起一个 vite，按顺序复用跑全部聚焦脚本（默认排除 smoke / miniapp-smoke）
node e2e/run-all.mjs --include-heavy        # 连 smoke / miniapp-smoke 两个重型脚本一起跑
node e2e/run-all.mjs --only control,energy  # 只跑指定脚本（可带或不带 .mjs 后缀）
node e2e/run-all.mjs --list                 # 只打印将被执行的脚本
```

只冷启一个 `vite`（`--strictPort`；端口被占或就绪超过 180s 会自动向后续号，默认从 5229 起），就绪后先用无头浏览器走一遍「登录 → `/dashboard`」**预热**（消除冷启动期首屏编译导致的导航超时），再把 `--base-url` 传给每个脚本复用同一服务，逐个串跑并实时转发输出；单个脚本失败自动重试一次（`--retries` 可调），最后汇总「PASS/FAIL + 断言数」。任一脚本最终失败（退出码非 0、或缺 `N 项全部通过` 汇总、或出现 `FAIL` 行）即整体退出码 1，便于提交前一把过。注：`miniapp-smoke.mjs` 自起静态服务，不接收 `--base-url`；单脚本默认 7 分钟上限（`--script-timeout` 可调）。本机实跑 23 个聚焦脚本 **23/23 全绿**（耗时约 58 分钟；其中 5 个脚本因冷启动首屏超时各重试 1 次后通过）。第 47 轮以 `--include-heavy` 复跑全部 **37 个脚本**（含 `smoke` / `miniapp-smoke`）**37/37 全绿**（耗时约 34 分钟）；`miniapp-smoke.mjs` 的汇总行已对齐统一口径（成功打印 `✓ N 项全部通过`、失败打印 `✗ X / Y 项失败`），因此 `--include-heavy` 亦能被正确解析。
