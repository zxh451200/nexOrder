import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import type { PageQuery } from '@/framework/request/types'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { useCostAdjustList, useDeleteCostAdjusts, type CostAdjust } from './api'

export default function CostAdjustPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PageQuery>({})
  const [filters, setFilters] = useState<PageQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState<string[]>([])
  const { data, isLoading } = useCostAdjustList({ ...filters, page, pageSize })
  const remove = useDeleteCostAdjusts()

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

  const columns: Column<CostAdjust>[] = [
    { key: 'code', title: t('stock.field.code'), mobile: 'title' },
    { key: 'docDate', title: t('stock.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'warehouseName', title: t('stock.field.warehouse'), render: (r) => r.warehouseName || '-' },
    { key: 'reason', title: t('stock.costAdjust.reason'), mobile: 'hidden', render: (r) => r.reason || '-' },
    { key: 'totalAdjustCent', title: t('stock.costAdjust.total'), align: 'end', render: (r) => <span className={r.totalAdjustCent < 0 ? 'num text-destructive' : 'num'}>{moneyText(r.totalAdjustCent, i18n.language)}</span> },
    { key: 'status', title: t('stock.field.status'), render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('stock.costAdjustMenu')}
        description={t('stock.costAdjust.description')}
        actions={
          <Can perm="stock:edit">
            <Button className="h-11 md:h-9" onClick={() => navigate('/stock/cost-adjust/new')}>
              <Plus aria-hidden="true" />
              {t('stock.action.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => { setFilters(draft); setPage(1); setSelected([]) }}
        onReset={() => { setDraft({}); setFilters({}); setPage(1); setSelected([]) }}
      >
        <Input className="md:w-56" value={String(draft.keyword ?? '')} onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))} placeholder={t('stock.costAdjust.searchPlaceholder')} aria-label={t('common.keyword')} />
        <DictSelect className="md:w-36" dict="biz_doc_status" placeholder={t('stock.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
        <RemoteSelect className="md:w-44" url="/warehouses" labelKey="name" placeholder={t('stock.field.warehouse')} value={draft.warehouseId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, warehouseId: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="stock-cost-adjust-list"
        onRowClick={(r) => navigate(`/stock/cost-adjust/${r.id}`)}
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="stock:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        rowActions={(r) => (
          <Can perm="stock:delete">
            <Button variant="ghost" size="icon" className="h-11 w-11 text-destructive md:h-9 md:w-9" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
              <Trash2 aria-hidden="true" />
            </Button>
          </Can>
        )}
        emptyText={t('stock.costAdjust.empty')}
      />
    </PageContainer>
  )
}
