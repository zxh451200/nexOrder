import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Badge } from '@/framework/ui/badge'
import { moneyText } from '@/pages/_shared/money'
import { useVoucher, type VoucherItem } from './api'

export function VoucherDetailDialog({ id, onOpenChange }: { id: string | null; onOpenChange: (open: boolean) => void }) {
  const { t, i18n } = useTranslation()
  const { data } = useVoucher(id ?? undefined)

  const columns: Column<VoucherItem>[] = [
    { key: 'lineNo', title: t('voucher.field.lineNo'), width: 60, mobile: 'hidden' },
    { key: 'summary', title: t('voucher.field.summary'), mobile: 'title' },
    { key: 'accountCode', title: t('voucher.field.accountCode'), mobile: 'sub', render: (r) => <span className="num">{r.accountCode}</span> },
    { key: 'accountName', title: t('voucher.field.accountName'), render: (r) => r.accountName },
    { key: 'debitCent', title: t('voucher.field.debit'), align: 'end', render: (r) => <span className="num">{moneyText(r.debitCent, i18n.language)}</span> },
    { key: 'creditCent', title: t('voucher.field.credit'), align: 'end', render: (r) => <span className="num">{moneyText(r.creditCent, i18n.language)}</span> },
  ]

  return (
    <ResponsiveDialog
      open={!!id}
      onOpenChange={onOpenChange}
      size="xl"
      title={t('voucher.detail.title')}
      footer={<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>}
    >
      {data ? (
        <div className="flex flex-col gap-4">
          <dl className="grid grid-cols-2 gap-2 text-sm md:grid-cols-3">
            <Detail label={t('voucher.field.code')} value={data.code} />
            <Detail label={t('voucher.field.date')} value={data.voucherDate} />
            <Detail label={t('voucher.field.period')} value={data.period} />
            <Detail label={t('voucher.field.source')} value={t(`voucher.source.${data.sourceType}`, { defaultValue: data.sourceType })} />
            <Detail label={t('voucher.field.status')} value={<Badge variant={data.status === 'exported' ? 'success' : 'default'}>{t(`voucher.status.${data.status}`, { defaultValue: data.status })}</Badge>} />
            <Detail label={t('voucher.field.summary')} value={data.summary} />
          </dl>
          <DataTable columns={columns} data={data.items} rowKey="id" pagination={false} emptyText={t('voucher.detail.empty')} />
          <div className="flex flex-wrap justify-end gap-6 text-sm">
            <span>{t('voucher.field.debit')}：<span className="num font-medium">{moneyText(data.totalDebitCent, i18n.language)}</span></span>
            <span>{t('voucher.field.credit')}：<span className="num font-medium">{moneyText(data.totalCreditCent, i18n.language)}</span></span>
          </div>
        </div>
      ) : (
        <p className="py-6 text-sm text-muted-foreground">{t('common.loading')}</p>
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
