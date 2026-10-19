/**
 * 报表图表：按定义里保存的 chart（table/bar/line/pie）把运行结果画出来。
 *
 * 只做一件事——第一条维度做类目、第一个度量做数值。
 * 为什么不多做：后端返回的是「分组 × 度量」的二维结果，图表形状图省事用第一组，
 * 想要别的组合就在定义里调整 group_by/metrics 重新运行；前端不在这一层再发明一套透视规则
 * （否则同一个报表在表格和图上会出现两种口径）。
 *
 * 金额/数量的原始值都是定点整数（分 / 1e-3），坐标轴仍按原始值画，
 * 只在提示框里用后端列的单位换算——避免「图上除以 100、表里没除」这种两套口径。
 */
import {
  Bar, BarChart, CartesianGrid, Cell, Legend, Line, LineChart,
  Pie, PieChart, ResponsiveContainer, Tooltip, XAxis, YAxis,
} from 'recharts'
import { useTranslation } from 'react-i18next'
import type { ReportRow, ResultColumn } from './api'
import { columnLabel, formatCell } from './format'

// 主题里的 --chart-* 是 HSL 分量（与 tailwind.config.ts 的 hsl(var(--chart-1)) 对应），
// 直接写 var(--chart-1) 会得到无效颜色（SVG 里表现为黑色）。
const COLORS = ['hsl(var(--chart-1))', 'hsl(var(--chart-2))', 'hsl(var(--chart-3))', 'hsl(var(--chart-4))', 'hsl(var(--chart-5))']

export function ChartPanel({ chart, columns, rows }: { chart: string; columns: ResultColumn[]; rows: ReportRow[] }) {
  const { t, i18n } = useTranslation()
  const dim = columns.find((c) => c.role === 'dimension' && !c.lookup)
  const metric = columns.find((c) => c.role === 'metric')
  if (!dim || !metric) {
    return (
      <p className="rounded-lg border border-dashed border-border p-4 text-sm text-muted-foreground">
        {t('report.chart.needBoth')}
      </p>
    )
  }

  const data = rows.map((r) => ({
    name: String(r[dim.key] ?? ''),
    value: Number(r[metric.key] ?? 0),
  }))
  const dimLabel = columnLabel(t, dim.label)
  const metricLabel = columnLabel(t, metric.label)
  const fmt = (v: number) => formatCell(metric, v, i18n.language)

  return (
    <section className="rounded-lg border border-border bg-card p-3" aria-label={metricLabel}>
      <h3 className="mb-2 text-sm font-semibold text-foreground">
        {metricLabel} · {dimLabel}
      </h3>
      <div className="h-72 w-full">
        <ResponsiveContainer width="100%" height="100%">
          {chart === 'line' ? (
            <LineChart data={data} margin={{ top: 8, right: 16, bottom: 8, left: 8 }}>
              <CartesianGrid strokeDasharray="3 3" style={{ stroke: 'hsl(var(--border))' }} />
              <XAxis dataKey="name" tick={{ fontSize: 12 }} />
              <YAxis tick={{ fontSize: 12 }} tickFormatter={(v) => fmt(Number(v))} width={90} />
              <Tooltip formatter={(v) => fmt(Number(v))} />
              <Line type="monotone" dataKey="value" name={metricLabel} style={{ stroke: 'hsl(var(--chart-1))' }} strokeWidth={2} dot={false} />
            </LineChart>
          ) : chart === 'pie' ? (
            <PieChart>
              <Tooltip formatter={(v) => fmt(Number(v))} />
              <Legend />
              <Pie data={data} dataKey="value" nameKey="name" outerRadius="75%" label>
                {data.map((_, i) => <Cell key={i} style={{ fill: COLORS[i % COLORS.length] }} />)}
              </Pie>
            </PieChart>
          ) : (
            <BarChart data={data} margin={{ top: 8, right: 16, bottom: 8, left: 8 }}>
              <CartesianGrid strokeDasharray="3 3" style={{ stroke: 'hsl(var(--border))' }} />
              <XAxis dataKey="name" tick={{ fontSize: 12 }} />
              <YAxis tick={{ fontSize: 12 }} tickFormatter={(v) => fmt(Number(v))} width={90} />
              <Tooltip formatter={(v) => fmt(Number(v))} />
              <Bar dataKey="value" name={metricLabel} style={{ fill: 'hsl(var(--chart-1))' }} radius={[4, 4, 0, 0]} />
            </BarChart>
          )}
        </ResponsiveContainer>
      </div>
      <p className="mt-2 text-xs text-muted-foreground">{t('report.chart.firstPairHint')}</p>
    </section>
  )
}
