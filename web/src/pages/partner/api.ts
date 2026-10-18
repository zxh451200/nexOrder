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
