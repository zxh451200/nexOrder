import { useState } from 'react'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDeleteFlow, useFlowList, type Flow, type FlowQuery } from './api'
import { DocTypeSelect, DocTypeTag } from './DocTypePicker'
import { FlowFormDialog } from './FlowFormDialog'

/** 流程定义列表：一种单据一条流程，节点在编辑弹窗里维护。 */
export default function FlowPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<FlowQuery>({})
  const [filters, setFilters] = useState<FlowQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useFlowList({ ...filters, page, pageSize })
  const remove = useDeleteFlow()
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Flow | null>(null)

  const openForm = (row: Flow | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const search = () => {
    setFilters(draft)
    setPage(1)
  }

  const reset = () => {
    setDraft({})
    setFilters({})
    setPage(1)
  }

  const onDelete = async (row: Flow) => {
    const ok = await confirm({
      title: t('flow.action.delete'),
      destructive: true,
      description: t('flow.confirm.delete', { name: row.name }),
    })
    if (!ok) return
    try {
      await remove.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch {
      // 后端会挡住「还有 n 条待办在跑，不能删除」，失败原因由 http 拦截器弹出
    }
  }

  const columns: Column<Flow>[] = [
    { key: 'code', title: t('flow.field.code'), mobile: 'title' },
    { key: 'name', title: t('flow.field.name'), mobile: 'sub' },
    { key: 'docType', title: t('flow.field.docType'), mobile: 'hidden', render: (r) => <DocTypeTag value={r.docType} /> },
    {
      key: 'nodeCount',
      title: t('flow.field.nodeCount'),
      width: 90,
      align: 'center',
      render: (r) => (
        <span className="num" title={t('flow.field.nodeCount')}>
          {r.nodeCount}
        </span>
      ),
    },
    {
      key: 'enabled',
      title: t('flow.field.enabled'),
      width: 90,
      align: 'center',
      mobile: 'normal',
      render: (r) => (
        <span className={r.enabled ? 'font-medium text-foreground' : 'text-muted-foreground'}>{r.enabled ? t('common.yes') : t('common.no')}</span>
      ),
    },
    { key: 'remark', title: t('flow.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('flow.defMenu')}
        description={t('flow.defDescription')}
        actions={
          <Can perm="flow:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('flow.action.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar onSearch={search} onReset={reset}>
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('flow.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DocTypeSelect
          className="md:w-44"
          placeholder={t('flow.field.docType')}
          value={draft.docType as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, docType: v }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="flow-def-list"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('flow.empty')}
        rowActions={(r) => (
          <>
            <Can perm="flow:edit">
              <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="flow:delete">
              <Button
                variant="ghost"
                size="icon"
                className="h-11 w-11 text-destructive md:h-9 md:w-9"
                aria-label={t('common.delete')}
                onClick={() => onDelete(r)}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <FlowFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
