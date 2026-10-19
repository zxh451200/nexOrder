/**
 * 报表接口的前端 mock：先让页面跑通，再接真库。
 *
 * 数据集目录、字段名与错误文案都按后端真实形状写（internal/pkg/reportset 的注册表 +
 * reportset.Build 的白名单报错），这样 mock 阶段暴露的问题和真接口一致。
 * 校验在写内存之前跑一遍，等价于后端 Save 里的 validateForm/Check。
 */
import { defineMock, mockError } from '@/framework/request/mock'
import type { DatasetCatalog, ReportForm, ReportView } from './api'

const T = '2025-03-01T10:00:00.000Z'

/** 操作符需要的值个数（与后端 opTable 的 n 一致，-1 = 任意多个）。 */
const ARITY: Record<string, number> = { eq: 1, ne: 1, gt: 1, gte: 1, lt: 1, lte: 1, between: 2, in: -1, nin: -1 }

export const mockDatasets: DatasetCatalog[] = [
  {
    name: 'sales_summary',
    title: '销售汇总',
    scoped: true,
    dims: [
      { name: 'customer', label: 'report.dim.customer', kind: 'int', lookup: 'partner' },
      { name: 'warehouse', label: 'report.dim.warehouse', kind: 'int', lookup: 'warehouse' },
      { name: 'goods', label: 'report.dim.goods', kind: 'int', lookup: 'goods' },
      { name: 'status', label: 'report.dim.status', kind: 'code', dict: 'biz_doc_status' },
      { name: 'doc_month', label: 'report.dim.docMonth', kind: 'bucket' },
    ],
    metrics: [
      { name: 'amount_cent', label: 'report.metric.amount', unit: 'cent' },
      { name: 'tax_cent', label: 'report.metric.tax', unit: 'cent' },
      { name: 'gross_cent', label: 'report.metric.gross', unit: 'cent' },
      { name: 'qty_milli', label: 'report.metric.qty', unit: 'milli' },
      { name: 'doc_count', label: 'report.metric.docCount', unit: 'count' },
    ],
    filters: [
      { name: 'doc_date', label: 'report.filter.docDate', kind: 'date', ops: ['gte', 'lte', 'between', 'eq', 'gt', 'lt'], multi: false },
      { name: 'status', label: 'report.filter.status', kind: 'code', ops: ['eq', 'ne', 'in', 'nin'], multi: true },
      { name: 'customer', label: 'report.dim.customer', kind: 'int', ops: ['eq', 'ne', 'in', 'nin'], multi: true },
      { name: 'line_amount', label: 'report.filter.lineAmount', kind: 'num', ops: ['gte', 'lte', 'between', 'gt', 'lt', 'eq', 'ne'], multi: false },
    ],
  },
  {
    name: 'stock_balance',
    title: '库存结存',
    scoped: false,
    dims: [
      { name: 'goods', label: 'report.dim.goods', kind: 'int', lookup: 'goods' },
      { name: 'warehouse', label: 'report.dim.warehouse', kind: 'int', lookup: 'warehouse' },
      { name: 'batch', label: 'report.dim.batch', kind: 'int', lookup: 'batch' },
    ],
    metrics: [
      { name: 'qty_milli', label: 'report.metric.qty', unit: 'milli' },
      { name: 'value_cent', label: 'report.metric.stockValue', unit: 'cent' },
      { name: 'sku_count', label: 'report.metric.skuCount', unit: 'count' },
    ],
    filters: [
      { name: 'goods', label: 'report.dim.goods', kind: 'int', ops: ['eq', 'ne', 'in', 'nin'], multi: true },
      { name: 'warehouse', label: 'report.dim.warehouse', kind: 'int', ops: ['eq', 'ne', 'in', 'nin'], multi: true },
      { name: 'qty', label: 'report.filter.qty', kind: 'num', ops: ['gte', 'lte', 'between', 'gt', 'lt', 'eq', 'ne'], multi: false },
    ],
  },
  {
    name: 'bill_aging',
    title: '往来账龄',
    scoped: true,
    dims: [
      { name: 'partner', label: 'report.dim.partner', kind: 'int', lookup: 'partner' },
      { name: 'direction', label: 'report.dim.direction', kind: 'code', dict: 'biz_finance_direction' },
      { name: 'aging_bucket', label: 'report.dim.agingBucket', kind: 'code' },
    ],
    metrics: [
      { name: 'amount_cent', label: 'report.metric.amount', unit: 'cent' },
      { name: 'open_cent', label: 'report.metric.open', unit: 'cent' },
      { name: 'bill_count', label: 'report.metric.billCount', unit: 'count' },
    ],
    filters: [
      { name: 'doc_date', label: 'report.filter.docDate', kind: 'date', ops: ['gte', 'lte', 'between', 'eq', 'gt', 'lt'], multi: false },
      { name: 'due_date', label: 'report.filter.dueDate', kind: 'date', ops: ['gte', 'lte', 'between', 'eq', 'gt', 'lt'], multi: false },
      { name: 'partner', label: 'report.dim.partner', kind: 'int', ops: ['eq', 'ne', 'in', 'nin'], multi: true },
      { name: 'amount', label: 'report.filter.lineAmount', kind: 'num', ops: ['gte', 'lte', 'between', 'gt', 'lt', 'eq', 'ne'], multi: false },
    ],
  },
]

let items: ReportView[] = [
  {
    id: '1880000000000000101',
    code: 'sales_summary-100001',
    name: '按客户看销售',
    dataset: 'sales_summary',
    datasetTitle: '销售汇总',
    scoped: true,
    groupBy: ['customer'],
    metrics: ['amount_cent', 'qty_milli', 'doc_count'],
    filters: [{ field: 'status', op: 'eq', values: ['approved'] }],
    chart: 'table',
    shared: true,
    enabled: true,
    ownerId: '1880000000000000001',
    ownerName: '张三',
    remark: '月度经营会用的那张表',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000102',
    code: 'stock_balance-100002',
    name: '仓库结存',
    dataset: 'stock_balance',
    datasetTitle: '库存结存',
    scoped: false,
    groupBy: ['warehouse'],
    metrics: ['qty_milli', 'value_cent'],
    filters: [{ field: 'qty', op: 'gte', values: ['1'] }],
    chart: 'bar',
    shared: false,
    enabled: true,
    ownerId: '1880000000000000002',
    ownerName: '李四',
    remark: '',
    createdAt: T,
    updatedAt: T,
  },
]

export const mockStore = {
  all: () => items,
  byCode: (code: string) => items.find((x) => x.code === code),
  dataset: (name: string) => mockDatasets.find((d) => d.name === name),
  add: (row: ReportView) => {
    items = [row, ...items]
  },
  replace: (code: string, next: ReportView) => {
    items = items.map((x) => (x.code === code ? next : x))
  },
  dropCodes: (codes: string[]) => {
    items = items.filter((x) => !codes.includes(x.code))
  },
  /** 批量删除接口收的是主键 id（与后端一致），不是 code。 */
  dropIds: (ids: string[]) => {
    items = items.filter((x) => !ids.includes(x.id))
  },
}

/** 与 reportset.Build + Service.validateForm 同一套拒绝理由：命中不了白名单就 400，不做修正后放行。 */
export function validateForm(f: ReportForm): string {
  if (!String(f.name ?? '').trim()) return '报表名称不能为空'
  const ds = mockStore.dataset(String(f.dataset ?? '').trim())
  if (!ds) return `未注册的数据集：${f.dataset ?? ''}`
  if (!f.metrics?.length) return '至少选择一个已注册的度量'
  for (const m of f.metrics) if (!ds.metrics.some((x) => x.name === m)) return `未注册的度量："${m}"（数据集 ${ds.name}）`
  for (const g of f.groupBy ?? []) if (!ds.dims.some((x) => x.name === g)) return `未注册的维度："${g}"（数据集 ${ds.name}）`
  for (const c of f.filters ?? []) {
    const field = ds.filters.find((x) => x.name === c.field)
    if (!field) return `未注册的过滤列："${c.field}"（数据集 ${ds.name}）`
    if (!field.ops.includes(c.op)) return `过滤列 "${field.name}" 不支持操作符 "${c.op}"`
    const vals = (c.values ?? []).map((v) => String(v ?? '').trim()).filter((v) => v !== '')
    const n = ARITY[c.op] ?? 1
    if (n < 0 ? vals.length === 0 : vals.length !== n) {
      return `操作符 "${c.op}" 需要 ${n < 0 ? '至少 1' : n} 个值，收到 ${vals.length} 个`
    }
  }
  if (f.chart && !['table', 'bar', 'line', 'pie'].includes(f.chart)) return `展示方式不在字典 biz_chart_type 内：${f.chart}`
  return ''
}

const find = (code: string): ReportView => mockStore.byCode(code) ?? mockError(404, 'Not found')

defineMock([
  { method: 'GET', url: '/report-datasets', handler: () => ({ datasets: mockDatasets }) },
  {
    method: 'GET',
    url: '/reports',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => `${x.name} ${x.code}`.toLowerCase().includes(kw))
      if (query.dataset) rows = rows.filter((x) => x.dataset === query.dataset)
      if (query.chart) rows = rows.filter((x) => x.chart === query.chart)
      if (query.enabled) rows = rows.filter((x) => String(x.enabled) === query.enabled)
      if (query.shared) rows = rows.filter((x) => String(x.shared) === query.shared)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/reports/:code', handler: ({ params }) => find(params.code) },
])
