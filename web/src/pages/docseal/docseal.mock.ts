import { defineMock, mockError } from '@/framework/request/mock'
import type { ChainView, DocSealSpec, DocSummary, SealInput, SigState, VerifyResult } from './api'

// 电子单证存证（docseal）mock：演示若干单证的哈希链（药剂 / 质检 / 监管上报）。
// 真实摘要与 SM2 签名由后端 edoc.Append 在业务写操作时落库（表 biz_doc_seal），这里只为页面演示构造确定性链条。

const SPEC: DocSealSpec = {
  source: '电子单证防篡改与留痕（跨模块统一能力 internal/x/edoc）',
  algorithm: 'SHA-256（默认）/ SM3（NEXADMIN_EDOC_HASH_ALG=sm3 时新写入版本使用，逐版本记录）',
  rule: [
    '每份单证按（module, docKey）串接：本版本摘要 = hash(内容)，并记录上一版本摘要 prev。',
    '版本号自 1 起连续；首环 prev 为空。',
    '每个版本记录摘要算法（hash_alg）：切换算法只影响新版本，旧链保留原算法，混合链逐环重算校验。',
    '任一版本内容 / 摘要被改写都会断链（Verify 检出链内改写与首环篡改）。',
    '开启 NEXADMIN_EDOC_SIGN=sm2 后，新版本用 SM2 私钥签名（模块 / 单证 / 版本 / 算法 / 摘要 / 前驱），签名与公钥指纹随版本落库。',
    '关键环节双人复核由 edoc.Review 校验（提交人与复核人须为不同账号且已通过）。',
  ],
  note: '留痕由各业务模块在写操作时经 edoc.Append 落库（药剂 / 质检 / 监管上报等）；本页只读展示与校验，不产生新留痕。',
}

type Version = { hash: string; prev: string; sigAlg: string; signature: string }
type MockChain = { module: string; docKey: string; updatedAt: string; versions: Version[] }

// 确定性伪摘要（仅演示用；真实摘要不可逆且由后端生成）。
function fakeHash(module: string, docKey: string, version: number): string {
  const seed = module + '/' + docKey + '/v' + version
  let h1 = 2166136261
  let h2 = 5381
  for (let i = 0; i < seed.length; i++) {
    const c = seed.charCodeAt(i)
    h1 = ((h1 ^ c) * 16777619) >>> 0
    h2 = ((h2 * 33) ^ c) >>> 0
  }
  const hex = (n: number, w: number) => n.toString(16).padStart(w, '0')
  return (hex(h1, 8) + hex(h2, 8)).repeat(4)
}

// sigFrom：版本号大于该值的版本演示为已签名（0 表示全部签名，n 表示全部未签名）。
function makeChain(module: string, docKey: string, n: number, updatedAt: string, sigFrom: number): MockChain {
  const versions: Version[] = []
  for (let v = 1; v <= n; v++) {
    const signed = v > sigFrom
    versions.push({
      hash: fakeHash(module, docKey, v),
      prev: v === 1 ? '' : fakeHash(module, docKey, v - 1),
      sigAlg: signed ? 'SM2' : '',
      signature: signed ? 'MEUCIQD' + fakeHash(module, docKey, v).slice(0, 60) + 'mock' : '',
    })
  }
  return { module, docKey, updatedAt, versions }
}

const CHAINS: MockChain[] = [
  makeChain('pesticide', '2026PH3-0117', 3, '2026-04-02T09:10:00.000Z', 0),
  makeChain('quality', 'Q2026-0001', 2, '2026-03-20T06:30:00.000Z', 2),
  makeChain('regreport', 'RPT-20260401-01', 4, '2026-04-01T02:00:00.000Z', 2),
]

function toSeals(c: MockChain): SealInput[] {
  return c.versions.map((v, i) => ({ hash: v.hash, prev: v.prev, version: i + 1 }))
}

function sigStateOf(v: Version): SigState {
  return v.signature ? 'valid' : 'none'
}

function overallSigState(versions: Version[]): { state: SigState; signed: number } {
  const signed = versions.filter((v) => v.signature).length
  if (signed === 0) return { state: 'none', signed }
  if (signed < versions.length) return { state: 'partial', signed }
  return { state: 'valid', signed }
}

// 与后端 edoc.Verify 一致：每环摘要非空、首环无前驱且版本为 1、其余环 prev = 上一环 hash 且版本连续。
function verifyChain(seals: SealInput[]): boolean {
  for (let i = 0; i < seals.length; i++) {
    const s = seals[i]
    if (!s.hash) return false
    let want = 0
    if (i > 0) {
      want = seals[i - 1].version
      if (s.prev !== seals[i - 1].hash) return false
    } else if (s.prev) {
      return false
    }
    if (s.version !== want + 1) return false
  }
  return seals.length > 0
}

defineMock([
  { method: 'GET', url: '/docseals/spec', handler: () => SPEC },
  {
    method: 'GET',
    url: '/docseals/chain',
    handler: ({ query }) => {
      const module = String(query.module ?? '').trim()
      const docKey = String(query.docKey ?? '').trim()
      if (!module || !docKey) mockError(400, 'module 与 docKey 不能为空')
      const c = CHAINS.find((x) => x.module === module && x.docKey === docKey)
      if (!c) mockError(404, 'Not found')
      const sig = overallSigState(c.versions)
      const chain: ChainView = {
        module,
        docKey,
        algorithm: SPEC.algorithm,
        algorithms: ['SHA-256'],
        verified: verifyChain(toSeals(c)),
        sigState: sig.state,
        signedCount: sig.signed,
        versions: c.versions.map((v, i) => ({
          version: i + 1,
          hash: v.hash,
          prev: v.prev,
          alg: 'SHA-256',
          sigAlg: v.sigAlg,
          signature: v.signature,
          sigState: sigStateOf(v),
          createdAt: c.updatedAt,
        })),
      }
      return chain
    },
  },
  {
    method: 'GET',
    url: '/docseals',
    handler: ({ query }) => {
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      const rows: DocSummary[] = CHAINS
        .filter((c) => !kw || c.module.toLowerCase().includes(kw) || c.docKey.toLowerCase().includes(kw))
        .map((c) => {
          const head = c.versions[c.versions.length - 1]
          return {
            module: c.module,
            docKey: c.docKey,
            versions: c.versions.length,
            headHash: head.hash,
            algorithm: 'SHA-256',
            sigAlg: head.sigAlg,
            sigState: sigStateOf(head),
            chainOk: verifyChain(toSeals(c)),
            updatedAt: c.updatedAt,
          }
        })
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'POST',
    url: '/docseals/verify',
    handler: ({ body }) => {
      const seals = ((body as { seals?: SealInput[] }) || {}).seals || []
      const result: VerifyResult = { algorithm: SPEC.algorithm, verified: verifyChain(seals), seals }
      return result
    },
  },
])
