import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { DocAction } from '@/pages/_shared/doc'
import type { LineItemForm } from '@/pages/_shared/lineItems'

/** 与后端 internal/modules/quotation 的 dto.go 对齐；金额/数量都是定点整数。 */
export type { DocAction }

export interface QuotationItem {
  id: string
  lineNo: number
  goodsId: string
  goodsCode: string
  goodsName: string
  skuId: string
  skuCode?: string
  skuSpec?: string
  batchId: string
  uom: string
  qtyMilli: number
  uom2: string
  qty2Milli: number
  unitPriceMicro: number
  amountCent: number
  discountCent: number
  taxRateMicro: number
  taxCent: number
  totalCent: number
  remark: string
}

export interface Quotation {
  id: string
  code: string
  customerId: string
  customerCode: string
  customerName: string
  warehouseId: string
  warehouseName: string
  docDate: string
  validUntil: string | null
  status: string
  ownerId: string
  ownerName: string
  period: string
  totalQtyMilli: number
  totalAmountCent: number
  discountCent: number
  taxCent: number
  remark: string
  actions: string[]
  editable: boolean
  items: QuotationItem[]
}

export interface QuotationForm {
  code: string
  docDate: string | null
  validUntil: string | null
  customerId?: string
  warehouseId?: string
  ownerId?: string
  discountCent: number
  remark: string
  items: LineItemForm[]
}

export type QuotationQuery = PageQuery & { status?: string }

const KEY = ['quotation'] as const

export function useQuotationList(query: QuotationQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Quotation>>('/quotations', query),
    placeholderData: keepPreviousData,
  })
}

export function useQuotation(id: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'detail', id ?? ''],
    queryFn: () => api.get<Quotation>(`/quotations/${id}`),
    enabled: !!id,
  })
}

export function useSaveQuotation() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: QuotationForm }) =>
      id ? api.put<Quotation>(`/quotations/${id}`, data) : api.post<Quotation>('/quotations', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteQuotation() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del(`/quotations/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useQuotationAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) => api.post<Quotation>(`/quotations/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 已审核报价单转销售订单草稿；成功后返回新订单，前端跳详情。 */
export function useFromQuotation() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (quotationId: string) => api.post<{ id: string; code: string }>('/sales-orders/from-quotation', { quotationId }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sales'] }),
  })
}
