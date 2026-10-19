/**
 * 运行结果表：表头完全由后端返回的 columns 决定（动态列），前端不认识任何列名。
 *
 * 两处刻意的取舍：
 *  1. 带名称解析的维度（客户 / 仓库 / 商品…）后端会额外补出 `_name` 与 `_code` 列，
 *     所以这里把裸雪花 ID 那列让位给名称列：19 位 ID 在 JS number 里还会丢精度，
 *     显示出来只会误导人。
 *  2. 合计行取 res.totals（后端不分组的整表合计），不是把当页行加起来——
 *     截断时后者的口径是错的。
 */
import { useTranslation } from 'react-i18next'
import { DictTag } from '@/framework/components/DictTag'
import { DataTable, type Column } from '@/framework/components/DataTable'
import type { ReportRow, ResultColumn, RunResult } from './api'
import { columnLabel, formatCell, formatTotal, intText } from './format'

export type DisplayRow = ReportRow & { __key: string; __total?: string }

/** 去掉「已被名称列取代」的 ID 维度列。 */
function visibleColumns(cols: ResultColumn[]): ResultColumn[] {
  const keys = new Set(cols.map((c) => c.key))
  return cols.filter((c) => !(c.role === 'dimension' && c.lookup && keys.has(`${c.key}_name`)))
}

export function useResultColumns(res: RunResult | undefined): Column<DisplayRow>[] {
  const { t, i18n } = useTranslation()
  if (!res) return []
  const cols = visibleColumns(res.columns ?? [])

  return cols.map((c, index) => ({
    key: c.key,
    title: columnLabel(t, c.label),
    align: c.role === 'metric' ? ('end' as const) : ('start' as const),
    width: c.role === 'metric' ? 150 : index === 0 ? 200 : 160,
    mobile: index === 0 ? ('title' as const) : ('normal' as const),
    render: (row: DisplayRow) => {
      if (row.__total) {
        const text = c.role === 'metric' ? formatTotal(c, res.totals, i18n.language) : index === 0 ? t('report.total') : ''
        return text ? <span className="num font-semibold">{text}</span> : null
      }
      const value = row[c.key]
      if (c.role === 'dimension' && c.dict) {
        return value === null || value === undefined || value === '' ? null : <DictTag dict={c.dict} value={String(value)} />
      }
      const text = formatCell(c, value, i18n.language)
      return text ? <span className={c.role === 'metric' ? 'num' : undefined}>{text}</span> : null
    },
  }))
}

export function toDisplayRows(res: RunResult | undefined): DisplayRow[] {
  if (!res) return []
  const rows: DisplayRow[] = (res.rows ?? []).map((r, i) => ({ ...r, __key: String(i) }))
  const hasMetric = (res.columns ?? []).some((c) => c.role === 'metric')
  if (hasMetric && rows.length > 0) rows.push({ __key: '__total', __total: '1' })
  return rows
}

/** 手机卡片视图里合计行容易被划过去，所以在表下再给一行紧凑的度量合计。 */
export function TotalsSummary({ res }: { res: RunResult }) {
  const { t, i18n } = useTranslation()
  const metrics = (res.columns ?? []).filter((c) => c.role === 'metric')
  if (metrics.length === 0) return null
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-lg border border-border bg-muted/40 px-3 py-2 text-sm">
      <span className="font-semibold text-foreground">{t('report.total')}</span>
      {metrics.map((c) => (
        <span key={c.key} className="text-muted-foreground">
          {columnLabel(t, c.label)}
          <span className="num ms-1 text-foreground">{formatTotal(c, res.totals, i18n.language) || intText(0, i18n.language)}</span>
        </span>
      ))}
    </div>
  )
}

export function ResultTable({ res }: { res: RunResult }) {
  const { t } = useTranslation()
  const columns = useResultColumns(res)
  return (
    <DataTable
      columns={columns}
      data={toDisplayRows(res)}
      rowKey={(r) => r.__key}
      pagination={false}
      columnSettingsKey="report-result"
      emptyText={t('report.emptyResult')}
    />
  )
}
