import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Partner {
  id: string
  code: string
  name: string
  roles: string
  contact: string
  phone: string
  taxNo: string
  creditCode: string
  termDays: number
  status: string
  createdAt: string
  updatedAt: string
}

export interface PartnerForm {
  code: string
  name: string
  roles: string
  contact: string
  phone: string
  taxNo: string
  creditCode: string
  termDays: number
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type PartnerQuery = PageQuery

const KEY = ['partner'] as const

export function usePartnerList(query: PartnerQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Partner>>('/partners', query),
    placeholderData: keepPreviousData,
  })
}

export function useSavePartner() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: PartnerForm }) =>
      id ? api.put<Partner>(`/partners/${id}`, data) : api.post<Partner>('/partners', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeletePartners() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/partners/${ids[0]}`) : api.del('/partners', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 导入结果：逐行交代，失败带 Excel 行号。 */
export interface PartnerImportError {
  row: number
  message: string
}

export interface PartnerImportResult {
  created: number
  updated: number
  skipped: number
  errors: PartnerImportError[]
}

/** 上传 xlsx 导入往来单位（新建或按编码更新）。 */
export function useImportPartners() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (file: File) => {
      const fd = new FormData()
      fd.append('file', file)
      return api.post<PartnerImportResult>('/partners/import', fd, { timeout: 120_000 })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 下载导入模板（带登录态，所以走接口拿 Blob 再触发下载）。 */
export async function downloadPartnerTemplate() {
  const blob = await api.get<Blob>('/partners/import-template', undefined, { responseType: 'blob', silent: true })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'partners-import-template.xlsx'
  a.click()
  URL.revokeObjectURL(url)
}

/** 协议价（PartnerPrice）：同一往来单位与商品只保留一条当前价，1e-4 元。 */
export interface PartnerPrice {
  id: string
  partnerId: string
  goodsId: string
  goodsCode: string
  goodsName: string
  priceMicro: number
  remark: string
  updatedAt: string
}

export function usePartnerPrices(partnerId: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'prices', partnerId ?? ''],
    queryFn: () => api.get<PartnerPrice[]>('/partner-prices', { partnerId }),
    enabled: !!partnerId,
  })
}

export function useSavePartnerPrice() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { partnerId: string; goodsId: string; priceMicro: number; remark: string }) =>
      api.post<PartnerPrice>('/partner-prices', body),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...KEY, 'prices'] }),
  })
}

export function useDeletePartnerPrice() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del(`/partner-prices/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...KEY, 'prices'] }),
  })
}
