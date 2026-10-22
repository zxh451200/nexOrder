import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface VoucherItem {
  id: string
  lineNo: number
  summary: string
  accountCode: string
  accountName: string
  debitCent: number
  creditCent: number
  auxType: string
  auxName: string
}

export interface Voucher {
  id: string
  code: string
  voucherDate: string
  period: string
  status: string
  sourceType: string
  sourceCode: string
  summary: string
  totalDebitCent: number
  totalCreditCent: number
  exportedAt?: string
  remark: string
  items: VoucherItem[]
  createdAt: string
  updatedAt: string
}

export interface Skipped {
  sourceCode: string
  reason: string
}

export interface GenerateResult {
  generated: Voucher[]
  skipped: Skipped[]
}

export interface GenerateForm {
  docType: string
  docIds?: string[]
  from?: string
  to?: string
}

export interface ManualItem {
  summary?: string
  accountCode: string
  accountName?: string
  debitCent: number
  creditCent: number
}

export interface ManualForm {
  voucherDate: string
  summary: string
  remark?: string
  items: ManualItem[]
}

export type VoucherQuery = PageQuery & {
  status?: string
  sourceType?: string
  from?: string
  to?: string
}

const KEY = ['voucher'] as const

export function useVoucherList(query: VoucherQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Voucher>>('/vouchers', query),
    placeholderData: keepPreviousData,
  })
}

export function useVoucher(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'detail', id ?? ''],
    queryFn: () => api.get<Voucher>(`/vouchers/${id}`),
    enabled: !!id,
  })
}

export function useGenerateVouchers() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: GenerateForm) => api.post<GenerateResult>('/vouchers/generate', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useSaveManualVoucher() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: ManualForm }) =>
      id ? api.put<Voucher>(`/vouchers/${id}`, data) : api.post<Voucher>('/vouchers', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useVoucherAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) =>
      api.post<Voucher>(`/vouchers/${id}/${action}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteVouchers() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/vouchers/${ids[0]}`) : api.del('/vouchers', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export async function exportVouchers(ids: string[]) {
  const blob = await api.post<Blob>('/vouchers/export', { ids }, { responseType: 'blob' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'vouchers.csv'
  a.click()
  URL.revokeObjectURL(url)
}
