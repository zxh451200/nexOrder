import { useState } from 'react'
import { Printer, ShoppingCart } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DateRangePicker } from '@/framework/components/DateRangePicker'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import { fmtDate, type DocAction } from '@/pages/_shared/doc'
import { qtyText, moneyText } from '@/pages/_shared/money'
import { useReturnList, useSalesReturnAction, type SalesReturn } from './api'

/**
 * 销售退货单全局列表。
 *
 * 退货单的「主入口」仍然是原销售单详情（它带着原单行的可退数量），
 * 但「这个月退了哪些、哪些还没审核」需要一个全局视图，否则只能一单一单翻。
 * 数据范围（业务员只看自己的单）由后端 scopedDocs 裁剪，前端不做过滤。
 */
export default function SalesReturnPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<Record<string, unknown>>({})
  const [filters, setFilters] = useState<Record<string, unknown>>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useReturnList({ ...filters, page, pageSize })

  const columns: Column<SalesReturn>[] = [
    { key: 'code', title: t('sales.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code}</span> },
    { key: 'docDate', title: t('sales.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'customerName', title: t('sales.field.customerName'), render: (r) => r.customerName || '-' },
    { key: 'warehouseName', title: t('sales.field.warehouseName'), mobile: 'hidden', render: (r) => r.warehouseName || '-' },
    { key: 'totalQtyMilli', title: t('sales.field.totalQtyMilli'), align: 'end', render: (r) => <span className="num">{qtyText(r.totalQtyMilli)}</span> },
    { key: 'totalAmountCent', title: t('sales.field.totalAmountCent'), align: 'end', render: (r) => <span className="num">{moneyText(r.totalAmountCent, i18n.language)}</span> },
    { key: 'reasonCode', title: t(`sales.field.reason`), mobile: 'hidden', render: (r) => (r.reasonCode ? <DictTag dict="biz_return_reason" value={r.reasonCode} /> : '-') },
    { key: 'status', title: t('sales.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    {
      key: 'originDocCode', title: t('sales.returns.origin'), mobile: 'hidden',
      render: (r) => (
        <Button variant="link" className="h-auto p-0 text-xs" onClick={() => navigate(`/sales/${r.originDocId}`)}>
          {r.originDocCode || r.originDocId}
        </Button>
      ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('sales.returnMenu')} description={t('sales.returnDescription')} />

      <FilterBar
        onSearch={() => { setFilters(draft); setPage(1) }}
        onReset={() => { setDraft({}); setFilters({}); setPage(1) }}
      >
        <Input
          className="md:w-56"
          value={(draft.keyword as string) ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('sales.searchReturnPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect className="md:w-44" url="/partners" labelKey="name" params={{ roles: 'customer' }} placeholder={t('sales.field.customerName')} value={draft.partnerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, partnerId: v }))} />
        <DictSelect className="md:w-36" dict="biz_doc_status" placeholder={t('sales.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
        <DateRangePicker className="md:w-64" value={{ from: draft.from as string, to: draft.to as string }} onChange={(v) => setDraft((d) => ({ ...d, from: v.from, to: v.to }))} placeholder={t('sales.field.docDate')} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="sales-returns"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        emptyText={t('sales.returnEmpty')}
        rowActions={(r) => <ReturnActions ret={r} onChanged={() => setFilters({ ...filters })} />}
      />
    </PageContainer>
  )
}

/** 一行的动作：审核链按钮（后端给的动作）+ 打印 + 去原单。 */
function ReturnActions({ ret, onChanged }: { ret: SalesReturn; onChanged: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const action = useSalesReturnAction(ret.id)

  const run = async (a: DocAction) => {
    const label = t(`sales.action.${a}`)
    if (['reject', 'void', 'reverse', 'unapprove'].includes(a)) {
      if (!(await confirm({ title: label, description: t('sales.confirm.action', { action: label }), destructive: true }))) return
    }
    try {
      await action.mutateAsync(a)
      onChanged()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  return (
    <>
      <DocActionButtons ns="sales" actions={ret.actions} onRun={run} variant="icon" disabled={action.isPending} />
      <Can perm="docprint:list">
        <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.print')} onClick={() => navigate(`/docprint?docType=sales_return&docId=${ret.id}`)}>
          <Printer aria-hidden="true" />
        </Button>
      </Can>
      <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('sales.returns.origin')} onClick={() => navigate(`/sales/${ret.originDocId}`)}>
        <ShoppingCart aria-hidden="true" />
      </Button>
    </>
  )
}
