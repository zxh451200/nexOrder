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

/** 协议价（PartnerPrice）：同一往来单位与商品可有多条数量阶梯，1e-4 元；空日期表示不限。 */
export interface PartnerPrice {
  id: string
  partnerId: string
  goodsId: string
  goodsCode: string
  goodsName: string
  minQtyMilli: number
  priceMicro: number
  validFrom: string
  validTo: string
  remark: string
  updatedAt: string
}

/** 保存协议价：带 id 按 id 更新；不带 id 时同一阶梯（商品+数量+有效期）更新原行。 */
export interface PartnerPriceForm {
  id?: string
  partnerId: string
  goodsId: string
  minQtyMilli: number
  priceMicro: number
  validFrom: string
  validTo: string
  remark: string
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
    mutationFn: (body: PartnerPriceForm) => api.post<PartnerPrice>('/partner-prices', body),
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

/** 往来单位地址（PartnerAddr）：默认地址每个往来单位最多一条。 */
export interface PartnerAddr {
  id: string
  partnerId: string
  label: string
  contact: string
  phone: string
  province: string
  city: string
  district: string
  detail: string
  isDefault: boolean
  updatedAt: string
}

export type PartnerAddrBody = Omit<PartnerAddr, 'id' | 'updatedAt' | 'partnerId'> & { partnerId: string }

export function usePartnerAddrs(partnerId: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'addrs', partnerId ?? ''],
    queryFn: () => api.get<PartnerAddr[]>('/partner-addrs', { partnerId }),
    enabled: !!partnerId,
  })
}

export function useSavePartnerAddr() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id?: string; body: PartnerAddrBody }) =>
      id ? api.put<PartnerAddr>(`/partner-addrs/${id}`, body) : api.post<PartnerAddr>('/partner-addrs', body),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...KEY, 'addrs'] }),
  })
}

export function useDeletePartnerAddr() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del(`/partner-addrs/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...KEY, 'addrs'] }),
  })
}
