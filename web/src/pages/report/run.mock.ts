/**
 * 运行接口（POST /reports/:code/run）的 mock：列元数据与行值都按后端形状造，
 * 用来先把动态表头、合计行、截断与数据范围提示这几条路径跑通。
 *
 * 与 report.RunResult / reportset.Column 对齐的形状：
 *  - columns 维度在前、度量在后；带 lookup 的维度后面补 `_name`（partner/warehouse/goods 再补 `_code`）；
 *  - rows 的键就是 columns 的 key，值只可能是整数 / 字符串 / null；
 *  - totals 是整表合计（不是当页相加），truncated 表示行数被上限砍过；
 *  - 编码里含 "empty" 的报表返回 0 行，用来验空状态。
 */
import { defineMock, mockError } from '@/framework/request/mock'
import type { DatasetCatalog, DimInfo, MetricInfo, ReportRow, ResultColumn, RunResult } from './api'
import { mockStore } from './report.mock'

/** 名称池按后端 lookup 种类取，编码池同理（lookupHasCode = partner / warehouse / goods）。 */
const NAMES: Record<string, string[]> = {
  partner: ['华东贸易', '南方食品', '北方物流', '中原百货'],
  warehouse: ['中心仓', '冷链仓', '电商仓'],
  goods: ['可乐 330ml', '矿泉水 550ml', '洗衣液 2L', '纸巾 抽装'],
  batch: ['B20250101', 'B20250215'],
  user: ['张三', '李四'],
  dept: ['销售一部', '采购部'],
}
const CODES: Record<string, string[]> = {
  partner: ['C001', 'C002', 'C003', 'C004'],
  warehouse: ['WH01', 'WH02', 'WH03'],
  goods: ['G001', 'G002', 'G003', 'G004'],
}
const BUCKETS = ['2025-01', '2025-02', '2025-03', '2025-04', '2025-05']
const CODE_VALUES = ['approved', 'draft', 'void']
const AGING = ['0-30', '31-60', '61-90', '90+']
const TEXTS = ['PCS', 'KG', 'CNY']

const at = <T,>(pool: T[], i: number): T => pool[i % pool.length]

function dimValue(d: DimInfo, i: number): string | number {
  switch (d.kind) {
    case 'bucket':
      return at(BUCKETS, i)
    case 'code':
      return d.name.includes('aging') ? at(AGING, i) : at(CODE_VALUES, i)
    case 'text':
      return at(TEXTS, i)
    default:
      // ID 维度：mock 也要给成后端那种 19 位雪花（前端不显示裸 id 列，见 ResultTable）
      return 1880000000000000000 + ((i % 4) + 1)
  }
}

function metricValue(m: MetricInfo, i: number): number {
  switch (m.unit) {
    case 'cent':
      return 12_500_000 + i * 1_234_567
    case 'milli':
      return 1_500 * (i + 1)
    case 'micro':
      return 350_000 + i * 1_000
    default:
      return (i % 7) + 1
  }
}

/** 只从数据集目录里取元数据：目录没有的字段就当作不存在（与后端白名单同口径）。 */
function buildColumns(ds: DatasetCatalog, groupBy: string[], metrics: string[]): ResultColumn[] {
  const cols: ResultColumn[] = []
  for (const name of groupBy) {
    const d = ds.dims.find((x) => x.name === name)
    if (!d) continue
    cols.push({ key: d.name, label: d.label, role: 'dimension', kind: d.kind, dict: d.dict, lookup: d.lookup })
    if (d.lookup && NAMES[d.lookup]) {
      cols.push({ key: `${d.name}_name`, label: `${d.label}.name`, role: 'dimension', kind: 'text' })
      if (CODES[d.lookup]) cols.push({ key: `${d.name}_code`, label: `${d.label}.code`, role: 'dimension', kind: 'text' })
    }
  }
  for (const name of metrics) {
    const m = ds.metrics.find((x) => x.name === name)
    if (!m) continue
    cols.push({ key: m.name, label: m.label, role: 'metric', kind: 'int', unit: m.unit })
  }
  return cols
}

defineMock([
  {
    method: 'POST',
    url: '/reports/:code/run',
    handler: ({ params, query }) => {
      const row = mockStore.byCode(params.code) ?? mockError(404, 'Not found')
      if (!row.enabled) mockError(400, `报表已停用：${row.name}`)
      const ds = mockStore.dataset(row.dataset) ?? mockError(400, `未注册的数据集：${row.dataset}`)

      const limit = Math.max(1, Number(query.limit ?? 500) || 500)
      const wanted = params.code.toLowerCase().includes('empty') ? 0 : Math.min(120, limit)
      const columns = buildColumns(ds, row.groupBy, row.metrics)

      const rows: ReportRow[] = []
      for (let i = 0; i < wanted; i++) {
        const r: ReportRow = {}
        for (const c of columns) {
          if (c.role === 'metric') {
            r[c.key] = metricValue(ds.metrics.find((m) => m.name === c.key)!, i)
            continue
          }
          const dim = c.key.replace(/_(name|code)$/, '')
          const lookup = ds.dims.find((d) => d.name === dim)?.lookup
          if (c.key.endsWith('_name')) r[c.key] = at(NAMES[lookup ?? 'partner'], i)
          else if (c.key.endsWith('_code')) r[c.key] = at(CODES[lookup ?? ''] ?? [''], i)
          else r[c.key] = dimValue(ds.dims.find((d) => d.name === c.key)!, i)
        }
        rows.push(r)
      }

      const totals: Record<string, number> = {}
      for (const c of columns) {
        if (c.role === 'metric') totals[c.key] = rows.reduce((sum, r) => sum + Number(r[c.key] ?? 0), 0)
      }

      const res: RunResult = {
        code: row.code,
        name: row.name,
        dataset: row.dataset,
        datasetTitle: row.datasetTitle,
        columns,
        rows,
        total: rows.length,
        totals,
        limit,
        truncated: wanted >= limit,
        // 快照表（库存结存）裁不了，接口会如实回 false
        scopeApplied: ds.scoped,
        executedAt: new Date().toISOString(),
      }
      return res
    },
  },
])
