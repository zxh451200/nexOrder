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
import { useDeleteLocations, useLocationList, type WarehouseLocation, type WarehouseLocationQuery } from './locationApi'
import { LocationFormDialog } from './LocationFormDialog'

export default function LocationPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<WarehouseLocationQuery>({})
  const [filters, setFilters] = useState<WarehouseLocationQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useLocationList({ ...filters, page, pageSize })
  const remove = useDeleteLocations()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<WarehouseLocation | null>(null)

  const openForm = (row: WarehouseLocation | null) => {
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

  const columns: Column<WarehouseLocation>[] = [
    {
      key: 'code',
      title: t('warehouse.locationField.code'),
      mobile: 'title',
    },
    {
      key: 'name',
      title: t('warehouse.locationField.name'),
      mobile: 'sub',
    },
    {
      key: 'warehouseName',
      title: t('warehouse.locationField.warehouseName'),
    },
    {
      key: 'zone',
      title: t('warehouse.locationField.zone'),
    },
    {
      key: 'sort',
      title: t('warehouse.locationField.sort'),
      align: 'end',
      render: (r) => <span className="num text-muted-foreground">{r.sort}</span>,
    },
    {
      key: 'status',
      title: t('warehouse.locationField.status'),
      render: (r) => <DictTag dict="sys_status" value={r.status} />,
    },
    {
      key: 'remark',
      title: t('warehouse.locationField.remark'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-1 text-muted-foreground">{r.remark || '-'}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('warehouse.locationMenu')}
        description={t('warehouse.locationDescription')}
        actions={
          <Can perm="warehouse:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('warehouse.location.action.add')}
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
        <RemoteSelect
          className="md:w-44"
          url="/warehouses"
          labelKey="name"
          placeholder={t('warehouse.locationField.warehouseId')}
          value={draft.warehouseId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, warehouseId: v }))}
        />
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('warehouse.location.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect
          className="md:w-36"
          dict="sys_status"
          placeholder={t('warehouse.locationField.status')}
          value={draft.status as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="warehouse-location-list"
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
        emptyText={t('warehouse.location.empty')}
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

      <LocationFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
