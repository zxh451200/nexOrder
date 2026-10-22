import { useState } from 'react'
import { toast } from 'sonner'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { moneyText } from '@/pages/_shared/money'
import { OpeningDialog } from './OpeningDialog'
import {
  useBalanceSheet,
  useClosePeriod,
  useCloseYear,
  useReopenPeriod,
  useReopenYear,
  useIncomeStatement,
  useTrialBalance,
  type BalanceSheet,
  type IncomeStatement,
  type StatementRow,
  type TrialRow,
} from './api'

type Tab = 'trial' | 'income' | 'balance'

function currentMonth() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}

export default function GlPage() {
  const { t, i18n } = useTranslation()
  const [period, setPeriod] = useState(currentMonth())
  const [tab, setTab] = useState<Tab>('trial')
  const [openingOpen, setOpeningOpen] = useState(false)
  const trial = useTrialBalance(period)
  const income = useIncomeStatement(period)
  const balance = useBalanceSheet(period)
  const close = useClosePeriod()
  const reopen = useReopenPeriod()
  const closeYear = useCloseYear()
  const reopenYear = useReopenYear()
  const confirm = useConfirm()
  const year = period.slice(0, 4)

  const onClose = async () => {
    if (!(await confirm({ description: t('gl.closeConfirm', { period }) }))) return
    try {
      await close.mutateAsync(period)
      toast.success(t('gl.closeSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }
  const onCloseYear = async () => {
    if (!(await confirm({ description: t('gl.yearCloseConfirm', { year }) }))) return
    try {
      await closeYear.mutateAsync(year)
      toast.success(t('gl.yearCloseSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }
  const onReopenYear = async () => {
    if (!(await confirm({ destructive: true, description: t('gl.yearReopenConfirm', { year }) }))) return
    try {
      await reopenYear.mutateAsync(year)
      toast.success(t('gl.yearReopenSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }
  const onReopen = async () => {
    if (!(await confirm({ destructive: true, description: t('gl.reopenConfirm', { period }) }))) return
    try {
      await reopen.mutateAsync(period)
      toast.success(t('gl.reopenSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const money = (v: number) => <span className="num">{moneyText(v, i18n.language)}</span>

  const trialColumns: Column<TrialRow>[] = [
    { key: 'code', title: t('gl.field.code'), mobile: 'title', render: (r) => <span className="num">{r.code}</span> },
    { key: 'name', title: t('gl.field.name'), mobile: 'sub' },
    { key: 'opening', title: t('gl.field.opening'), align: 'end', mobile: 'hidden', render: (r) => (r.openingDebitCent ? money(r.openingDebitCent) : money(r.openingCreditCent)) },
    { key: 'periodDebitCent', title: t('gl.field.periodDebit'), align: 'end', render: (r) => money(r.periodDebitCent) },
    { key: 'periodCreditCent', title: t('gl.field.periodCredit'), align: 'end', mobile: 'hidden', render: (r) => money(r.periodCreditCent) },
    { key: 'closing', title: t('gl.field.closing'), align: 'end', render: (r) => (r.closingDebitCent ? money(r.closingDebitCent) : money(r.closingCreditCent)) },
  ]

  const statementColumns: Column<StatementRow>[] = [
    { key: 'code', title: t('gl.field.code'), mobile: 'title', render: (r) => <span className="num">{r.code}</span> },
    { key: 'name', title: t('gl.field.name'), mobile: 'sub' },
    { key: 'amountCent', title: t('gl.field.amount'), align: 'end', render: (r) => money(r.amountCent) },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('gl.menu')}
        description={t('gl.description')}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Input type="month" value={period} onChange={(e) => setPeriod(e.target.value)} className="h-11 w-40 md:h-9" aria-label={t('gl.field.period')} />
            <Can perm="gl:edit">
              <Button variant="outline" className="h-11 md:h-9" onClick={() => setOpeningOpen(true)}>{t('gl.openings')}</Button>
            </Can>
            <Can perm="gl:close">
              <Button variant="outline" className="h-11 md:h-9" onClick={onClose} disabled={close.isPending}>{t('gl.close')}</Button>
            </Can>
            <Can perm="gl:close">
              <Button variant="ghost" className="h-11 md:h-9" onClick={onReopen} disabled={reopen.isPending}>{t('gl.reopen')}</Button>
            </Can>
            <Can perm="gl:close">
              <Button variant="outline" className="h-11 md:h-9" onClick={onCloseYear} disabled={closeYear.isPending}>{t('gl.yearClose')}</Button>
            </Can>
            <Can perm="gl:close">
              <Button variant="ghost" className="h-11 md:h-9" onClick={onReopenYear} disabled={reopenYear.isPending}>{t('gl.yearReopen')}</Button>
            </Can>
          </div>
        }
      />

      <div className="flex flex-wrap gap-2">
        {(['trial', 'income', 'balance'] as Tab[]).map((k) => (
          <Button key={k} size="sm" variant={tab === k ? 'default' : 'outline'} className="h-11 px-4 md:h-8" onClick={() => setTab(k)}>
            {t(`gl.tab.${k}`)}
          </Button>
        ))}
      </div>

      {tab === 'trial' ? (
        <section className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <Badge variant={trial.data?.balanced ? 'success' : 'destructive'}>
              {trial.data?.balanced ? t('gl.balanced') : t('gl.unbalanced')}
            </Badge>
            <span>{t('gl.totalDebit')}：{money(moneyValue(trial.data?.totalDebitCent))}</span>
            <span>{t('gl.totalCredit')}：{money(moneyValue(trial.data?.totalCreditCent))}</span>
          </div>
          <DataTable columns={trialColumns} data={trial.data?.rows ?? []} rowKey="code" pagination={false} loading={trial.isFetching} emptyText={t('gl.empty')} />
        </section>
      ) : null}

      {tab === 'income' ? (
        <section className="flex flex-col gap-2">
          <DataTable columns={statementColumns} data={income.data?.rows ?? []} rowKey="code" pagination={false} loading={income.isFetching} emptyText={t('gl.empty')} />
          <div className="flex flex-wrap justify-end gap-6 rounded-md border bg-muted/40 p-3 text-sm">
            <span>{t('gl.revenue')}：{money(moneyValue(income.data?.revenueCent))}</span>
            <span>{t('gl.expense')}：{money(moneyValue(income.data?.expenseCent))}</span>
            <span className="font-medium">{t('gl.profit')}：{money(moneyValue(income.data?.profitCent))}</span>
          </div>
        </section>
      ) : null}

      {tab === 'balance' ? (
        <BalanceView data={balance.data} loading={balance.isFetching} money={money} />
      ) : null}

      <OpeningDialog open={openingOpen} onOpenChange={setOpeningOpen} period={period} />
    </PageContainer>
  )
}

function moneyValue(v?: number) {
  return v ?? 0
}

function BalanceView({ data, loading, money }: { data?: BalanceSheet; loading: boolean; money: (v: number) => React.ReactNode }) {
  const { t } = useTranslation()
  const cols: Column<StatementRow>[] = [
    { key: 'code', title: t('gl.field.code'), mobile: 'title', render: (r) => <span className="num">{r.code}</span> },
    { key: 'name', title: t('gl.field.name'), mobile: 'sub' },
    { key: 'amountCent', title: t('gl.field.amount'), align: 'end', render: (r) => money(r.amountCent) },
  ]
  const Section = ({ title, rows, total }: { title: string; rows: StatementRow[]; total: number }) => (
    <section className="flex flex-col gap-2">
      <div className="flex items-center justify-between">
        <h3 className="text-sm font-semibold text-foreground">{title}</h3>
        <span className="text-sm">{t('gl.subtotal')}：{money(total)}</span>
      </div>
      <DataTable columns={cols} data={rows} rowKey="code" pagination={false} loading={loading} emptyText={t('gl.empty')} />
    </section>
  )
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <Badge variant={data?.balanced ? 'success' : 'destructive'}>
          {data?.balanced ? t('gl.balanced') : t('gl.unbalanced')}
        </Badge>
        {!data?.balanced ? <span>{t('gl.difference')}：{money(data?.differenceCent ?? 0)}</span> : null}
      </div>
      <Section title={t('gl.assets')} rows={data?.assets ?? []} total={data?.totalAssetsCent ?? 0} />
      <Section title={t('gl.liabilities')} rows={data?.liabilities ?? []} total={data?.totalLiabilitiesCent ?? 0} />
      <Section title={t('gl.equity')} rows={data?.equity ?? []} total={data?.totalEquityCent ?? 0} />
    </div>
  )
}
