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

/** 导入结果：与往来单位导入同形，逐行带 Excel 行号。 */
export interface GoodsImportError {
  row: number
  message: string
}

export interface GoodsImportResult {
  created: number
  updated: number
  skipped: number
  errors: GoodsImportError[]
}

export function useImportGoods() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (file: File) => {
      const fd = new FormData()
      fd.append('file', file)
      return api.post<GoodsImportResult>('/goodses/import', fd, { timeout: 120_000 })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 下载商品导入模板（带登录态）。 */
export async function downloadGoodsTemplate() {
  const blob = await api.get<Blob>('/goodses/import-template', undefined, { responseType: 'blob', silent: true })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'goods-import-template.xlsx'
  a.click()
  URL.revokeObjectURL(url)
}

/** 商品规格（GoodsSKU）：同一商品下编码唯一，库存仍按 商品+仓库+批次。 */
export interface GoodsSku {
  id: string
  goodsId: string
  code: string
  spec: string
  barCode: string
  status: string
}

export function useGoodsSkus(goodsId: string | undefined, enabledOnly = false) {
  return useQuery({
    queryKey: [...KEY, 'skus', goodsId ?? '', enabledOnly],
    queryFn: () => api.get<GoodsSku[]>('/goods-skus', { goodsId, enabled: enabledOnly ? '1' : undefined }),
    enabled: !!goodsId,
  })
}

export function useSaveGoodsSku() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id?: string; body: Omit<GoodsSku, 'id'> }) =>
      id ? api.put<GoodsSku>(`/goods-skus/${id}`, body) : api.post<GoodsSku>('/goods-skus', body),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...KEY, 'skus'] }),
  })
}

export function useDeleteGoodsSku() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del(`/goods-skus/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...KEY, 'skus'] }),
  })
}
