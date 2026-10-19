import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Eye, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { PeriodBanner } from '@/pages/_shared/PeriodBanner'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import { moneyText, qtyText } from '@/pages/_shared/money'
import { useDeleteSales, useSalesAction, useSalesList, type DocAction, type Sales, type SalesQuery } from './api'
import { SalesFormDialog } from './SalesFormDialog'

export default function SalesPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<SalesQuery>({})
  const [filters, setFilters] = useState<SalesQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useSalesList({ ...filters, page, pageSize })
  const remove = useDeleteSales()
  const act = useSalesAction()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)

  const openForm = (id: string | null) => {
    setEditingId(id)
    setFormOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  // 动作集合来自后端 View.actions（docflow.Allowed），按钮能不能出现由 <Can> 按权限码判定；
  // 这里不判断「某状态该显示哪些按钮」，那是服务层唯一的一处规则。
  const run = async (row: Sales, a: DocAction) => {
    const label = t(`sales.action.${a}`)
    if (!(await confirm({ title: label, description: t('sales.confirm.action', { action: label }) }))) return
    try {
      await act.mutateAsync({ id: row.id, action: a })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      // 409 状态被别人改过 / 403 期间已结账 / 429 点太快，都原样把原因报出来
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Sales>[] = [
    { key: 'code', title: t('sales.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code || '-'}</span> },
    { key: 'docDate', title: t('sales.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    // 关联字段显示名称，不显示裸雪花 ID
    { key: 'customerName', title: t('sales.field.customerName'), render: (r) => r.customerName || r.customerCode || '-' },
    { key: 'warehouseName', title: t('sales.field.warehouseName'), mobile: 'hidden', render: (r) => r.warehouseName || '-' },
    { key: 'ownerName', title: t('sales.field.ownerName'), mobile: 'sub', render: (r) => r.ownerName || '-' },
    { key: 'totalQtyMilli', title: t('sales.field.totalQtyMilli'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{qtyText(r.totalQtyMilli)}</span> },
    {
      key: 'totalAmountCent',
      title: t('sales.field.totalAmountCent'),
      align: 'end',
      render: (r) => <span className="num font-medium">{moneyText(r.totalAmountCent, i18n.language)}</span>,
    },
    { key: 'status', title: t('sales.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'lineCount', title: t('sales.field.lineCount'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{r.lineCount}</span> },
    { key: 'remark', title: t('sales.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('sales.menu')}
        description={t('sales.description')}
        actions={
          <Can perm="sales:edit">
            <Button className="h-11 md:h-9" onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('sales.action.add')}
            </Button>
          </Can>
        }
      />

      <PeriodBanner />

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
          placeholder={t('sales.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect className="md:w-44" url="/partners" labelKey="name" params={{ roles: 'customer' }} placeholder={t('sales.field.customerName')} value={draft.customerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, customerId: v }))} />
        <RemoteSelect className="md:w-44" url="/warehouses" labelKey="name" placeholder={t('sales.field.warehouseName')} value={draft.warehouseId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, warehouseId: v }))} />
        <RemoteSelect className="md:w-44" url="/users" labelKey="nickname" placeholder={t('sales.field.ownerName')} value={draft.ownerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, ownerId: v }))} />
        <DictSelect className="md:w-36" dict="biz_doc_status" placeholder={t('sales.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="sales-list"
        onRowClick={(r) => navigate(`/sales/${r.id}`)}
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="sales:delete">
            <Button variant="destructive" size="sm" className="h-11 px-4 md:h-8" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('sales.empty')}
        rowActions={(r) => (
          <>
            <DocActionButtons ns="sales" actions={r.actions} onRun={(a) => run(r, a)} disabled={act.isPending} variant="icon" />
            <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('sales.action.view')} onClick={() => navigate(`/sales/${r.id}`)}>
              <Eye aria-hidden="true" />
            </Button>
            <Can perm="sales:edit">
              {/* 只有草稿/已驳回能改（后端判定，见 View.editable）：其余状态走对应动作 */}
              <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} disabled={!r.editable} onClick={() => openForm(r.id)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="sales:delete">
              <Button
                variant="ghost"
                size="icon"
                className="h-11 w-11 text-destructive md:h-9 md:w-9"
                aria-label={t('common.delete')}
                disabled={!r.editable}
                onClick={() => onDelete([r.id])}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <SalesFormDialog open={formOpen} onOpenChange={setFormOpen} editingId={editingId} />
    </PageContainer>
  )
}
