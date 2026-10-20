import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { UploadedFile } from '@/framework/upload/types'

export interface Goods {
  id: string
  code: string
  name: string
  spec: string
  barCode: string
  unit: string
  categoryId: string
  costMethod: string
  shelfLifeDays: number
  /** 安全库存下限（1e-3 数量）；0 = 不预警 */
  safetyStockMilli: number
  status: string
  remark: string
  image: UploadedFile[]
  createdAt: string
  updatedAt: string
}

export interface GoodsForm {
  code: string
  name: string
  spec: string
  barCode: string
  unit: string
  categoryId: string
  costMethod: string
  shelfLifeDays: number
  safetyStockMilli: number
  status: string
  remark: string
  image: UploadedFile[]
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type GoodsQuery = PageQuery

const KEY = ['goods'] as const

export function useGoodsList(query: GoodsQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Goods>>('/goodses', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveGoods() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: GoodsForm }) =>
      id ? api.put<Goods>(`/goodses/${id}`, data) : api.post<Goods>('/goodses', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteGoodss() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/goodses/${ids[0]}`) : api.del('/goodses', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
