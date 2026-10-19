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
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDeleteFlows, useFlowList, type Flow, type FlowQuery } from './api'
import { FlowFormDialog } from './FlowFormDialog'

export default function FlowPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<FlowQuery>({})
  const [filters, setFilters] = useState<FlowQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useFlowList({ ...filters, page, pageSize })
  const remove = useDeleteFlows()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Flow | null>(null)

  const openForm = (row: Flow | null) => {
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

  const columns: Column<Flow>[] = [
    {
      key: 'code',
      title: t('flow.field.code'),
      mobile: 'title',
    },
    {
      key: 'name',
      title: t('flow.field.name'),
      mobile: 'sub',
    },
    {
      key: 'docType',
      title: t('flow.field.docType'),
      render: (r) => <DictTag dict="biz_doc_type" value={r.docType} />,
    },
    {
      key: 'mode',
      title: t('flow.field.mode'),
      render: (r) => <DictTag dict="biz_flow_mode" value={r.mode} />,
    },
    {
      key: 'enabled',
      title: t('flow.field.enabled'),
      render: (r) => (r.enabled ? t('common.yes') : t('common.no')),
    },
    {
      key: 'remark',
      title: t('flow.field.remark'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('flow.menu')}
        description={t('flow.description')}
        actions={
          <Can perm="flow:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('flow.action.add')}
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
          placeholder={t('flow.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect className="md:w-36" dict="biz_doc_type" placeholder={t('flow.field.docType')} value={draft.docType as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, docType: v }))} />
        <DictSelect className="md:w-36" dict="biz_flow_mode" placeholder={t('flow.field.mode')} value={draft.mode as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, mode: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="flow-list"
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
          <Can perm="flow:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('flow.empty')}
        rowActions={(r) => (
          <>
            <Can perm="flow:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="flow:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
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
