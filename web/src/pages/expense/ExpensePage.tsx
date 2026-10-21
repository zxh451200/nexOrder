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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { useDeleteExpense, useExpenseAction, useExpenseList, type Expense } from './api'
import { ExpenseFormDialog } from './ExpenseFormDialog'

/** Radix 的 SelectItem 不接受空串值，用星号表示「不筛」。 */
const ALL = '*'

interface Filters {
  keyword?: string
  kind?: string
  status?: string
}

/** 费用单 / 其他收入单：登记支出与收入，状态动作与数据范围都由后端决定。 */
export default function ExpensePage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<Filters>({ kind: ALL })
  const [filters, setFilters] = useState<Filters>({ kind: ALL })
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useExpenseList({
    keyword: filters.keyword,
    kind: filters.kind === ALL ? undefined : filters.kind,
    status: filters.status,
    page,
    pageSize,
  })
  const del = useDeleteExpense()
  const act = useExpenseAction()
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<string | null>(null)

  const openForm = (id: string | null) => {
    setEditing(id)
    setFormOpen(true)
  }

  const kindLabel = (kind: string) =>
    kind === 'income' ? t('expense.kind.income') : kind === 'expense' ? t('expense.kind.expense') : kind

  const runAction = async (row: Expense, action: string) => {
    const label = t(`expense.action.${action}`)
    if (!(await confirm({ destructive: action === 'void' || action === 'unapprove', description: t('expense.confirm.action', { action: label }) }))) return
    try {
      await act.mutateAsync({ id: row.id, action })
      toast.success(t('common.operateSuccess'))
    } catch {
      // 状态已变 / 范围外由后端说明
    }
  }

  const columns: Column<Expense>[] = [
    { key: 'code', title: t('expense.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code || '-'}</span> },
    { key: 'kind', title: t('expense.field.kind'), render: (r) => kindLabel(r.kind) },
    { key: 'category', title: t('expense.field.category') },
    { key: 'partnerName', title: t('expense.field.partnerName'), render: (r) => r.partnerName || r.partnerCode || '-' },
    { key: 'docDate', title: t('expense.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'amountCent', title: t('expense.field.amountCent'), align: 'end', render: (r) => <span className="num font-medium">{moneyText(r.amountCent, i18n.language)}</span> },
    { key: 'status', title: t('expense.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'ownerName', title: t('expense.field.ownerName'), render: (r) => r.ownerName || '-' },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('expense.menu')}
        description={t('expense.description')}
        actions={
          <Can perm="expense:edit">
            <Button className="h-11 md:h-9" onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('expense.action.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
        }}
        onReset={() => {
          setDraft({ kind: ALL })
          setFilters({ kind: ALL })
          setPage(1)
        }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('expense.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <Select value={draft.kind ?? ALL} onValueChange={(v) => setDraft((d) => ({ ...d, kind: v }))}>
          <SelectTrigger className="h-11 md:h-9 md:w-36" aria-label={t('expense.field.kind')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL}>{t('expense.kind.all')}</SelectItem>
            <SelectItem value="expense">{t('expense.kind.expense')}</SelectItem>
            <SelectItem value="income">{t('expense.kind.income')}</SelectItem>
          </SelectContent>
        </Select>
        <DictSelect
          className="md:w-36"
          dict="biz_doc_status"
          placeholder={t('expense.field.status')}
          value={draft.status}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="expense-list"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        emptyText={t('expense.empty')}
        rowActions={(r) => (
          <>
            {r.editable ? (
              <Can perm="expense:edit">
                <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => openForm(r.id)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            {r.actions.map((a) => (
              <Can key={a} perm={`expense:${a}`}>
                <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => runAction(r, a)}>
                  {t(`expense.action.${a}`)}
                </Button>
              </Can>
            ))}
            {r.editable ? (
              <Can perm="expense:delete">
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-11 w-11 text-destructive md:h-9 md:w-9"
                  aria-label={t('common.delete')}
                  onClick={async () => {
                    if (await confirm({ destructive: true, description: t('common.deleteConfirm') })) {
                      try {
                        await del.mutateAsync(r.id)
                        toast.success(t('common.operateSuccess'))
                      } catch {
                        // 状态已变 / 范围外由后端说明
                      }
                    }
                  }}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
          </>
        )}
      />

      <ExpenseFormDialog open={formOpen} onOpenChange={setFormOpen} editingId={editing} />
    </PageContainer>
  )
}
