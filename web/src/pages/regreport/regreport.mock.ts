import { defineMock, genId, mockError } from '@/framework/request/mock'
import type {
  Regreport,
  RegreportForm,
  ReportInterfaceEntry,
  ReportInterfaceTemplateField,
  ReportSeal,
  ValidateIssue,
  ValidateResult,
} from './api'

// 监管上报（regreport）mock：真实粮库业务样例数据；字段与后端 View / 模型对齐（ID 为数字字符串）。
// 失败语义（docs-biz/03 §8）：默认非严格模式下上报失败仍返回成功响应，以 status=failed + last_code/last_message/
// next_retry_at 表达并由重试队列兜底；本 mock 的模拟上传器默认恒成功（send / retry 直接把状态推进为 sent），
// 但为把该失败分支纳入运行期 e2e，特将「仓储设施年报」一条设为确定性失败桩（见 DETERMINISTIC_FAILURE_*）。

let items: Regreport[] = [
  {
    id: '1880000000000000001',
    reportType: '储备粮油月度库存上报',
    period: '2026-01',
    status: 'sent',
    sentAt: '2026-01-05T09:30:00.000Z',
    attempts: 1,
    lastCode: 0,
    lastMessage: 'ok',
    nextRetryAt: null,
    createdAt: '2026-01-05T09:28:00.000Z',
    updatedAt: '2026-01-05T09:30:00.000Z',
  },
  {
    id: '1880000000000000002',
    reportType: '粮油质量月度上报',
    period: '2026-02',
    status: 'sent',
    sentAt: '2026-02-06T10:15:00.000Z',
    attempts: 1,
    lastCode: 0,
    lastMessage: 'ok',
    nextRetryAt: null,
    createdAt: '2026-02-06T10:12:00.000Z',
    updatedAt: '2026-02-06T10:15:00.000Z',
  },
  {
    id: '1880000000000000003',
    reportType: '仓储设施年报',
    period: '2026-01',
    status: 'failed',
    sentAt: null,
    attempts: 3,
    lastCode: 5001,
    lastMessage: '省平台连接超时',
    nextRetryAt: '2026-01-08T02:00:00.000Z',
    createdAt: '2026-01-07T23:40:00.000Z',
    updatedAt: '2026-01-08T01:00:00.000Z',
  },
  {
    id: '1880000000000000004',
    reportType: '粮情检测周报上报',
    period: '2026-03',
    status: 'failed',
    sentAt: null,
    attempts: 2,
    lastCode: 4001,
    lastMessage: '报文校验不通过：期次格式错误',
    nextRetryAt: '2026-03-15T01:30:00.000Z',
    createdAt: '2026-03-15T00:50:00.000Z',
    updatedAt: '2026-03-15T01:10:00.000Z',
  },
  {
    id: '1880000000000000005',
    reportType: '储备粮轮换进度上报',
    period: '2026-04',
    status: 'pending',
    sentAt: null,
    attempts: 0,
    lastCode: 0,
    lastMessage: '',
    nextRetryAt: null,
    createdAt: '2026-04-02T08:20:00.000Z',
    updatedAt: '2026-04-02T08:20:00.000Z',
  },
  {
    id: '1880000000000000006',
    reportType: '粮油购销存月度上报',
    period: '2026-05',
    status: 'sent',
    sentAt: '2026-05-07T08:45:00.000Z',
    attempts: 2,
    lastCode: 0,
    lastMessage: 'ok',
    nextRetryAt: null,
    createdAt: '2026-05-07T08:40:00.000Z',
    updatedAt: '2026-05-07T08:45:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Regreport, b: Regreport) => b.id.localeCompare(a.id)

// 确定性失败桩：仅「仓储设施年报」这一条记录恒定失败，用于把「非严格模式 200 + status=failed → 断点续传」
// 分支纳入运行期 e2e（真实后端语义：HTTP 200 但 report.status=failed，并写 last_code / last_message /
// next_retry_at，交重试队列兜底）。其它记录仍走 deliver 的成功路径（failed → sent），成功断言不受影响。
const DETERMINISTIC_FAILURE_ID = '1880000000000000003'
const DETERMINISTIC_FAILURE_CODE = 5001
const DETERMINISTIC_FAILURE_MESSAGE = '省平台连接超时'

/** 上报 / 重试的确定性失败分支：保持 status=failed，累加尝试次数并刷新反馈与下次重试时间（未来）。 */
function deliverFailure(id: string): { report: Regreport; seal: ReportSeal | null } {
  const cur = find(id)
  const now = new Date()
  const next: Regreport = {
    ...cur,
    status: 'failed',
    sentAt: null,
    attempts: (cur.attempts ?? 0) + 1,
    lastCode: DETERMINISTIC_FAILURE_CODE,
    lastMessage: DETERMINISTIC_FAILURE_MESSAGE,
    nextRetryAt: new Date(now.getTime() + 10 * 60 * 1000).toISOString(),
    updatedAt: now.toISOString(),
  }
  items = items.map((x) => (x.id === cur.id ? next : x))
  return { report: next, seal: null }
}

/** 模拟一次上报：确定性失败记录恒返回 failed；sent 幂等返回；否则置 sent 并返回防篡改摘要（与后端 send / retry 同语义）。 */
function deliver(id: string): { report: Regreport; seal: ReportSeal | null } {
  if (id === DETERMINISTIC_FAILURE_ID) return deliverFailure(id)
  const cur = find(id)
  if (cur.status === 'sent') return { report: cur, seal: null }
  const now = new Date().toISOString()
  const next: Regreport = {
    ...cur,
    status: 'sent',
    sentAt: now,
    attempts: (cur.attempts ?? 0) + 1,
    lastCode: 0,
    lastMessage: 'ok',
    nextRetryAt: null,
    updatedAt: now,
  }
  items = items.map((x) => (x.id === cur.id ? next : x))
  return { report: next, seal: { hash: `sha256:${genId()}`, prev: '', version: 1 } }
}

// 固定路径必须先于 /:id 注册
// 上报接口目录（内置只读）：与后端 internal/modules/regreport/interfaces.go 的 reportInterfaces
// 逐项一致（selfcheck 门禁比对）；编号/名称/类目取自官方原文，source 为本地取数模块（非官方字段）。
// 顺序：编号升序，同号按版本 2020→2022；1101~1106 同名同义，versions 记两者。
/** 报文模板：字段表出处与状态（与后端 internal/modules/regreport 返回一致）。 */
const REPORT_INTERFACE_TEMPLATE_SOURCE = '《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）2020 版》§7.1 接口字段表'
const REPORT_INTERFACE_TEMPLATE_STATUS_READY = '已取得字段表'
const REPORT_INTERFACE_TEMPLATE_STATUS_MISSING = '归档原文未含该接口字段表'

/** 预检问题码字典（与后端 regreport.ValidateRules 一致，供「问题码说明」展示）。 */
const REPORT_INTERFACE_VALIDATE_RULES = [
  { code: 'missing_required', message: '缺少（或为空）官方主键 K / 必填 Y 字段：官方要求 K / Y 缺失则整条数据无效' },
  { code: 'unknown_field', message: '记录含官方字段表之外的字段，上报前应剔除' },
  { code: 'bad_czbz', message: '操作标志 czbz 只允许 i（新增）/ u（更新）/ d（删除）' },
  { code: 'bad_format', message: '日期 / 时间字段格式不符：date=yyyy-MM-dd，datetime=yyyy-MM-dd HH:mm:ss' },
  { code: 'bad_type', message: '数值字段不是数字' },
  { code: 'batch_too_large', message: '单批记录数超过官方上限（100 条），请分批' },
  { code: 'empty_batch', message: '待校验记录为空（批级问题）' },
  { code: 'no_field_table', message: '归档原文未含该接口字段表，无法预检（批级问题）' },
]

const REPORT_INTERFACE_SOURCE_DOC = '《粮食和物资储备管理平台 数据互通共享技术规范（非涉密数据部分）2020 版》§7.1 表 7-1（25 个上传接口）；《粮食购销领域监管信息化规范》V2022 §7.4.1.1 表 7.1（41 个上传接口）'

const REPORT_INTERFACES: ReportInterfaceEntry[] = [
  { number: '1101', name: '单位信息', category: '基础信息', version: '2020', versions: ['2020', '2022'], source: 'base' },
  { number: '1102', name: '库区信息', category: '基础信息', version: '2020', versions: ['2020', '2022'], source: 'base' },
  { number: '1103', name: '仓房信息', category: '基础信息', version: '2020', versions: ['2020', '2022'], source: 'base' },
  { number: '1104', name: '廒间信息', category: '基础信息', version: '2020', versions: ['2020', '2022'], source: 'base' },
  { number: '1105', name: '货位信息', category: '基础信息', version: '2020', versions: ['2020', '2022'], source: 'base' },
  { number: '1106', name: '油罐信息', category: '基础信息', version: '2020', versions: ['2020', '2022'], source: 'base' },
  { number: '1107', name: '文件信息', category: '基础信息', version: '2020', versions: ['2020'], source: 'base' },
  { number: '1107', name: '设备信息', category: '基础信息', version: '2022', versions: ['2022'], source: 'device' },
  { number: '1108', name: '药剂信息', category: '基础信息', version: '2022', versions: ['2022'], source: 'pesticide' },
  { number: '1109', name: '文件信息', category: '基础信息', version: '2022', versions: ['2022'], source: 'base' },
  { number: '1110', name: '库区绘图点位标注', category: '基础信息', version: '2022', versions: ['2022'], source: 'base' },
  { number: '1111', name: '库区视频监控设备点位标注', category: '基础信息', version: '2022', versions: ['2022'], source: 'device' },
  { number: '1112', name: '人员信息', category: '基础信息', version: '2022', versions: ['2022'], source: 'duty' },
  { number: '1113', name: '企业信用信息', category: '基础信息', version: '2022', versions: ['2022'], source: 'base' },
  { number: '1114', name: '财务数据', category: '基础信息', version: '2022', versions: ['2022'], source: 'report' },
  { number: '1201', name: '粮食入库信息', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1201', name: '合同', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1202', name: '粮食入库检验信息', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'quality' },
  { number: '1202', name: '粮食入库', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1203', name: '粮食入库结算信息', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1203', name: '粮食入库检验', category: '粮食购销', version: '2022', versions: ['2022'], source: 'quality' },
  { number: '1204', name: '粮食出库信息', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1204', name: '粮食入库结算', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1205', name: '粮食出库结算信息', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1205', name: '粮食出库', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1206', name: '倒仓信息', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1206', name: '粮食出库结算', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1207', name: '粮食库存数据', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1207', name: '倒仓', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1208', name: '损溢单数据', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'quantity' },
  { number: '1208', name: '粮食库存', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1209', name: '粮食性质转变单数据', category: '粮食出入库', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1209', name: '损溢单', category: '粮食购销', version: '2022', versions: ['2022'], source: 'quantity' },
  { number: '1210', name: '粮食性质转变单', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1211', name: '廒间库存', category: '粮食购销', version: '2022', versions: ['2022'], source: 'quantity' },
  { number: '1212', name: '客户信息', category: '粮食购销', version: '2022', versions: ['2022'], source: 'stock' },
  { number: '1301', name: '温湿度检测', category: '粮库日常管理', version: '2020', versions: ['2020'], source: 'graincond' },
  { number: '1301', name: '安全管理', category: '粮库管理', version: '2022', versions: ['2022'], source: 'safety' },
  { number: '1302', name: '害虫检测', category: '粮库日常管理', version: '2020', versions: ['2020'], source: 'graincond' },
  { number: '1302', name: '温湿度检测', category: '粮库管理', version: '2022', versions: ['2022'], source: 'graincond' },
  { number: '1303', name: '气体检测', category: '粮库日常管理', version: '2020', versions: ['2020'], source: 'graincond' },
  { number: '1303', name: '害虫检测', category: '粮库管理', version: '2022', versions: ['2022'], source: 'graincond' },
  { number: '1304', name: '通风作业', category: '粮库日常管理', version: '2020', versions: ['2020'], source: 'graincond' },
  { number: '1304', name: '气体检测', category: '粮库管理', version: '2022', versions: ['2022'], source: 'graincond' },
  { number: '1305', name: '熏蒸作业', category: '粮库日常管理', version: '2020', versions: ['2020'], source: 'graincond' },
  { number: '1305', name: '通风作业', category: '粮库管理', version: '2022', versions: ['2022'], source: 'graincond' },
  { number: '1306', name: '熏蒸作业', category: '粮库管理', version: '2022', versions: ['2022'], source: 'graincond' },
  { number: '1307', name: '仓内视频图像', category: '粮库管理', version: '2022', versions: ['2022'], source: 'videoai' },
  { number: '1308', name: '视频监控异常事件告警基本信息', category: '粮库管理', version: '2022', versions: ['2022'], source: 'videoai' },
  { number: '1309', name: '违规预警信息', category: '粮库管理', version: '2022', versions: ['2022'], source: 'alarm' },
  { number: '1310', name: '质检', category: '粮库管理', version: '2022', versions: ['2022'], source: 'quality' },
  { number: '1401', name: '轮换计划信息', category: '轮换计划及合同', version: '2020', versions: ['2020'], source: 'quantity' },
  { number: '1401', name: '储备规模', category: '行政管理', version: '2022', versions: ['2022'], source: 'quantity' },
  { number: '1402', name: '轮换计划明细信息', category: '轮换计划及合同', version: '2020', versions: ['2020'], source: 'quantity' },
  { number: '1402', name: '储备计划信息', category: '行政管理', version: '2022', versions: ['2022'], source: 'quantity' },
  { number: '1403', name: '合同信息', category: '轮换计划及合同', version: '2020', versions: ['2020'], source: 'stock' },
  { number: '1403', name: '轮换计划信息', category: '行政管理', version: '2022', versions: ['2022'], source: 'quantity' },
  { number: '1404', name: '轮换计划明细信息', category: '行政管理', version: '2022', versions: ['2022'], source: 'quantity' },
  { number: '1405', name: '项目信息', category: '行政管理', version: '2022', versions: ['2022'], source: 'report' },
  { number: '1501', name: '质检', category: '质检', version: '2020', versions: ['2020'], source: 'quality' },
]
/** 报文模板字段表（与后端 internal/modules/regreport/template*.go 逐字段一致：selfcheck 门禁比对）。
 * 键为 `接口编号|规范版本`（仅 2020 有字段表）；1207/1301/1302/1303/1501 取自 report 官方表样。 */
const REPORT_INTERFACE_TEMPLATE_FIELDS: Record<string, ReportInterfaceTemplateField[]> = {
  '1101|2020': [
    { key: 'dwdm', title: '单位代码', required: 'K', rule: '引用LS/T1714-2018的表4.1，即18位统一社会信用代码' },
    { key: 'dwmc', title: '单位名称', required: 'Y', rule: '单位全称' },
    { key: 'dwlx', title: '单位类型', required: 'Y', rule: '引用LS/T1701-2004的表A.1' },
    { key: 'zcrq', title: '注册日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'zczb', title: '注册资本', required: 'N', rule: '单位：万元' },
    { key: 'zcze', title: '资产总额', required: 'N', rule: '单位：万元' },
    { key: 'fddbr', title: '法定代表人', required: 'Y' },
    { key: 'frsfzh', title: '法人身份证号', required: 'N', rule: '法定代表人身份证号' },
    { key: 'frlxfs', title: '法人联系方式', required: 'N', rule: '国内标准手机号码或固定电话号码，座机号格式:区号-号码' },
    { key: 'qylxr', title: '企业联系人', required: 'Y' },
    { key: 'bgdh', title: '办公电话', required: 'Y', rule: '国内标准手机号码或固定电话号码，座机号格式:区号-号码' },
    { key: 'zcdz', title: '注册地址', required: 'N', rule: '省（自治区、直辖市）+市（自治州、区）+县或县级市（自治县、街道）+详细地址（含门牌号）注：以工商注册地址为准' },
    { key: 'dzyx', title: '电子邮箱', required: 'N' },
    { key: 'qygfwzdz', title: '企业官方网站地址', required: 'N' },
    { key: 'czhm', title: '传真号码', required: 'N', rule: '国内标准传真号码，传真号格式:区号-号码' },
    { key: 'yzbm', title: '邮政编码', required: 'Y' },
    { key: 'xzqhdm', title: '行政区划代码', required: 'Y', rule: '引用GB/T2260-2007年区划代码，6位阿拉伯数字组成' },
    { key: 'kqs', title: '库区数', required: 'Y' },
    { key: 'cfs', title: '仓房数', required: 'Y' },
    { key: 'ygs', title: '油罐数', required: 'Y' },
    { key: 'jd', title: '经度', required: 'Y', rule: '以度数表示。例如：49.500012' },
    { key: 'wd', title: '纬度', required: 'Y', rule: '以度数表示。例如：49.500012' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间注(后同)：在“主键/必填”列中，“K”表示主键，“Y”表示必填，“N”表示可以为空。' },
  ],
  '1102|2020': [
    { key: 'kqdm', title: '库区代码', required: 'K', rule: '引用LS/T1714-2018的表4.2' },
    { key: 'dwdm', title: '单位代码', required: 'Y', rule: '关联1101接口中单位代码' },
    { key: 'kqmc', title: '库区名称', required: 'Y', rule: '如果一个单位下仅有一个库区，填写单位名称多个库区，在库区前加单位名称' },
    { key: 'kqdz', title: '库区地址', required: 'Y', rule: '省（自治区、直辖市）+市（自治州、区）+县或县级市（自治县、街道）+详细地址（含门牌号）' },
    { key: 'xzqhdm', title: '行政区划代码', required: 'Y', rule: '引用GB/T2260-2007年区划代码，6位阿拉伯数字组成' },
    { key: 'kqcq', title: '库区产权', required: 'Y', rule: '1:自有2:租赁9:其他' },
    { key: 'yxcr', title: '有效仓容', required: 'Y', rule: '单位：吨' },
    { key: 'yxgr', title: '有效罐容', required: 'Y', rule: '单位：吨' },
    { key: 'zdmj', title: '占地面积', required: 'Y', rule: '指库区土地面积，单位：平方米' },
    { key: 'cfs', title: '仓房数', required: 'Y' },
    { key: 'ygs', title: '油罐数', required: 'Y' },
    { key: 'jd', title: '库区经度', required: 'Y', rule: '以度数表示。例如：49.500012' },
    { key: 'wd', title: '库区纬度', required: 'Y', rule: '以度数表示。例如：49.500012' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1103|2020': [
    { key: 'cfdm', title: '仓房代码', required: 'K', rule: '参照LS/T1714-2018的表4.3，仓房代码由库区代码和仓房顺序码组成，仓房顺序码由3位调整为4位，对不足4位仓房顺序码，第1位补0' },
    { key: 'cfmc', title: '仓房名称', required: 'Y', rule: '仓房名称前不加库区名称' },
    { key: 'kqdm', title: '库区代码', required: 'Y', rule: '关联1102接口中的库区代码' },
    { key: 'cflxdm', title: '仓房类型代码', required: 'Y', rule: '引用LS/T1705-2017粮食信息分类与编码粮食设施分类与代码' },
    { key: 'jfsyrq', title: '交付使用日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'qtjg', title: '墙体结构', required: 'Y', rule: '01：钢筋砼02：砖混03：钢板04：砼99：其他' },
    { key: 'fdjg', title: '房顶结构', required: 'Y', rule: '01：钢筋砼02：砖混03：钢板04：砼99：其他' },
    { key: 'fjjg', title: '房架结构', required: 'Y', rule: '01：钢筋砼02：砖混03：钢板04：砼99：其他' },
    { key: 'dmjg', title: '地面结构', required: 'Y', rule: '01：钢筋砼02：砖混03：钢板04：砼99：其他' },
    { key: 'sjcr', title: '设计仓容', required: 'Y', rule: '单位：吨' },
    { key: 'cwc', title: '仓外长', required: 'Y', rule: '单位：米' },
    { key: 'cwk', title: '仓外宽', required: 'Y', rule: '单位：米' },
    { key: 'cwyg', title: '仓外檐高', required: 'Y', rule: '单位：米' },
    { key: 'cwdg', title: '仓外顶高', required: 'Y', rule: '单位：米' },
    { key: 'tcwj', title: '筒仓外径', required: 'Y', rule: '单位：米' },
    { key: 'cnc', title: '仓内长', required: 'Y', rule: '单位：米' },
    { key: 'cnk', title: '仓内宽', required: 'Y', rule: '单位：米' },
    { key: 'cnyg', title: '仓内檐高', required: 'Y', rule: '单位：米' },
    { key: 'cnzlxg', title: '仓内装粮线高', required: 'Y', rule: '单位：米' },
    { key: 'tcnj', title: '筒仓内径', required: 'Y', rule: '单位：米' },
    { key: 'cntj', title: '仓内体积', required: 'Y', rule: '单位：立方米' },
    { key: 'cmsl', title: '仓门数量', required: 'Y' },
    { key: 'cmwz', title: '仓门位置', required: 'N' },
    { key: 'cmgd', title: '仓门高度', required: 'N', rule: '单位：米' },
    { key: 'cmkd', title: '仓门宽度', required: 'N', rule: '单位：米' },
    { key: 'cfsfwh', title: '仓房是否完好', required: 'Y', rule: '1：是0：否9:其他或不确定' },
    { key: 'nfgrbw', title: '能否隔热保温', required: 'Y', rule: '1：能0：否9:其他或不确定' },
    { key: 'grbwcs', title: '隔热保温措施', required: 'N', rule: '如果仓房能隔热保温，需填写隔热保温措施' },
    { key: 'nfszcc', title: '能否散装储存', required: 'Y', rule: '1：能0：否9:其他或不确定' },
    { key: 'ywfsfqfczz', title: '有无防鼠防雀防虫装置及设施', required: 'Y', rule: '1：有0：无9:其他或不确定' },
    { key: 'ywfhfbfdss', title: '有无防火防爆防盗设施', required: 'Y', rule: '1：有0：无9:其他或不确定' },
    { key: 'ywlqjcss', title: '有无粮情检测设施', required: 'Y', rule: '1：有0：无9:其他或不确定' },
    { key: 'ywjxtfss', title: '有无机械通风设施', required: 'Y', rule: '1：有0：无9:其他或不确定' },
    { key: 'nfhlxzsc', title: '能否环流熏蒸杀虫', required: 'Y', rule: '1：能0：否9:其他或不确定' },
    { key: 'nffddyqtcl', title: '能否富氮低氧气调储粮', required: 'Y', rule: '1：能0：否9:其他或不确定' },
    { key: 'nfcwcc', title: '能否仓外测虫', required: 'Y', rule: '1：能0：否9:其他或不确定' },
    { key: 'cfzt', title: '仓房状态', required: 'Y', rule: '1：完好2：需小修3：需大修4：待报废5：待拆除6：死角仓9：其他' },
    { key: 'cfccfs', title: '仓房存储方式', required: 'Y', rule: '0：散装1：包装' },
    { key: 'bgr', title: '保管员', required: 'Y', rule: '保管人员姓名，若有多个保管员，则用“|”进行分隔' },
    { key: 'jd', title: '仓房经度', required: 'Y', rule: '以度数表示。例如：49.500012' },
    { key: 'wd', title: '仓房纬度', required: 'Y', rule: '以度数表示。例如：49.500012' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1104|2020': [
    { key: 'ajdh', title: '廒间代码', required: 'K', rule: '参照LS/T1714-2018的表4.4，廒间代码中仓房代码部分的变化，见1103接口仓房编码规则' },
    { key: 'ajmc', title: '廒间名称', required: 'Y' },
    { key: 'cfbh', title: '仓房编码', required: 'Y', rule: '关联1103接口中仓房代码' },
    { key: 'ajcd', title: '廒间长度', required: 'N', rule: '单位：米' },
    { key: 'ajkd', title: '廒间宽度', required: 'N', rule: '单位：米' },
    { key: 'ajgd', title: '廒间高度', required: 'N', rule: '单位：米' },
    { key: 'ajsjcr', title: '廒间设计仓容', required: 'N', rule: '单位：吨' },
    { key: 'ajlxdh', title: '廒间联系电话', required: 'N' },
    { key: 'ajqyrq', title: '廒间启用日期', required: 'N', rule: '格式：yyyy-MM-dd' },
    { key: 'ajzt', title: '廒间状态', required: 'Y', rule: '1：完好2：需小修3：需大修4：待报废5：待拆除6：死角仓9：其他' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1105|2020': [
    { key: 'hwdm', title: '货位代码', required: 'K', rule: '参照LS/T1714-2018的表4.5，货位代码中仓房代码部分的变化，见1103接口仓房编码规则' },
    { key: 'hwmc', title: '货位名称', required: 'Y', rule: '对于一个仓房下仅有一个货位的情况，货位名称为仓房名称+“货位”；对于一个仓房下有多个货位的情况，货位名称前添加仓房名称' },
    { key: 'ajdm', title: '廒间代码', required: 'Y', rule: '关联1104接口中廒间代码' },
    { key: 'hwqyrq', title: '货位启用日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'hwrl', title: '货位容量', required: 'Y', rule: '单位：吨默认：-1' },
    { key: 'bgdw', title: '保管单位', required: 'N', rule: '指实际承担日常保管工作的单位或科室' },
    { key: 'bgy', title: '保管员', required: 'N', rule: '保管人员姓名，若一个货位有多个保管员，则用“|”进行分隔' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1106|2020': [
    { key: 'ygdm', title: '油罐代码', required: 'K', rule: '参照LS/T1714-2018的表4.3，油罐代码由库区代码和油罐顺序码组成，油罐顺序码由3位调整为4位，对不足4位油罐顺序码，第1位补0' },
    { key: 'ygmc', title: '油罐名称', required: 'Y', rule: '油罐名称前不加库区名称' },
    { key: 'kqdm', title: '库区代码', required: 'Y', rule: '关联1102接口中的库区代码' },
    { key: 'gr', title: '罐容', required: 'Y', rule: '单位：吨' },
    { key: 'jzsj', title: '建造时间', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'ygjfssssfwh', title: '油罐及附属设施是否完好', required: 'Y', rule: '1：是0：否9:其他或不确定' },
    { key: 'ywjrzz', title: '有无加热装置', required: 'Y', rule: '1：有0：无9:其他或不确定' },
    { key: 'yglx', title: '油罐类型', required: 'Y', rule: '1：立式油罐2：卧式油罐3：油槽(池)4：地下油罐5：其他' },
    { key: 'gnzj', title: '罐内直径', required: 'Y', rule: '单位：米' },
    { key: 'gngd', title: '罐内高度', required: 'Y', rule: '单位：米' },
    { key: 'jdfs', title: '检定方式', required: 'Y', rule: '1：标定0：非标定9:其他或不确定' },
    { key: 'hjfs', title: '焊接方式', required: 'Y', rule: '1：对接2：搭接9:其他或不确定' },
    { key: 'ygzt', title: '油罐状态', required: 'Y', rule: '1：完好2：需小修3：需大修4：待报废5：待拆除6：长期闲置9：其他' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1107|2020': [
    { key: 'wjmc', title: '文件名称', required: 'K', rule: '图片采用jpg格式，库区平面图采用库区代码.jpg的命名方式；出入库图片命名方式参考《LS/T1805-2016粮食数据采集技术规范政策性粮食收购》中4.2.2.6照片数据，其中业务流水号与粮食出入库信息数据接口中的业务单号保持一致。出入库检斤视频命名方式参考出入库图片命名方式' },
    { key: 'kqdm', title: '库区代码', required: 'K', rule: '关联1102接口中的库区代码。' },
    { key: 'wjlx', title: '文件类型', required: 'Y', rule: '1：库区平面图2：入库图片3：出库图片4：入库检斤视频5：出库检斤视频' },
    { key: 'wjl', title: '文件流', required: 'Y', rule: '二进制文件流，编码格式为UTF-8' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1201|2020': [
    { key: 'rkywdh', title: '入库业务单号', required: 'K', rule: '入库业务单号由12位数字组成，第1-2位为业务代码（14代表粮食入库），第3-8位依次为年份的后两位、2位月份、2位日期，后四位为顺序码。例如：141605041234' },
    { key: 'hwdm', title: '货位代码', required: 'K', rule: '关联1104接口货位代码' },
    { key: 'ywlx', title: '业务类型', required: 'Y', rule: '2：入库（默认）' },
    { key: 'ywrq', title: '业务日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'jhmxh', title: '计划明细号', required: 'N', rule: '依据计划入库时，需填写计划明细号，关联1402接口中计划明细号' },
    { key: 'hth', title: '合同号', required: 'N', rule: '对于签订合同的入库，需填写合同号，关联1403接口中合同号' },
    { key: 'cyr', title: '承运人', required: 'Y' },
    { key: 'lxdh', title: '联系电话', required: 'Y', rule: '国内标准手机号码或固定电话号码，座机号格式:区号-号码' },
    { key: 'sfzh', title: '身份证号', required: 'Y' },
    { key: 'xxdz', title: '详细地址', required: 'Y', rule: '省（自治区、直辖市）+市（自治州、区）+县或县级市（自治县、街道）+详细地址（含门牌号）' },
    { key: 'ysgj', title: '运输工具', required: 'Y', rule: '1：汽车2：火车3：轮船9：其他' },
    { key: 'cch', title: '车船号', required: 'Y' },
    { key: 'djsj', title: '登记时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'djmgryxm', title: '登记门岗人员姓名', required: 'N' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'Y', rule: '参考LS/T1703-2017粮食信息分类与编码粮食及加工产品分类与代码，不足7位需在末位补0' },
    { key: 'lsxzdm', title: '粮食性质代码', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表2' },
    { key: 'shnd', title: '收获年度', required: 'Y' },
    { key: 'cddm', title: '产地代码', required: 'Y', rule: '参考《库存粮食识别代码》（LS/T1713-2015）的5.4.3中相关规定' },
    { key: 'jjlx', title: '检斤类型', required: 'Y', rule: '0：称重入库1：标准包入库默认为称重入库，标准包入库相关字段可为空' },
    { key: 'mz', title: '毛重', required: 'Y', rule: '单位：公斤' },
    { key: 'mzjby', title: '毛重监磅员', required: 'N' },
    { key: 'mzjlsj', title: '毛重计量时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'mzjly', title: '毛重计量员', required: 'N' },
    { key: 'zcy', title: '值仓员', required: 'N' },
    { key: 'pz', title: '皮重', required: 'Y', rule: '单位：公斤' },
    { key: 'pzjby', title: '皮重监磅员', required: 'N' },
    { key: 'pzjlsj', title: '皮重计量时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'pzjly', title: '皮重计量员', required: 'N' },
    { key: 'bzw', title: '包装物', required: 'N', rule: '1：麻袋2：编织袋3：散装9：其他' },
    { key: 'bzbdbz', title: '标准包单包重', required: 'N', rule: '单位：公斤' },
    { key: 'bzbjs', title: '标准包件数', required: 'N', rule: '单位：件' },
    { key: 'zjkl', title: '质检扣量', required: 'Y', rule: '单位：公斤' },
    { key: 'bzwkl', title: '包装物扣量', required: 'N', rule: '单位：公斤' },
    { key: 'qtkl', title: '其他扣量', required: 'N', rule: '单位：公斤' },
    { key: 'klyy', title: '扣量原因', required: 'N' },
    { key: 'ksz', title: '扣水杂', required: 'N', rule: '单位：公斤' },
    { key: 'kzs', title: '扣整晒', required: 'N', rule: '单位：公斤' },
    { key: 'xckl', title: '现场扣量', required: 'N', rule: '单位：公斤' },
    { key: 'jz', title: '净重', required: 'Y', rule: '单位：公斤' },
    { key: 'cmsj', title: '出门时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'cmqrmgryxm', title: '出门确认门岗人员姓名', required: 'Y' },
    { key: 'rkjsdh', title: '入库结算单号', required: 'Y', rule: '关联1203接口入库结算单号' },
    { key: 'bz', title: '备注', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1202|2020': [
    { key: 'rkjydh', title: '入库检验单号', required: 'K', rule: '入库业务单号由12位数字组成，第1-2位为业务代码（14代表粮食入库），第3-8位依次为年份的后两位、2位月份、2位日期，后四位为顺序码。例如：141605041234' },
    { key: 'hwdm', title: '货位代码', required: 'K', rule: '关联1104接口货位代码' },
    { key: 'rkywdh', title: '入库业务单号', required: 'Y', rule: '关联1201接口中入库业务单号' },
    { key: 'qysj', title: '扦样时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'qyrxm', title: '扦样人姓名', required: 'Y' },
    { key: 'qylb', title: '扦样类别', required: 'N', rule: '0：人工；1：自动；2：智能随机' },
    { key: 'jyxm', title: '检验项目', required: 'Y', rule: '参照LS/T1704.1-2004表1粮食检验指标分类与代码表中的代码值，多个检验项目以英文逗号分隔，对于本标准中未包含的检验项目，暂采用以下代码：呕吐毒素：0901玉米赤霉烯酮：0902' },
    { key: 'jyjg', title: '检验结果', required: 'Y', rule: '以英文逗号分隔，与检验项目顺序保持一致' },
    { key: 'zkj', title: '增扣价', required: 'Y', rule: '单位：元，以英文逗号分隔，与检验项目顺序保持一致' },
    { key: 'zkl', title: '增扣量', required: 'Y', rule: '单位：公斤，以英文逗号分隔，与检验项目顺序保持一致' },
    { key: 'jyrxm', title: '检验人姓名', required: 'Y' },
    { key: 'jysj', title: '检验时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'jyjl', title: '检验结论', required: 'Y', rule: '0：不合格1：合格' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'Y', rule: '参考LS/T1703-2017粮食信息分类与编码粮食及加工产品分类与代码，不足7位需在末位补0' },
    { key: 'lsdd', title: '粮食定等', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表3' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1203|2020': [
    { key: 'rkjsdh', title: '入库结算单号', required: 'K', rule: '由库点代码+结算日期（yyyyMMdd）+4位顺序号组成' },
    { key: 'hwdm', title: '货位代码', required: 'Y', rule: '关联1104接口货位代码' },
    { key: 'hth', title: '合同号', required: 'N', rule: '关联1403接口中合同号' },
    { key: 'jssl', title: '结算数量', required: 'Y', rule: '单位：公斤' },
    { key: 'jsdj', title: '结算单价', required: 'Y', rule: '单位：元/公斤' },
    { key: 'jsje', title: '结算金额', required: 'Y', rule: '单位：元' },
    { key: 'jssj', title: '结算时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'jsfs', title: '结算方式', required: 'Y', rule: '0：现金1：转账' },
    { key: 'skr', title: '收款人', required: 'Y', rule: '收款人单位名称或个人均可' },
    { key: 'yhhbdm', title: '银行行别代码', required: 'N', rule: '102：中国工商银行103：中国农业银行104：中国银行105：中国建设银行314：农村商业银行402：农村信用合作社403：中国邮政储蓄999：其它银行' },
    { key: 'skrsfzh', title: '收款人身份证号', required: 'N', rule: '收款人是个人的时候需要填写身份证号' },
    { key: 'khhh', title: '开户行号', required: 'N' },
    { key: 'khhmc', title: '开户行名称', required: 'N' },
    { key: 'yhzh', title: '银行账号', required: 'N' },
    { key: 'fphm', title: '发票号码', required: 'N' },
    { key: 'fpzt', title: '发票状态', required: 'N', rule: '1：正常0：作废' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1204|2020': [
    { key: 'ckywdh', title: '出库业务单号', required: 'K', rule: '业务单号由12位数字组成，第1-2位为业务编码（15代表粮食出库），第3-8位依次为年份的后两位、2位月份、2位日期，后四位为顺序码。例如：141605041234' },
    { key: 'hwdm', title: '货位代码', required: 'K', rule: '关联1104接口货位代码' },
    { key: 'cktzdh', title: '出库通知单号', required: 'Y' },
    { key: 'ywlx', title: '业务类型', required: 'Y', rule: '1：出库（默认）' },
    { key: 'ywrq', title: '业务日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'hth', title: '合同号', required: 'Y', rule: '关联1403接口中合同号' },
    { key: 'cyr', title: '承运人', required: 'N' },
    { key: 'lxdh', title: '联系电话', required: 'N', rule: '国内标准手机号码或固定电话号码，座机号格式:区号-号码' },
    { key: 'sfzh', title: '身份证号', required: 'N' },
    { key: 'ysgj', title: '运输工具', required: 'Y', rule: '1：汽车2：火车3：轮船9：其他' },
    { key: 'cch', title: '车船号', required: 'Y' },
    { key: 'djsj', title: '登记时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'djmgryxm', title: '登记门岗人员姓名', required: 'N' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'Y', rule: '参考LS/T1703-2017粮食信息分类与编码粮食及加工产品分类与代码，不足7位需在末位补0' },
    { key: 'lsdjdm', title: '粮食等级代码', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表3' },
    { key: 'lsxzdm', title: '粮食性质代码', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表2' },
    { key: 'shnd', title: '收获年度', required: 'Y' },
    { key: 'cddm', title: '产地代码', required: 'Y', rule: '参考《库存粮食识别代码》（LS/T1713-2015）的5.4.3中相关规定' },
    { key: 'pz', title: '皮重', required: 'Y', rule: '单位：公斤' },
    { key: 'pzjby', title: '皮重监磅员', required: 'N' },
    { key: 'pzjlsj', title: '皮重计量时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'pzjly', title: '皮重计量员', required: 'N' },
    { key: 'mz', title: '毛重', required: 'Y', rule: '单位：公斤' },
    { key: 'mzjby', title: '毛重监磅员', required: 'N' },
    { key: 'mzjlsj', title: '毛重计量时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'mzjly', title: '毛重计量员', required: 'N' },
    { key: 'bzw', title: '包装物', required: 'N', rule: '1：麻袋2：编织袋3：散装9：其他' },
    { key: 'bzbdbz', title: '标准包单包重', required: 'N', rule: '单位：公斤' },
    { key: 'bzbjs', title: '标准包件数', required: 'N', rule: '单位：件' },
    { key: 'jz', title: '净重', required: 'Y', rule: '单位：公斤' },
    { key: 'kzl', title: '扣（增）量', required: 'N', rule: '单位：公斤' },
    { key: 'cmsj', title: '出门时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'cmqrmgryxm', title: '出门确认门岗人员姓名', required: 'N' },
    { key: 'ckjsdh', title: '出库结算单号', required: 'N', rule: '由库点代码+业务单号组成参考《粮食数据采集技术规范》（LS/T1805-2016）的表9' },
    { key: 'bz', title: '备注', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1205|2020': [
    { key: 'ckjsdh', title: '出库结算单号', required: 'K', rule: '由库点代码+结算日期（yyyyMMdd）+4位顺序号组成' },
    { key: 'hth', title: '合同号', required: 'Y', rule: '关联1403接口中合同号' },
    { key: 'jssl', title: '结算数量', required: 'Y', rule: '单位：公斤' },
    { key: 'jsdj', title: '结算单价', required: 'Y', rule: '单位：元/公斤' },
    { key: 'jsje', title: '结算金额', required: 'Y', rule: '单位：元' },
    { key: 'jssj', title: '结算时间', required: 'Y', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'jsfs', title: '结算方式', required: 'Y', rule: '0：现金1：转账' },
    { key: 'fkr', title: '付款人', required: 'Y', rule: '付款人单位名称' },
    { key: 'yhhbdm', title: '银行行别代码', required: 'N', rule: '102：中国工商银行103：中国农业银行104：中国银行105：中国建设银行314：农村商业银行402：农村信用合作社403：中国邮政储蓄999：其它银行' },
    { key: 'khhh', title: '开户行号', required: 'N' },
    { key: 'khhmc', title: '开户行名称', required: 'N' },
    { key: 'yhzh', title: '银行账号', required: 'N' },
    { key: 'fphm', title: '发票号码', required: 'N' },
    { key: 'fpzt', title: '发票状态', required: 'N', rule: '1：正常0：作废' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1206|2020': [
    { key: 'dcdh', title: '倒仓单号', required: 'K', rule: '由倒仓单位代码+倒仓日期（yyyyMMdd）+4位顺序号组成' },
    { key: 'dclx', title: '倒仓类型', required: 'Y', rule: '0:倒仓1:移库' },
    { key: 'dcjhwjbh', title: '倒仓计划文件编号', required: 'Y' },
    { key: 'tzdh', title: '通知单号', required: 'Y' },
    { key: 'dcdw', title: '倒仓单位', required: 'Y', rule: '关联1101接口单位代码' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'Y', rule: '参考LS/T1703-2017粮食信息分类与编码粮食及加工产品分类与代码，不足7位需在末位补0' },
    { key: 'dchwdm', title: '倒出货位代码', required: 'Y', rule: '关联1104接口货位代码' },
    { key: 'drhwdm', title: '倒入货位代码', required: 'Y', rule: '关联1104接口货位代码' },
    { key: 'dcrq', title: '倒仓日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'dcsl', title: '倒仓数量', required: 'Y' },
    { key: 'bzw', title: '包装物', required: 'N', rule: '1：麻袋2：编织袋3：散装9：其他' },
    { key: 'bzbjs', title: '标准包件数', required: 'N', rule: '单位：件' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1207|2020': [
    { key: 'hwdm', title: '货位代码', required: 'K', rule: '关联 1104 接口货位代码' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'K', rule: '参考 LS/T 1703-2017，不足 7 位末位补 0' },
    { key: 'lsxzdm', title: '粮食性质代码', required: 'Y', rule: '参考 LS/T 1713-2015 表 2' },
    { key: 'lsdjdm', title: '粮食等级代码', required: 'N', rule: '参考 LS/T 1713-2015 表 3' },
    { key: 'shnd', title: '收获年度', required: 'Y', rule: '4 位年度' },
    { key: 'gb', title: '国别', required: 'Y', rule: 'GB/T 2659-2000 数字代码（3 位）' },
    { key: 'cd', title: '产地', required: 'Y', rule: 'LS/T 1713-2015 的 5.4.3' },
    { key: 'bgy', title: '保管员', required: 'N' },
    { key: 'lqgsdwdm', title: '粮权归属单位代码', required: 'Y', rule: '参见 1101 接口单位代码' },
    { key: 'glfs', title: '管理方式', required: 'Y', rule: '01 直储 / 02 代储 / 03 租仓' },
    { key: 'scdd', title: '收储地点', required: 'Y', rule: '1 库内 / 2 库外' },
    { key: 'clfs', title: '储粮方式', required: 'Y', rule: '1 散装 / 2 包装 / 3 围包散存 / 9 其他' },
    { key: 'hwzt', title: '货位（油罐）状态', required: 'Y', rule: '1 空仓 / 2 入库中 / 3 封仓 / 4 出库中 / 9 其他' },
    { key: 'rcsj', title: '入仓时间', required: 'K', rule: '第一车粮食入仓时间，yyyy-MM-dd HH:mm:ss' },
    { key: 'fcrq', title: '封仓日期', required: 'N', rule: 'yyyy-MM-dd' },
    { key: 'ccwcsj', title: '出仓完成时间', required: 'N', rule: '最后一车粮食出仓时间' },
    { key: 'qcsj', title: '清仓时间', required: 'N', rule: 'yyyy-MM-dd HH:mm:ss' },
    { key: 'sjsl', title: '实际数量', required: 'N', rule: '实际库存数量' },
    { key: 'jjsl', title: '计价数量', required: 'N', rule: '减掉扣量后的数量' },
    { key: 'bclbs', title: '包存粮包数', required: 'N', rule: '散粮存储时为 0' },
    { key: 'sjzlxg', title: '实际装粮线高', required: 'N' },
    { key: 'ldtj', title: '粮堆体积', required: 'N' },
    { key: 'ldkxd', title: '粮堆孔隙度', required: 'N' },
    { key: 'bz', title: '备注', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i 新增（默认）/ u 更新 / d 删除' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1208|2020': [
    { key: 'sydh', title: '损溢单号', required: 'K', rule: '由货位代码+业务日期（yyyyMMdd）+3位顺序号组成' },
    { key: 'hwdm', title: '货位代码', required: 'Y', rule: '关联1104接口货位代码' },
    { key: 'ywrq', title: '业务日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'rksl', title: '入库数量', required: 'Y', rule: '单位：公斤' },
    { key: 'rksj', title: '入库时间', required: 'Y', rule: 'yyyy-MM-ddHH:mm:ss' },
    { key: 'rksf', title: '入库水分', required: 'N', rule: '单位：%' },
    { key: 'rkzz', title: '入库杂质', required: 'N', rule: '单位：%' },
    { key: 'cksl', title: '出库数量', required: 'Y', rule: '单位：公斤' },
    { key: 'cksj', title: '出库时间', required: 'Y', rule: 'yyyy-MM-ddHH:mm:ss' },
    { key: 'cksf', title: '出库水分', required: 'N', rule: '单位：%' },
    { key: 'ckzz', title: '出库杂质', required: 'N', rule: '单位：%' },
    { key: 'sysl', title: '损溢数量', required: 'Y', rule: '单位：公斤损耗为正数，溢余为负数' },
    { key: 'syyy', title: '损溢原因', required: 'Y' },
    { key: 'ccshr', title: '仓储审核人', required: 'N' },
    { key: 'zjshr', title: '质检审核人', required: 'N' },
    { key: 'tjshr', title: '统计审核人', required: 'N' },
    { key: 'kjshr', title: '会计审核人', required: 'N' },
    { key: 'ldshr', title: '领导审核人', required: 'N' },
    { key: 'bz', title: '备注', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1209|2020': [
    { key: 'lsxzzbdh', title: '粮食性质转变单号', required: 'K', rule: '由货位代码+划转日期（yyyyMMdd）+3位顺序号组成' },
    { key: 'hwdm', title: '货位代码', required: 'Y', rule: '关联1104接口货位代码' },
    { key: 'lssl', title: '粮食数量', required: 'Y', rule: '单位：公斤' },
    { key: 'hzsl', title: '划转数量', required: 'Y', rule: '单位：公斤' },
    { key: 'bzwh', title: '批准文号', required: 'Y' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'Y', rule: '参考LS/T1703-2017粮食信息分类与编码粮食及加工产品分类与代码，不足7位需在末位补0' },
    { key: 'hzqlsxzdm', title: '划转前粮食性质代码', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表2表' },
    { key: 'hzhlsxzdm', title: '划转后粮食性质代码', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表2' },
    { key: 'hzrq', title: '划转日期', required: 'Y', rule: 'yyyy-MM-dd' },
    { key: 'ccshr', title: '仓储审核人', required: 'N' },
    { key: 'zjshr', title: '质检审核人', required: 'N' },
    { key: 'tjshr', title: '统计审核人', required: 'N' },
    { key: 'kjshr', title: '会计审核人', required: 'N' },
    { key: 'ldshr', title: '领导审核人', required: 'N' },
    { key: 'bz', title: '备注', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1301|2020': [
    { key: 'wsdjcdh', title: '温湿度检测单号', required: 'K', rule: '由货位代码 + 检测日期（yyyyMMdd）+ 4 位顺序号组成' },
    { key: 'jcsj', title: '检测时间', required: 'Y', rule: 'yyyy-MM-dd HH:mm:ss' },
    { key: 'hwdm', title: '货位代码', required: 'Y', rule: '关联 1104 接口货位代码' },
    { key: 'cfww', title: '仓房外温', required: 'Y', rule: '默认 -100 表示无效数据' },
    { key: 'cfws', title: '仓房外湿', required: 'Y', rule: '默认 -1 表示无效数据' },
    { key: 'cfnw', title: '仓房内温', required: 'Y', rule: '默认 -100 表示无效数据' },
    { key: 'cfns', title: '仓房内湿', required: 'Y', rule: '默认 -1 表示无效数据' },
    { key: 'lszgw', title: '粮食最高温', required: 'Y', rule: '去除无效值，取所有监测温度值的最大值' },
    { key: 'lszdw', title: '粮食最低温', required: 'Y', rule: '去除无效值，取最小值，默认 0' },
    { key: 'lspjw', title: '粮食平均温', required: 'Y', rule: '粮食平均温 = 监测温度值总和 / 监测点个数（去除无效值）' },
    { key: 'lswdzjh', title: '粮食温度值集合', required: 'Y', rule: '格式「温度值,层数,行数,列数」，多条用 | 分隔；坏点值 -100；检测点排序参考 LS/T 1811-2017 D.5' },
    { key: 'lssdzjh', title: '粮食湿度值集合', required: 'N', rule: '百分比，格式同上，坏点值 -1' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i 新增（默认）/ u 更新 / d 删除' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1302|2020': [
    { key: 'hcjcdh', title: '害虫检测单号', required: 'K', rule: '由货位代码 + 检测日期（yyyyMMdd）+ 4 位顺序号组成' },
    { key: 'jcsj', title: '检测时间', required: 'Y', rule: 'yyyy-MM-dd HH:mm:ss' },
    { key: 'hwdm', title: '货位代码', required: 'Y', rule: '关联 1104 接口货位代码' },
    { key: 'jchcff', title: '检查害虫方法', required: 'Y', rule: '0 粮堆扦样 / 1 墙面粮面检查' },
    { key: 'fsbw', title: '发生部位', required: 'N' },
    { key: 'hczl', title: '害虫种类', required: 'Y', rule: 'LS/T 1709-2018 表 1；多个用 # 隔开，如 21212#21213' },
    { key: 'ckmdzjh', title: '虫口密度值集合', required: 'Y', rule: '与害虫种类顺序对应，用 | 分隔；多个取样点用英文半角逗号分隔' },
    { key: 'cldjpd', title: '虫粮等级判定', required: 'N', rule: 'LS/T 1707.2-2017 表 1' },
    { key: 'hckyxfx', title: '害虫抗药性分析', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i 新增（默认）/ u 更新 / d 删除' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1303|2020': [
    { key: 'qtndjcdh', title: '气体浓度检测单号', required: 'K', rule: '由货位代码 + 检测日期（yyyyMMdd）+ 4 位顺序号组成' },
    { key: 'jcsj', title: '检测时间', required: 'Y', rule: 'yyyy-MM-dd HH:mm:ss' },
    { key: 'hwdm', title: '货位代码', required: 'Y', rule: '关联 1104 接口货位代码' },
    { key: 'yqhlzjh', title: '氧气含量值集合', required: 'N', rule: '百分比，多个取样点用英文半角逗号分隔，按取样点顺序排列' },
    { key: 'eyhthlzjh', title: '二氧化碳含量值集合', required: 'N', rule: '百分比，同上' },
    { key: 'lxfndzjh', title: '硫酰氟浓度值集合', required: 'N', rule: 'mL/m³，同上' },
    { key: 'lhqndzjh', title: '磷化氢浓度值集合', required: 'N', rule: 'mL/m³，同上' },
    { key: 'yyhdhlzjh', title: '一氧化氮含量值集合', required: 'N', rule: '百分比，同上' },
    { key: 'yyhthlzjh', title: '一氧化碳含量值集合', required: 'N', rule: '百分比，同上' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i 新增（默认）/ u 更新 / d 删除' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1304|2020': [
    { key: 'tfzydh', title: '通风作业单号', required: 'K', rule: '货位代码+作业日期（yyyyMMdd）+3位顺序号' },
    { key: 'cfdm', title: '仓房代码', required: 'Y', rule: '关联1103接口仓房代码' },
    { key: 'tfmd', title: '通风目的', required: 'Y' },
    { key: 'ldkxd', title: '粮堆孔隙度', required: 'N', rule: '单位：%' },
    { key: 'tflx', title: '通风类型', required: 'Y', rule: '1：自然空气通风2：加热空气通风3：冷却空气通风4：内循环控温5：空调控温通风6：维持通风' },
    { key: 'fwlx', title: '风网类型', required: 'Y', rule: '1：地槽2：地上笼3：移动式4：箱式5：径向6：夹底9：其他' },
    { key: 'fwszfs', title: '风网设置方式', required: 'N' },
    { key: 'zfdjmj', title: '主风道截面积', required: 'N', rule: '单位：平方米' },
    { key: 'fwkkl', title: '风网开孔率', required: 'N', rule: '单位：%' },
    { key: 'kqtjb', title: '空气途径比', required: 'N', rule: '单位：%' },
    { key: 'tfkszgs', title: '通风口设置个数', required: 'N', rule: '单位：个' },
    { key: 'tfjxh', title: '通风机型号', required: 'N' },
    { key: 'tfjts', title: '通风机台数', required: 'N', rule: '单位：台' },
    { key: 'dtfjedqy', title: '单台风机额定全压', required: 'N', rule: '单位：千帕' },
    { key: 'dtfjedfl', title: '单台风机额定风量', required: 'N', rule: '单位：立方米/小时' },
    { key: 'dtfjedgl', title: '单台风机额定功率', required: 'N', rule: '单位：千瓦' },
    { key: 'sffs', title: '送风方式', required: 'Y', rule: '1：压入式通风2：吸出式通风3：压入与吸出相结合式通风4：环流通风9：其它' },
    { key: 'dtfjscfl', title: '单台风机实测风量', required: 'N', rule: '单位：立方米/小时' },
    { key: 'dtfjzgl', title: '单台风机轴功率', required: 'N', rule: '单位：千瓦' },
    { key: 'zfl', title: '总风量', required: 'N', rule: '单位：立方米/小时' },
    { key: 'dwtfl', title: '单位通风量', required: 'N', rule: '单位：立方米/小时*吨' },
    { key: 'scxtzl', title: '实测系统阻力', required: 'N', rule: '单位：千帕' },
    { key: 'zhdl', title: '总耗电量', required: 'N', rule: '单位：千瓦' },
    { key: 'zydyjdqw', title: '作业第一阶段气温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydyjdpjqs', title: '作业第一阶段平均气湿', required: 'N', rule: '单位：%' },
    { key: 'zydyjdtfqpjlw', title: '作业第一阶段通风前平均粮温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydyjdzysc', title: '作业第一阶段作业时长', required: 'N', rule: '单位：小时' },
    { key: 'zydejdqw', title: '作业第二阶段气温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydejdpjqs', title: '作业第二阶段平均气湿', required: 'N', rule: '单位：%' },
    { key: 'zydejdtfqpjlw', title: '作业第二阶段通风前平均粮温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydejdzysc', title: '作业第二阶段作业时长', required: 'N', rule: '单位：小时' },
    { key: 'zydsjdqw', title: '作业第三阶段气温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydsjdpjqs', title: '作业第三阶段平均气湿', required: 'N', rule: '单位：%' },
    { key: 'zydsjdtfqpjlw', title: '作业第三阶段通风前平均粮温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydsjdzysc', title: '作业第三阶段作业时长', required: 'N', rule: '单位：小时' },
    { key: 'zydsijdqw', title: '作业第四阶段气温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydsijdpjqs', title: '作业第四阶段平均气湿', required: 'N', rule: '单位：%' },
    { key: 'zydsijdtfqpjlw', title: '作业第四阶段通风前平均粮温', required: 'N', rule: '单位：摄氏度' },
    { key: 'zydsijdzysc', title: '作业第四阶段作业时长', required: 'N', rule: '单位：小时' },
    { key: 'zyqpjlw', title: '作业前平均粮温', required: 'Y', rule: '单位：摄氏度' },
    { key: 'jshpjlw', title: '结束后平均粮温', required: 'Y', rule: '单位：摄氏度' },
    { key: 'jwfd', title: '降温幅度', required: 'N', rule: '单位：摄氏度' },
    { key: 'dljwnh', title: '吨粮降温能耗', required: 'N', rule: '单位：千瓦/摄氏度*吨' },
    { key: 'ssl', title: '失水率', required: 'N', rule: '单位：%' },
    { key: 'bsxgpjjg', title: '保水效果评价结果', required: 'N' },
    { key: 'tfjwjyxpjzc', title: '通风降温均匀性评价_整仓', required: 'N' },
    { key: 'tfjwjyxpjsc', title: '通风降温均匀性评价_上层', required: 'N' },
    { key: 'tfjwjyxpjzjc', title: '通风降温均匀性评价_中（间）层', required: 'N' },
    { key: 'tfjwjyxpjxc', title: '通风降温均匀性评价_下层', required: 'N' },
    { key: 'zyqpjsf', title: '作业前平均水分', required: 'Y', rule: '单位：%' },
    { key: 'zyhpjsf', title: '结束后平均水分', required: 'Y', rule: '单位：%' },
    { key: 'jsfd', title: '降水幅度', required: 'N', rule: '单位：%' },
    { key: 'dljsnh', title: '吨粮降水能耗', required: 'N', rule: '单位：千瓦/1%*吨' },
    { key: 'tfjsjyxfxzc', title: '通风降水均匀性分析_整仓', required: 'N' },
    { key: 'tfjsjyxfxsc', title: '通风降水均匀性分析_上层', required: 'N' },
    { key: 'tfjsjyxfxzjc', title: '通风降水均匀性分析_中（间）层', required: 'N' },
    { key: 'tfjsjyxfxxc', title: '通风降水均匀性分析_下层', required: 'N' },
    { key: 'tfzyfzr', title: '通风作业负责人', required: 'Y' },
    { key: 'tfzyry', title: '通风作业人员', required: 'Y', rule: '多个人员之间用逗号隔开' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1305|2020': [
    { key: 'xzzydh', title: '熏蒸作业单号', required: 'K', rule: '仓房代码+作业日期（yyyyMMdd）+3位顺序号' },
    { key: 'cfdm', title: '仓房代码', required: 'Y', rule: '关联1103接口仓房代码' },
    { key: 'xzkssj', title: '熏蒸开始时间', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'xzjssj', title: '熏蒸结束时间', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'hcjcdh', title: '害虫检测单号', required: 'Y', rule: '关联1302接口害虫检测单号' },
    { key: 'djcxz', title: '第几次熏蒸', required: 'Y' },
    { key: 'cgxzfs', title: '常规熏蒸方式', required: 'N', rule: '0：粮面潮解1：布袋埋藏2：探管3：综合施药' },
    { key: 'hlxzfs', title: '环流熏蒸方式', required: 'N', rule: '0：固定式布置形式1：移动式布置形式' },
    { key: 'hlxzynhljsjh', title: '环流熏蒸与内环流技术结合', required: 'N', rule: '0：分别使用_固定式1：分别使用_移动式2：二合一应用_单向控制3：二合一应用_双向控制' },
    { key: 'xzfazd', title: '熏蒸方案制定', required: 'N' },
    { key: 'xzfaqcr', title: '熏蒸方案起草人', required: 'N' },
    { key: 'xzfapzr', title: '熏蒸方案批准人', required: 'N' },
    { key: 'xzfabbqk', title: '熏蒸方案报备情况', required: 'N' },
    { key: 'syryzzqk', title: '施药人员资质情况', required: 'N' },
    { key: 'syzzsh', title: '施药资质审核', required: 'N' },
    { key: 'yjmc', title: '药剂名称', required: 'Y' },
    { key: 'jx', title: '剂型', required: 'N' },
    { key: 'nd', title: '浓度', required: 'N', rule: '单位：%' },
    { key: 'lddwyyl', title: '粮堆单位用药量', required: 'N', rule: '单位：g/m³' },
    { key: 'kjdwyyl', title: '空间单位用药量', required: 'N', rule: '单位：g/m³' },
    { key: 'zyyl', title: '总用药量', required: 'N', rule: '单位：kg' },
    { key: 'syff', title: '施药方法', required: 'N', rule: '0：潮解法1：仓外发生器2：钢瓶气' },
    { key: 'fzsycs', title: '辅助施药措施', required: 'N' },
    { key: 'kqhqjaqjcqk', title: '空气呼吸器及安全检查情况', required: 'N' },
    { key: 'lhqjczztsqk', title: '磷化氢检测装置调试情况', required: 'N' },
    { key: 'yqsdjczztsqk', title: '氧气深度检测装置调试情况', required: 'N' },
    { key: 'lhqbjyaqjc', title: '磷化氢报警仪安全检查', required: 'N' },
    { key: 'yqbjyaqjc', title: '氧气报警仪安全检查', required: 'N' },
    { key: 'byqcnlhqnd', title: '补药前仓内磷化氢浓度', required: 'N', rule: 'g/m³' },
    { key: 'mbnd', title: '目标浓度', required: 'N', rule: 'g/m³' },
    { key: 'jsbyl', title: '计算补药量', required: 'N', rule: 'g' },
    { key: 'sjbyl', title: '实际补药量', required: 'N', rule: 'g' },
    { key: 'byff', title: '补药方法', required: 'N' },
    { key: 'zyrs', title: '作业人数', required: 'N' },
    { key: 'byzypzr', title: '补药作业批准人', required: 'N' },
    { key: 'xczhr', title: '现场指挥人', required: 'N' },
    { key: 'fznd', title: '峰值浓度', required: 'N', rule: 'g/m³' },
    { key: 'mbndwcts', title: '目标浓度维持天数', required: 'N', rule: '天' },
    { key: 'lswzjc', title: '漏气位置监测', required: 'N' },
    { key: 'lqbwcqdbjcs', title: '漏气部位采取的补救措施', required: 'N' },
    { key: 'mbsj', title: '密闭时间', required: 'N', rule: '天' },
    { key: 'ctz', title: 'CT值', required: 'N' },
    { key: 'sqqlhqnd', title: '散气前磷化氢浓度', required: 'N', rule: 'g/m³' },
    { key: 'sqrq', title: '散气日期', required: 'N', rule: '格式：yyyy-MM-dd' },
    { key: 'sqff', title: '散气方法', required: 'N' },
    { key: 'sqpzr', title: '散气批准人', required: 'N' },
    { key: 'sqcsts', title: '散气持续天数', required: 'N', rule: '天' },
    { key: 'sqjsslhqnd', title: '散气结束时磷化氢浓度', required: 'N', rule: 'g/m³' },
    { key: 'czsjzysj', title: '残渣收集作业时间', required: 'N', rule: '格式：yyyy-MM-dd' },
    { key: 'czsjzyrs', title: '残渣收集作业人数', required: 'N' },
    { key: 'czsjff', title: '残渣收集方法', required: 'N' },
    { key: 'czsjzypzr', title: '残渣收集作业批准人', required: 'N' },
    { key: 'czclcs', title: '残渣处理措施', required: 'N' },
    { key: 'czclzyrs', title: '残渣处理作业人数', required: 'N' },
    { key: 'czclpzr', title: '残渣处理批准人', required: 'N' },
    { key: 'xzhhcjcqk', title: '熏蒸后活虫检出情况', required: 'N' },
    { key: 'xzhckmd', title: '熏蒸后虫口密度', required: 'N', rule: '头/kg' },
    { key: 'pyswthhcs', title: '培养15天后活虫数', required: 'N', rule: '头/kg' },
    { key: 'pysswthhcs', title: '培养45天后活虫数', required: 'N', rule: '头/kg' },
    { key: 'xzxgpj', title: '熏蒸效果评价', required: 'Y', rule: '0：良好1：一般2：不好' },
    { key: 'xzfzr', title: '熏蒸负责人', required: 'N' },
    { key: 'xzzyry', title: '熏蒸作业人员', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1401|2020': [
    { key: 'lhjhdh', title: '轮换计划单号', required: 'K', rule: '由计划下达单位统一社会信用代码+计划年度（yyyy）+3位顺序号组成' },
    { key: 'jhwh', title: '计划文号', required: 'N' },
    { key: 'jhmc', title: '计划名称', required: 'N' },
    { key: 'jhnd', title: '计划年度', required: 'Y' },
    { key: 'kszxrq', title: '开始执行日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'jzzxrq', title: '截止执行日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'jhxddw', title: '计划下达单位', required: 'Y', rule: '下达单位的统一社会信用代码' },
    { key: 'jhxdsj', title: '计划下达时间', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1402|2020': [
    { key: 'jhmxdh', title: '计划明细单号', required: 'K', rule: '由轮换计划单号+库区代码+四位顺序码组成' },
    { key: 'lhjhdh', title: '轮换计划单号', required: 'Y', rule: '关联1401接口中轮换计划单号' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'Y', rule: '参考LS/T1703-2017粮食信息分类与编码粮食及加工产品分类与代码，不足7位需在末位补0' },
    { key: 'lsdjdm', title: '粮食等级代码', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表3' },
    { key: 'lsxzdm', title: '粮食性质代码', required: 'Y', rule: '参考LS/T1713-2015库存粮食识别代码表2' },
    { key: 'shnd', title: '收获年度', required: 'Y' },
    { key: 'lhhwdm', title: '轮换货位代码', required: 'Y', rule: '关联1104接口货位代码' },
    { key: 'lhsl', title: '轮换数量', required: 'N', rule: '单位：吨' },
    { key: 'lhlx', title: '轮换类型', required: 'Y', rule: '1:轮出2:轮入' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1403|2020': [
    { key: 'hth', title: '合同号', required: 'K', rule: '单位代码（1101接口的单位代码）+自定义编码（长度不超46位，建议使用原系统中的合同编号即可）' },
    { key: 'htmc', title: '合同名称', required: 'Y' },
    { key: 'dwdm', title: '单位代码', required: 'K', rule: '合同签订单位，关联1101接口单位代码' },
    { key: 'ywlx', title: '业务类别', required: 'Y', rule: '1:销售合同2:采购合同3:轮换合同' },
    { key: 'khlx', title: '客户类型', required: 'Y', rule: '1:企业2:个人' },
    { key: 'khtyshxydm', title: '客户统一社会信用代码', required: 'N', rule: '个人客户不填写此项' },
    { key: 'khmc', title: '客户名称', required: 'Y', rule: '企业全称或个人姓名' },
    { key: 'fddbr', title: '法定代表人', required: 'N', rule: '个人客户填写姓名' },
    { key: 'txdz', title: '通讯地址', required: 'N', rule: '省（自治区、直辖市）+市（自治州、区）+县或县级市（自治县、街道）+详细地址（含门牌号）' },
    { key: 'yzbm', title: '邮政编码', required: 'N' },
    { key: 'lxrxm', title: '联系人姓名', required: 'N' },
    { key: 'lxrdh', title: '联系电话', required: 'N', rule: '国内标准手机号码或固定电话号码，座机号格式:区号-号码' },
    { key: 'sfzh', title: '身份证号', required: 'N' },
    { key: 'dzyx', title: '电子信箱', required: 'N' },
    { key: 'qdrq', title: '签订日期', required: 'Y', rule: '格式：yyyy-MM-dd' },
    { key: 'qddd', title: '签订地点', required: 'Y' },
    { key: 'htdj', title: '合同单价', required: 'Y', rule: '单位：元/吨' },
    { key: 'htzje', title: '合同总金额', required: 'Y', rule: '单位：元6)' },
    { key: 'lybzj', title: '履约保证金', required: 'N', rule: '单位：元' },
    { key: 'khfkhh', title: '客户方开户行', required: 'N', rule: '102：中国工商银行103：中国农业银行104：中国银行105：中国建设银行314：农村商业银行402：农村信用合作社403：中国邮政储蓄999：其它银行' },
    { key: 'khfzh', title: '客户方账号', required: 'N' },
    { key: 'khqyr', title: '客户签约人', required: 'N' },
    { key: 'bfkhh', title: '本方开户行', required: 'Y', rule: '102：中国工商银行103：中国农业银行104：中国银行105：中国建设银行314：农村商业银行402：农村信用合作社403：中国邮政储蓄999：其它银行' },
    { key: 'bfzh', title: '本方账号', required: 'Y' },
    { key: 'bfqyr', title: '本方签约人', required: 'Y' },
    { key: 'shr', title: '审批人', required: 'N' },
    { key: 'shsj', title: '审批时间', required: 'N', rule: '格式：yyyy-MM-ddHH:mm:ss' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i:新增数据（默认）u:更新数据d:删除数据' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
  '1501|2020': [
    { key: 'zjbgdh', title: '质检报告单号', required: 'K', rule: '由检验类别 + 检验日期（yyyyMMdd）+ 4 位顺序号组成' },
    { key: 'hwdm', title: '货位代码', required: 'K', rule: '关联 1104 接口货位代码' },
    { key: 'lspzdm', title: '粮食品种代码', required: 'Y', rule: '参考 LS/T 1703-2017，不足 7 位末位补 0' },
    { key: 'lsdjdm', title: '粮食等级代码', required: 'Y', rule: '参考 LS/T 1713-2015 表 3' },
    { key: 'rkrq', title: '入库日期', required: 'Y', rule: 'yyyy-MM-dd' },
    { key: 'jylb', title: '检验类别', required: 'Y', rule: '01 入仓验收 / 02 出仓检验 / 03 3月末普检 / 04 9月末普检 / 05 入仓初检 / 06 月度检查 / 07 3月末库内普查 / 08 9月末库内普查' },
    { key: 'jysj', title: '检验时间', required: 'N', rule: 'yyyy-MM-dd HH:mm:ss' },
    { key: 'jydw', title: '检验单位', required: 'Y' },
    { key: 'jyr', title: '检验人', required: 'N', rule: '多人用 | 分隔' },
    { key: 'jyyj', title: '检验依据', required: 'Y', rule: '1 国标 / 0 其他' },
    { key: 'zblb', title: '指标类别', required: 'Y', rule: '1 质量指标 / 2 储存品质 / 3 食品安全；多个用 # 隔开，如 1#2#3' },
    { key: 'jyxm', title: '检验项目', required: 'Y', rule: '参照 LS/T 1704.1-2004；未收录项目暂用代码（呕吐毒素 0901、玉米赤霉烯酮 0902）' },
    { key: 'jyxmz', title: '检验项目值', required: 'Y', rule: '英文逗号分隔，与检验项目顺序一致' },
    { key: 'zbjgpd', title: '指标结果判定', required: 'Y', rule: '质量指标填达标/不达标；储存品质填宜存/轻度不宜存/重度不宜存；食品安全填合格/不合格；多项用 # 分隔' },
    { key: 'qfrq', title: '签发日期', required: 'N', rule: 'yyyy-MM-dd' },
    { key: 'bgcjsj', title: '报告出具时间', required: 'N', rule: 'yyyy-MM-dd HH:mm:ss' },
    { key: 'shrxm', title: '审核人姓名', required: 'Y' },
    { key: 'qydbh', title: '扦样单编号', required: 'N' },
    { key: 'qysj', title: '扦样时间', required: 'Y', rule: 'yyyy-MM-dd HH:mm:ss' },
    { key: 'qyqy', title: '扦样区域', required: 'Y', rule: '一个货位扦多份样时用「东 1」「西 2」描述；单份填 /' },
    { key: 'qyrxm', title: '扦样人姓名', required: 'Y' },
    { key: 'jdrxm', title: '监督人姓名', required: 'N' },
    { key: 'ypbh', title: '样品编号', required: 'N' },
    { key: 'ypsl', title: '样品数量', required: 'Y' },
    { key: 'dbsl', title: '代表数量', required: 'Y' },
    { key: 'ypdj', title: '样品等级', required: 'Y', rule: '参考 LS/T 1713-2015 表 3' },
    { key: 'sfzcccnx', title: '是否正常存储年限', required: 'Y', rule: '0 否 / 1 是' },
    { key: 'bz', title: '备注', required: 'N' },
    { key: 'czbz', title: '操作标志', required: 'Y', rule: 'i 新增（默认）/ u 更新 / d 删除' },
    { key: 'zhgxsj', title: '最后更新时间', required: 'Y', rule: '该条数据最后更新时间' },
  ],
}

const REPORT_INTERFACE_VALIDATE_MAX_BATCH = 100

/** 上报报文预检（仅前端演示）：与后端 validate 规则一致（2020 字段表 / 批级 / czbz）。
 * 只读校验，不落库、不写审计；本版本取不到字段表时返回 have:false + no_field_table。 */
export function mockValidateRecords(
  number: string,
  version: string | undefined,
  data: Record<string, unknown>[],
): ValidateResult {
  const v = version && version.trim() ? version.trim() : '2020'
  const entry = REPORT_INTERFACES.find((x) => x.number === number && x.versions.includes(v))
  const name = entry?.name ?? ''
  const issues: ValidateIssue[] = []
  const fields = REPORT_INTERFACE_TEMPLATE_FIELDS[number + '|' + v]

  if (!fields) {
    issues.push({ index: -1, field: '', code: 'no_field_table', message: REPORT_INTERFACE_TEMPLATE_STATUS_MISSING })
    return { number, name, version: v, have: false, records: data.length, valid: false, invalidRecords: 0, issues }
  }

  const records = data.length
  if (records === 0) {
    issues.push({ index: -1, field: '', code: 'empty_batch', message: '待校验的记录为空' })
  } else if (records > REPORT_INTERFACE_VALIDATE_MAX_BATCH) {
    issues.push({
      index: -1,
      field: '',
      code: 'batch_too_large',
      message: `单批记录数不得超过 ${REPORT_INTERFACE_VALIDATE_MAX_BATCH} 条`,
    })
  } else {
    const known = new Set(fields.map((f) => f.key))
    data.forEach((rec, index) => {
      for (const f of fields) {
        if (f.required !== 'K' && f.required !== 'Y') continue
        const value = rec[f.key]
        if (value === undefined || value === null || value === '') {
          issues.push({
            index,
            field: f.key,
            code: 'missing_required',
            message: f.required === 'K' ? '缺少主键字段' : '缺少必填字段',
          })
        }
      }
      for (const key of Object.keys(rec)) {
        if (!known.has(key)) issues.push({ index, field: key, code: 'unknown_field', message: '字段不在该接口字段表中' })
      }
      const czbz = rec.czbz
      if (czbz !== undefined && czbz !== null && !(czbz === 'i' || czbz === 'u' || czbz === 'd')) {
        issues.push({ index, field: 'czbz', code: 'bad_czbz', message: '操作标志只能为 i / u / d' })
      }
    })
  }

  const invalidIndexes = new Set(issues.filter((x) => x.index >= 0).map((x) => x.index))
  return {
    number,
    name,
    version: v,
    have: true,
    records,
    valid: issues.length === 0,
    invalidRecords: invalidIndexes.size,
    issues,
  }
}

defineMock([
  {
    method: 'GET',
    url: '/regreports',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.reportType.toLowerCase().includes(kw) || x.period.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/regreports/uploaders', handler: () => ({ uploaders: ['mock'], signers: ['plain'] }) },
  {
    method: 'GET',
    url: '/regreports/interfaces',
    handler: ({ query }) => {
      const version = String(query.version ?? '').trim()
      const category = String(query.category ?? '').trim()
      const list = REPORT_INTERFACES.filter(
        (x) => (!version || x.versions.includes(version)) && (!category || x.category === category),
      )
      return { source: REPORT_INTERFACE_SOURCE_DOC, list }
    },
  },
  { method: 'GET', url: '/regreports/interfaces/validate-rules', handler: () => ({ rules: REPORT_INTERFACE_VALIDATE_RULES }) },
  {
    method: 'GET',
    url: '/regreports/interfaces/:number/template',
    handler: ({ params, query }) => {
      const number = String(params.number)
      const version = String(query.version ?? '').trim()
      const cands = version === '' ? ['2022', '2020'] : [version]
      const entry = REPORT_INTERFACES.find((x) => x.number === number && cands.some((v) => x.versions.includes(v)))
      if (!entry) return mockError(404, 'Not found')
      for (const v of cands) {
        const fields = REPORT_INTERFACE_TEMPLATE_FIELDS[number + '|' + v]
        if (fields) {
          return { number, name: entry.name, category: entry.category, version: v, have: true, status: REPORT_INTERFACE_TEMPLATE_STATUS_READY, source: REPORT_INTERFACE_TEMPLATE_SOURCE, fields }
        }
      }
      const desc = REPORT_INTERFACES.find((x) => x.number === number && x.version === (version || '2022')) ?? entry
      return { number, name: desc.name, category: desc.category, version: desc.version, have: false, status: REPORT_INTERFACE_TEMPLATE_STATUS_MISSING, source: '', fields: [] }
    },
  },
  {
    method: 'POST',
    url: '/regreports/interfaces/:number/validate',
    handler: ({ params, body }) => {
      const payload = (body ?? {}) as { version?: unknown; data?: unknown }
      const version = typeof payload.version === 'string' && payload.version ? payload.version : undefined
      const data = Array.isArray(payload.data) ? (payload.data as Record<string, unknown>[]) : []
      return mockValidateRecords(String(params.number), version, data)
    },
  },
  { method: 'GET', url: '/regreports/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/regreports',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as RegreportForm
      const row: Regreport = { ...f, id: genId(), attempts: 0, lastCode: 0, lastMessage: '', nextRetryAt: null, createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  { method: 'POST', url: '/regreports/:id/send', handler: ({ params }) => deliver(params.id) },
  { method: 'POST', url: '/regreports/:id/retry', handler: ({ params }) => deliver(params.id) },
  {
    method: 'PUT',
    url: '/regreports/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Regreport = { ...cur, ...(body as RegreportForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/regreports/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/regreports',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
