import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface WarehouseLocation {
  id: string
  warehouseId: string
  warehouseName: string
  code: string
  name: string
  zone: string
  sort: number
  status: string
  remark: string
  createdAt: string
  updatedAt: string
}

export interface WarehouseLocationForm {
  warehouseId: string
  code: string
  name: string
  zone: string
  sort: number
  status: string
  remark: string
}

/** 列表查询：warehouseId / keyword / status 与分页。 */
export type WarehouseLocationQuery = PageQuery

const KEY = ['warehouse-location'] as const

export function useLocationList(query: WarehouseLocationQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<WarehouseLocation>>('/warehouse-locations', query),
    placeholderData: keepPreviousData,
  })
}

export function useLocation(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'detail', id],
    queryFn: () => api.get<WarehouseLocation>(`/warehouse-locations/${id}`),
    enabled: !!id,
  })
}

export function useSaveLocation() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: WarehouseLocationForm }) =>
      id ? api.put<WarehouseLocation>(`/warehouse-locations/${id}`, data) : api.post<WarehouseLocation>('/warehouse-locations', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteLocations() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/warehouse-locations/${ids[0]}`) : api.del('/warehouse-locations', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
