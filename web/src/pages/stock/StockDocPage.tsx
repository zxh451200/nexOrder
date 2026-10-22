import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Plus, Trash2, Upload } from 'lucide-react'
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
import { Badge } from '@/framework/ui/badge'
import { Input } from '@/framework/ui/input'
import { fmtMoney, fmtQty, useDeleteDocs, useDocList, type StockDoc } from './api'
import { StockOpeningImportDialog } from './StockOpeningImportDialog'

function fmtDate(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? `${v}T00:00:00` : v)
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function StockDocPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<Record<string, unknown>>({})
  const [filters, setFilters] = useState<Record<string, unknown>>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useDocList({ ...filters, page, pageSize })
  const remove = useDeleteDocs()
  const [selected, setSelected] = useState<string[]>([])
  const [openingOpen, setOpeningOpen] = useState(false)

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const columns: Column<StockDoc>[] = [
    { key: 'code', title: t('stock.field.code'), mobile: 'title' },
    {
      key: 'docType',
      title: t('stock.field.docType'),
      mobile: 'sub',
      render: (r) => <DictTag dict="biz_stock_doc_type" value={r.docType} />,
    },
    {
      key: 'docDate',
      title: t('stock.field.docDate'),
      render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span>,
    },
    {
      key: 'warehouseId',
      title: t('stock.field.warehouse'),
      mobile: 'hidden',
      render: (r) => (
        <span className="line-clamp-1">
          {r.warehouseName || '-'}
          {r.targetWarehouseName ? (
            <span className="text-muted-foreground">
              {' '}&rarr; {r.targetWarehouseName}
            </span>
          ) : null}
        </span>
      ),
    },
    {
      key: 'totalQtyMilli',
      title: t('stock.field.totalQty'),
      align: 'end',
      mobile: 'hidden',
      render: (r) => <span className="num">{fmtQty(r.totalQtyMilli)}</span>,
    },
    {
      key: 'totalAmountCent',
      title: t('stock.field.totalAmount'),
      align: 'end',
      mobile: 'hidden',
      render: (r) => <span className="num">{fmtMoney(r.totalAmountCent)}</span>,
    },
    {
      key: 'status',
      title: t('stock.field.status'),
      render: (r) => (
        <div className="flex flex-wrap items-center gap-1">
          <DictTag dict="biz_doc_status" value={r.status} />
          {r.estimated ? <Badge variant="warning">{t('stock.estimatedTag')}</Badge> : null}
        </div>
      ),
    },
    {
      key: 'originDocType',
      title: t('stock.field.origin'),
      mobile: 'hidden',
      render: (r) => (r.originDocType ? <span className="text-muted-foreground">{r.originDocType}</span> : '-'),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('stock.docMenu')}
        description={t('stock.docDescription')}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Can perm="stock:edit">
              <Button variant="outline" onClick={() => setOpeningOpen(true)}>
                <Upload aria-hidden="true" />
                {t('stock.openingImport.button')}
              </Button>
            </Can>
            <Can perm="stock:edit">
              <Button onClick={() => navigate('/stock/new')}>
                <Plus aria-hidden="true" />
                {t('stock.action.add')}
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
          value={String(draft.keyword ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('stock.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect
          className="md:w-40"
          dict="biz_stock_doc_type"
          placeholder={t('stock.field.docType')}
          value={draft.docType as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, docType: v }))}
        />
        <DictSelect
          className="md:w-36"
          dict="biz_doc_status"
          placeholder={t('stock.field.status')}
          value={draft.status as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
        <RemoteSelect
          className="md:w-44"
          url="/warehouses"
          labelKey="name"
          placeholder={t('stock.field.warehouse')}
          value={draft.warehouseId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, warehouseId: v }))}
        />
        <Input
          className="md:w-40"
          type="date"
          aria-label={t('stock.field.from')}
          value={String(draft.from ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, from: e.target.value }))}
        />
        <Input
          className="md:w-40"
          type="date"
          aria-label={t('stock.field.to')}
          value={String(draft.to ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, to: e.target.value }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="stock-doc-list"
        onRowClick={(r) => navigate(`/stock/${r.id}`)}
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
          <Can perm="stock:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('stock.empty')}
      />
          <StockOpeningImportDialog open={openingOpen} onOpenChange={setOpeningOpen} />
</PageContainer>
  )
}
