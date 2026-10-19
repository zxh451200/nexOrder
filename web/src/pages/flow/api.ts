import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Flow {
  id: string
  code: string
  name: string
  docType: string
  mode: string
  enabled: boolean
  remark: string
  createdAt: string
  updatedAt: string
}

export interface FlowForm {
  code: string
  name: string
  docType: string
  mode: string
  enabled: boolean
  remark: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type FlowQuery = PageQuery

const KEY = ['flow'] as const

export function useFlowList(query: FlowQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Flow>>('/flows', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveFlow() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: FlowForm }) =>
      id ? api.put<Flow>(`/flows/${id}`, data) : api.post<Flow>('/flows', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteFlows() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/flows/${ids[0]}`) : api.del('/flows', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
