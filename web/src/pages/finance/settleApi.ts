import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { Aging, AgingAlertView, GenerateResult, Periods, Settle, SettleFormBody, Statement } from './types'

/**
 * 核销 / 账龄 / 对账单 / 结账期间的读接口与核销写入。
 * 路径同样来自 internal/modules/finance/module.go 的 /finance 分组。
 */

export type SettleQuery = PageQuery

/** 核销列表：后端只认 settleType / period / partnerId / from / to，多余的键会被当成列名过滤，所以别乱传。 */
export function useSettleList(query: SettleQuery) {
  return useQuery({
    queryKey: ['finance', 'settle', 'list', query],
    queryFn: () => api.get<Page<Settle>>('/finance/settles', query),
    placeholderData: keepPreviousData,
  })
}

export function useCreateSettle() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: SettleFormBody) => api.post<Settle>('/finance/settles', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

/**
 * 反冲核销：POST /finance/settles/:id/reverse，body 可选 { settleDate, remark }。
 * 留空时后端按今天补；反冲写的是新的负数行，原行不删。
 */
export function useReverseSettle() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, settleDate, remark }: { id: string; settleDate?: string; remark?: string }) =>
      api.post<Settle>(`/finance/settles/${id}/reverse`, { settleDate: settleDate || null, remark: remark ?? '' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

/** 账龄查询：asOf（截止日，只用于分档不做筛选）、family（recv/pay）、partnerId、direction。 */
export function useAgingAlerts(query: PageQuery) {
  return useQuery({
    queryKey: ['finance', 'aging-alerts', query],
    queryFn: () => api.get<AgingAlertView>('/finance/aging/alerts', query),
    placeholderData: keepPreviousData,
  })
}

export function useAging(query: PageQuery) {
  return useQuery({
    queryKey: ['finance', 'aging', query],
    queryFn: () => api.get<Aging>('/finance/aging', query),
    placeholderData: keepPreviousData,
  })
}

/**
 * 往来对账单：partnerId 必选（后端缺了就报「请选择往来单位」），
 * 所以没有 partnerId 时不发请求，界面先让操作者把单位选好。
 */
export function useStatement(query: PageQuery, partnerId: string) {
  return useQuery({
    queryKey: ['finance', 'statement', query],
    queryFn: () => api.get<Statement>('/finance/statement', query),
    enabled: !!partnerId,
  })
}

export function usePeriods() {
  return useQuery({
    queryKey: ['finance', 'periods'],
    queryFn: () => api.get<Periods>('/finance/periods'),
  })
}

/** 结账 / 反结账：两个动作两个权限码（finance:close 与 finance:reopen），路径里的期间形如 2025-03。 */
export function useClosePeriod() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ period, remark }: { period: string; remark?: string }) =>
      api.post<{ period: string; status: string }>(`/finance/periods/${period}/close`, { remark: remark ?? '' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

export function useReopenPeriod() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (period: string) =>
      api.post<{ period: string; status: string }>(`/finance/periods/${period}/reopen`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

/**
 * 「从单据生成账单」的源单据：出库单/入库单是库存单据，只能借库存模块的列表接口读
 * （GET /stock/docs?docType=…，权限码 stock:list）。
 * 退货单（biz_sales_return / biz_purchase_return）后端没有对外列表接口，前端拿不到候选，
 * 这一项在界面上明确说明，不假装可选。
 */
export interface SourceDoc {
  id: string
  code: string
  docDate: string | null
  status: string
  docType: string
  partnerId: string
  partnerName: string
  warehouseName: string
  ownerName?: string
  totalQtyMilli: number
  totalAmountCent: number
}

/** 退货两类由财务模块自己提供候选（GET /finance/source-docs）：销售/采购模块只有挂在原单下的退货列表。 */
const RETURN_DOC_TYPES = ['sales_return', 'purchase_return']

export function useSourceDocs(docType: string, partnerId?: string) {
  const isReturn = RETURN_DOC_TYPES.includes(docType)
  return useQuery({
    queryKey: ['finance', 'source-docs', docType, partnerId ?? ''],
    queryFn: () =>
      isReturn
        ? api.get<Page<SourceDoc>>('/finance/source-docs', {
            docType,
            partnerId: partnerId || undefined,
            page: 1,
            pageSize: 50,
          })
        : api.get<Page<SourceDoc>>('/stock/docs', {
            docType,
            partnerId: partnerId || undefined,
            page: 1,
            pageSize: 50,
          }),
    enabled: isReturn || docType === 'sales_out' || docType === 'purchase_in',
    placeholderData: keepPreviousData,
  })
}

export type { GenerateResult }
