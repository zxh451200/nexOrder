import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Warehouse {
  id: string
  code: string
  name: string
  managerId: string
  address: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface WarehouseForm {
  code: string
  name: string
  managerId: string
  address: string
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type WarehouseQuery = PageQuery

const KEY = ['warehouse'] as const

export function useWarehouseList(query: WarehouseQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Warehouse>>('/warehouses', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveWarehouse() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: WarehouseForm }) =>
      id ? api.put<Warehouse>(`/warehouses/${id}`, data) : api.post<Warehouse>('/warehouses', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteWarehouses() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/warehouses/${ids[0]}`) : api.del('/warehouses', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
