import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Finance {
  id: string
  code: string
  partnerId: string
  direction: string
  billDate: string | null
  dueDate: string | null
  ownerId: string
  status: string
  remark: string
  createdAt: string
  updatedAt: string
}

export interface FinanceForm {
  code: string
  partnerId: string
  direction: string
  billDate: string | null
  dueDate: string | null
  ownerId: string
  status: string
  remark: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type FinanceQuery = PageQuery

const KEY = ['finance'] as const

export function useFinanceList(query: FinanceQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Finance>>('/finances', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveFinance() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: FinanceForm }) =>
      id ? api.put<Finance>(`/finances/${id}`, data) : api.post<Finance>('/finances', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteFinances() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/finances/${ids[0]}`) : api.del('/finances', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
