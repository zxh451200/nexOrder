import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DateRangePicker } from '@/framework/components/DateRangePicker'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { fmtDate } from '@/pages/_shared/doc'
import { useStatement } from './settleApi'
import { Amount, FamilyPicker, SummaryBox, SummaryGrid } from './ui'
import type { StatementRow } from './types'

/**
 * 往来对账单：期初 + 期间发生 = 期末，另外单列「未核销余额」。
 *
 * 两个余额不是一回事：期末余额是往来总额（含已核销），未核销余额只算还没勾对的账单余额。
 * 后端在 statementBills / unsettledByPartner 两处分别算，前端只展示，不做加减。
 * 往来单位是必选项：对账单按单位出，没选就不知道该给谁对账。
 */
export default function StatementPage() {
  const { t, i18n } = useTranslation()
  const [family, setFamily] = useState('recv')
  const [partnerId, setPartnerId] = useState('')
  const [range, setRange] = useState<{ from?: string; to?: string }>({})
  const { data, isLoading } = useStatement(
    { family, from: range.from, to: range.to } as never,
    partnerId,
  )

  const columns: Column<StatementRow>[] = [
    { key: 'docDate', title: t('finance.field.docDate'), mobile: 'title', render: (r) => <span className="num font-medium">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'kind', title: t('finance.statement.kind'), mobile: 'sub', render: (r) => t(`finance.statement.kindName.${r.kind}`, { defaultValue: r.kind }) },
    { key: 'code', title: t('finance.field.code'), render: (r) => <span className="num">{r.code}</span> },
    { key: 'subject', title: t('finance.statement.subject'), render: (r) => r.subject },
    { key: 'inCent', title: t('finance.statement.in'), align: 'end', mobile: 'hidden', render: (r) => (r.inCent ? <Amount cent={r.inCent} /> : '-') },
    { key: 'outCent', title: t('finance.statement.out'), align: 'end', mobile: 'hidden', render: (r) => (r.outCent ? <Amount cent={r.outCent} /> : '-') },
    { key: 'balanceCent', title: t('finance.statement.balance'), align: 'end', render: (r) => <Amount cent={r.balanceCent} className="font-semibold" /> },
    { key: 'remark', title: t('finance.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('finance.statementMenu')} description={t('finance.statementDescription')} />

      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <RemoteSelect className="w-full md:w-56" url="/partners" labelKey="name" placeholder={t('finance.statement.pickPartner')} value={partnerId || undefined} onChange={(v) => setPartnerId(String(v ?? ''))} />
          <FamilyPicker value={family} onChange={setFamily} />
          <DateRangePicker className="md:w-64" value={{ from: range.from, to: range.to }} onChange={(v) => setRange({ from: v.from, to: v.to })} placeholder={t('finance.field.docDate')} />
        </div>
      </div>

      {!partnerId ? (
        <p className="rounded-lg border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          {t('finance.statement.pickPartnerHint')}
        </p>
      ) : data ? (
        <>
          <div className="text-sm text-muted-foreground">
            {data.partnerName} · {fmtDate(data.from, i18n.language)} — {fmtDate(data.to, i18n.language)}
          </div>
          <SummaryGrid>
            <SummaryBox label={t('finance.statement.opening')} cent={data.openingCent} />
            <SummaryBox label={t('finance.statement.billNet')} cent={data.billInCent - data.billOutCent} hint={t('finance.statement.billHint')} />
            <SummaryBox label={t('finance.statement.payNet')} cent={data.payInCent - data.payOutCent} hint={t('finance.statement.payHint')} />
            <SummaryBox label={t('finance.statement.closing')} cent={data.closingCent} />
            <SummaryBox label={t('finance.statement.unsettled')} cent={data.unsettledCent} hint={t('finance.statement.unsettledHint')} />
          </SummaryGrid>

          <DataTable
            columns={columns}
            data={data.rows ?? []}
            rowKey={(r) => `${r.kind}-${r.code}-${r.docDate}`}
            loading={isLoading}
            columnSettingsKey="finance-statement"
            pagination={false}
            emptyText={t('finance.statement.empty')}
          />
        </>
      ) : (
        <p className="py-6 text-sm text-muted-foreground">{isLoading ? t('common.loading') : t('finance.statement.loadFailed')}</p>
      )}
    </PageContainer>
  )
}
