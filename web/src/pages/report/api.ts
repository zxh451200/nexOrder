/**
 * 报表模块的接口层。
 *
 * 路径与字段严格按后端契约（internal/modules/report/module.go + dto.go）：
 * 定义按 **code**（业务键）定位，批量删除按 **id** 走 query，二者不要混。
 * ID 在 JSON 里是字符串，前端不做数值运算。
 */
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

/** 字段种类：决定过滤值怎么输入与转换（与 reportset.Kind 同名取值）。 */
export type FieldKind = 'int' | 'num' | 'text' | 'code' | 'date' | 'bucket'

/** 量纲：金额=分(cent)、数量=1e-3(milli)、单价=1e-4(micro)、计数=count、整数=int、文本=bucket。 */
export type MetricUnit = 'cent' | 'milli' | 'micro' | 'count' | 'int' | 'bucket'

export interface DimInfo {
  name: string
  label: string
  kind: FieldKind
  lookup?: string
  dict?: string
}

export interface MetricInfo {
  name: string
  label: string
  unit: MetricUnit
}

export interface FilterInfo {
  name: string
  label: string
  kind: FieldKind
  /** 该列允许的操作符（顺序即下拉顺序），由后端白名单给出，前端不自己列一套 */
  ops: string[]
  multi: boolean
  /** 名称解析种类（partner/warehouse/goods/user/dept/batch）：有它就用远程下拉，别让人手敲雪花 ID */
  lookup?: string
  /** 字典编码：有它就用 DictSelect 出候选值 */
  dict?: string
}

/** GET /report-datasets 返回的一个数据集（可选维度 / 度量 / 过滤列的唯一来源）。 */
export interface DatasetCatalog {
  name: string
  title: string
  /** false 表示这张表不能按数据范围裁剪（如库存结存快照） */
  scoped: boolean
  dims: DimInfo[]
  metrics: MetricInfo[]
  filters: FilterInfo[]
}

/** 过滤条件：field/op 只能是注册名与白名单操作符，values 一律字符串。 */
export interface Cond {
  field: string
  op: string
  values: string[]
}

export interface ReportView {
  id: string
  code: string
  name: string
  dataset: string
  datasetTitle: string
  scoped: boolean
  groupBy: string[]
  metrics: string[]
  filters: Cond[]
  chart: string
  shared: boolean
  enabled: boolean
  ownerId: string
  ownerName: string
  remark: string
  createdAt: string
  updatedAt: string
}

/** POST /reports 与 PUT /reports/:code 的请求体（对应后端 Form）。 */
export interface ReportForm {
  code: string
  name: string
  dataset: string
  groupBy: string[]
  metrics: string[]
  filters: Cond[]
  chart: string
  shared: boolean
  enabled: boolean
  remark: string
}

export interface ResultColumn {
  key: string
  label: string
  role: 'dimension' | 'metric'
  kind: FieldKind
  unit?: MetricUnit
  lookup?: string
  dict?: string
}

export type ReportRow = Record<string, string | number | null>

/** POST /reports/:code/run 的返回（列 + 行 + 整表合计 + 截断/范围标记）。 */
export interface RunResult {
  code: string
  name: string
  dataset: string
  datasetTitle: string
  columns: ResultColumn[]
  rows: ReportRow[]
  total: number
  totals: Record<string, number>
  limit: number
  truncated: boolean
  scopeApplied: boolean
  executedAt: string
}

/** POST /reports/:code/export 的返回：异步任务受理凭据。 */
export interface ExportTicket {
  id: string
  type: string
  status: string
}

/** 列表筛选：enabled/shared 用字符串传三态（未填即不筛）。 */
export type ReportQuery = PageQuery & {
  dataset?: string
  chart?: string
  enabled?: string
  shared?: string
  ownerId?: string
}

const KEY = ['report'] as const

export function useReportDatasets() {
  return useQuery({
    queryKey: [...KEY, 'datasets'],
    queryFn: () => api.get<{ datasets: DatasetCatalog[] }>('/report-datasets'),
    staleTime: 5 * 60 * 1000,
  })
}

/** 按数据集名取它的元数据（目录未加载完时返回 undefined）。 */
export function useDataset(name?: string) {
  const { data, isLoading } = useReportDatasets()
  const datasets = data?.datasets ?? []
  return { datasets, ds: datasets.find((d) => d.name === name), isLoading }
}

export function useReportList(query: ReportQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<ReportView>>('/reports', query),
    placeholderData: keepPreviousData,
  })
}

export function useReport(code?: string) {
  return useQuery({
    queryKey: [...KEY, 'one', code],
    queryFn: () => api.get<ReportView>(`/reports/${code}`),
    enabled: !!code,
  })
}

export function useSaveReport() {
  const qc = useQueryClient()
  return useMutation({
    // 修改用 code 定位（后端会先按 code 找到雪花主键再存）
    mutationFn: ({ code, data }: { code?: string; data: ReportForm }) =>
      code ? api.put<ReportView>(`/reports/${code}`, data, { silent: true }) : api.post<ReportView>('/reports', data, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 单条删除按 code。 */
export function useDeleteReport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (code: string) => api.del(`/reports/${encodeURIComponent(code)}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 批量删除按 id（后端 DELETE /reports?ids= 只认主键，不认 code）。 */
export function useDeleteReports() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) => api.del('/reports', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** limit 走 query（后端 runLimit 只读 c.Query，读不到 body）。 */
export function useRunReport(code?: string, limit?: number) {
  return useQuery({
    queryKey: [...KEY, 'run', code, limit ?? ''],
    queryFn: () => api.post<RunResult>(`/reports/${code}/run`, undefined, { params: { limit }, silent: true }),
    enabled: !!code,
  })
}

export function useExportReport(code?: string, limit?: number) {
  return useMutation({
    mutationFn: (headers: string[]) =>
      api.post<ExportTicket>(`/reports/${code}/export`, headers.length ? { headers } : {}, {
        params: { limit },
        silent: true,
      }),
  })
}
