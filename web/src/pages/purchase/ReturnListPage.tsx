import { useState } from 'react'
import { Printer, Truck } from 'lucide-react'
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
import { usePurchaseReturnAction, useReturnList, type PurchaseReturn } from './api'

/**
 * 采购退货单全局列表：与销售侧对称——原单详情仍是主要入口，这里回答
 * 「这个月退了哪些、哪些还没审核」，数据范围同样由后端裁剪。
 */
export default function PurchaseReturnPage() {
  const { t, i18n } = useTranslation()
  const [draft, setDraft] = useState<Record<string, unknown>>({})
  const [filters, setFilters] = useState<Record<string, unknown>>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useReturnList({ ...filters, page, pageSize })

  const columns: Column<PurchaseReturn>[] = [
    { key: 'code', title: t('purchase.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code}</span> },
    { key: 'docDate', title: t('purchase.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'supplierName', title: t('purchase.field.supplierName'), render: (r) => r.supplierName || '-' },
    { key: 'warehouseName', title: t('purchase.field.warehouseName'), mobile: 'hidden', render: (r) => r.warehouseName || '-' },
    { key: 'totalQtyMilli', title: t('purchase.field.totalQtyMilli'), align: 'end', render: (r) => <span className="num">{qtyText(r.totalQtyMilli)}</span> },
    { key: 'totalAmountCent', title: t('purchase.field.totalAmountCent'), align: 'end', render: (r) => <span className="num">{moneyText(r.totalAmountCent, i18n.language)}</span> },
    { key: 'reasonCode', title: t(`purchase.field.reason`), mobile: 'hidden', render: (r) => (r.reasonCode ? <DictTag dict="biz_return_reason" value={r.reasonCode} /> : '-') },
    { key: 'status', title: t('purchase.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    {
      key: 'originDocCode', title: t('purchase.returns.origin'), mobile: 'hidden',
      render: (r) => <OriginLink originDocId={r.originDocId} code={r.originDocCode} />,
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('purchase.returnMenu')} description={t('purchase.returnDescription')} />

      <FilterBar
        onSearch={() => { setFilters(draft); setPage(1) }}
        onReset={() => { setDraft({}); setFilters({}); setPage(1) }}
      >
        <Input
          className="md:w-56"
          value={(draft.keyword as string) ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('purchase.searchReturnPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect className="md:w-44" url="/partners" labelKey="name" params={{ roles: 'supplier' }} placeholder={t('purchase.field.supplierName')} value={draft.partnerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, partnerId: v }))} />
        <DictSelect className="md:w-36" dict="biz_doc_status" placeholder={t('purchase.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
        <DateRangePicker className="md:w-64" value={{ from: draft.from as string, to: draft.to as string }} onChange={(v) => setDraft((d) => ({ ...d, from: v.from, to: v.to }))} placeholder={t('purchase.field.docDate')} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="purchase-returns"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        emptyText={t('purchase.returnEmpty')}
        rowActions={(r) => <ReturnActions ret={r} onChanged={() => setFilters({ ...filters })} />}
      />
    </PageContainer>
  )
}

function OriginLink({ originDocId, code }: { originDocId: string; code: string }) {
  const navigate = useNavigate()
  return (
    <Button variant="link" className="h-auto p-0 text-xs" onClick={() => navigate(`/purchase/${originDocId}`)}>
      {code || originDocId}
    </Button>
  )
}

function ReturnActions({ ret, onChanged }: { ret: PurchaseReturn; onChanged: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const action = usePurchaseReturnAction(ret.id)

  const run = async (a: DocAction) => {
    const label = t(`purchase.action.${a}`)
    if (['reject', 'void', 'reverse', 'unapprove'].includes(a)) {
      if (!(await confirm({ title: label, description: t('purchase.confirm.action', { action: label }), destructive: true }))) return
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
      <DocActionButtons ns="purchase" actions={ret.actions} onRun={run} variant="icon" disabled={action.isPending} />
      <Can perm="docprint:list">
        <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.print')} onClick={() => navigate(`/docprint?docType=purchase_return&docId=${ret.id}`)}>
          <Printer aria-hidden="true" />
        </Button>
      </Can>
      <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('purchase.returns.origin')} onClick={() => navigate(`/purchase/${ret.originDocId}`)}>
        <Truck aria-hidden="true" />
      </Button>
    </>
  )
}
