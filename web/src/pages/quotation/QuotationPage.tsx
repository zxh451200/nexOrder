import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { FileSignature, Pencil, Plus, Trash2, Truck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText, qtyText } from '@/pages/_shared/money'
import { useDeleteQuotation, useFromQuotation, useQuotationAction, useQuotationList, type Quotation } from './api'
import { QuotationFormDialog } from './QuotationFormDialog'

/** 报价单：价格承诺，不产生库存/往来；审核后可一键转销售订单草稿。 */
export default function QuotationPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<{ keyword?: string; status?: string }>({})
  const [filters, setFilters] = useState<{ keyword?: string; status?: string }>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useQuotationList({ ...filters, page, pageSize })
  const del = useDeleteQuotation()
  const act = useQuotationAction()
  const convert = useFromQuotation()
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<string | null>(null)

  const openForm = (id: string | null) => {
    setEditing(id)
    setFormOpen(true)
  }

  const runAction = async (row: Quotation, action: string) => {
    const label = t(`quotation.action.${action}`)
    if (!(await confirm({ destructive: action === 'void' || action === 'unapprove', description: t('quotation.confirm.action', { action: label }) }))) return
    try {
      await act.mutateAsync({ id: row.id, action })
      toast.success(t('common.operateSuccess'))
    } catch {
      // 状态已变/范围外由后端说明
    }
  }

  const convertToOrder = async (row: Quotation) => {
    if (!(await confirm({ description: t('quotation.confirm.convert', { code: row.code }) }))) return
    try {
      const order = await convert.mutateAsync(row.id)
      toast.success(t('quotation.convertSuccess', { code: order.code }))
      navigate(`/sales/${order.id}`)
    } catch {
      // 非已审核/范围外由后端说明
    }
  }

  const columns: Column<Quotation>[] = [
    { key: 'code', title: t('quotation.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code || '-'}</span> },
    { key: 'docDate', title: t('quotation.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'validUntil', title: t('quotation.field.validUntil'), mobile: 'hidden', render: (r) => <span className="num">{r.validUntil ? fmtDate(r.validUntil, i18n.language) : '-'}</span> },
    { key: 'customerName', title: t('quotation.field.customerName'), render: (r) => r.customerName || r.customerCode || '-' },
    { key: 'totalQtyMilli', title: t('quotation.field.totalQtyMilli'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{qtyText(r.totalQtyMilli)}</span> },
    { key: 'totalAmountCent', title: t('quotation.field.totalAmountCent'), align: 'end', render: (r) => <span className="num font-medium">{moneyText(r.totalAmountCent, i18n.language)}</span> },
    { key: 'status', title: t('quotation.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'ownerName', title: t('quotation.field.ownerName'), mobile: 'hidden' },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('quotation.menu')}
        description={t('quotation.description')}
        actions={
          <Can perm="quotation:edit">
            <Button className="h-11 md:h-9" onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('quotation.action.add')}
            </Button>
          </Can>
        }
      />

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
          placeholder={t('quotation.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect
          className="md:w-36"
          dict="biz_doc_status"
          placeholder={t('quotation.field.status')}
          value={draft.status}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="quotation-list"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        emptyText={t('quotation.empty')}
        rowActions={(r) => (
          <>
            {r.editable ? (
              <Can perm="quotation:edit">
                <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => openForm(r.id)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            {r.actions.map((a) => (
              <Can key={a} perm={`quotation:${a}`}>
                <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => runAction(r, a)}>
                  {t(`quotation.action.${a}`)}
                </Button>
              </Can>
            ))}
            {r.status === 'approved' ? (
              <Can perm="quotation:edit">
                <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => convertToOrder(r)} disabled={convert.isPending}>
                  <Truck aria-hidden="true" />
                  {t('quotation.action.convert')}
                </Button>
              </Can>
            ) : null}
            {r.editable ? (
              <Can perm="quotation:delete">
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-11 w-11 text-destructive md:h-9 md:w-9"
                  aria-label={t('common.delete')}
                  onClick={async () => {
                    if (await confirm({ destructive: true, description: t('common.deleteConfirm') })) del.mutate(r.id)
                  }}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
          </>
        )}
      />

      <QuotationFormDialog open={formOpen} onOpenChange={setFormOpen} editingId={editing} />
    </PageContainer>
  )
}
