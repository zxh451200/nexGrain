// 来源：docs-biz/11-开源选型与授权台账 与 docs-biz/06-部署与信创，更新时同步。
// 本文件把两篇文档里的选型 / 授权结论如实转成结构化数据，供「技术选型与授权台账」页面展示；
// 文档更新（尤其 star 数、License 复核结果）时，请同步维护本文件。

export const SOURCE_NOTE = '来源：docs-biz/11-开源选型与授权台账 与 docs-biz/06-部署与信创，更新时同步。'

export type ComponentKind = 'runtime' | 'frontend' | 'capability' | 'engine'
export type Commercial = 'yes' | 'caution' | 'no'
export type ComponentStatus = 'adopted' | 'evaluating' | 'banned'
export type Responsibility = 'framework' | 'user'

export interface OpenComponent {
  /** 组件名 */
  name: string
  /** 类型：运行时依赖 / 前端库 / 能力层 / 引擎 */
  kind: ComponentKind
  /** 用途 */
  purpose: string
  /** 许可证（文档原文） */
  license: string
  /** SPDX 标识；GitHub 未能识别 / 多许可叠加者为「待核」 */
  spdx: string
  /** 可商用闭源自托管结论 */
  commercial: Commercial
  /** 仓库地址或说明 */
  repo: string
  /** Star 数（2026-10-18，近似值；空串表示未获取） */
  stars: string
  /** 采用状态 */
  status: ComponentStatus
  /** 备注 */
  note?: string
}

export interface BannedItem {
  /** 组件名 */
  name: string
  /** 许可证 */
  license: string
  /** 禁选理由（含许可 / 架构因素） */
  reason: string
  /** 替代品 */
  alternative: string
}

export interface XcItem {
  /** 维度：操作系统 / CPU / 数据库 / 缓存 / 对象存储 / 密码 … */
  item: string
  /** 目标形态 */
  target: string
  /** 责任方：框架方 / 用户区 */
  responsibility: Responsibility
  /** 现状 / 说明 */
  current: string
}

// §1 直接依赖 + §2 计划 / 备选组件（status: 已采用 / 评估中）
export const components: OpenComponent[] = [
  {
    name: 'Go',
    kind: 'runtime',
    purpose: '后端语言与运行时（go 1.25.0）',
    license: 'BSD-3-Clause',
    spdx: 'BSD-3-Clause',
    commercial: 'yes',
    repo: 'https://github.com/golang/go',
    stars: '139,000',
    status: 'adopted',
    note: '官方仓库，宽松许可',
  },
  {
    name: 'Gin',
    kind: 'runtime',
    purpose: '后端 HTTP 路由（v1.10.1）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/gin-gonic/gin',
    stars: '89,000',
    status: 'adopted',
    note: '框架区路由基于原生 Gin',
  },
  {
    name: 'GORM',
    kind: 'runtime',
    purpose: 'ORM（v1.25.12）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/go-gorm/gorm',
    stars: '40,000',
    status: 'adopted',
  },
  {
    name: 'go-sql-driver/mysql',
    kind: 'runtime',
    purpose: 'MySQL / MariaDB 驱动（v1.8.1）',
    license: 'MPL-2.0',
    spdx: 'MPL-2.0',
    commercial: 'yes',
    repo: 'https://github.com/go-sql-driver/mysql',
    stars: '15,000',
    status: 'adopted',
    note: 'MPL-2.0 为文件级弱 copyleft，作为未修改依赖可闭源分发，保留许可声明',
  },
  {
    name: 'jackc/pgx',
    kind: 'runtime',
    purpose: 'PostgreSQL 驱动底座（间接 v5.7.2；gorm.io/driver/postgres v1.5.11 建于其上）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/jackc/pgx',
    stars: '14,000',
    status: 'adopted',
  },
  {
    name: 'go-redis',
    kind: 'runtime',
    purpose: 'Redis / Valkey 客户端（v9.7.3）',
    license: 'BSD-2-Clause',
    spdx: 'BSD-2-Clause',
    commercial: 'yes',
    repo: 'https://github.com/redis/go-redis',
    stars: '22,000',
    status: 'adopted',
    note: '客户端许可宽松；服务端 Redis 版本许可见「禁选清单」',
  },
  {
    name: 'Viper',
    kind: 'runtime',
    purpose: '配置加载（v1.15.0）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/spf13/viper',
    stars: '30,000',
    status: 'adopted',
  },
  {
    name: 'zap',
    kind: 'runtime',
    purpose: '日志（v1.27.0）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/uber-go/zap',
    stars: '25,000',
    status: 'adopted',
  },
  {
    name: 'golang-jwt',
    kind: 'runtime',
    purpose: 'JWT 鉴权（v5.2.2）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/golang-jwt/jwt',
    stars: '9,200',
    status: 'adopted',
  },
  {
    name: 'React',
    kind: 'frontend',
    purpose: '前端框架（18.3.1）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/facebook/react',
    stars: '251,000',
    status: 'adopted',
  },
  {
    name: 'Vite',
    kind: 'frontend',
    purpose: '前端构建（5.4.21）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/vitejs/vite',
    stars: '83,000',
    status: 'adopted',
  },
  {
    name: 'TailwindCSS',
    kind: 'frontend',
    purpose: '原子化样式（3.4.19）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/tailwindlabs/tailwindcss',
    stars: '98,000',
    status: 'adopted',
  },
  {
    name: 'TanStack Query',
    kind: 'frontend',
    purpose: '数据请求 / 缓存（5.104.3）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/TanStack/query',
    stars: '50,000',
    status: 'adopted',
  },
  {
    name: 'TanStack Table',
    kind: 'frontend',
    purpose: '表格内核（8.21.3）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/TanStack/table',
    stars: '28,000',
    status: 'adopted',
  },
  {
    name: 'TanStack Virtual',
    kind: 'frontend',
    purpose: '长列表虚拟化',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/TanStack/virtual',
    stars: '7,150',
    status: 'evaluating',
    note: '当前未在 package.json 直接声明；react-table 8.x 自带行虚拟化，如需独立虚拟化再加此依赖',
  },
  {
    name: 'ECharts',
    kind: 'frontend',
    purpose: '图表（5.6.0）',
    license: 'Apache-2.0',
    spdx: 'Apache-2.0',
    commercial: 'yes',
    repo: 'https://github.com/apache/echarts',
    stars: '68,000',
    status: 'adopted',
    note: 'Apache 软件基金会项目',
  },
  {
    name: 'Three.js',
    kind: 'frontend',
    purpose: '3D 可视化 / 数字孪生（0.186.1）',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/mrdoob/three.js',
    stars: '117,000',
    status: 'adopted',
  },
  {
    name: '@types/three',
    kind: 'frontend',
    purpose: 'Three.js 类型定义（0.186.0）',
    license: 'MIT（GitHub 未自动识别，标「待核」）',
    spdx: '待核',
    commercial: 'yes',
    repo: 'https://github.com/DefinitelyTyped/DefinitelyTyped',
    stars: '51,000',
    status: 'adopted',
    note: '仅编译期类型，不进入产物；star 为 DefinitelyTyped 聚合仓库，非单包',
  },
  {
    name: '其余 npm 直接依赖',
    kind: 'frontend',
    purpose: 'react-router-dom / zustand / zod / axios / recharts / lucide-react / dompurify / @radix-ui/* / @tiptap/* 等（UI / 状态 / 表单 / 富文本）',
    license: '多数为 MIT（未逐项检索，待核）',
    spdx: '待核',
    commercial: 'caution',
    repo: '见 web/package.json',
    stars: '',
    status: 'evaluating',
    note: '需逐项补许可与 star，可另附详表',
  },
  {
    name: 'Tongsuo 铜锁',
    kind: 'capability',
    purpose: '国密 TLS（SM2 / SM3 / SM4）备选',
    license: 'Apache-2.0',
    spdx: 'Apache-2.0',
    commercial: 'yes',
    repo: 'https://github.com/Tongsuo-Project/Tongsuo',
    stars: '1,545',
    status: 'evaluating',
    note: '含专利授权条款；国密场景首选，许可宽松',
  },
  {
    name: 'lib-bpmn-engine',
    kind: 'engine',
    purpose: '嵌入式 Go BPMN 流程引擎备选',
    license: 'MIT',
    spdx: 'MIT',
    commercial: 'yes',
    repo: 'https://github.com/nitram509/lib-bpmn-engine',
    stars: '363',
    status: 'evaluating',
    note: '社区规模小（近似单维护者），需自测；许可宽松。本项目当前采用自研 BPMN 2.0 子集，此为其回退路径',
  },
  {
    name: 'GFlow',
    kind: 'engine',
    purpose: '嵌入式 Go 审批流引擎备选',
    license: 'Apache-2.0',
    spdx: 'Apache-2.0',
    commercial: 'yes',
    repo: 'https://github.com/rulego/gflow-engine',
    stars: '25',
    status: 'evaluating',
    note: '社区极小，仅建议 POC；项目名存在同名歧义（待核）',
  },
  {
    name: 'Mosquitto',
    kind: 'capability',
    purpose: 'MQTT Broker 备选（替代 EMQX）',
    license: 'EPL-2.0（另含 EDL-1.0，待核）',
    spdx: 'EPL-2.0',
    commercial: 'caution',
    repo: 'https://github.com/eclipse-mosquitto/mosquitto',
    stars: '11,000',
    status: 'evaluating',
    note: 'Eclipse 项目；EPL-2.0 弱 copyleft，以独立进程调用可闭源',
  },
  {
    name: 'SeaweedFS',
    kind: 'capability',
    purpose: '对象存储备选（替代 MinIO）',
    license: 'Apache-2.0',
    spdx: 'Apache-2.0',
    commercial: 'yes',
    repo: 'https://github.com/seaweedfs/seaweedfs',
    stars: '35,000',
    status: 'evaluating',
  },
  {
    name: 'Valkey',
    kind: 'capability',
    purpose: '内存库备选（替代 Redis ≥7.4）',
    license: 'BSD-3-Clause',
    spdx: 'BSD-3-Clause',
    commercial: 'yes',
    repo: 'https://github.com/valkey-io/valkey',
    stars: '27,000',
    status: 'evaluating',
    note: 'Linux 基金会项目，由 Redis 7.2 分支 fork',
  },
  {
    name: 'PostgreSQL',
    kind: 'capability',
    purpose: '关系库备选',
    license: 'PostgreSQL License（BSD 类，待核）',
    spdx: '待核',
    commercial: 'yes',
    repo: 'https://github.com/postgres/postgres',
    stars: '22,000',
    status: 'evaluating',
    note: 'OSI 认可；宽松许可',
  },
  {
    name: 'MariaDB',
    kind: 'capability',
    purpose: '关系库备选',
    license: 'GPL-2.0',
    spdx: 'GPL-2.0',
    commercial: 'caution',
    repo: 'https://github.com/MariaDB/server',
    stars: '8,400',
    status: 'evaluating',
    note: '服务端 GPLv2；作为独立 Server 通过网络协议使用不传染，勿静态链接其库',
  },
]

// §3 禁选清单（含替代品），以及 §5 授权黑名单
export const banned: BannedItem[] = [
  {
    name: 'Flowable（JVM 系）',
    license: 'Apache-2.0',
    reason: '栈不匹配：JVM 系，与 Go 单体技术栈不一致，内存 / 运维重',
    alternative: 'lib-bpmn-engine / GFlow',
  },
  {
    name: 'Camunda 8',
    license: '引擎 Zeebe 为 Apache-2.0；自管理生产需商业授权（待核）',
    reason: '生产商业授权，非免费闭源自托管',
    alternative: 'lib-bpmn-engine',
  },
  {
    name: 'EMQX ≥5.9',
    license: 'Apache-2.0（≤5.8）/ BSL-1.1（≥5.9，非 OSI，待核）',
    reason: '≥5.9 改 BSL-1.1，限制竞品 / 生产使用，非 OSI',
    alternative: 'Mosquitto，或锁定 EMQX ≤5.8',
  },
  {
    name: 'TimescaleDB 压缩 / 集群',
    license: 'Apache-2.0（核心）/ TSL（压缩、多节点等高级特性，非 OSI，待核）',
    reason: '高级特性为 TSL，非开源免费',
    alternative: 'PostgreSQL 原生分区表，或仅用 Apache-2.0 核心',
  },
  {
    name: 'MinIO',
    license: 'AGPL-3.0',
    reason: 'AGPL-3.0，SaaS / 网络分发触发开源义务；检索时该仓库显示 archived',
    alternative: 'SeaweedFS',
  },
  {
    name: 'Redis ≥7.4',
    license: 'BSD-3-Clause（≤7.2）/ RSALv2+SSPLv1（≥7.4，非 OSI）/ AGPLv3（8.0 起可选，待核）',
    reason: '≥7.4 改 RSALv2 / SSPL，非 OSI',
    alternative: 'Valkey，或锁定 Redis ≤7.2',
  },
  {
    name: 'Grafana',
    license: 'AGPL-3.0',
    reason: 'AGPL-3.0，面向甲方分发 / 提供 SaaS 有开源义务（仅内部自用不分发尚可）',
    alternative: '自建 ECharts 看板 / 内嵌报表',
  },
  {
    name: 'Ant Design',
    license: 'MIT',
    reason: '非授权问题：与「Tailwind + 语义 token + Radix 骨架」设计体系冲突，双 UI 体系增大维护成本',
    alternative: '现有 framework 骨架 / Radix',
  },
  {
    name: 'Casbin',
    license: 'Apache-2.0',
    reason: '非授权问题：框架自带 RBAC + datascope + roleassign，重复引入会形成双权限源',
    alternative: '框架内置权限体系',
  },
  {
    name: 'Kafka',
    license: 'Apache-2.0',
    reason: '非授权问题：重量级，需 KRaft / ZK 运维，本项目用 DB / Redis 队列足够',
    alternative: '内置 job / 事件',
  },
  {
    name: 'EdgeX Foundry',
    license: 'Apache-2.0',
    reason: '非授权问题：整套边缘微服务过重、栈不匹配，采集逻辑自研',
    alternative: '自研采集 + MQTT',
  },
  {
    name: '微服务框架（Spring Cloud / go-micro / Dapr 等）',
    license: '各异',
    reason: '架构选型问题：本项目定位「模块化单体」，避免微服务复杂度',
    alternative: 'NexAdmin 模块化单体',
  },
]

// 信创相关性 → 责任方对照（06 §2 里程碑 + §3 交付划分）
export const xc: XcItem[] = [
  {
    item: '信创数据库',
    target: '达梦 DM8',
    responsibility: 'framework',
    current: '当前仅 mysql / mariadb / postgres；需框架方交付 GORM 达梦方言与迁移适配',
  },
  {
    item: '信创操作系统',
    target: '银河麒麟 Kylin V10（ARM64）',
    responsibility: 'user',
    current: '需交叉编译（GOOS=linux GOARCH=arm64）+ systemd 自启',
  },
  {
    item: '信创 CPU',
    target: '飞腾 Phytium ARM64',
    responsibility: 'user',
    current: 'Go 原生支持，需产出 arm64 构建产物并在真机验证',
  },
  {
    item: '国密算法',
    target: '国密 SM2 / SM3 / SM4',
    responsibility: 'framework',
    current: '现状 SHA-256（edoc.Hasher 可替换），全链路国密需框架方实现',
  },
  {
    item: '国密 TLS 反代',
    target: 'Tongsuo（SM2 证书 HTTPS 终结）',
    responsibility: 'user',
    current: 'Nginx 挂 Tongsuo 做国密 TLS（Apache-2.0）',
  },
  {
    item: '信创缓存',
    target: 'Valkey（Redis 兼容）',
    responsibility: 'user',
    current: 'cache driver 为 redis 时已兼容',
  },
  {
    item: '信创对象存储',
    target: 'SeaweedFS（S3 兼容）',
    responsibility: 'user',
    current: 'storage driver 为 s3 时已支持',
  },
]