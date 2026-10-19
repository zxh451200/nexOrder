import { useState } from 'react'
import { Eye, Pencil, Plus, Trash2, Wand2 } from 'lucide-react'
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
import { useBillAction, useBillList, useDeleteBills, type BillQuery } from './api'
import { BillDetailDialog } from './BillDetailDialog'
import { BillFormDialog } from './BillFormDialog'
import { GenerateBillsDialog } from './GenerateBillsDialog'
import { Amount, DirectionTag } from './ui'
import type { Bill } from './types'

export default function BillPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<BillQuery>({})
  const [filters, setFilters] = useState<BillQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useBillList({ ...filters, page, pageSize })
  const remove = useDeleteBills()
  const act = useBillAction()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [generateOpen, setGenerateOpen] = useState(false)
  const [viewId, setViewId] = useState<string | null>(null)

  const openForm = (id: string | null) => {
    setEditingId(id)
    setFormOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('finance.bill.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  // 按钮集合完全来自后端 View.actions；这里不判断「哪个状态能做什么」，
  // 期间已结账 / 已有核销 这类拒绝由后端返回，原样提示。
  const run = async (row: Bill, a: DocAction) => {
    const label = t(`finance.action.${a}`)
    if (!(await confirm({ title: label, destructive: true, description: t('finance.confirm.action', { action: label, code: row.code }) }))) return
    try {
      await act.mutateAsync({ id: row.id, action: a })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Bill>[] = [
    { key: 'code', title: t('finance.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code || '-'}</span> },
    { key: 'docDate', title: t('finance.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'partnerName', title: t('finance.field.partnerName'), render: (r) => r.partnerName || '-' },
    { key: 'direction', title: t('finance.field.direction'), mobile: 'sub', render: (r) => <DirectionTag value={r.direction} /> },
    { key: 'amountCent', title: t('finance.field.amountCent'), align: 'end', render: (r) => <Amount cent={r.amountCent} /> },
    { key: 'settledCent', title: t('finance.field.settledCent'), align: 'end', mobile: 'hidden', render: (r) => <Amount cent={r.settledCent} /> },
    { key: 'balanceCent', title: t('finance.field.balanceCent'), align: 'end', mobile: 'normal', render: (r) => <Amount cent={r.balanceCent} className="font-semibold" /> },
    { key: 'dueDate', title: t('finance.field.dueDate'), mobile: 'hidden', render: (r) => <span className="num">{fmtDate(r.dueDate, i18n.language) || '-'}</span> },
    { key: 'status', title: t('finance.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'originCode', title: t('finance.field.originCode'), mobile: 'hidden', render: (r) => r.originCode || '-' },
    { key: 'ownerName', title: t('finance.field.ownerName'), mobile: 'hidden', render: (r) => r.ownerName || '-' },
    {
      key: 'isOpening',
      title: t('finance.field.isOpening'),
      align: 'center',
      mobile: 'hidden',
      render: (r) => (r.isOpening ? <span className="text-foreground">{t('finance.yes')}</span> : <span className="text-muted-foreground">-</span>),
    },
    { key: 'remark', title: t('finance.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('finance.billMenu')}
        description={t('finance.billDescription')}
        actions={
          <div className="flex flex-wrap gap-2">
            <Can perm="finance:edit">
              <Button className="h-11 md:h-9" variant="outline" onClick={() => setGenerateOpen(true)}>
                <Wand2 aria-hidden="true" />
                {t('finance.generate.entry')}
              </Button>
            </Can>
            <Can perm="finance:edit">
              <Button className="h-11 md:h-9" onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('finance.bill.add')}
              </Button>
            </Can>
          </div>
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
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('finance.searchBillPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect className="md:w-44" url="/partners" labelKey="name" placeholder={t('finance.field.partnerName')} value={draft.partnerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, partnerId: v }))} />
        <DictSelect className="md:w-36" dict="biz_finance_direction" placeholder={t('finance.field.direction')} value={draft.direction as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, direction: v }))} />
        <DictSelect className="md:w-36" dict="biz_doc_status" placeholder={t('finance.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
        <RemoteSelect className="md:w-40" url="/users" labelKey="nickname" placeholder={t('finance.field.ownerName')} value={draft.ownerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, ownerId: v }))} />
        <DateRangePicker className="md:w-64" value={{ from: draft.from as string, to: draft.to as string }} onChange={(v) => setDraft((d) => ({ ...d, from: v.from, to: v.to }))} placeholder={t('finance.field.docDate')} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="finance-bills"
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
        emptyText={t('finance.billEmpty')}
        rowActions={(r) => (
          <>
            <DocActionButtons ns="finance" actions={r.actions} onRun={(a) => run(r, a)} disabled={act.isPending} variant="icon" />
            <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('finance.btn.detail')} onClick={() => setViewId(r.id)}>
              <Eye aria-hidden="true" />
            </Button>
            <Can perm="finance:edit">
              <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => openForm(r.id)}>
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

      <BillFormDialog open={formOpen} onOpenChange={setFormOpen} editingId={editingId} />
      <GenerateBillsDialog open={generateOpen} onOpenChange={setGenerateOpen} />
      <BillDetailDialog id={viewId} onOpenChange={() => setViewId(null)} />
    </PageContainer>
  )
}
