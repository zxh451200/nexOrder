/**
 * 报表定义写接口与导出的 mock（拆两个文件是为了各自保持在可读长度内）。
 *
 * 形状严格照后端：
 *  - 新增 POST /reports、修改 PUT /reports/:code（业务键定位，不是雪花 id）；
 *  - 批量删除 DELETE /reports?ids=1,2 用主键；
 *  - 导出 POST /reports/:code/export 只回任务凭据，文件在「导出中心」里。
 */
import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { ReportForm, ReportView } from './api'
import { mockStore, validateForm } from './report.mock'

const now = () => new Date().toISOString()

function toView(f: ReportForm, base?: ReportView): ReportView {
  const ds = mockStore.dataset(f.dataset)!
  const code = String(f.code ?? '').trim() || `${ds.name}-${genId().slice(-6)}`
  return {
    id: base?.id ?? genId(),
    code,
    name: String(f.name ?? '').trim(),
    dataset: ds.name,
    datasetTitle: ds.title,
    scoped: ds.scoped,
    groupBy: f.groupBy ?? [],
    metrics: f.metrics ?? [],
    filters: (f.filters ?? []).map((c) => ({ field: c.field, op: c.op, values: c.values ?? [] })),
    chart: f.chart || 'table',
    shared: !!f.shared,
    enabled: f.enabled !== false,
    ownerId: base?.ownerId ?? '1880000000000000001',
    ownerName: base?.ownerName ?? '张三',
    remark: String(f.remark ?? '').trim(),
    createdAt: base?.createdAt ?? now(),
    updatedAt: now(),
  }
}

const guard = (f: ReportForm, selfCode?: string) => {
  const msg = validateForm(f)
  if (msg) mockError(400, msg)
  const code = String(f.code ?? '').trim()
  if (code && code !== selfCode && mockStore.byCode(code)) mockError(409, `报表编码已存在：${code}`)
  return code
}

defineMock([
  {
    method: 'POST',
    url: '/reports',
    handler: ({ body }) => {
      const f = body as ReportForm
      guard(f)
      const row = toView(f)
      mockStore.add(row)
      return row
    },
  },
  {
    method: 'PUT',
    url: '/reports/:code',
    handler: ({ params, body }) => {
      const base = mockStore.byCode(params.code) ?? mockError(404, 'Not found')
      const f = body as ReportForm
      const code = guard(f, base.code)
      const next = toView({ ...f, code: code || base.code }, base)
      mockStore.replace(base.code, next)
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/reports/:code',
    handler: ({ params }) => {
      if (!mockStore.byCode(params.code)) mockError(404, 'Not found')
      mockStore.dropCodes([params.code])
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/reports',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',').filter(Boolean)
      if (ids.length === 0) mockError(400, '请选择要删除的报表')
      mockStore.dropIds(ids)
      return null
    },
  },
  {
    // 提交前也编译一遍配置（后端 Service.Check），配置坏了就 400 而不是等任务失败
    method: 'POST',
    url: '/reports/:code/export',
    handler: ({ params }) => {
      const row = mockStore.byCode(params.code) ?? mockError(404, 'Not found')
      const msg = validateForm({
        code: row.code,
        name: row.name,
        dataset: row.dataset,
        groupBy: row.groupBy,
        metrics: row.metrics,
        filters: row.filters,
        chart: row.chart,
        shared: row.shared,
        enabled: row.enabled,
        remark: row.remark,
      })
      if (msg) mockError(400, msg)
      return { id: genId(), type: 'report.export', status: 'pending' }
    },
  },
])
