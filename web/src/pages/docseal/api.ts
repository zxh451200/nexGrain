import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

/** 签名状态：none 未签名；valid 有效；invalid 无效；unverified 缺少公钥未校验；partial 仅链视图整体状态。 */
export type SigState = 'none' | 'valid' | 'invalid' | 'unverified' | 'partial'

/** 单证台账一行：一份单证（module + docKey）的版本数、链头摘要、链是否自洽。 */
export interface DocSummary {
  module: string
  docKey: string
  versions: number
  headHash: string
  algorithm: string
  sigAlg: string
  sigState: SigState
  chainOk: boolean
  updatedAt: string
}

/** 单证的一个留痕版本。 */
export interface VersionView {
  version: number
  hash: string
  prev: string
  alg: string
  sigAlg: string
  signature: string
  sigState: SigState
  createdAt: string
}

/** 一份单证的完整留痕链 + 自洽校验结果。 */
export interface ChainView {
  module: string
  docKey: string
  algorithm: string
  algorithms: string[]
  verified: boolean
  sigState: SigState
  signedCount: number
  versions: VersionView[]
}

/** 校验器输入的一环。 */
export interface SealInput {
  hash: string
  prev: string
  version: number
}

/** 校验结果。 */
export interface VerifyResult {
  algorithm: string
  verified: boolean
  seals: SealInput[]
}

/** 留痕 / 防篡改口径。 */
export interface DocSealSpec {
  source: string
  algorithm: string
  rule: string[]
  note: string
}

const KEY = ['docseal'] as const

/** 台账查询：keyword（业务模块 / 单证）与分页。 */
export type DocSealQuery = PageQuery

/** 单证存证台账（GET /docseals）。 */
export function useDocSealList(query: DocSealQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<DocSummary>>('/docseals', query),
    placeholderData: keepPreviousData,
  })
}

/** 留痕口径（GET /docseals/spec）：静态内容 10 分钟内不重复请求。 */
export function useDocSealSpec() {
  return useQuery({
    queryKey: [...KEY, 'spec'],
    queryFn: () => api.get<DocSealSpec>('/docseals/spec'),
    staleTime: 10 * 60 * 1000,
  })
}

/** 一份单证的留痕链（GET /docseals/chain）：enabled 为 false 时不请求。 */
export function useDocSealChain(module: string, docKey: string, enabled: boolean) {
  return useQuery({
    queryKey: [...KEY, 'chain', module, docKey],
    queryFn: () => api.get<ChainView>('/docseals/chain', { module, docKey }),
    enabled,
  })
}

/** 对任意链条做离线校验（POST /docseals/verify，只读）。 */
export function verifySeals(seals: SealInput[]) {
  return api.post<VerifyResult>('/docseals/verify', { seals })
}
