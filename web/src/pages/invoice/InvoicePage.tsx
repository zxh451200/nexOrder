import { useState } from 'react'
import { Eye, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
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
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import type { DocAction } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { useDeleteInvoices, useInvoiceAction, useInvoiceList, type Invoice, type InvoiceQuery } from './api'
import { InvoiceDetailDialog } from './InvoiceDetailDialog'
import { InvoiceFormDialog } from './InvoiceFormDialog'

/**
 * 发票与出入库勾稽列表。
 *
 * 状态动作完全来自后端 View.actions：这里不判断「哪个状态能做什么」，
 * 期间已结账、单据余额不足这类拒绝由服务层返回并原样提示。
 */
export default function InvoicePage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<InvoiceQuery>({})
  const [filters, setFilters] = useState<InvoiceQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useInvoiceList({ ...filters, page, pageSize })
  const remove = useDeleteInvoices()
  const act = useInvoiceAction()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [viewId, setViewId] = useState<string | null>(null)

  const openForm = (id: string | null) => {
    setEditingId(id)
    setFormOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('invoice.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const run = async (row: Invoice, a: DocAction) => {
    const label = t(`invoice.action.${a}`)
    if (!(await confirm({ title: label, destructive: true, description: t('invoice.confirm.action', { action: label, code: row.code }) }))) return
    try {
      await act.mutateAsync({ id: row.id, action: a })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Invoice>[] = [
    { key: 'code', title: t('invoice.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code || '-'}</span> },
    { key: 'invoiceNo', title: t('invoice.field.invoiceNo'), mobile: 'sub', render: (r) => <span className="num">{r.invoiceNo || '-'}</span> },
    { key: 'direction', title: t('invoice.field.direction'), mobile: 'sub', render: (r) => <DictTag dict="biz_invoice_direction" value={r.direction} /> },
    { key: 'partnerName', title: t('invoice.field.partnerName'), render: (r) => r.partnerName || '-' },
    { key: 'docDate', title: t('invoice.field.docDate'), render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'amountCent', title: t('invoice.field.amountCent'), align: 'end', render: (r) => <span className="num font-medium">{moneyText(r.amountCent, i18n.language)}</span> },
    { key: 'linkedCent', title: t('invoice.field.linkedCent'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.linkedCent, i18n.language)}</span> },
    { key: 'taxCent', title: t('invoice.field.taxCent'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.taxCent, i18n.language)}</span> },
    { key: 'status', title: t('invoice.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'ownerName', title: t('invoice.field.ownerName'), mobile: 'hidden', render: (r) => r.ownerName || '-' },
    { key: 'remark', title: t('invoice.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('invoice.menu')}
        description={t('invoice.description')}
        actions={
          <Can perm="invoice:edit">
            <Button className="h-11 md:h-9" onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('invoice.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
          setSelected([])
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
          setSelected([])
        }}
      >
        <Input
          className="md:w-56"
          value={String(draft.keyword ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('invoice.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect
          className="md:w-36"
          dict="biz_invoice_direction"
          placeholder={t('invoice.field.direction')}
          value={draft.direction as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, direction: v }))}
        />
        <RemoteSelect
          className="md:w-44"
          url="/partners"
          labelKey="name"
          placeholder={t('invoice.field.partnerName')}
          value={draft.partnerId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, partnerId: v }))}
        />
        <DictSelect
          className="md:w-36"
          dict="biz_doc_status"
          placeholder={t('invoice.field.status')}
          value={draft.status as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
        <DateRangePicker
          className="md:w-64"
          value={{ from: draft.from as string, to: draft.to as string }}
          onChange={(v) => setDraft((d) => ({ ...d, from: v.from, to: v.to }))}
          placeholder={t('invoice.field.docDate')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="invoice-list"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="invoice:delete">
            <Button variant="destructive" size="sm" className="h-11 px-4 md:h-8" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('invoice.empty')}
        onRowClick={(r) => setViewId(r.id)}
        rowActions={(r) => (
          <>
            <DocActionButtons ns="invoice" actions={r.actions} onRun={(a) => run(r, a)} disabled={act.isPending} variant="icon" />
            <Button
              variant="ghost"
              size="icon"
              className="h-11 w-11 md:h-9 md:w-9"
              aria-label={t('invoice.detail.title')}
              onClick={() => setViewId(r.id)}
            >
              <Eye aria-hidden="true" />
            </Button>
            {r.editable ? (
              <Can perm="invoice:edit">
                <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => openForm(r.id)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            {r.editable ? (
              <Can perm="invoice:delete">
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-11 w-11 text-destructive md:h-9 md:w-9"
                  aria-label={t('common.delete')}
                  onClick={() => onDelete([r.id])}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
          </>
        )}
      />

      <InvoiceFormDialog open={formOpen} onOpenChange={setFormOpen} editingId={editingId} />
      <InvoiceDetailDialog id={viewId} onOpenChange={() => setViewId(null)} />
    </PageContainer>
  )
}
