import { useState } from 'react'
import { Eye, Pencil, Plus, Printer, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DateRangePicker } from '@/framework/components/DateRangePicker'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import type { DocAction } from '@/pages/_shared/doc'
import { Attachments } from '@/pages/_shared/Attachments'
import { WithdrawButton } from '@/pages/_shared/WithdrawButton'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import { useDeletePayments, usePayment, usePaymentAction, usePaymentList, type PaymentQuery } from './api'
import { PaymentFormDialog } from './PaymentFormDialog'
import { Amount, DirectionTag } from './ui'
import type { Payment, Settle } from './types'

export default function PaymentPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PaymentQuery>({})
  const [filters, setFilters] = useState<PaymentQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = usePaymentList({ ...filters, page, pageSize })
  const remove = useDeletePayments()
  const act = usePaymentAction()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [viewId, setViewId] = useState<string | null>(null)

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('finance.payment.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const run = async (row: Payment, a: DocAction) => {
    const label = t(`finance.action.${a}`)
    if (!(await confirm({ title: label, destructive: true, description: t('finance.confirm.action', { action: label, code: row.code }) }))) return
    try {
      await act.mutateAsync({ id: row.id, action: a })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Payment>[] = [
    { key: 'code', title: t('finance.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code || '-'}</span> },
    { key: 'docDate', title: t('finance.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'partnerName', title: t('finance.field.partnerName'), render: (r) => r.partnerName || '-' },
    { key: 'direction', title: t('finance.field.direction'), mobile: 'sub', render: (r) => <DirectionTag value={r.direction} /> },
    { key: 'amountCent', title: t('finance.field.amountCent'), align: 'end', render: (r) => <Amount cent={r.amountCent} /> },
    { key: 'settledCent', title: t('finance.field.settledCent'), align: 'end', mobile: 'hidden', render: (r) => <Amount cent={r.settledCent} /> },
    { key: 'remainingCent', title: t('finance.field.remainingCent'), align: 'end', render: (r) => <Amount cent={r.remainingCent} className="font-semibold" /> },
    { key: 'method', title: t('finance.field.method'), mobile: 'hidden', render: (r) => <DictTag dict="biz_pay_method" value={r.method} /> },
    { key: 'account', title: t('finance.field.account'), mobile: 'hidden', render: (r) => r.account || '-' },
    { key: 'status', title: t('finance.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'ownerName', title: t('finance.field.ownerName'), mobile: 'hidden', render: (r) => r.ownerName || '-' },
    { key: 'remark', title: t('finance.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('finance.paymentMenu')}
        description={t('finance.paymentDescription')}
        actions={
          <Can perm="finance:edit">
            <Button className="h-11 md:h-9" onClick={() => { setEditingId(null); setFormOpen(true) }}>
              <Plus aria-hidden="true" />
              {t('finance.payment.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => { setFilters(draft); setPage(1); setSelected([]) }}
        onReset={() => { setDraft({}); setFilters({}); setPage(1); setSelected([]) }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('finance.searchPaymentPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect className="md:w-44" url="/partners" labelKey="name" placeholder={t('finance.field.partnerName')} value={draft.partnerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, partnerId: v }))} />
        <DictSelect className="md:w-36" dict="biz_finance_direction" placeholder={t('finance.field.direction')} value={draft.direction as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, direction: v }))} />
        <DictSelect className="md:w-36" dict="biz_pay_method" placeholder={t('finance.field.method')} value={draft.method as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, method: v }))} />
        <DictSelect className="md:w-36" dict="biz_doc_status" placeholder={t('finance.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
        <RemoteSelect className="md:w-40" url="/users" labelKey="nickname" placeholder={t('finance.field.ownerName')} value={draft.ownerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, ownerId: v }))} />
        <DateRangePicker className="md:w-64" value={{ from: draft.from as string, to: draft.to as string }} onChange={(v) => setDraft((d) => ({ ...d, from: v.from, to: v.to }))} placeholder={t('finance.field.docDate')} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="finance-payments"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="finance:delete">
            <Button variant="destructive" size="sm" className="h-11 px-4 md:h-8" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('finance.paymentEmpty')}
        rowActions={(r) => (
          <>
            <DocActionButtons ns="finance" actions={r.actions} onRun={(a) => run(r, a)} disabled={act.isPending} variant="icon" />
            <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('finance.btn.detail')} onClick={() => setViewId(r.id)}>
              <Eye aria-hidden="true" />
            </Button>
            <Can perm="finance:edit">
              <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => { setEditingId(r.id); setFormOpen(true) }}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="finance:delete">
              <Button variant="ghost" size="icon" className="h-11 w-11 text-destructive md:h-9 md:w-9" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <PaymentFormDialog open={formOpen} onOpenChange={setFormOpen} editingId={editingId} />
      <PaymentDetailDialog id={viewId} onClose={() => setViewId(null)} />
    </PageContainer>
  )
}

/** 详情：收付款单本身 + 它的核销记录（GET /finance/payments/:id 才带 settles）。 */
function PaymentDetailDialog({ id, onClose }: { id: string | null; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { data } = usePayment(id ?? undefined)

  const settleColumns: Column<Settle>[] = [
    { key: 'settleDate', title: t('finance.field.settleDate'), render: (r) => <span className="num">{fmtDate(r.settleDate, i18n.language)}</span> },
    { key: 'settleType', title: t('finance.field.settleType'), render: (r) => <DictTag dict="biz_settle_type" value={r.settleType} /> },
    { key: 'billACode', title: t('finance.field.billACode'), mobile: 'hidden', render: (r) => r.billACode || '-' },
    { key: 'amountCent', title: t('finance.field.amountCent'), align: 'end', render: (r) => <Amount cent={r.amountCent} /> },
    { key: 'remark', title: t('finance.field.remark'), mobile: 'hidden' },
  ]

  return (
    <ResponsiveDialog open={!!id} onOpenChange={() => onClose()} size="lg" title={t('finance.paymentDetail.title')}
      footer={
        id ? (
          <div className="flex flex-wrap gap-2">
            {data?.status === 'submitted' ? (
              <WithdrawButton docType="payment" docId={id} code={data.code} invalidateKey={['finance']} />
            ) : null}
            <Can perm="docprint:list">
              <Button variant="outline" onClick={() => navigate(`/docprint?docType=payment&docId=${id}`)}>
                <Printer aria-hidden="true" />
                {t('common.print')}
              </Button>
            </Can>
          </div>
        ) : null
      }
    >
      {data ? (
        <div className="flex flex-col gap-4">
          <dl className="grid grid-cols-2 gap-2 text-sm md:grid-cols-3">
            <div><dt className="text-xs text-muted-foreground">{t('finance.field.code')}</dt><dd className="num truncate">{data.code}</dd></div>
            <div><dt className="text-xs text-muted-foreground">{t('finance.field.partnerName')}</dt><dd className="truncate">{data.partnerName || '-'}</dd></div>
            <div><dt className="text-xs text-muted-foreground">{t('finance.field.direction')}</dt><dd><DirectionTag value={data.direction} /></dd></div>
            <div><dt className="text-xs text-muted-foreground">{t('finance.field.status')}</dt><dd><DictTag dict="biz_doc_status" value={data.status} /></dd></div>
            <div><dt className="text-xs text-muted-foreground">{t('finance.field.amountCent')}</dt><dd><Amount cent={data.amountCent} /></dd></div>
            <div><dt className="text-xs text-muted-foreground">{t('finance.field.remainingCent')}</dt><dd><Amount cent={data.remainingCent} /></dd></div>
          </dl>
          <section>
            <h3 className="mb-2 text-sm font-semibold text-foreground">{t('finance.paymentDetail.settles')}</h3>
            <DataTable columns={settleColumns} data={data.settles ?? []} rowKey="id" pagination={false} emptyText={t('finance.settleEmpty')} />
          </section>
          <Attachments docType="payment" docId={id ?? ''} />
        </div>
      ) : (
        <p className="py-6 text-sm text-muted-foreground">{t('finance.paymentDetail.loadFailed')}</p>
      )}
    </ResponsiveDialog>
  )
}
