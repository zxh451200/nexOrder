import { useQuery } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page } from '@/framework/request/types'

/**
 * 「要打印哪张单」的候选来源。
 *
 * docprint 后端只有 Load(docType, docID)，没有「按类型列出可打印单据」的接口，
 * 所以这里把 docType 映射到各业务模块已有的列表接口（路径与查询参数都取自后端真实注册的路由）。
 * 代价是使用者还要有对应业务模块的 list 权限；没有映射的单据类型退化为手填单据 ID。
 */
export interface DocCandidate {
  id: string
  code?: string
  status?: string
  docDate?: string
  billDate?: string
  createdAt?: string
  docType?: string
}

interface DocSource {
  path: string
  /** 库存 8 类单据共用 biz_stock_doc，靠 docType 查询参数区分 */
  needsDocTypeParam: boolean
}

const stockTypes = ['purchase_in', 'sales_out', 'transfer', 'other_in', 'other_out', 'loss', 'gain', 'opening']

const sources: Record<string, DocSource> = {
  sales_order: { path: '/saleses', needsDocTypeParam: false },
  purchase_order: { path: '/purchases', needsDocTypeParam: false },
  stocktake: { path: '/stock/stocktakes', needsDocTypeParam: false },
  bill: { path: '/finance/bills', needsDocTypeParam: false },
  payment: { path: '/finance/payments', needsDocTypeParam: false },
}
for (const t of stockTypes) sources[t] = { path: '/stock/docs', needsDocTypeParam: true }

/** 该单据类型是否有列表接口可挑单（没有就走手填 ID）。 */
export function hasDocSource(docType: string): boolean {
  return !!sources[docType]
}

/** 单据行上的日期（各模块字段名不同，取第一个有值的）。 */
export function docDateOf(row: DocCandidate): string {
  return row.docDate ?? row.billDate ?? row.createdAt ?? ''
}

export function useDocCandidates(docType: string, keyword: string, pageSize = 20) {
  const src = sources[docType]
  return useQuery({
    queryKey: ['docprint', 'docs', docType, keyword, pageSize],
    queryFn: () =>
      api.get<Page<DocCandidate>>(
        src.path,
        { keyword, page: 1, pageSize, ...(src.needsDocTypeParam ? { docType } : {}) },
        // 跨模块接口在无权限时由页面内联提示，不再叠一条 toast
        { silent: true },
      ),
    enabled: !!src,
  })
}
