import { useState } from 'react'
import { Check, Route, Shuffle, UserPlus, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Can } from '@/framework/auth/Can'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { useTaskList, type FlowTask, type TaskQuery } from './api'
import { DecideDialog } from './DecideDialog'
import { DelegateDialog, type DelegateMode } from './DelegateDialog'
import { DocTypeSelect, DocTypeTag } from './DocTypePicker'
import { TraceDialog, type TraceTarget } from './TraceDialog'

/**
 * 待办列表：默认只看自己的（GET /flow/tasks）。
 * 有 flow:all 权限时才出现「全部待办」切换，切过去走 GET /flow/tasks/all?scope=all。
 *
 * 某一行能不能处理只看后端给的 isCurrent（顺序审批：只有当前节点的待办能裁决），
 * 前端不再判一遍「什么状态可以审批」——那套规则的主人 docflow 在服务层。
 */
export default function TaskPage() {
  const { t, i18n } = useTranslation()
  const [scope, setScope] = useState<'mine' | 'all'>('mine')
  const [draft, setDraft] = useState<TaskQuery>({})
  const [filters, setFilters] = useState<TaskQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useTaskList(scope, { ...filters, page, pageSize })

  const [decideOpen, setDecideOpen] = useState(false)
  const [decideTask, setDecideTask] = useState<FlowTask | null>(null)
  const [decideApprove, setDecideApprove] = useState(true)
  const [delegate, setDelegate] = useState<{ task: FlowTask; mode: DelegateMode } | null>(null)
  const [traceTarget, setTraceTarget] = useState<TraceTarget | null>(null)

  const openDecide = (row: FlowTask, approve: boolean) => {
    setDecideTask(row)
    setDecideApprove(approve)
    setDecideOpen(true)
  }

  const switchScope = (next: 'mine' | 'all') => {
    setScope(next)
    setPage(1)
  }

  const columns: Column<FlowTask>[] = [
    { key: 'docCode', title: t('flow.field.docCode'), mobile: 'title', render: (r) => <span className="num">{r.docCode || '-'}</span> },
    { key: 'docType', title: t('flow.field.docType'), mobile: 'hidden', render: (r) => <DocTypeTag value={r.docType} /> },
    { key: 'nodeName', title: t('flow.field.nodeName'), mobile: 'sub', render: (r) => (
      <span className="flex items-center gap-2">
        <span className="truncate">{r.nodeName || '-'}</span>
        <DictTag dict="biz_flow_mode" value={r.mode} />
      </span>
    ) },
    { key: 'docAmountCent', title: t('flow.field.amount'), align: 'end', mobile: 'normal', render: (r) => <span className="num">{moneyText(r.docAmountCent, i18n.language)}</span> },
    { key: 'approverName', title: t('flow.field.approverName'), mobile: 'hidden' },
    { key: 'status', title: t('flow.field.status'), mobile: 'normal', render: (r) => <DictTag dict="biz_flow_task_status" value={r.status} /> },
    { key: 'createdAt', title: t('flow.field.createdAt'), mobile: 'hidden', render: (r) => <span className="num">{fmtDate(r.createdAt, i18n.language, true)}</span> },
    {
      key: 'isCurrent',
      title: t('flow.field.node'),
      mobile: 'hidden',
      render: (r) => (r.isCurrent ? <span className="text-foreground">{t('flow.todo.current')}</span> : <span className="text-muted-foreground">{t('flow.todo.waiting')}</span>),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('flow.todoMenu')}
        description={t('flow.todoDescription')}
        actions={
          <div className="flex items-center gap-1 rounded-lg border border-border bg-card p-1">
            <Button type="button" size="sm" variant={scope === 'mine' ? 'default' : 'ghost'} className="h-11 px-3 md:h-9" onClick={() => switchScope('mine')}>
              {t('flow.todo.mine')}
            </Button>
            <Can perm="flow:all">
              <Button type="button" size="sm" variant={scope === 'all' ? 'default' : 'ghost'} className="h-11 px-3 md:h-9" onClick={() => switchScope('all')}>
                {t('flow.todo.all')}
              </Button>
            </Can>
          </div>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
        }}
      >
        <DocTypeSelect
          className="md:w-44"
          placeholder={t('flow.field.docType')}
          value={draft.docType as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, docType: v }))}
        />
        <DictSelect
          className="md:w-36"
          dict="biz_flow_task_status"
          placeholder={t('flow.field.status')}
          value={draft.status as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
      </FilterBar>

      {scope === 'all' ? <p className="text-xs text-muted-foreground">{t('flow.todo.allHint')}</p> : null}

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="flow-task-list"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={scope === 'all' ? t('flow.todo.emptyAll') : t('flow.todo.emptyMine')}
        rowActions={(r) => (
          <>
            {r.isCurrent ? (
              <Can perm="flow:approve">
                <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => openDecide(r, true)}>
                  <Check aria-hidden="true" />
                  {t('flow.action.approve')}
                </Button>
                <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 text-destructive md:h-9" onClick={() => openDecide(r, false)}>
                  <X aria-hidden="true" />
                  {t('flow.action.reject')}
                </Button>
              </Can>
            ) : null}
            {r.isCurrent ? (
              <>
                <Can perm="flow:transfer">
                  <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => setDelegate({ task: r, mode: 'transfer' })}>
                    <Shuffle aria-hidden="true" />
                    {t('flow.action.transfer')}
                  </Button>
                </Can>
                <Can perm="flow:add_sign">
                  <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => setDelegate({ task: r, mode: 'addSign' })}>
                    <UserPlus aria-hidden="true" />
                    {t('flow.action.addSign')}
                  </Button>
                </Can>
              </>
            ) : null}
            <Button
              variant="ghost"
              size="icon"
              className="h-11 w-11 md:h-9 md:w-9"
              aria-label={t('flow.action.trace')}
              onClick={() => setTraceTarget({ docType: r.docType, docId: r.docId, code: r.docCode, amountCent: r.docAmountCent })}
            >
              <Route aria-hidden="true" />
            </Button>
          </>
        )}
      />

      <DecideDialog open={decideOpen} onOpenChange={setDecideOpen} task={decideTask} approve={decideApprove} />
      <DelegateDialog open={!!delegate} onOpenChange={(o) => !o && setDelegate(null)} task={delegate?.task ?? null} mode={delegate?.mode ?? 'transfer'} />
      <TraceDialog open={!!traceTarget} onOpenChange={(o) => !o && setTraceTarget(null)} target={traceTarget} />
    </PageContainer>
  )
}
