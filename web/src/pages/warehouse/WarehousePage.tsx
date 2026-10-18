import { useState } from 'react'
import { Pencil, Plus, Trash2 } from 'lucide-react'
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
import { useDeleteWarehouses, useWarehouseList, type Warehouse, type WarehouseQuery } from './api'
import { WarehouseFormDialog } from './WarehouseFormDialog'

export default function WarehousePage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<WarehouseQuery>({})
  const [filters, setFilters] = useState<WarehouseQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useWarehouseList({ ...filters, page, pageSize })
  const remove = useDeleteWarehouses()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Warehouse | null>(null)

  const openForm = (row: Warehouse | null) => {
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

  const columns: Column<Warehouse>[] = [
    {
      key: 'code',
      title: t('warehouse.field.code'),
      mobile: 'title',
    },
    {
      key: 'name',
      title: t('warehouse.field.name'),
      mobile: 'sub',
    },
    {
      key: 'managerId',
      title: t('warehouse.field.managerId'),
      render: (r) => <span className="num text-muted-foreground">{r.managerId || '-'}</span>,
    },
    {
      key: 'address',
      title: t('warehouse.field.address'),
    },
    {
      key: 'status',
      title: t('warehouse.field.status'),
      render: (r) => <DictTag dict="sys_status" value={r.status} />,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('warehouse.menu')}
        description={t('warehouse.description')}
        actions={
          <Can perm="warehouse:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('warehouse.action.add')}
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
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('warehouse.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect className="md:w-44" url="/users" labelKey="nickname" placeholder={t('warehouse.field.managerId')} value={draft.managerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, managerId: v }))} />
        <DictSelect className="md:w-36" dict="sys_status" placeholder={t('warehouse.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="warehouse-list"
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
          <Can perm="warehouse:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('warehouse.empty')}
        rowActions={(r) => (
          <>
            <Can perm="warehouse:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="warehouse:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <WarehouseFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
