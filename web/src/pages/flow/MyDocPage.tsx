import { useState } from 'react'
import { Reply, Route, Undo2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { useMyDocs, useSubmitDoc, useWithdrawDoc, type FlowDoc, type MyDocQuery } from './api'
import { DocTypeSelect, DocTypeTag } from './DocTypePicker'
import { TraceDialog, type TraceTarget } from './TraceDialog'

/**
 * 我的申请：GET /flow/docs 返回「我名下、进过审批流的单据」及其当前状态与当前节点，
 * 具体裁剪口径（单据归属人 + 数据范围）在后端 service 里，前端只展示结果。
 */
export default function MyDocPage() {
  const { t, i18n } = useTranslation()
  const [draft, setDraft] = useState<MyDocQuery>({})
  const [filters, setFilters] = useState<MyDocQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useMyDocs({ ...filters, page, pageSize })
  const submit = useSubmitDoc()
  const withdraw = useWithdrawDoc()
  const confirm = useConfirm()
  const [traceTarget, setTraceTarget] = useState<TraceTarget | null>(null)

  const onWithdraw = async (row: FlowDoc) => {
    if (!(await confirm({ destructive: true, description: t('flow.delegate.withdrawConfirm', { code: row.code }) }))) return
    try {
      await withdraw.mutateAsync({ docType: row.docType, docId: String(row.docId) })
      toast.success(t('flow.delegate.withdrawn'))
    } catch {
      // 已有审批记录 / 非本人 / 状态已变，后端给出原因
    }
  }

  const onResubmit = async (row: FlowDoc) => {
    try {
      const res = await submit.mutateAsync({ docType: row.docType, docId: String(row.docId) })
      toast.success(res.required ? t('flow.doc.submitted', { name: res.flowName }) : t('flow.doc.noFlow', { reason: res.reason }))
    } catch {
      // 状态不允许送审 / 流程没配，后端已经给出原因
    }
  }

  const columns: Column<FlowDoc>[] = [
    { key: 'code', title: t('flow.field.docCode'), mobile: 'title', render: (r) => <span className="num">{r.code || '-'}</span> },
    { key: 'docType', title: t('flow.field.docType'), mobile: 'hidden', render: (r) => <DocTypeTag value={r.docType} /> },
    { key: 'docDate', title: t('flow.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'status', title: t('flow.field.status'), mobile: 'normal', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'amountCent', title: t('flow.field.amount'), align: 'end', mobile: 'normal', render: (r) => <span className="num">{moneyText(r.amountCent, i18n.language)}</span> },
    { key: 'flowName', title: t('flow.field.flowName'), mobile: 'hidden' },
    { key: 'ownerName', title: t('flow.field.ownerName'), mobile: 'hidden' },
    {
      key: 'currentNodes',
      title: t('flow.field.currentNode'),
      mobile: 'hidden',
      render: (r) =>
        r.currentNodeNo > 0 ? (
          <span className="flex items-center gap-2">
            <NodeBadge no={r.currentNodeNo} />
            <span className="truncate">{(r.currentNodes ?? []).join(' / ') || '-'}</span>
          </span>
        ) : (
          <span className="text-muted-foreground">{t('flow.doc.noPending')}</span>
        ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('flow.mineMenu')} description={t('flow.docDescription')} />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
        }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('flow.doc.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DocTypeSelect
          className="md:w-44"
          placeholder={t('flow.field.docType')}
          value={draft.docType as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, docType: v }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey={(r) => `${r.docType}:${r.docId}`}
        loading={isLoading}
        columnSettingsKey="flow-my-doc-list"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('flow.doc.empty')}
        rowActions={(r) => (
          <>
            {r.currentNodeNo === 0 ? (
              <Can perm="flow:submit">
                <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => onResubmit(r)}>
                  <Reply aria-hidden="true" />
                  {t('flow.action.resubmit')}
                </Button>
              </Can>
            ) : null}
            {r.status === 'submitted' && r.currentNodeNo > 0 ? (
              <Can perm="flow:withdraw">
                <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => onWithdraw(r)}>
                  <Undo2 aria-hidden="true" />
                  {t('flow.action.withdraw')}
                </Button>
              </Can>
            ) : null}
            <Button
              variant="ghost"
              size="icon"
              className="h-11 w-11 md:h-9 md:w-9"
              aria-label={t('flow.action.trace')}
              onClick={() => setTraceTarget({ docType: r.docType, docId: String(r.docId), code: r.code, amountCent: r.amountCent })}
            >
              <Route aria-hidden="true" />
            </Button>
          </>
        )}
      />

      <TraceDialog open={!!traceTarget} onOpenChange={(o) => !o && setTraceTarget(null)} target={traceTarget} />
    </PageContainer>
  )
}

/** 当前节点序号：只做展示，不带任何「该谁批」的判断 */
function NodeBadge({ no }: { no: number }) {
  return <span className="inline-flex size-8 shrink-0 items-center justify-center rounded-full border border-border bg-muted text-xs text-foreground">{no}</span>
}
