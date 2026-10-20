import { Printer } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { Can } from '@/framework/auth/Can'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Attachments } from '@/pages/_shared/Attachments'
import { WithdrawButton } from '@/pages/_shared/WithdrawButton'
import { fmtDate } from '@/pages/_shared/doc'
import { qtyText } from '@/pages/_shared/money'
import { useBill } from './api'
import { Amount, DirectionTag } from './ui'
import type { BillItem, Settle } from './types'

/**
 * 账单详情弹窗。
 *
 * 明细行与核销行只有 GET /finance/bills/:id 才返回，列表行不带，
 * 所以这里按 id 现取；期间、余额、已核销额全部读后端字段，页面不做减法。
 */
export function BillDetailDialog({ id, onOpenChange }: { id: string | null; onOpenChange: (open: boolean) => void }) {
  const { t, i18n } = useTranslation()
  const { data: detail } = useBill(id ?? undefined)
  const navigate = useNavigate()

  const itemColumns: Column<BillItem>[] = [
    { key: 'lineNo', title: t('finance.field.lineNo'), width: 56, align: 'end' },
    { key: 'uom', title: t('finance.field.uom'), mobile: 'hidden' },
    { key: 'qtyMilli', title: t('finance.field.qtyMilli'), align: 'end', render: (r) => <span className="num">{qtyText(r.qtyMilli)}</span> },
    { key: 'amountCent', title: t('finance.field.amountCent'), align: 'end', render: (r) => <Amount cent={r.amountCent} /> },
    { key: 'discountCent', title: t('finance.field.discountCent'), align: 'end', mobile: 'hidden', render: (r) => <Amount cent={r.discountCent} /> },
    { key: 'taxCent', title: t('finance.field.taxCent'), align: 'end', mobile: 'hidden', render: (r) => <Amount cent={r.taxCent} /> },
    { key: 'totalCent', title: t('finance.field.totalCent'), align: 'end', render: (r) => <Amount cent={r.totalCent} /> },
  ]

  const settleColumns: Column<Settle>[] = [
    { key: 'settleDate', title: t('finance.field.settleDate'), render: (r) => <span className="num">{fmtDate(r.settleDate, i18n.language)}</span> },
    { key: 'settleType', title: t('finance.field.settleType'), render: (r) => <DictTag dict="biz_settle_type" value={r.settleType} /> },
    { key: 'amountCent', title: t('finance.field.amountCent'), align: 'end', render: (r) => <Amount cent={r.amountCent} /> },
    { key: 'remark', title: t('finance.field.remark'), mobile: 'hidden' },
  ]

  return (
    <ResponsiveDialog open={!!id} onOpenChange={onOpenChange} size="lg" title={t('finance.billDetail.title')}
      footer={
        id ? (
          <div className="flex flex-wrap gap-2">
            {detail?.status === 'submitted' ? (
              <WithdrawButton docType="bill" docId={id} code={detail.code} invalidateKey={['finance']} />
            ) : null}
            <Can perm="docprint:list">
              <Button variant="outline" onClick={() => navigate(`/docprint?docType=bill&docId=${id}`)}>
                <Printer aria-hidden="true" />
                {t('common.print')}
              </Button>
            </Can>
          </div>
        ) : null
      }
    >
      {detail ? (
        <div className="flex flex-col gap-4">
          <dl className="grid grid-cols-2 gap-2 text-sm md:grid-cols-3">
            <Detail label={t('finance.field.code')} value={detail.code} />
            <Detail label={t('finance.field.partnerName')} value={detail.partnerName} />
            <Detail label={t('finance.field.direction')} value={<DirectionTag value={detail.direction} />} />
            <Detail label={t('finance.field.status')} value={<DictTag dict="biz_doc_status" value={detail.status} />} />
            <Detail label={t('finance.field.amountCent')} value={<Amount cent={detail.amountCent} />} />
            <Detail label={t('finance.field.balanceCent')} value={<Amount cent={detail.balanceCent} />} />
            <Detail label={t('finance.field.period')} value={detail.period} />
            <Detail label={t('finance.field.currency')} value={detail.currency} />
            <Detail label={t('finance.field.originCode')} value={detail.originCode || '-'} />
          </dl>
          <section>
            <h3 className="mb-2 text-sm font-semibold text-foreground">{t('finance.billDetail.items')}</h3>
            <DataTable columns={itemColumns} data={detail.items ?? []} rowKey="id" pagination={false} emptyText={t('finance.items.empty')} />
          </section>
          <section>
            <h3 className="mb-2 text-sm font-semibold text-foreground">{t('finance.billDetail.settles')}</h3>
            <DataTable columns={settleColumns} data={detail.settles ?? []} rowKey="id" pagination={false} emptyText={t('finance.settleEmpty')} />
          </section>
          <Attachments docType="bill" docId={id ?? ''} />
        </div>
      ) : (
        <p className="py-6 text-sm text-muted-foreground">{t('finance.billDetail.loadFailed')}</p>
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
