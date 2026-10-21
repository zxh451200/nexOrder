import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { DocAction } from '@/pages/_shared/doc'
import type { LineItemForm } from '@/pages/_shared/lineItems'

/**
 * 字段口径与后端 internal/modules/sales 的 View / Form 一一对应。
 *
 * 两条约定：
 *  - 金额与数量全是后端来的定点整数（分 / 1e-3 数量 / 1e-4 元单价 / 1e-6 税率），
 *    前端只在显示与录入时换算（见 @/pages/_shared/money），不做任何合计运算：合计的唯一主人是后端。
 *  - 关联字段除了 id 还带 *Name / *Code，列表与详情都不用拿裸雪花 id 去猜名字。
 */

/** 单据动作类型与名单都在 _shared/doc，销售与采购共用同一套词汇。 */
export type { DocAction }

export interface SalesItem {
  id: string
  docId: string
  lineNo: number
  goodsId: string
  goodsCode: string
  goodsName: string
  skuCode?: string
  skuSpec?: string
  skuId: string
  batchId: string
  uom: string
  qtyMilli: number
  uom2: string
  qty2Milli: number
  unitPriceMicro: number
  amountCent: number
  discountCent: number
  taxRateMicro: number
  taxCent: number
  totalCent: number
  costMicro: number
  deliveredMilli: number
  returnedMilli: number
  remainingQtyMilli: number
  originLineId: string
  remark: string
}

export interface SalesReturnItem {
  id: string
  docId: string
  lineNo: number
  goodsId: string
  goodsCode: string
  goodsName: string
  uom: string
  qtyMilli: number
  unitPriceMicro: number
  amountCent: number
  discountCent: number
  taxRateMicro: number
  taxCent: number
  originLineId: string
  remark: string
}

export interface SalesReturn {
  id: string
  code: string
  docDate: string
  status: string
  reason: string
  reasonCode: string
  originDocId: string
  totalQtyMilli: number
  totalAmountCent: number
  customerId: string
  customerName: string
  originDocCode: string
  warehouseId: string
  warehouseName: string
  remark: string
  createdAt: string
  items: SalesReturnItem[]
  /** 后端算出来的可用动作（退货单也能走审核链了：/sales-returns/:id/<动作>）。 */
  actions: string[]
}

export interface Sales {
  id: string
  code: string
  docDate: string
  status: string
  period: string
  ownerId: string
  ownerName: string
  deptId: string
  customerId: string
  customerCode: string
  customerName: string
  warehouseId: string
  warehouseName: string
  originDocType: string
  originDocId: string
  totalQtyMilli: number
  totalAmountCent: number
  discountCent: number
  taxCent: number
  settledCent: number
  remark: string
  createdAt: string
  updatedAt: string
  /** 当前状态下还能做的动作（后端 docflow 给出，前端只渲染能点的按钮） */
  actions: string[]
  /** 能否编辑 / 能否退货：判定规则在后端一处，前端不照抄状态字面量 */
  editable: boolean
  returnable: boolean
  lineCount: number
  items?: SalesItem[]
  returns?: SalesReturn[]
}

/**
 * 明细行请求体。形状与采购完全一致，所以复用 _shared 的 LineItemForm：
 * 定点口径只有一份定义，两个模块各自抄一遍迟早会漂。
 */
export type SalesItemForm = LineItemForm

export interface SalesForm {
  /** 留空由后端在同一事务里取号；编辑时后端忽略此字段（单号不可变） */
  code: string
  docDate: string | null
  customerId: string
  warehouseId: string
  ownerId: string
  discountCent: number
  remark: string
  items: SalesItemForm[]
}

export interface ReturnLineForm {
  lineId: string
  qtyMilli: number
}

export interface ReturnForm {
  docDate: string | null
  reason: string
  reasonCode: string
  remark: string
  customerId: string
  warehouseId: string
  lines: ReturnLineForm[]
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type SalesQuery = PageQuery

const KEY = ['sales'] as const

export function useSalesList(query: SalesQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Sales>>('/saleses', query),
    placeholderData: keepPreviousData,
  })
}

/** 详情：带明细与由本单生成的退货单。 */
export function useSales(id: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'detail', id],
    queryFn: () => api.get<Sales>(`/saleses/${id}`),
    enabled: !!id,
  })
}

export function useSaveSales() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: SalesForm }) =>
      id ? api.put<Sales>(`/saleses/${id}`, data) : api.post<Sales>('/saleses', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteSales() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/saleses/${ids[0]}`) : api.del('/saleses', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/**
 * 状态动作。id 随参数传而不是在 hook 里固定，
 * 这样列表页的每一行能共用同一个 mutation（点行内按钮时也只需一个 pending 态）。
 * 成功后失效整个 sales 键组，列表与详情的状态、可用按钮一起刷新。
 */
export function useSalesAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: DocAction }) =>
      api.post<Sales>(`/saleses/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 从原单生成退货单。 */
export function useCreateSalesReturn(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: ReturnForm) => api.post<SalesReturn>(`/saleses/${id}/returns`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 退货单自己的状态动作。退货单必须能被审核：库存与财务只认「已生效」单据做上游，
 *  草稿退货单既入不了库也生不成红字应收。 */
export function useSalesReturnAction(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (action: DocAction) => api.post<SalesReturn>(`/sales-returns/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 最近成交价：录单时给业务员一个可点选的参考价。 */
export interface PriceHint {
  priceMicro: number
  docDate: string
  code: string
}

export function fetchPriceHint(customerId: string, goodsId: string) {
  return api.get<PriceHint | null>('/sales/price-hint', { customerId, goodsId })
}

/** 退货单全局列表：按单号/状态/客户/日期筛选，数据范围由后端裁剪。 */
export function useReturnList(query: Record<string, unknown>) {
  return useQuery({
    queryKey: ['sales', 'returns', query],
    queryFn: () => api.get<Page<SalesReturn>>('/sales-returns', query as never),
    placeholderData: keepPreviousData,
  })
}

/** 动作名单与顺序来自 _shared/doc，与销售/采购后端矩阵同一份定义。 */
export { docActions, actionOrder, destructiveActions } from '@/pages/_shared/doc'
