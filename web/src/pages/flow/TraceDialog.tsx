import { useTranslation } from 'react-i18next'
import { DictTag } from '@/framework/components/DictTag'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Skeleton } from '@/framework/ui/skeleton'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { useRequired, useTrace, type FlowTask } from './api'
import { DocTypeTag } from './DocTypePicker'

/**
 * 审批轨迹（GET /flow/trace/:docId?docType=）：一张单据的全部任务，含被 skip 的，
 * 后端已按 node_no、id 升序返回，这里就按这个时间顺序渲染，不再自己排序、也不自己判状态。
 */

export interface TraceTarget {
  docType: string
  docId: string
  code?: string
  amountCent?: number
}

export interface TraceDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  target: TraceTarget | null
}

function Head({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className="truncate text-sm text-foreground">{children}</span>
    </div>
  )
}

function Step({ task, lang }: { task: FlowTask; lang: string }) {
  const { t } = useTranslation()
  return (
    <li className="flex gap-3">
      <div className="flex flex-col items-center">
        <span className="mt-1 inline-flex size-8 shrink-0 items-center justify-center rounded-full border border-border bg-muted text-xs text-foreground">
          {task.nodeNo}
        </span>
        <span className="mt-1 w-px flex-1 bg-border" aria-hidden="true" />
      </div>
      <div className="min-w-0 flex-1 pb-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-medium text-foreground">{task.nodeName || t('flow.trace.nodeFallback', { no: task.nodeNo })}</span>
          <DictTag dict="biz_flow_task_status" value={task.status} />
          <DictTag dict="biz_flow_mode" value={task.mode} />
          {task.originApproverId && task.originApproverId !== '0' ? <span className="text-xs text-muted-foreground">{t('flow.trace.transferred')}</span> : null}
          {task.addedBy && task.addedBy !== '0' ? <span className="text-xs text-muted-foreground">{t('flow.trace.added')}</span> : null}
        </div>
        <p className="mt-1 text-sm text-muted-foreground">
          {task.approverName || '-'}
          <span className="num ms-2">{task.decidedAt ? fmtDate(task.decidedAt, lang, true) : fmtDate(task.createdAt, lang, true)}</span>
        </p>
        {task.transferNote ? <p className="mt-1 text-xs text-muted-foreground">{t('flow.trace.transferNote')}：{task.transferNote}</p> : null}
        {task.comment ? <p className="mt-1 rounded-md bg-muted px-2 py-1 text-sm text-foreground">{task.comment}</p> : null}
      </div>
    </li>
  )
}

export function TraceDialog({ open, onOpenChange, target }: TraceDialogProps) {
  const { t, i18n } = useTranslation()
  const trace = useTrace(open ? target?.docType : undefined, open ? target?.docId : undefined)
  const doc = trace.data
  const required = useRequired(target?.docType, target?.amountCent ?? doc?.amountCent, open)
  const tasks = doc?.tasks ?? []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('flow.trace.title')}
      description={target?.code ?? doc?.code}
      footer={<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>}
    >
      {trace.isLoading ? <Skeleton className="h-24 w-full" /> : null}
      {trace.isError ? <p className="text-sm text-destructive">{t('flow.trace.failed')}</p> : null}
      {doc ? (
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-2 gap-3 rounded-lg border border-border bg-card p-3 md:grid-cols-4">
            <Head label={t('flow.field.docCode')}>
              <span className="num">{doc.code || '-'}</span>
            </Head>
            <Head label={t('flow.field.docType')}>
              <DocTypeTag value={doc.docType} />
            </Head>
            <Head label={t('flow.field.status')}>
              <DictTag dict="biz_doc_status" value={doc.status} />
            </Head>
            <Head label={t('flow.field.amount')}>{moneyText(doc.amountCent, i18n.language)}</Head>
            <Head label={t('flow.field.ownerName')}>{doc.ownerName || '-'}</Head>
            <Head label={t('flow.field.docDate')}>{fmtDate(doc.docDate, i18n.language)}</Head>
            <Head label={t('flow.field.flowName')}>{doc.flowName || '-'}</Head>
            <Head label={t('flow.field.currentNode')}>
              {doc.currentNodeNo > 0 ? <Badge variant="outline">{t('flow.trace.atNode', { no: doc.currentNodeNo })}</Badge> : <Badge variant="secondary">{t('flow.trace.noPending')}</Badge>}
            </Head>
          </div>

          <p className="text-xs text-muted-foreground">
            {required.data?.required
              ? t('flow.trace.matchedFlow', { name: required.data.flowName })
              : t('flow.trace.noFlow', { reason: required.data?.reason ?? '' })}
          </p>

          <div>
            <h3 className="mb-2 text-sm font-semibold text-foreground">{t('flow.trace.steps')}</h3>
            {tasks.length === 0 ? (
              <p className="rounded-md border border-dashed border-border p-3 text-sm text-muted-foreground">{t('flow.trace.none')}</p>
            ) : (
              <ol className="flex flex-col">
                {tasks.map((task) => (
                  <Step key={task.id} task={task} lang={i18n.language} />
                ))}
              </ol>
            )}
            <p className="text-xs text-muted-foreground">{t('flow.trace.unapproveHint')}</p>
          </div>
        </div>
      ) : null}
    </ResponsiveDialog>
  )
}
