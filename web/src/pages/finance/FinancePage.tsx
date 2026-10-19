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
import { useDeleteFinances, useFinanceList, type Finance, type FinanceQuery } from './api'
import { FinanceFormDialog } from './FinanceFormDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function FinancePage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<FinanceQuery>({})
  const [filters, setFilters] = useState<FinanceQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useFinanceList({ ...filters, page, pageSize })
  const remove = useDeleteFinances()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Finance | null>(null)

  const openForm = (row: Finance | null) => {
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

  const columns: Column<Finance>[] = [
    {
      key: 'code',
      title: t('finance.field.code'),
      mobile: 'title',
    },
    {
      key: 'partnerId',
      title: t('finance.field.partnerId'),
      render: (r) => <span className="num text-muted-foreground">{r.partnerId || '-'}</span>,
    },
    {
      key: 'direction',
      title: t('finance.field.direction'),
      mobile: 'sub',
      render: (r) => <DictTag dict="biz_finance_direction" value={r.direction} />,
    },
    {
      key: 'billDate',
      title: t('finance.field.billDate'),
      render: (r) => <span className="num">{fmt(r.billDate, i18n.language, false)}</span>,
    },
    {
      key: 'dueDate',
      title: t('finance.field.dueDate'),
      render: (r) => <span className="num">{fmt(r.dueDate, i18n.language, false)}</span>,
    },
    {
      key: 'ownerId',
      title: t('finance.field.ownerId'),
      render: (r) => <span className="num text-muted-foreground">{r.ownerId || '-'}</span>,
    },
    {
      key: 'status',
      title: t('finance.field.status'),
      render: (r) => <DictTag dict="biz_doc_status" value={r.status} />,
    },
    {
      key: 'remark',
      title: t('finance.field.remark'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('finance.menu')}
        description={t('finance.description')}
        actions={
          <Can perm="finance:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('finance.action.add')}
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
          placeholder={t('finance.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect className="md:w-44" url="/partners" labelKey="name" placeholder={t('finance.field.partnerId')} value={draft.partnerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, partnerId: v }))} />
        <DictSelect className="md:w-36" dict="biz_finance_direction" placeholder={t('finance.field.direction')} value={draft.direction as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, direction: v }))} />
        <RemoteSelect className="md:w-44" url="/users" labelKey="nickname" placeholder={t('finance.field.ownerId')} value={draft.ownerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, ownerId: v }))} />
        <DictSelect className="md:w-36" dict="biz_doc_status" placeholder={t('finance.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="finance-list"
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
          <Can perm="finance:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('finance.empty')}
        rowActions={(r) => (
          <>
            <Can perm="finance:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="finance:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <FinanceFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
