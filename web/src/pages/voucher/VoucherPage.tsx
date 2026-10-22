import { useState } from 'react'
import { Check, Download, Pencil, Plus, Send, Trash2, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { DatePicker } from '@/framework/components/DatePicker'
import { Input } from '@/framework/ui/input'
import type { PageQuery } from '@/framework/request/types'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { GenerateDialog } from './GenerateDialog'
import { VoucherFormDialog } from './VoucherFormDialog'
import { VoucherDetailDialog } from './VoucherDetailDialog'
import { exportVouchers, useDeleteVouchers, useVoucherAction, useVoucherList, type Voucher } from './api'

const SOURCE_TYPES = ['purchase_in', 'sales_out', 'sales_return', 'purchase_return', 'payment', 'expense', 'invoice_adjust']

export default function VoucherPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PageQuery>({})
  const [filters, setFilters] = useState<PageQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState<string[]>([])
  const [generateOpen, setGenerateOpen] = useState(false)
  const [detailId, setDetailId] = useState<string | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Voucher | null>(null)
  const { data, isLoading } = useVoucherList({ ...filters, page, pageSize })
  const remove = useDeleteVouchers()
  const act = useVoucherAction()

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('voucher.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onAct = async (id: string, action: string) => {
    try {
      await act.mutateAsync({ id, action })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onExport = async (ids: string[]) => {
    if (!ids.length) {
      toast.error(t('voucher.exportEmpty'))
      return
    }
    try {
      await exportVouchers(ids)
      toast.success(t('voucher.exportSuccess'))
      setSelected([])
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Voucher>[] = [
    { key: 'code', title: t('voucher.field.code'), mobile: 'title' },
    { key: 'voucherDate', title: t('voucher.field.date'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.voucherDate, i18n.language)}</span> },
    { key: 'period', title: t('voucher.field.period'), mobile: 'hidden', render: (r) => <span className="num">{r.period}</span> },
    { key: 'summary', title: t('voucher.field.summary'), render: (r) => <span className="line-clamp-1">{r.summary}</span> },
    { key: 'sourceType', title: t('voucher.field.source'), mobile: 'hidden', render: (r) => t(`voucher.source.${r.sourceType}`, { defaultValue: r.sourceType }) },
    { key: 'totalDebitCent', title: t('voucher.field.debit'), align: 'end', render: (r) => <span className="num">{moneyText(r.totalDebitCent, i18n.language)}</span> },
    { key: 'totalCreditCent', title: t('voucher.field.credit'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.totalCreditCent, i18n.language)}</span> },
    { key: 'status', title: t('voucher.field.status'), render: (r) => <Badge variant={r.status === 'exported' ? 'success' : 'default'}>{t(`voucher.status.${r.status}`, { defaultValue: r.status })}</Badge> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('voucher.menu')}
        description={t('voucher.description')}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Can perm="voucher:edit">
              <Button className="h-11 md:h-9" onClick={() => { setEditing(null); setFormOpen(true) }}>
                <Plus aria-hidden="true" />
                {t('voucher.add')}
              </Button>
            </Can>
            <Can perm="voucher:edit">
              <Button variant="outline" className="h-11 md:h-9" onClick={() => setGenerateOpen(true)}>
                <Send aria-hidden="true" />
                {t('voucher.generate')}
              </Button>
            </Can>
            <Can perm="voucher:export">
              <Button variant="outline" className="h-11 md:h-9" onClick={() => onExport(selected)}>
                <Download aria-hidden="true" />
                {t('voucher.export')}
              </Button>
            </Can>
          </div>
        }
      />

      <FilterBar
        onSearch={() => { setFilters(draft); setPage(1); setSelected([]) }}
        onReset={() => { setDraft({}); setFilters({}); setPage(1); setSelected([]) }}
      >
        <Input className="md:w-56" value={String(draft.keyword ?? '')} onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))} placeholder={t('voucher.searchPlaceholder')} aria-label={t('common.keyword')} />
        <select
          className="h-11 w-full rounded-md border border-input bg-background px-3 text-base md:h-9 md:w-36 md:text-sm"
          value={String(draft.status ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, status: e.target.value }))}
          aria-label={t('voucher.field.status')}
        >
          <option value="">{t('voucher.field.status')}</option>
          <option value="draft">{t('voucher.status.draft')}</option>
          <option value="submitted">{t('voucher.status.submitted')}</option>
          <option value="approved">{t('voucher.status.approved')}</option>
          <option value="rejected">{t('voucher.status.rejected')}</option>
          <option value="exported">{t('voucher.status.exported')}</option>
          <option value="voided">{t('voucher.status.voided')}</option>
        </select>
        <select
          className="h-11 w-full rounded-md border border-input bg-background px-3 text-base md:h-9 md:w-44 md:text-sm"
          value={String(draft.sourceType ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, sourceType: e.target.value }))}
          aria-label={t('voucher.field.source')}
        >
          <option value="">{t('voucher.field.source')}</option>
          {SOURCE_TYPES.map((s) => (
            <option key={s} value={s}>{t(`voucher.source.${s}`)}</option>
          ))}
        </select>
        <div className="flex items-center gap-2">
          <DatePicker value={String(draft.from ?? '')} onChange={(v) => setDraft((d) => ({ ...d, from: v }))} />
          <span className="text-muted-foreground">—</span>
          <DatePicker value={String(draft.to ?? '')} onChange={(v) => setDraft((d) => ({ ...d, to: v }))} />
        </div>
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="voucher-list"
        onRowClick={(r) => setDetailId(r.id)}
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <div className="flex flex-wrap gap-2">
            <Can perm="voucher:export">
              <Button variant="outline" size="sm" onClick={() => onExport(ids)}>
                <Download aria-hidden="true" />
                {t('voucher.export')}
              </Button>
            </Can>
            <Can perm="voucher:delete">
              <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
                <Trash2 aria-hidden="true" />
                {t('common.delete')}
              </Button>
            </Can>
          </div>
        )}
        rowActions={(r) => (
          <div className="flex flex-wrap items-center gap-1">
            {(r.status === 'draft' || r.status === 'rejected') ? (
              <>
                {r.sourceType === 'manual' ? (
                  <Can perm="voucher:edit">
                    <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => { setEditing(r); setFormOpen(true) }}>
                      <Pencil aria-hidden="true" />
                    </Button>
                  </Can>
                ) : null}
                <Can perm="voucher:edit">
                  <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('voucher.submit')} onClick={() => onAct(r.id, 'submit')}>
                    <Send aria-hidden="true" />
                  </Button>
                </Can>
                <Can perm="voucher:delete">
                  <Button variant="ghost" size="icon" className="h-11 w-11 text-destructive md:h-9 md:w-9" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                    <Trash2 aria-hidden="true" />
                  </Button>
                </Can>
              </>
            ) : null}
            {r.status === 'submitted' ? (
              <>
                <Can perm="voucher:approve">
                  <Button variant="ghost" size="icon" className="h-11 w-11 text-success md:h-9 md:w-9" aria-label={t('voucher.approve')} onClick={() => onAct(r.id, 'approve')}>
                    <Check aria-hidden="true" />
                  </Button>
                </Can>
                <Can perm="voucher:approve">
                  <Button variant="ghost" size="icon" className="h-11 w-11 text-destructive md:h-9 md:w-9" aria-label={t('voucher.reject')} onClick={() => onAct(r.id, 'reject')}>
                    <X aria-hidden="true" />
                  </Button>
                </Can>
              </>
            ) : null}
          </div>
        )}
        emptyText={t('voucher.empty')}
      />

      <GenerateDialog open={generateOpen} onOpenChange={setGenerateOpen} onDone={() => setSelected([])} />
      <VoucherDetailDialog id={detailId} onOpenChange={(o) => { if (!o) setDetailId(null) }} />
      <VoucherFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
