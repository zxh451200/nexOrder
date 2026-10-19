/**
 * 报表运行页：按保存的定义出数（POST /reports/:code/run）。
 *
 * 三件必须说出来的事，界面上一条都不许省：
 *  - truncated：行数被上限截断了，此时看到的只是前 N 行（合计仍是整表合计）；
 *  - scopeApplied=true：这次是真按操作者的数据范围裁过再聚合的；
 *  - scopeApplied=false 且数据集本身不能裁剪（库存结存这类快照表）：如实说明，
 *    不能假装裁过——报表的可信度就靠这句话。
 * 空结果走空状态，不当错误处理。
 */
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { ArrowLeft, Download, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { fmtDate } from '@/pages/_shared/doc'
import { Button } from '@/framework/ui/button'
import { Skeleton } from '@/framework/ui/skeleton'
import { useExportReport, useReport, useRunReport } from './api'
import { ChartPanel } from './ChartPanel'
import { EnumPicker } from './EnumPicker'
import { ResultTable, TotalsSummary } from './ResultTable'
import { columnLabel, datasetLabel } from './format'

/** 与后端 reportset.MaxLimit 对齐的可选行数。 */
const LIMITS = [100, 200, 500, 1000, 2000, 5000]

export default function ReportRunPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { code = '' } = useParams()
  const [limit, setLimit] = useState(500)

  const view = useReport(code)
  const run = useRunReport(code, limit)
  const exportJob = useExportReport(code, limit)
  const res = run.data

  const onExport = async () => {
    if (!res) return
    try {
      // 把已翻译的表头按 columns 顺序带过去，导出件的表头才是人话（后端限 64 列）
      const job = await exportJob.mutateAsync(res.columns.map((c) => columnLabel(t, c.label)))
      toast.success(t('report.exportQueued', { id: job.id }))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  return (
    <PageContainer>
      <PageHeader
        title={view.data?.name || code}
        description={
          res
            ? `${datasetLabel(t, res.dataset, res.datasetTitle)} · ${fmtDate(res.executedAt, i18n.language, true)}`
            : datasetLabel(t, view.data?.dataset ?? '', view.data?.datasetTitle)
        }
        actions={
          <>
            <Button variant="outline" onClick={() => navigate('/report')}>
              <ArrowLeft aria-hidden="true" />
              {t('report.action.back')}
            </Button>
            <Button variant="outline" onClick={() => void run.refetch()} disabled={run.isFetching}>
              <RefreshCw aria-hidden="true" />
              {t('report.action.rerun')}
            </Button>
            <Can perm="report:run">
              <Button onClick={onExport} disabled={!res || exportJob.isPending}>
                <Download aria-hidden="true" />
                {t('report.action.export')}
              </Button>
            </Can>
          </>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs text-muted-foreground">{t('report.field.limit')}</span>
        <div className="w-40">
          <EnumPicker
            options={LIMITS.map((n) => ({ value: String(n), label: String(n) }))}
            value={[String(limit)]}
            onChange={(v) => v[0] && setLimit(Number(v[0]))}
            title={t('report.field.limit')}
          />
        </div>
      </div>

      {run.isError ? (
        <div role="alert" className="rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {run.error instanceof Error ? run.error.message : t('common.operateFailed')}
        </div>
      ) : null}

      {res ? (
        <div className="flex flex-col gap-2">
          {res.truncated ? (
            <p className="rounded-lg border border-border bg-muted px-3 py-2 text-sm text-foreground" role="status">
              {t('report.truncated', { limit: res.limit })}
            </p>
          ) : null}
          {res.scopeApplied ? (
            <p className="text-xs text-muted-foreground" role="status">
              {t('report.scopeApplied')}
            </p>
          ) : view.data ? (
            <p className="text-xs text-muted-foreground" role="status">
              {view.data.scoped ? t('report.scopeNone') : t('report.scopeNotSupported')}
            </p>
          ) : null}
          <p className="text-xs text-muted-foreground">{t('report.rowCount', { n: res.rows.length })}</p>
        </div>
      ) : null}

      {run.isFetching && !res ? (
        <div className="flex flex-col gap-2">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-11 w-full" />
          ))}
        </div>
      ) : null}

      {res ? <ResultTable res={res} /> : null}
      {res && res.rows.length > 0 ? <TotalsSummary res={res} /> : null}
      {res && res.rows.length > 0 && view.data?.chart && view.data.chart !== 'table' ? (
        <ChartPanel chart={view.data.chart} columns={res.columns} rows={res.rows} />
      ) : null}
    </PageContainer>
  )
}
