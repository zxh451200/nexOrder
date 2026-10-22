import { useState } from 'react'
import { Link2, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText } from '@/pages/_shared/money'
import { useInvoice, useIssueInvoice, useRemoveLink, type InvoiceAdjust, type InvoiceLink } from './api'
import { LinkDocDialog } from './LinkDocDialog'

/**
 * 发票详情：表头 + 勾稽单据 + 暂估成本调整明细。
 *
 * 「已开票 / 暂估」读的是被勾单据的当前状态（后端 join 回查），
 * 「本次调整」读勾稽行上的 adjust_cent；页面不再做任何金额推算。
 */
export function InvoiceDetailDialog({ id, onOpenChange }: { id: string | null; onOpenChange: (open: boolean) => void }) {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const { data: detail } = useInvoice(id ?? undefined)
  const remove = useRemoveLink()
  const issue = useIssueInvoice()
  const [linkOpen, setLinkOpen] = useState(false)

  const onRemove = async (link: InvoiceLink) => {
    if (!detail) return
    if (!(await confirm({ destructive: true, description: t('invoice.link.removeConfirm', { code: link.docCode }) }))) return
    try {
      await remove.mutateAsync({ id: detail.id, linkId: link.id })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const canIssue = detail?.direction === 'output' && detail.status === 'approved' && detail.issueStatus !== 'issued'

  const onIssue = async () => {
    if (!detail) return
    try {
      await issue.mutateAsync(detail.id)
      toast.success(t('invoice.issueSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('invoice.issueFailed'))
    }
  }

  const linkColumns: Column<InvoiceLink>[] = [
    { key: 'docCode', title: t('invoice.link.docCode'), mobile: 'title', render: (r) => <span className="num font-medium">{r.docCode}</span> },
    { key: 'docType', title: t('invoice.link.docType'), mobile: 'sub', render: (r) => <DictTag dict="biz_stock_doc_type" value={r.docType} /> },
    { key: 'docDate', title: t('invoice.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language) || '-'}</span> },
    { key: 'amountCent', title: t('invoice.link.amount'), align: 'end', render: (r) => <span className="num font-medium">{moneyText(r.amountCent, i18n.language)}</span> },
    {
      key: 'estimated',
      title: t('invoice.link.estimated'),
      align: 'center',
      mobile: 'hidden',
      render: (r) => (r.estimated ? <span className="text-foreground">{t('common.yes')}</span> : <span className="text-muted-foreground">{t('common.no')}</span>),
    },
    { key: 'invoicedCent', title: t('invoice.link.invoiced'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.invoicedCent ?? 0, i18n.language)}</span> },
    { key: 'adjustCent', title: t('invoice.link.adjust'), align: 'end', render: (r) => <span className="num">{moneyText(r.adjustCent, i18n.language)}</span> },
    { key: 'cogsCent', title: t('invoice.link.cogs'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.cogsCent, i18n.language)}</span> },
  ]

  const adjustColumns: Column<InvoiceAdjust>[] = [
    { key: 'goodsName', title: t('invoice.link.goods'), mobile: 'title', render: (r) => r.goodsName || r.goodsId },
    { key: 'warehouseName', title: t('invoice.link.warehouse'), mobile: 'sub', render: (r) => r.warehouseName || '-' },
    { key: 'batchNo', title: t('invoice.link.batch'), mobile: 'hidden', render: (r) => r.batchNo || '-' },
    { key: 'amountCent', title: t('invoice.link.adjust'), align: 'end', render: (r) => <span className="num">{moneyText(r.amountCent, i18n.language)}</span> },
    { key: 'cogsCent', title: t('invoice.link.cogs'), align: 'end', render: (r) => <span className="num">{moneyText(r.cogsCent, i18n.language)}</span> },
  ]

  return (
    <ResponsiveDialog
      open={!!id}
      onOpenChange={onOpenChange}
      size="xl"
      title={t('invoice.detail.title')}
      footer={<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>}
    >
      {detail ? (
        <div className="flex flex-col gap-4">
          <dl className="grid grid-cols-2 gap-2 text-sm md:grid-cols-3">
            <Detail label={t('invoice.field.code')} value={detail.code} />
            <Detail label={t('invoice.field.invoiceNo')} value={detail.invoiceNo || '-'} />
            <Detail label={t('invoice.field.direction')} value={<DictTag dict="biz_invoice_direction" value={detail.direction} />} />
            <Detail label={t('invoice.field.partnerName')} value={detail.partnerName} />
            <Detail label={t('invoice.field.docDate')} value={fmtDate(detail.docDate, i18n.language)} />
            <Detail label={t('invoice.field.status')} value={<DictTag dict="biz_doc_status" value={detail.status} />} />
            <Detail label={t('invoice.field.amountCent')} value={moneyText(detail.amountCent, i18n.language)} />
            <Detail label={t('invoice.field.taxCent')} value={moneyText(detail.taxCent, i18n.language)} />
            <Detail label={t('invoice.field.linkedCent')} value={moneyText(detail.linkedCent, i18n.language)} />
            <Detail label={t('invoice.field.period')} value={detail.period} />
            <Detail label={t('invoice.field.ownerName')} value={detail.ownerName || '-'} />
            <Detail label={t('invoice.field.remark')} value={detail.remark || '-'} />
            {detail.direction === 'output' ? (
              <>
                <Detail label={t('invoice.field.issueStatus')} value={detail.issueStatus === 'issued' ? t('invoice.issueStatus.issued') : detail.issueStatus || '-'} />
                <Detail label={t('invoice.field.issuedNo')} value={detail.issuedNo || '-'} />
              </>
            ) : null}
          </dl>
          {detail.issueMessage ? <p className="text-xs text-muted-foreground">{detail.issueMessage}</p> : null}
          {canIssue ? (
            <Can perm="invoice:issue">
              <Button type="button" className="h-11 self-start md:h-9" onClick={onIssue} disabled={issue.isPending}>
                {t('invoice.issue')}
              </Button>
            </Can>
          ) : null}

          <section>
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-semibold text-foreground">{t('invoice.detail.links')}</h3>
              {detail.editable ? (
                <Can perm="invoice:link">
                  <Button variant="outline" size="sm" className="h-11 px-4 md:h-9" onClick={() => setLinkOpen(true)}>
                    <Link2 aria-hidden="true" />
                    {t('invoice.link.add')}
                  </Button>
                </Can>
              ) : null}
            </div>
            <DataTable
              columns={linkColumns}
              data={detail.links ?? []}
              rowKey="id"
              pagination={false}
              emptyText={t('invoice.link.empty')}
              rowActions={detail.editable ? (r) => (
                <Can perm="invoice:link">
                  <Button
                    variant="ghost"
                    size="icon"
                    className="h-11 w-11 text-destructive md:h-9 md:w-9"
                    aria-label={t('invoice.link.remove')}
                    onClick={() => onRemove(r)}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </Can>
              ) : undefined}
            />
          </section>

          <section>
            <h3 className="mb-2 text-sm font-semibold text-foreground">{t('invoice.detail.adjustments')}</h3>
            <DataTable
              columns={adjustColumns}
              data={detail.adjustments ?? []}
              rowKey="id"
              pagination={false}
              emptyText={t('invoice.detail.adjustmentsEmpty')}
            />
          </section>

          <LinkDocDialog open={linkOpen} onOpenChange={setLinkOpen} invoice={detail} />
        </div>
      ) : (
        <p className="py-6 text-sm text-muted-foreground">{t('invoice.detail.loadFailed')}</p>
      )}
    </ResponsiveDialog>
  )
}

function Detail({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="truncate text-sm text-foreground">{value || '-'}</dd>
    </div>
  )
}
