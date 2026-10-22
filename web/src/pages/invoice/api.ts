import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { DocAction } from '@/pages/_shared/doc'

/**
 * 发票与勾稽接口。路径来自 internal/modules/invoice/module.go：
 * 模块挂在 /api/v1 下，所以是 /invoices 而不是 /invoice。
 * 金额一律是分；单号由后端取号，invoiceNo 是对方票号。
 */

export type { DocAction }

export type InvoiceDirection = 'input' | 'output'

export interface InvoiceLink {
  id: string
  docType: string
  docId: string
  docCode: string
  docDate?: string
  amountCent: number
  adjustCent: number
  cogsCent: number
  wasEstimated: boolean
  settle?: boolean
  totalAmountCent?: number
  invoicedCent?: number
  remainingCent?: number
  estimated?: boolean
}

export interface InvoiceAdjust {
  id: string
  linkId: string
  goodsId: string
  goodsName: string
  warehouseId: string
  warehouseName: string
  batchId: string
  batchNo: string
  amountCent: number
  cogsCent: number
}

export interface Invoice {
  id: string
  code: string
  invoiceNo: string
  direction: InvoiceDirection
  partnerId: string
  partnerCode: string
  partnerName: string
  docDate: string
  amountCent: number
  taxCent: number
  status: string
  issueStatus?: string
  issuedNo?: string
  issuedAt?: string
  issueMessage?: string
  ownerId: string
  ownerName: string
  period: string
  remark: string
  linkedCent: number
  linkCount: number
  actions: string[]
  editable: boolean
  links?: InvoiceLink[]
  adjustments?: InvoiceAdjust[]
  createdAt?: string
  updatedAt?: string
}

export interface InvoiceForm {
  direction: InvoiceDirection
  invoiceNo: string
  partnerId: string
  docDate: string | null
  amountCent: number
  taxCent: number
  remark: string
}

export interface AvailableDoc {
  id: string
  code: string
  docType: string
  docDate: string
  partnerId: string
  partnerName: string
  totalAmountCent: number
  invoicedCent: number
  remainingCent: number
  estimated: boolean
}

export interface InvoiceLinkForm {
  docType: string
  docId: string
  amountCent: number
  /** 暂估入库单的到票结清：允许金额与暂估价不同，差额自动重估成本。 */
  settle?: boolean
}

export type InvoiceQuery = PageQuery & {
  direction?: string
  partnerId?: string
  status?: string
  from?: string
  to?: string
}

export type AvailableDocQuery = PageQuery & {
  direction?: string
  partnerId?: string
}

const KEY = ['invoice'] as const

export function useInvoiceList(query: InvoiceQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Invoice>>('/invoices', query),
    placeholderData: keepPreviousData,
  })
}

export function useInvoice(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'detail', id ?? ''],
    queryFn: () => api.get<Invoice>(`/invoices/${id}`),
    enabled: !!id,
  })
}

/** 可勾稽的出入库单：已生效、方向与往来单位匹配、仍有未开票余额。 */
export function useAvailableDocs(query: AvailableDocQuery) {
  return useQuery({
    queryKey: [...KEY, 'available', query],
    queryFn: () => api.get<Page<AvailableDoc>>('/invoices/available-docs', query),
    placeholderData: keepPreviousData,
    enabled: !!query.direction,
  })
}

export function useSaveInvoice() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: InvoiceForm }) =>
      id ? api.put<Invoice>(`/invoices/${id}`, data) : api.post<Invoice>('/invoices', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteInvoices() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/invoices/${ids[0]}`) : api.del('/invoices', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 状态动作：动作名只来自后端 actions，路由本身决定动作。 */
export function useInvoiceAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: DocAction }) =>
      api.post<Invoice>(`/invoices/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useIssueInvoice() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Invoice>(`/invoices/${id}/issue`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useAddLink() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: InvoiceLinkForm }) =>
      api.post<Invoice>(`/invoices/${id}/links`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useRemoveLink() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, linkId }: { id: string; linkId: string }) =>
      api.del<Invoice>(`/invoices/${id}/links/${linkId}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
