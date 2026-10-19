import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Input } from '@/framework/ui/input'
import { useAging } from './settleApi'
import { Amount, DirectionTag, FamilyPicker, SummaryBox, SummaryGrid } from './ui'
import type { AgingRow } from './types'

/**
 * 账龄表。分档口径完全在后端（finance/aging.go 的 agingBucket，按到期日相对截止日）：
 * 前端只把五个桶画出来，不自己算天数——否则「刚好第 30 天算哪一档」会出现两个答案。
 *
 * 顺序提醒：后端是「先按数据范围裁剪、再聚合」，所以这里的合计已经不含无权单据。
 */
export default function AgingPage() {
  const { t } = useTranslation()
  const [family, setFamily] = useState('recv')
  const [asOf, setAsOf] = useState('')
  const [partnerId, setPartnerId] = useState('')
  const [direction, setDirection] = useState<string | undefined>()
  const { data, isLoading } = useAging({ family, asOf: asOf || undefined, partnerId: partnerId || undefined, direction } as never)

  const buckets: { key: keyof AgingRow; label: string }[] = [
    { key: 'notDueCent', label: t('finance.aging.notDue') },
    { key: 'd1To30Cent', label: t('finance.aging.d1To30') },
    { key: 'd31To60Cent', label: t('finance.aging.d31To60') },
    { key: 'd61To90Cent', label: t('finance.aging.d61To90') },
    { key: 'over90Cent', label: t('finance.aging.over90') },
  ]

  const columns: Column<AgingRow>[] = [
    { key: 'partnerName', title: t('finance.field.partnerName'), mobile: 'title', render: (r) => <span className="font-medium">{r.partnerName || '-'}</span> },
    { key: 'direction', title: t('finance.field.direction'), mobile: 'sub', render: (r) => <DirectionTag value={r.direction} /> },
    ...buckets.map((b) => ({
      key: b.key as string,
      title: b.label,
      align: 'end' as const,
      mobile: 'hidden' as const,
      render: (r: AgingRow) => <Amount cent={Number(r[b.key] ?? 0)} />,
    })),
    { key: 'totalCent', title: t('finance.aging.total'), align: 'end', render: (r) => <Amount cent={r.totalCent} className="font-semibold" /> },
    { key: 'billCount', title: t('finance.aging.billCount'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{r.billCount}</span> },
  ]

  const total = data?.total
  return (
    <PageContainer>
      <PageHeader
        title={t('finance.agingMenu')}
        description={t('finance.agingDescription', { asOf: data?.asOf ?? '-' })}
      />

      <div className="flex flex-col gap-3">
        <FamilyPicker value={family} onChange={setFamily} />
        <FilterBar onSearch={() => undefined} onReset={() => { setAsOf(''); setPartnerId(''); setDirection(undefined) }}>
          <Input type="date" className="md:w-44" value={asOf} onChange={(e) => setAsOf(e.target.value)} aria-label={t('finance.aging.asOf')} />
          <RemoteSelect className="md:w-44" url="/partners" labelKey="name" placeholder={t('finance.field.partnerName')} value={partnerId || undefined} onChange={(v) => setPartnerId(String(v ?? ''))} />
          <DictSelect className="md:w-40" dict="biz_finance_direction" placeholder={t('finance.field.direction')} value={direction} onChange={(v) => setDirection(v as string | undefined)} />
        </FilterBar>
      </div>

      {total ? (
        <SummaryGrid>
          {buckets.map((b) => (
            <SummaryBox key={b.key as string} label={b.label} cent={Number(total[b.key] ?? 0)} hint={b.key === 'notDueCent' ? t('finance.aging.notDueHint') : undefined} />
          ))}
          <SummaryBox label={t('finance.aging.total')} cent={total.totalCent} hint={t('finance.aging.billCountHint', { n: total.billCount })} />
        </SummaryGrid>
      ) : null}

      <DataTable
        columns={columns}
        data={data?.rows ?? []}
        rowKey={(r) => `${r.partnerId}-${r.direction}`}
        loading={isLoading}
        columnSettingsKey="finance-aging"
        pagination={false}
        emptyText={t('finance.aging.empty')}
      />
    </PageContainer>
  )
}
