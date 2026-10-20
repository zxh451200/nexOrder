import { useState } from 'react'
import { Layers, Pencil, Plus, Trash2, Upload } from 'lucide-react'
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
import { qtyText } from '@/pages/_shared/money'
import { useDeleteGoodss, useGoodsList, type Goods, type GoodsQuery } from './api'
import { GoodsFormDialog } from './GoodsFormDialog'
import { GoodsSkuDialog } from './GoodsSkuDialog'
import { GoodsImportDialog } from './GoodsImportDialog'

export default function GoodsPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<GoodsQuery>({})
  const [filters, setFilters] = useState<GoodsQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useGoodsList({ ...filters, page, pageSize })
  const remove = useDeleteGoodss()
  const [importOpen, setImportOpen] = useState(false)
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Goods | null>(null)
  const [skuGoods, setSkuGoods] = useState<Goods | null>(null)

  const openForm = (row: Goods | null) => {
    setEditing(row)
    setFormOpen(true)
  }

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

  const columns: Column<Goods>[] = [
    {
      key: 'code',
      title: t('goods.field.code'),
      mobile: 'title',
    },
    {
      key: 'name',
      title: t('goods.field.name'),
      mobile: 'sub',
    },
    {
      key: 'spec',
      title: t('goods.field.spec'),
    },
    {
      key: 'barCode',
      title: t('goods.field.barCode'),
    },
    {
      key: 'unit',
      title: t('goods.field.unit'),
      render: (r) => <DictTag dict="biz_unit" value={r.unit} />,
    },
    {
      key: 'categoryId',
      title: t('goods.field.categoryId'),
      render: (r) => <span className="num text-muted-foreground">{r.categoryId || '-'}</span>,
    },
    {
      key: 'costMethod',
      title: t('goods.field.costMethod'),
      render: (r) => <DictTag dict="biz_cost_method" value={r.costMethod} />,
    },
    {
      key: 'shelfLifeDays',
      title: t('goods.field.shelfLifeDays'),
    },
    {
      key: 'safetyStockMilli',
      title: t('goods.field.safetyStock'),
      render: (r) => <span className="num">{r.safetyStockMilli ? qtyText(r.safetyStockMilli) : '-'}</span>,
    },
    {
      key: 'status',
      title: t('goods.field.status'),
      render: (r) => <DictTag dict="sys_status" value={r.status} />,
    },
    {
      key: 'remark',
      title: t('goods.field.remark'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span>,
    },
    {
      key: 'image',
      title: t('goods.field.image'),
      render: (r) =>
        r.image[0] ? (
          <img src={r.image[0].url} alt={r.image[0].name} className="size-10 rounded-md border border-border object-cover" />
        ) : (
          <span className="text-muted-foreground">-</span>
        ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('goods.menu')}
        description={t('goods.description')}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Can perm="goods:edit">
              <Button variant="outline" onClick={() => setImportOpen(true)}>
                <Upload aria-hidden="true" />
                {t('goods.import.button')}
              </Button>
            </Can>
            <Can perm="goods:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('goods.action.add')}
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
          placeholder={t('goods.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect className="md:w-36" dict="biz_unit" placeholder={t('goods.field.unit')} value={draft.unit as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, unit: v }))} />
        <RemoteSelect className="md:w-44" url="/categories" labelKey="name" placeholder={t('goods.field.categoryId')} value={draft.categoryId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, categoryId: v }))} />
        <DictSelect className="md:w-36" dict="biz_cost_method" placeholder={t('goods.field.costMethod')} value={draft.costMethod as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, costMethod: v }))} />
        <DictSelect className="md:w-36" dict="sys_status" placeholder={t('goods.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="goods-list"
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
          <Can perm="goods:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('goods.empty')}
        rowActions={(r) => (
          <>
            <Can perm="goods:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
              <Button variant="ghost" size="icon" aria-label={t('goodsSku.title')} onClick={() => setSkuGoods(r)}>
                <Layers aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="goods:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <GoodsFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <GoodsSkuDialog goods={skuGoods} open={!!skuGoods} onOpenChange={(o) => !o && setSkuGoods(null)} />
      <GoodsImportDialog open={importOpen} onOpenChange={setImportOpen} />
    </PageContainer>
  )
}
