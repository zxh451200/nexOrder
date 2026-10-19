import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { DocAction } from '@/pages/_shared/doc'
import type { Bill, BillFormBody, GenerateFormBody, GenerateResult, Payment, PaymentFormBody } from './types'

/**
 * 财务写读接口。路径全部来自 internal/modules/finance/module.go：
 * 模块把自己挂在 /api/v1/finance 分组下，所以是 /finance/bills 而不是 /bills。
 * 单条删除在真实后端也走 DELETE /finance/bills/:id，批量走 DELETE /finance/bills?ids=a,b。
 */

export type BillQuery = PageQuery
export type PaymentQuery = PageQuery

const BILL_KEY = ['finance', 'bill'] as const
const PAY_KEY = ['finance', 'payment'] as const

/** 账单列表：status / direction / ownerId / period / isOpening / partnerId / from / to / keyword 由后端白名单接收。 */
export function useBillList(query: BillQuery) {
  return useQuery({
    queryKey: [...BILL_KEY, 'list', query],
    queryFn: () => api.get<Page<Bill>>('/finance/bills', query),
    placeholderData: keepPreviousData,
  })
}

/** 账单详情：列表行没有 items，编辑与查看都按 id 回读。 */
export function useBill(id?: string) {
  return useQuery({
    queryKey: [...BILL_KEY, 'detail', id],
    queryFn: () => api.get<Bill>(`/finance/bills/${id}`),
    enabled: !!id,
  })
}

export function useSaveBill() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: BillFormBody }) =>
      id ? api.put<Bill>(`/finance/bills/${id}`, data) : api.post<Bill>('/finance/bills', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

export function useDeleteBills() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/finance/bills/${ids[0]}`) : api.del('/finance/bills', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

/**
 * 账单状态动作：POST /finance/bills/:id/<action>，权限码 finance:<action>。
 * 动作名只能来自后端返回的 actions —— 路由本身决定动作，不接受请求传参。
 */
export function useBillAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: DocAction }) =>
      api.post<Bill>(`/finance/bills/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

/** 从出库/入库/退货单生成应收应付账单。 */
export function useGenerateBills() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: GenerateFormBody) => api.post<GenerateResult>('/finance/bills/generate', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

export function usePaymentList(query: PaymentQuery) {
  return useQuery({
    queryKey: [...PAY_KEY, 'list', query],
    queryFn: () => api.get<Page<Payment>>('/finance/payments', query),
    placeholderData: keepPreviousData,
  })
}

export function usePayment(id?: string) {
  return useQuery({
    queryKey: [...PAY_KEY, 'detail', id],
    queryFn: () => api.get<Payment>(`/finance/payments/${id}`),
    enabled: !!id,
  })
}

export function useSavePayment() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: PaymentFormBody }) =>
      id ? api.put<Payment>(`/finance/payments/${id}`, data) : api.post<Payment>('/finance/payments', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

export function useDeletePayments() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1
        ? api.del(`/finance/payments/${ids[0]}`)
        : api.del('/finance/payments', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

export function usePaymentAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: DocAction }) =>
      api.post<Payment>(`/finance/payments/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['finance'] }),
  })
}

export { docActions, actionOrder, destructiveActions } from '@/pages/_shared/doc'
