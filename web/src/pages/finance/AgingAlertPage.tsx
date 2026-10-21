import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { useAgingAlerts } from './settleApi'
import { Amount, DirectionTag, FamilyPicker, SummaryBox, SummaryGrid } from './ui'
import type { AgingAlertRow } from './types'

/**
 * 账龄报警簿：只列「逾期超过 N 天、仍未结清」的账单，按逾期天数倒序。
 * 与账龄表的区别是粒度——这里是单据级，催收直接拿单号去对；
 * 口径与范围裁剪都复用后端 AgingAlerts，前端不再自己算天数或余额。
 */
export default function AgingAlertPage() {
  const { t, i18n } = useTranslation()
  const [family, setFamily] = useState('recv')
  const [asOf, setAsOf] = useState('')
  const [overdueDays, setOverdueDays] = useState('30')
  const [partnerId, setPartnerId] = useState('')
  const [direction, setDirection] = useState<string | undefined>()
  const { data, isLoading } = useAgingAlerts({
    family, asOf: asOf || undefined, overdueDays, partnerId: partnerId || undefined, direction,
  } as never)

  const columns: Column<AgingAlertRow>[] = [
    { key: 'partnerName', title: t('finance.field.partnerName'), mobile: 'title', render: (r) => <span className="font-medium">{r.partnerName || '-'}</span> },
    { key: 'code', title: t('finance.agingAlert.billCode'), mobile: 'sub', render: (r) => <span className="num">{r.code}</span> },
    { key: 'direction', title: t('finance.field.direction'), mobile: 'hidden', render: (r) => <DirectionTag value={r.direction} /> },
    { key: 'dueDate', title: t('finance.field.dueDate'), mobile: 'sub', render: (r) => <span className="num">{r.dueDate ? fmtDate(r.dueDate, i18n.language) : '-'}</span> },
    { key: 'overdueDays', title: t('finance.agingAlert.overdueDays'), align: 'end', render: (r) => <span className="num font-medium text-destructive">{r.overdueDays}</span> },
    { key: 'balanceCent', title: t('finance.agingAlert.balance'), align: 'end', render: (r) => <Amount cent={r.balanceCent} className="font-semibold" /> },
    { key: 'docDate', title: t('finance.field.docDate'), mobile: 'hidden', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'period', title: t('finance.field.period'), mobile: 'hidden' },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('finance.agingAlertMenu')} description={t('finance.agingAlertDescription', { asOf: data?.asOf ?? '-' })} />
      <div className="flex flex-col gap-3">
        <FamilyPicker value={family} onChange={setFamily} />
        <FilterBar
          onSearch={() => undefined}
          onReset={() => { setAsOf(''); setOverdueDays('30'); setPartnerId(''); setDirection(undefined) }}
        >
          <Input type="date" className="md:w-44" value={asOf} onChange={(e) => setAsOf(e.target.value)} aria-label={t('finance.aging.asOf')} />
          <Input type="number" min={0} className="md:w-32" value={overdueDays} onChange={(e) => setOverdueDays(e.target.value)} aria-label={t('finance.agingAlert.threshold')} />
          <RemoteSelect className="md:w-44" url="/partners" labelKey="name" placeholder={t('finance.field.partnerName')} value={partnerId || undefined} onChange={(v) => setPartnerId(String(v ?? ''))} />
          <DictSelect className="md:w-40" dict="biz_finance_direction" placeholder={t('finance.field.direction')} value={direction} onChange={(v) => setDirection(v as string | undefined)} />
        </FilterBar>
      </div>

      {data ? (
        <SummaryGrid>
          <SummaryBox label={t('finance.agingAlert.count')} text={String(data.count)} />
          <SummaryBox label={t('finance.agingAlert.total')} cent={data.totalCent} />
          <SummaryBox label={t('finance.agingAlert.oldest')} text={t('finance.agingAlert.days', { n: data.oldestDays })} />
        </SummaryGrid>
      ) : null}

      <DataTable
        columns={columns}
        data={data?.rows ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="finance-aging-alert-list"
        pagination={false}
        emptyText={t('finance.agingAlert.empty')}
      />
    </PageContainer>
  )
}
