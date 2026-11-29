import { defineMock, genId, mockError } from '@/framework/request/mock'
import type {
  WfDef,
  WfDefForm,
  WfDefStatus,
  WfDefinition,
  WfEdge,
  WfInst,
  WfInstForm,
  WfNode,
  WfTemplate,
  Workflow,
  WorkflowForm,
} from './api'

// mock 环境下的「当前登录用户」：与后端 actorOf 取用户名一致，审批人比对以它为准。
const ACTOR = 'keeper'
const T = '2026-10-08T01:20:00.000Z'

// ============================== 业务数据：粮库作业审批 ==============================

// 药剂领用审批（会签 + 超时升级），与后端内置模板一致。
const pesticideDef: WfDefinition = {
  key: 'pesticide_requisition',
  name: '药剂领用审批',
  start: 'start',
  nodes: [
    { key: 'start', name: '开始', kind: 'start' },
    { key: 'keeper', name: '保管员初审', kind: 'approval', approvers: ['keeper'], mode: 'any', escalateTo: 'director' },
    { key: 'dual', name: '双人复核（会签）', kind: 'approval', approvers: ['keeper', 'pesticide_admin'], mode: 'all' },
    { key: 'director', name: '库主任审批', kind: 'approval', approvers: ['director'], mode: 'any' },
    { key: 'end', name: '结束', kind: 'end' },
  ],
  edges: [
    { from: 'start', to: 'keeper' },
    { from: 'keeper', to: 'dual' },
    { from: 'dual', to: 'director' },
    { from: 'director', to: 'end' },
  ],
}

// 熏蒸作业审批（限额条件分支），与后端内置模板一致。
const fumigationDef: WfDefinition = {
  key: 'fumigation_job',
  name: '熏蒸作业审批',
  start: 'start',
  nodes: [
    { key: 'start', name: '开始', kind: 'start' },
    { key: 'apply', name: '作业申请', kind: 'approval', approvers: ['keeper'], mode: 'any' },
    { key: 'gw', name: '是否超限额', kind: 'exclusive' },
    { key: 'section', name: '科长审批', kind: 'approval', approvers: ['section_chief'], mode: 'any' },
    { key: 'director', name: '库主任审批', kind: 'approval', approvers: ['director'], mode: 'any' },
    { key: 'end', name: '结束', kind: 'end' },
  ],
  edges: [
    { from: 'start', to: 'apply' },
    { from: 'apply', to: 'gw' },
    { from: 'gw', to: 'director', when: 'amount>50000' },
    { from: 'gw', to: 'section', when: '' },
    { from: 'section', to: 'end' },
    { from: 'director', to: 'end' },
  ],
}

// 出入库作业审批：保管员复核 -> 仓储科长审批 -> 库主任审批。
const stockDef: WfDefinition = {
  key: 'stock_inout',
  name: '出入库作业审批',
  start: 'start',
  nodes: [
    { key: 'start', name: '开始', kind: 'start' },
    { key: 'guard', name: '保管员复核', kind: 'approval', approvers: ['keeper'], mode: 'any' },
    { key: 'chief', name: '仓储科长审批', kind: 'approval', approvers: ['section_chief'], mode: 'any', escalateTo: 'director' },
    { key: 'director', name: '库主任审批', kind: 'approval', approvers: ['director'], mode: 'any' },
    { key: 'end', name: '结束', kind: 'end' },
  ],
  edges: [
    { from: 'start', to: 'guard' },
    { from: 'guard', to: 'chief' },
    { from: 'chief', to: 'director' },
    { from: 'director', to: 'end' },
  ],
}

// 仓房通风作业审批：超过 4 小时需库主任审批。
const ventilationDef: WfDefinition = {
  key: 'ventilation',
  name: '仓房通风作业审批',
  start: 'start',
  nodes: [
    { key: 'start', name: '开始', kind: 'start' },
    { key: 'apply', name: '作业申请', kind: 'approval', approvers: ['keeper'], mode: 'any' },
    { key: 'gw', name: '是否超过 4 小时', kind: 'exclusive' },
    { key: 'chief', name: '仓储科长审批', kind: 'approval', approvers: ['section_chief'], mode: 'any' },
    { key: 'director', name: '库主任审批', kind: 'approval', approvers: ['director'], mode: 'any' },
    { key: 'end', name: '结束', kind: 'end' },
  ],
  edges: [
    { from: 'start', to: 'apply' },
    { from: 'apply', to: 'gw' },
    { from: 'gw', to: 'director', when: 'hours>4' },
    { from: 'gw', to: 'chief', when: '' },
    { from: 'chief', to: 'end' },
    { from: 'director', to: 'end' },
  ],
}

let defs: WfDef[] = [
  { id: '1892000000000000101', key: 'pesticide_requisition', name: '药剂领用审批', status: 'published', version: 3, definition: pesticideDef, createdAt: T, updatedAt: '2026-10-05T09:12:00.000Z' },
  { id: '1892000000000000102', key: 'fumigation_job', name: '熏蒸作业审批', status: 'published', version: 2, definition: fumigationDef, createdAt: T, updatedAt: '2026-10-04T16:30:00.000Z' },
  { id: '1892000000000000103', key: 'stock_inout', name: '出入库作业审批', status: 'published', version: 1, definition: stockDef, createdAt: T, updatedAt: '2026-10-06T11:05:00.000Z' },
  { id: '1892000000000000104', key: 'ventilation', name: '仓房通风作业审批', status: 'draft', version: 1, definition: ventilationDef, createdAt: T, updatedAt: T },
]

const defById = (id: string) => defs.find((d) => d.id === id)

// 内置流程模板（GET /wf-templates，不落库），与后端 templateDefinitions 对齐。
const templates: WfTemplate[] = [
  { key: 'pesticide_requisition', name: '药剂领用审批（会签+升级）', definition: pesticideDef },
  { key: 'fumigation_job', name: '熏蒸作业审批（限额分支）', definition: fumigationDef },
]

// ============================== BPMN 子集引擎（对齐 internal/x/bpmn） ==============================

/** 内部实例：在 InstView 之外保留加签审批人（后端 Instance.ExtraApprovers，不对外暴露）。 */
interface StoredInst extends WfInst {
  extra: Record<string, string[]>
}

function view(inst: StoredInst): WfInst {
  return {
    id: inst.id,
    defId: inst.defId,
    defKey: inst.defKey,
    title: inst.title,
    bizType: inst.bizType,
    businessKey: inst.businessKey,
    status: inst.status,
    current: inst.current,
    done: inst.done,
    vars: inst.vars,
    votes: inst.votes,
    history: inst.history,
    createdAt: inst.createdAt,
    updatedAt: inst.updatedAt,
  }
}

function indexNodes(def: WfDefinition): Map<string, WfNode> {
  const map = new Map<string, WfNode>()
  for (const node of def.nodes) if (node.key) map.set(node.key, node)
  return map
}

function outEdges(def: WfDefinition, key: string): WfEdge[] {
  return def.edges.filter((edge) => edge.from === key)
}

function dedup(list: string[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const key of list) {
    if (!seen.has(key)) {
      seen.add(key)
      out.push(key)
    }
  }
  return out
}

function appendUnique(list: string[], value: string): string[] {
  return list.includes(value) ? list : [...list, value]
}

function removeKey(list: string[], value: string): string[] {
  return list.filter((item) => item !== value)
}

function reachable(def: WfDefinition, from: string): Set<string> {
  const seen = new Set<string>([from])
  const stack = [from]
  while (stack.length > 0) {
    const key = stack.pop() as string
    for (const edge of outEdges(def, key)) {
      if (!seen.has(edge.to)) {
        seen.add(edge.to)
        stack.push(edge.to)
      }
    }
  }
  return seen
}

function modeOf(node: WfNode): string {
  const mode = (node.mode ?? '').trim().toLowerCase()
  return mode === '' ? 'any' : mode
}

function nodeName(node: WfNode): string {
  return node.name && node.name.trim() !== '' ? node.name : node.key
}

function effectiveApprovers(node: WfNode, inst: StoredInst): string[] {
  const out = [...(node.approvers ?? [])]
  for (const approver of inst.extra[node.key] ?? []) {
    if (!out.includes(approver)) out.push(approver)
  }
  return out
}

function satisfied(mode: string, approvers: string[], votes: Record<string, string>): boolean {
  if (approvers.length === 0) return Object.keys(votes).length > 0
  if (mode === 'all') {
    for (const approver of approvers) if (votes[approver] !== 'approve') return false
    return true
  }
  for (const approver of approvers) if (votes[approver] === 'approve') return true
  return false
}

function compare(op: string, left: string, right: string): boolean {
  const leftNum = Number(left.trim())
  const rightNum = Number(right.trim())
  const numeric = left.trim() !== '' && right.trim() !== '' && Number.isFinite(leftNum) && Number.isFinite(rightNum)
  if (numeric) {
    switch (op) {
      case '>':
        return leftNum > rightNum
      case '<':
        return leftNum < rightNum
      case '>=':
        return leftNum >= rightNum
      case '<=':
        return leftNum <= rightNum
      case '==':
        return leftNum === rightNum
      case '!=':
        return leftNum !== rightNum
      default:
        return false
    }
  }
  if (op === '==') return left === right
  if (op === '!=') return left !== right
  return false
}

/** 条件表达式（对齐 bpmn.EvalCondition）：空表达式为默认流；无法解析返回 false。 */
function evalCondition(expr: string | undefined, vars: Record<string, string>): boolean {
  const text = (expr ?? '').trim()
  if (text === '') return true
  for (const op of ['>=', '<=', '==', '!=', '>', '<']) {
    const at = text.indexOf(op)
    if (at < 0) continue
    const left = text.slice(0, at).trim()
    const right = text.slice(at + op.length).trim().replace(/^["']|["']$/g, '')
    if (left === '' || right === '') return false
    if (!(left in vars)) return false
    return compare(op, vars[left], right)
  }
  return false
}

function follow(def: WfDefinition, inst: StoredInst, node: WfNode): string[] {
  const edges = outEdges(def, node.key)
  if (edges.length === 0) return []
  if (node.kind === 'exclusive') {
    for (const edge of edges) if (evalCondition(edge.when, inst.vars)) return [edge.to]
    throw new Error('排他网关 ' + node.key + ' 没有可用分支')
  }
  return edges.map((edge) => edge.to)
}

/** 消费 start / exclusive / end 节点，直到只剩审批节点；Current 为空即自动通过。 */
function autoAdvance(def: WfDefinition, inst: StoredInst): void {
  const nodes = indexNodes(def)
  for (let step = 0; step < 1000; step++) {
    let changed = false
    const next: string[] = []
    for (const key of dedup(inst.current)) {
      const node = nodes.get(key)
      if (!node) throw new Error('节点不存在: ' + key)
      if (node.kind === 'start' || node.kind === 'exclusive') {
        const targets = follow(def, inst, node)
        inst.done = appendUnique(inst.done, key)
        next.push(...targets)
        changed = true
      } else if (node.kind === 'end') {
        inst.done = appendUnique(inst.done, key)
        changed = true
      } else {
        next.push(key)
      }
    }
    inst.current = dedup(next)
    if (!changed) break
  }
  if (inst.current.length === 0) inst.status = 'approved'
}

function activeApproval(def: WfDefinition, inst: StoredInst): WfNode {
  const nodes = indexNodes(def)
  const found: WfNode[] = []
  for (const key of dedup(inst.current)) {
    const node = nodes.get(key)
    if (node && node.kind === 'approval') found.push(node)
  }
  if (found.length === 0) throw new Error('当前没有待审批节点')
  if (found.length > 1) throw new Error('当前存在多个待审批节点，无法确定操作目标')
  return found[0]
}

function requireRunning(inst: StoredInst): void {
  if (inst.status !== 'running') throw new Error('流程实例已结束（' + inst.status + '），不能继续操作')
}

/** 校验流程定义（对齐 bpmn.Validate），返回全部问题。 */
function validateDef(def: WfDefinition): string[] {
  const errs: string[] = []
  if (!def.key || def.key.trim() === '') errs.push('流程 key 不能为空')
  if (!def.nodes || def.nodes.length === 0) return [...errs, '流程至少需要一个节点']
  const nodes = indexNodes(def)
  const kinds = ['start', 'approval', 'exclusive', 'end']
  for (const node of def.nodes) {
    if (!kinds.includes(node.kind)) errs.push('节点 ' + node.key + ' 的类型非法: ' + node.kind)
    if (node.kind !== 'approval') continue
    const mode = modeOf(node)
    if (mode !== 'any' && mode !== 'all') errs.push('节点 ' + node.key + ' 的审批模式非法: ' + node.mode)
    if (node.escalateTo && node.escalateTo.trim() !== '' && !nodes.has(node.escalateTo)) {
      errs.push('节点 ' + node.key + ' 的升级目标不存在: ' + node.escalateTo)
    }
  }
  if (!def.start || def.start.trim() === '') {
    errs.push('未指定开始节点')
  } else {
    const startNode = nodes.get(def.start)
    if (!startNode) errs.push('开始节点不存在: ' + def.start)
    else if (startNode.kind !== 'start') errs.push('开始节点类型必须是 start: ' + def.start)
  }
  if (def.nodes.filter((node) => node.kind === 'end').length === 0) errs.push('流程至少需要一个结束节点')
  for (const edge of def.edges) {
    if (!nodes.has(edge.from)) errs.push('连线起点不存在: ' + edge.from)
    if (!nodes.has(edge.to)) errs.push('连线终点不存在: ' + edge.to)
  }
  for (const node of def.nodes) {
    if (node.kind !== 'exclusive') continue
    const edges = outEdges(def, node.key)
    if (edges.length === 0) {
      errs.push('排他网关 ' + node.key + ' 没有出边')
      continue
    }
    if (!edges.some((edge) => (edge.when ?? '').trim() === '')) {
      errs.push('排他网关 ' + node.key + ' 缺少默认出边（when 为空）')
    }
  }
  if (def.start && nodes.has(def.start)) {
    const reach = reachable(def, def.start)
    for (const node of def.nodes) {
      if (!node.key || node.key.trim() === '') continue
      if (!reach.has(node.key)) errs.push('节点 ' + node.key + ' 从开始节点不可达')
    }
  }
  return errs
}

// ---------- 流转动作（对齐 bpmn.Approve / Reject / Countersign / Rollback / Escalate） ----------

function startInstance(def: WfDefinition, vars: Record<string, string>, actor: string, now: string): StoredInst {
  const errs = validateDef(def)
  if (errs.length > 0) throw new Error('流程定义非法: ' + errs.join('；'))
  const inst: StoredInst = {
    id: genId(),
    defId: '',
    defKey: def.key,
    title: '',
    bizType: '',
    businessKey: '',
    status: 'running',
    current: [def.start],
    done: [],
    vars: { ...vars },
    votes: {},
    history: [{ at: now, node: def.start, actor, action: 'start' }],
    extra: {},
    createdAt: now,
    updatedAt: now,
  }
  autoAdvance(def, inst)
  return inst
}

function approveInstance(def: WfDefinition, inst: StoredInst, actor: string, comment: string, now: string): void {
  requireRunning(inst)
  const node = activeApproval(def, inst)
  const approvers = effectiveApprovers(node, inst)
  if (approvers.length > 0 && !approvers.includes(actor)) {
    throw new Error('用户 ' + actor + ' 不是节点「' + nodeName(node) + '」的审批人')
  }
  inst.votes[node.key] = { ...(inst.votes[node.key] ?? {}), [actor]: 'approve' }
  inst.history.push({ at: now, node: node.key, actor, action: 'approve', comment: comment || undefined })
  if (!satisfied(modeOf(node), approvers, inst.votes[node.key])) return
  inst.done = appendUnique(inst.done, node.key)
  inst.current = removeKey(inst.current, node.key)
  inst.current = dedup([...inst.current, ...follow(def, inst, node)])
  autoAdvance(def, inst)
}

function rejectInstance(def: WfDefinition, inst: StoredInst, actor: string, comment: string, now: string): void {
  requireRunning(inst)
  const node = activeApproval(def, inst)
  if (!effectiveApprovers(node, inst).includes(actor)) {
    throw new Error('用户 ' + actor + ' 不是节点「' + nodeName(node) + '」的审批人')
  }
  inst.votes[node.key] = { ...(inst.votes[node.key] ?? {}), [actor]: 'reject' }
  inst.history.push({ at: now, node: node.key, actor, action: 'reject', comment: comment || undefined })
  inst.done = appendUnique(inst.done, node.key)
  inst.current = []
  inst.status = 'rejected'
}

function countersignInstance(def: WfDefinition, inst: StoredInst, actor: string, approver: string, comment: string, now: string): void {
  requireRunning(inst)
  const target = (approver ?? '').trim()
  if (target === '') throw new Error('加签人不能为空')
  const node = activeApproval(def, inst)
  if (!inst.extra[node.key]) inst.extra[node.key] = []
  if (!effectiveApprovers(node, inst).includes(target)) inst.extra[node.key].push(target)
  const text = (comment ?? '').trim() !== '' ? comment.trim() : '加签 ' + target
  inst.history.push({ at: now, node: node.key, actor, action: 'countersign', comment: text })
}

function rollbackInstance(def: WfDefinition, inst: StoredInst, actor: string, toNode: string, comment: string, now: string): void {
  requireRunning(inst)
  const target = (toNode ?? '').trim()
  if (target === '') throw new Error('回退目标节点不能为空')
  const node = indexNodes(def).get(target)
  if (!node) throw new Error('回退目标节点不存在: ' + target)
  if (node.kind !== 'approval') throw new Error('只能回退到审批节点: ' + target)
  const down = reachable(def, target)
  for (const key of down) {
    delete inst.votes[key]
    delete inst.extra[key]
  }
  inst.done = inst.done.filter((key) => !down.has(key))
  inst.current = [target]
  inst.history.push({ at: now, node: target, actor, action: 'rollback', comment: comment || undefined })
  autoAdvance(def, inst)
}

function escalateInstance(def: WfDefinition, inst: StoredInst, actor: string, comment: string, now: string): void {
  requireRunning(inst)
  const node = activeApproval(def, inst)
  const target = (node.escalateTo ?? '').trim()
  if (target === '') throw new Error('节点「' + nodeName(node) + '」未配置升级目标')
  if (!indexNodes(def).has(target)) throw new Error('升级目标节点不存在: ' + target)
  inst.done = appendUnique(inst.done, node.key)
  inst.done = removeKey(inst.done, target)
  delete inst.votes[target]
  delete inst.extra[target]
  inst.current = [target]
  inst.history.push({ at: now, node: target, actor, action: 'escalate', comment: comment || undefined })
  autoAdvance(def, inst)
}

// ============================== 实例数据 ==============================

let insts: StoredInst[] = [
  {
    id: '1893000000000000101',
    defId: '1892000000000000102',
    defKey: 'fumigation_job',
    title: '磷化氢熏蒸作业审批 · 1号仓',
    bizType: 'fumigation',
    businessKey: 'FUM-2026-0031',
    status: 'running',
    current: ['apply'],
    done: ['start'],
    vars: { amount: '80000', hours: '6', warehouse: '1号仓' },
    votes: {},
    history: [{ at: '2026-10-08T01:20:00.000Z', node: 'start', actor: 'keeper', action: 'start' }],
    extra: {},
    createdAt: '2026-10-08T01:20:00.000Z',
    updatedAt: '2026-10-08T01:20:00.000Z',
  },
  {
    id: '1893000000000000102',
    defId: '1892000000000000101',
    defKey: 'pesticide_requisition',
    title: '药剂领用审批 · 磷化铝 2t',
    bizType: 'pesticide',
    businessKey: 'PES-2026-0117',
    status: 'running',
    current: ['dual'],
    done: ['start', 'keeper'],
    vars: { qty: '2', unit: 't', warehouse: '1号仓' },
    votes: { keeper: { keeper: 'approve' } },
    history: [
      { at: '2026-10-07T02:10:00.000Z', node: 'start', actor: 'keeper', action: 'start' },
      { at: '2026-10-07T03:05:00.000Z', node: 'keeper', actor: 'keeper', action: 'approve', comment: '库存充足，同意领用' },
    ],
    extra: {},
    createdAt: '2026-10-07T02:10:00.000Z',
    updatedAt: '2026-10-07T03:05:00.000Z',
  },
  {
    id: '1893000000000000103',
    defId: '1892000000000000101',
    defKey: 'pesticide_requisition',
    title: '药剂领用审批 · 防护面具 20 套',
    bizType: 'pesticide',
    businessKey: 'PES-2026-0118',
    status: 'running',
    current: ['director'],
    done: ['start', 'keeper', 'dual'],
    vars: { qty: '20', unit: '套' },
    votes: { keeper: { keeper: 'approve' }, dual: { keeper: 'approve', pesticide_admin: 'approve' } },
    history: [
      { at: '2026-10-06T05:00:00.000Z', node: 'start', actor: 'keeper', action: 'start' },
      { at: '2026-10-06T06:20:00.000Z', node: 'keeper', actor: 'keeper', action: 'approve' },
      { at: '2026-10-06T08:40:00.000Z', node: 'dual', actor: 'pesticide_admin', action: 'approve', comment: '符合领用规范' },
    ],
    extra: {},
    createdAt: '2026-10-06T05:00:00.000Z',
    updatedAt: '2026-10-06T08:40:00.000Z',
  },
  {
    id: '1893000000000000104',
    defId: '1892000000000000103',
    defKey: 'stock_inout',
    title: '出入库作业审批 · 2026年10月轮换入库',
    bizType: 'stock',
    businessKey: 'STK-2026-0908',
    status: 'approved',
    current: [],
    done: ['start', 'guard', 'chief', 'director'],
    vars: { direction: 'in', quantity: '1200', warehouse: '2号仓' },
    votes: { guard: { keeper: 'approve' }, chief: { section_chief: 'approve' }, director: { director: 'approve' } },
    history: [
      { at: '2026-10-02T00:30:00.000Z', node: 'start', actor: 'keeper', action: 'start' },
      { at: '2026-10-02T01:10:00.000Z', node: 'guard', actor: 'keeper', action: 'approve', comment: '数量核对无误' },
      { at: '2026-10-02T03:00:00.000Z', node: 'chief', actor: 'section_chief', action: 'approve', comment: '同意入库' },
      { at: '2026-10-03T02:00:00.000Z', node: 'director', actor: 'director', action: 'approve', comment: '准予执行' },
    ],
    extra: {},
    createdAt: '2026-10-02T00:30:00.000Z',
    updatedAt: '2026-10-03T02:00:00.000Z',
  },
  {
    id: '1893000000000000105',
    defId: '1892000000000000104',
    defKey: 'ventilation',
    title: '仓房通风作业审批 · 3号仓',
    bizType: 'ventilation',
    businessKey: 'VEN-2026-0042',
    status: 'rejected',
    current: [],
    done: ['start', 'apply'],
    vars: { hours: '3', warehouse: '3号仓' },
    votes: { apply: { keeper: 'reject' } },
    history: [
      { at: '2026-10-01T07:00:00.000Z', node: 'start', actor: 'keeper', action: 'start' },
      { at: '2026-10-01T07:30:00.000Z', node: 'apply', actor: 'keeper', action: 'reject', comment: '外温偏低，暂缓通风' },
    ],
    extra: {},
    createdAt: '2026-10-01T07:00:00.000Z',
    updatedAt: '2026-10-01T07:30:00.000Z',
  },
  {
    id: '1893000000000000106',
    defId: '1892000000000000103',
    defKey: 'stock_inout',
    title: '出入库作业审批 · 陈粮出库',
    bizType: 'stock',
    businessKey: 'STK-2026-0909',
    status: 'running',
    current: ['guard'],
    done: ['start'],
    vars: { direction: 'out', quantity: '800', warehouse: '4号仓' },
    votes: {},
    history: [{ at: '2026-10-08T02:40:00.000Z', node: 'start', actor: 'keeper', action: 'start' }],
    extra: {},
    createdAt: '2026-10-08T02:40:00.000Z',
    updatedAt: '2026-10-08T02:40:00.000Z',
  },
  {
    id: '1893000000000000107',
    defId: '1892000000000000101',
    defKey: 'pesticide_requisition',
    title: '药剂领用审批 · 会签待办单',
    bizType: 'pesticide',
    businessKey: 'PES-2026-0120',
    status: 'running',
    current: ['dual'],
    done: ['start', 'keeper'],
    vars: { qty: '5', unit: '件', warehouse: '1号仓' },
    votes: { keeper: { keeper: 'approve' }, dual: { pesticide_admin: 'approve' } },
    history: [
      { at: '2026-10-08T03:00:00.000Z', node: 'start', actor: 'keeper', action: 'start' },
      { at: '2026-10-08T03:30:00.000Z', node: 'keeper', actor: 'keeper', action: 'approve', comment: '初审通过' },
      { at: '2026-10-08T04:20:00.000Z', node: 'dual', actor: 'pesticide_admin', action: 'approve', comment: '双人复核：同意' },
    ],
    extra: {},
    createdAt: '2026-10-08T03:00:00.000Z',
    updatedAt: '2026-10-08T04:20:00.000Z',
  },
]

// ============================== 旧版单据 ==============================

let workflows: Workflow[] = [
  { id: '1880000000000000201', title: '磷化氢熏蒸作业单 · 1号仓', bizType: 'fumigation', status: 'pending', submitter: 'keeper', createdAt: '2026-10-08T01:00:00.000Z', updatedAt: '2026-10-08T01:30:00.000Z' },
  { id: '1880000000000000202', title: '药品领用单 · 磷化铝 2t', bizType: 'pesticide', status: 'draft', submitter: 'keeper', createdAt: '2026-10-07T06:00:00.000Z', updatedAt: '2026-10-07T06:00:00.000Z' },
  { id: '1880000000000000203', title: '出入库作业单 · 2026年10月轮换入库', bizType: 'stock', status: 'approved', submitter: 'keeper', createdAt: '2026-10-02T00:20:00.000Z', updatedAt: '2026-10-03T02:10:00.000Z' },
  { id: '1880000000000000204', title: '仓房通风作业单 · 3号仓', bizType: 'ventilation', status: 'rejected', submitter: 'keeper', createdAt: '2026-10-01T06:50:00.000Z', updatedAt: '2026-10-01T07:40:00.000Z' },
  { id: '1880000000000000205', title: '设备维修作业单 · 输送机 2#', bizType: 'device', status: 'pending', submitter: 'keeper', createdAt: '2026-10-06T03:00:00.000Z', updatedAt: '2026-10-06T03:20:00.000Z' },
]

// 旧版状态机（对齐 workflow.StateEngine）：draft -> pending -> approved / rejected。
function legacyNext(current: string, action: string): string {
  const cur = current || 'draft'
  if (action === 'submit' && cur === 'draft') return 'pending'
  if (action === 'approve' && cur === 'pending') return 'approved'
  if (action === 'reject' && cur === 'pending') return 'rejected'
  if (action === 'withdraw' && cur === 'pending') return 'draft'
  return mockError(400, '非法的审批动作: ' + action)
}

const findInst = (id: string) => insts.find((item) => item.id === id) ?? mockError(404, '审批实例不存在')
const findWorkflow = (id: string) => workflows.find((item) => item.id === id) ?? mockError(404, '单据不存在')

function paginate<T>(rows: T[], query: Record<string, unknown>, kw: (row: T) => string): { list: T[]; total: number; page: number; pageSize: number } {
  let filtered = rows
  const keyword = String(query.keyword ?? '').trim().toLowerCase()
  if (keyword) filtered = filtered.filter((row) => kw(row).toLowerCase().includes(keyword))
  filtered = filtered.slice().sort((a, b) => String((b as { id: string }).id).localeCompare(String((a as { id: string }).id)))
  const page = Number(query.page ?? 1)
  const pageSize = Number(query.pageSize ?? 10)
  return { list: filtered.slice((page - 1) * pageSize, page * pageSize), total: filtered.length, page, pageSize }
}

const nowIso = () => new Date().toISOString()

// 固定路径必须先于 /:id 注册
defineMock([
  // ---------- 流程定义 ----------
  {
    method: 'GET',
    url: '/wf-defs',
    handler: ({ query }) => paginate(defs, query, (d) => `${d.key} ${d.name} ${d.status}`),
  },
  {
    method: 'POST',
    url: '/wf-defs/validate',
    handler: ({ body }) => {
      const form = body as { definition: WfDefinition }
      const errors = validateDef(form.definition)
      return { valid: errors.length === 0, errors }
    },
  },
  { method: 'GET', url: '/wf-templates', handler: () => templates },
  {
    method: 'POST',
    url: '/wf-defs',
    handler: ({ body }) => {
      const form = body as WfDefForm
      const errors = validateDef(form.definition)
      if (errors.length > 0) mockError(400, '流程定义非法: ' + errors.join('；'))
      const now = nowIso()
      const row: WfDef = {
        id: genId(),
        key: (form.key ?? '').trim() || form.definition.key,
        name: (form.name ?? '').trim(),
        status: form.status ?? 'draft',
        version: 1,
        definition: form.definition,
        createdAt: now,
        updatedAt: now,
      }
      defs = [row, ...defs]
      return row
    },
  },
  { method: 'GET', url: '/wf-defs/:id', handler: ({ params }) => defById(params.id) ?? mockError(404, '流程定义不存在') },
  {
    method: 'PUT',
    url: '/wf-defs/:id',
    handler: ({ params, body }) => {
      const cur = defById(params.id) ?? mockError(404, '流程定义不存在')
      const form = body as WfDefForm
      const errors = validateDef(form.definition)
      if (errors.length > 0) mockError(400, '流程定义非法: ' + errors.join('；'))
      const next: WfDef = {
        ...cur,
        key: (form.key ?? '').trim() || form.definition.key || cur.key,
        name: (form.name ?? '').trim(),
        status: (form.status ?? cur.status) as WfDefStatus,
        version: cur.version + 1,
        definition: form.definition,
        updatedAt: nowIso(),
      }
      defs = defs.map((item) => (item.id === cur.id ? next : item))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/wf-defs/:id',
    handler: ({ params }) => {
      defs = defs.filter((item) => item.id !== params.id)
      return null
    },
  },
  // ---------- 流程实例 ----------
  {
    method: 'GET',
    url: '/wf-insts',
    handler: ({ query }) => {
      let rows = insts
      const status = String(query.status ?? '').trim()
      if (status) rows = rows.filter((item) => item.status === status)
      const page = paginate(rows, query, (i) => `${i.title} ${i.defKey} ${i.businessKey}`)
      return { ...page, list: page.list.map(view) }
    },
  },
  {
    method: 'POST',
    url: '/wf-insts',
    handler: ({ body }) => {
      const form = body as WfInstForm
      const def = defById(form.defId) ?? mockError(400, 'defId 无效')
      const inst = startInstance(def.definition, form.vars ?? {}, ACTOR, nowIso())
      inst.defId = def.id
      inst.defKey = def.key
      inst.title = (form.title ?? '').trim()
      inst.bizType = (form.bizType ?? '').trim()
      inst.businessKey = (form.businessKey ?? '').trim()
      insts = [inst, ...insts]
      return view(inst)
    },
  },
  {
    method: 'POST',
    url: '/wf-insts/:id/approve',
    handler: ({ params, body }) => runAction(params.id, (def, inst, at) => approveInstance(def.definition, inst, ACTOR, (body as { comment?: string } | undefined)?.comment ?? '', at)),
  },
  {
    method: 'POST',
    url: '/wf-insts/:id/reject',
    handler: ({ params, body }) => runAction(params.id, (def, inst, at) => rejectInstance(def.definition, inst, ACTOR, (body as { comment?: string } | undefined)?.comment ?? '', at)),
  },
  {
    method: 'POST',
    url: '/wf-insts/:id/countersign',
    handler: ({ params, body }) => {
      const form = body as { approver?: string; comment?: string }
      return runAction(params.id, (def, inst, at) => countersignInstance(def.definition, inst, ACTOR, form.approver ?? '', form.comment ?? '', at))
    },
  },
  {
    method: 'POST',
    url: '/wf-insts/:id/rollback',
    handler: ({ params, body }) => {
      const form = body as { toNode?: string; comment?: string }
      return runAction(params.id, (def, inst, at) => rollbackInstance(def.definition, inst, ACTOR, form.toNode ?? '', form.comment ?? '', at))
    },
  },
  {
    method: 'POST',
    url: '/wf-insts/:id/escalate',
    handler: ({ params, body }) => runAction(params.id, (def, inst, at) => escalateInstance(def.definition, inst, ACTOR, (body as { comment?: string } | undefined)?.comment ?? '', at)),
  },
  { method: 'GET', url: '/wf-insts/:id', handler: ({ params }) => view(findInst(params.id)) },
  // ---------- 旧版单据 ----------
  {
    method: 'GET',
    url: '/workflows',
    handler: ({ query }) => paginate(workflows, query, (w) => `${w.title} ${w.bizType} ${w.status} ${w.submitter}`),
  },
  { method: 'GET', url: '/workflows/:id', handler: ({ params }) => findWorkflow(params.id) },
  {
    method: 'POST',
    url: '/workflows',
    handler: ({ body }) => {
      const now = nowIso()
      const form = body as WorkflowForm
      const row: Workflow = { ...form, id: genId(), createdAt: now, updatedAt: now }
      workflows = [row, ...workflows]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/workflows/:id',
    handler: ({ params, body }) => {
      const cur = findWorkflow(params.id)
      const next: Workflow = { ...cur, ...(body as WorkflowForm), id: cur.id, updatedAt: nowIso() }
      workflows = workflows.map((item) => (item.id === cur.id ? next : item))
      return next
    },
  },
  {
    method: 'POST',
    url: '/workflows/:id/submit',
    handler: ({ params }) => doWorkflowAction(params.id, 'submit'),
  },
  {
    method: 'POST',
    url: '/workflows/:id/approve',
    handler: ({ params }) => doWorkflowAction(params.id, 'approve'),
  },
  {
    method: 'POST',
    url: '/workflows/:id/reject',
    handler: ({ params }) => doWorkflowAction(params.id, 'reject'),
  },
  {
    method: 'POST',
    url: '/workflows/:id/withdraw',
    handler: ({ params }) => doWorkflowAction(params.id, 'withdraw'),
  },
  {
    method: 'DELETE',
    url: '/workflows/:id',
    handler: ({ params }) => {
      workflows = workflows.filter((item) => item.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/workflows',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      workflows = workflows.filter((item) => !ids.includes(item.id))
      return null
    },
  },
])

/** 执行实例动作：取定义 -> 应用引擎 -> 落库；非法流转抛 400。 */
function runAction(
  id: string,
  apply: (def: WfDef, inst: StoredInst, at: string) => void,
): WfInst {
  const inst = findInst(id)
  const def = defById(inst.defId) ?? mockError(400, '流程定义不存在')
  try {
    apply(def, inst, nowIso())
  } catch (err) {
    mockError(400, err instanceof Error ? err.message : '非法的审批动作')
  }
  inst.updatedAt = nowIso()
  return view(inst)
}

function doWorkflowAction(id: string, action: string): Workflow {
  const cur = findWorkflow(id)
  const next: Workflow = { ...cur, status: legacyNext(cur.status, action), updatedAt: nowIso() }
  workflows = workflows.map((item) => (item.id === cur.id ? next : item))
  return next
}
