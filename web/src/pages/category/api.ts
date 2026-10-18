import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Category {
  id: string
  name: string
  kind: string
  parentId: string
  status: string
  sort: number
  createdAt: string
  updatedAt: string
}

export interface CategoryForm {
  name: string
  kind: string
  parentId: string
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type CategoryQuery = PageQuery

const KEY = ['category'] as const

export function useCategoryList(query: CategoryQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Category>>('/categories', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveCategory() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: CategoryForm }) =>
      id ? api.put<Category>(`/categories/${id}`, data) : api.post<Category>('/categories', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteCategorys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/categories/${ids[0]}`) : api.del('/categories', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 拖动排序：提交同一列表的完整 id 顺序；失败（含 409 列表已变化）后重新拉取即回滚。 */
export function useSortCategorys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) => api.put<null>('/categories/sort', { ids }),
    onSettled: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
