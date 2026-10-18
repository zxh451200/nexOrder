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
import { useDeleteCategorys, useCategoryList, useSortCategorys, type Category, type CategoryQuery } from './api'
import { CategoryFormDialog } from './CategoryFormDialog'

export default function CategoryPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<CategoryQuery>({})
  const [filters, setFilters] = useState<CategoryQuery>({})
  const { data, isLoading } = useCategoryList({ ...filters, page: 1, pageSize: 200 })
  const sort = useSortCategorys()
  // 带筛选时列表只是一部分，整组重排会被服务端以 409 拒绝，所以此时不开放拖动
  const filtered = Object.values(filters).some(Boolean)
  const remove = useDeleteCategorys()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Category | null>(null)

  const openForm = (row: Category | null) => {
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

  const columns: Column<Category>[] = [
    {
      key: 'name',
      title: t('category.field.name'),
      mobile: 'title',
    },
    {
      key: 'kind',
      title: t('category.field.kind'),
      mobile: 'sub',
      render: (r) => <DictTag dict="biz_category_kind" value={r.kind} />,
    },
    {
      key: 'parentId',
      title: t('category.field.parentId'),
      render: (r) => <span className="num text-muted-foreground">{r.parentId || '-'}</span>,
    },
    {
      key: 'status',
      title: t('category.field.status'),
      render: (r) => <DictTag dict="sys_status" value={r.status} />,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('category.menu')}
        description={t('category.description')}
        actions={
          <Can perm="category:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('category.action.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setSelected([])
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setSelected([])
        }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('category.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect className="md:w-36" dict="biz_category_kind" placeholder={t('category.field.kind')} value={draft.kind as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, kind: v }))} />
        <RemoteSelect className="md:w-44" url="/categories" labelKey="name" placeholder={t('category.field.parentId')} value={draft.parentId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, parentId: v }))} />
        <DictSelect className="md:w-36" dict="sys_status" placeholder={t('category.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="category-list"
        pagination={false}
        sortable={filtered ? undefined : { onReorder: (ids) => sort.mutateAsync(ids) }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="category:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('category.empty')}
        rowActions={(r) => (
          <>
            <Can perm="category:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="category:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <CategoryFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
