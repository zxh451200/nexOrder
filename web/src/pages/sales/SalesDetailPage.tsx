import { useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { ArrowLeft, Pencil, Printer, Undo2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { PeriodBanner } from '@/pages/_shared/PeriodBanner'
import { Attachments } from '@/pages/_shared/Attachments'
import { WithdrawButton } from '@/pages/_shared/WithdrawButton'
import { Button } from '@/framework/ui/button'
import { useSales, useSalesAction, useSalesReturnAction, type DocAction, type SalesItem, type SalesReturn } from './api'
import { SalesFormDialog } from './SalesFormDialog'
import { SalesReturnDialog } from './SalesReturnDialog'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText, priceText, qtyText, rateText } from '@/pages/_shared/money'

function ReturnRow({ ret }: { ret: SalesReturn }) {
  const { t, i18n } = useTranslation()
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
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border p-3">
      <span className="num text-sm font-medium text-foreground">{ret.code}</span>
      <span className="text-xs text-muted-foreground">{fmtDate(ret.docDate, i18n.language)}</span>
      <DictTag dict="biz_doc_status" value={ret.status} />
      {ret.reasonCode ? <DictTag dict="biz_return_reason" value={ret.reasonCode} /> : null}
      <span className="text-xs text-muted-foreground">{ret.reason || '-'}</span>
      <span className="num text-sm text-foreground">
        {qtyText(ret.totalQtyMilli)} · {moneyText(ret.totalAmountCent, i18n.language)}
      </span>
      {/* 仓库与商品名都取后端 enrich 的结果，不显示裸 ID */}
      <span className="text-xs text-muted-foreground">{ret.warehouseName || '-'}</span>
      <span className="text-xs text-muted-foreground">
        {(ret.items ?? []).map((it) => it.goodsName || it.goodsCode).filter(Boolean).join('，')}
      </span>
      <Can perm="docprint:list">
        <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.print')} onClick={() => navigate(`/docprint?docType=sales_return&docId=${ret.id}`)}>
          <Printer aria-hidden="true" />
        </Button>
      </Can>
      <DocActionButtons ns="sales" actions={ret.actions} onRun={run} variant="icon" disabled={action.isPending} />
    </li>
  )
}

function Field({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className="text-sm text-foreground">{value ?? '-'}</span>
    </div>
  )
}

export default function SalesDetailPage() {
  const { id = '' } = useParams()
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const { data: doc, isLoading, error } = useSales(id)
  const action = useSalesAction()
  const [editing, setEditing] = useState(false)
  const [returning, setReturning] = useState(false)

  const run = async (a: DocAction) => {
    const label = t(`sales.action.${a}`)
    if (!(await confirm({ title: label, description: t('sales.confirm.action', { action: label }) }))) return
    try {
      await action.mutateAsync({ id, action: a })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      // 409 状态被别人改过 / 403 期间已结账 / 429 点太快，都原样把原因报出来
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  if (isLoading) {
    return (
      <PageContainer>
        <p role="status" className="py-6 text-sm text-muted-foreground">
          {t('common.loading')}
        </p>
      </PageContainer>
    )
  }
  if (error || !doc) {
    return (
      <PageContainer>
        <PageHeader title={t('sales.menu')} description={t('sales.detail.loadFailed')} actions={<BackButton onBack={() => navigate('/sales')} />} />
      </PageContainer>
    )
  }

  const columns: Column<SalesItem>[] = [
    { key: 'lineNo', title: t('sales.field.lineNo'), width: 56, render: (r) => <span className="num">{r.lineNo}</span> },
    { key: 'goodsName', title: t('sales.items.goods'), mobile: 'title', render: (r) => <span>{r.goodsName || r.goodsCode || '-'}</span> },
    { key: 'skuSpec', title: t('sales.field.sku'), mobile: 'hidden', render: (r) => <span className="text-xs text-muted-foreground">{[r.skuCode, r.skuSpec].filter(Boolean).join(' / ') || '-'}</span> },
    { key: 'goodsCode', title: t('sales.field.goodsCode'), mobile: 'hidden', render: (r) => <span className="num">{r.goodsCode}</span> },
    { key: 'uom', title: t('sales.field.uom'), mobile: 'hidden', render: (r) => r.uom || '-' },
    { key: 'qtyMilli', title: t('sales.field.qtyMilli'), align: 'end', render: (r) => <span className="num">{qtyText(r.qtyMilli)}</span> },
    { key: 'unitPriceMicro', title: t('sales.field.unitPriceMicro'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{priceText(r.unitPriceMicro)}</span> },
    { key: 'amountCent', title: t('sales.field.amountCent'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.amountCent, i18n.language)}</span> },
    { key: 'discountCent', title: t('sales.field.discountCent'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.discountCent, i18n.language)}</span> },
    { key: 'taxRateMicro', title: t('sales.field.taxRateMicro'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{rateText(r.taxRateMicro)}%</span> },
    { key: 'taxCent', title: t('sales.field.taxCent'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.taxCent, i18n.language)}</span> },
    { key: 'totalCent', title: t('sales.field.totalCent'), align: 'end', render: (r) => <span className="num font-medium">{moneyText(r.totalCent, i18n.language)}</span> },
    {
      key: 'returnedMilli',
      title: t('sales.field.returnedMilli'),
      align: 'end',
      mobile: 'sub',
      render: (r) => (
        <span className={r.returnedMilli ? 'num text-destructive' : 'num'}>
          {qtyText(r.returnedMilli)} / {qtyText(r.remainingQtyMilli)}
        </span>
      ),
    },
    { key: 'deliveredMilli', title: t('sales.field.deliveredMilli'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{qtyText(r.deliveredMilli)}</span> },
  ]

  return (
    <PageContainer>
      <PeriodBanner docDate={doc.docDate} />
      <PageHeader
        title={`${t('sales.detail.title')} ${doc.code}`}
        description={doc.customerName || doc.remark || ''}
        actions={
          <div className="flex flex-wrap items-center justify-end gap-2">
            <BackButton onBack={() => navigate('/sales')} />
            <Can perm="docprint:list">
              <Button variant="outline" onClick={() => navigate(`/docprint?docType=sales_order&docId=${doc.id}`)}>
                <Printer aria-hidden="true" />
                {t('common.print')}
              </Button>
            </Can>
            <Can perm="sales:edit">
              <Button variant="outline" disabled={!doc.editable} onClick={() => setEditing(true)}>
                <Pencil aria-hidden="true" />
                {t('common.edit')}
              </Button>
            </Can>
            <Can perm="sales:return">
              <Button variant="outline" disabled={!doc.returnable} onClick={() => setReturning(true)}>
                <Undo2 aria-hidden="true" />
                {t('sales.action.return')}
              </Button>
            </Can>
            {/* 可用动作与权限都由后端/Can 决定，见 _shared/DocActionButtons */}
            <DocActionButtons ns="sales" actions={doc.actions} onRun={run} disabled={action.isPending} />
            {doc.status === 'submitted' ? (
              <WithdrawButton docType="sales_order" docId={doc.id} code={doc.code} invalidateKey={['sales']} />
            ) : null}
          </div>
        }
      />

      <section className="grid grid-cols-2 gap-3 rounded-lg border border-border p-3 md:grid-cols-4">
        <Field label={t('sales.field.status')} value={<DictTag dict="biz_doc_status" value={doc.status} />} />
        <Field label={t('sales.field.docDate')} value={<span className="num">{fmtDate(doc.docDate, i18n.language)}</span>} />
        <Field label={t('sales.field.period')} value={doc.period} />
        <Field label={t('sales.field.ownerName')} value={doc.ownerName || '-'} />
        <Field label={t('sales.field.customerName')} value={doc.customerName || doc.customerCode || '-'} />
        <Field label={t('sales.field.warehouseName')} value={doc.warehouseName || '-'} />
        <Field label={t('sales.field.totalQtyMilli')} value={qtyText(doc.totalQtyMilli)} />
        <Field label={t('sales.field.totalAmountCent')} value={<span className="num">{moneyText(doc.totalAmountCent, i18n.language)}</span>} />
        <Field label={t('sales.field.discountCent')} value={<span className="num">{moneyText(doc.discountCent, i18n.language)}</span>} />
        <Field label={t('sales.field.taxCent')} value={<span className="num">{moneyText(doc.taxCent, i18n.language)}</span>} />
        <Field label={t('sales.field.settledCent')} value={<span className="num">{moneyText(doc.settledCent, i18n.language)}</span>} />
        <Field label={t('sales.field.remark')} value={doc.remark || '-'} />
      </section>

      <DataTable
        columns={columns}
        data={doc.items ?? []}
        rowKey="id"
        pagination={false}
        emptyText={t('sales.items.empty')}
        className="md:[&_td]:align-top"
      />

      {(doc.returns ?? []).length > 0 ? (
        <section className="flex flex-col gap-2">
          <h2 className="border-b border-border pb-2 text-sm font-semibold text-foreground">{t('sales.returns.title')}</h2>
          <ul className="flex flex-col gap-2">
            {(doc.returns ?? []).map((r) => <ReturnRow key={r.id} ret={r} />)}
          </ul>
        </section>
      ) : null}

      <SalesFormDialog open={editing} onOpenChange={setEditing} editingId={editing ? doc.id : null} />
      <SalesReturnDialog open={returning} onOpenChange={setReturning} doc={doc} />
      <Attachments docType="sales" docId={doc.id} />
    </PageContainer>
  )
}

function BackButton({ onBack }: { onBack: () => void }) {
  const { t } = useTranslation()
  return (
    <Button variant="outline" onClick={onBack}>
      <ArrowLeft aria-hidden="true" />
      {t('sales.detail.back')}
    </Button>
  )
}
