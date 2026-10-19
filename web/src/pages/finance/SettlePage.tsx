import { useState } from 'react'
import { Link2, Undo2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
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
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { centsToText, textToCents } from '@/pages/_shared/money'
import { useBillList, usePaymentList } from './api'
import { useCreateSettle, useReverseSettle, useSettleList, type SettleQuery } from './settleApi'
import { Amount } from './ui'
import type { Settle, SettleFormBody } from './types'

/**
 * 核销类型 → 需要填哪几张单。这里只决定控件的显隐，
 * 「预收不能冲应付」「收款方向必须对得上」这些判定全部在 finance/settle.go 的 settleRules，
 * 前端再抄一份就会出现「界面允许、后端 400」的两套规则。
 */
const needs = {
  recv_from_pay: { payment: true, billB: false, dirA: 'receivable' },
  pay_from_pay: { payment: true, billB: false, dirA: 'payable' },
  adv_recv_to_recv: { payment: false, billB: true, dirA: 'receivable' },
  adv_pay_to_pay: { payment: false, billB: true, dirA: 'payable' },
  recv_to_pay: { payment: false, billB: true, dirA: 'receivable' },
} as const

type SettleType = keyof typeof needs

const emptyForm: SettleFormBody = {
  settleType: 'recv_from_pay', billAId: '', billBId: '', paymentId: '',
  amountCent: 0, settleDate: null, remark: '',
}

export default function SettlePage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<SettleQuery>({})
  const [filters, setFilters] = useState<SettleQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useSettleList({ ...filters, page, pageSize })
  const create = useCreateSettle()
  const reverse = useReverseSettle()

  const [open, setOpen] = useState(false)
  const [partnerId, setPartnerId] = useState('')
  const [form, setForm] = useState<SettleFormBody>(emptyForm)
  const [amountText, setAmountText] = useState('')

  const rule = needs[form.settleType as SettleType] ?? needs.recv_from_pay
  const bills = useBillList({ partnerId, page: 1, pageSize: 100 } as never)
  const payments = usePaymentList({ partnerId, page: 1, pageSize: 100 } as never)
  const billOptions = (bills.data?.list ?? []).filter((b) => b.direction === rule.dirA)
  const billBOptions = (bills.data?.list ?? []).filter((b) => b.direction !== rule.dirA)
  const paymentOptions = payments.data?.list ?? []

  const submit = async () => {
    const cent = textToCents(amountText)
    if (!cent || cent <= 0) {
      toast.error(t('finance.settle.amountRequired'))
      return
    }
    try {
      await create.mutateAsync({ ...form, amountCent: cent })
      toast.success(t('common.operateSuccess'))
      setOpen(false)
      setAmountText('')
      setForm(emptyForm)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onReverse = async (row: Settle) => {
    if (!(await confirm({ destructive: true, title: t('finance.settle.reverse'), description: t('finance.settle.reverseConfirm') }))) return
    try {
      await reverse.mutateAsync({ id: row.id })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Settle>[] = [
    { key: 'settleDate', title: t('finance.field.settleDate'), mobile: 'title', render: (r) => <span className="num font-medium">{fmtDate(r.settleDate, i18n.language)}</span> },
    { key: 'settleType', title: t('finance.field.settleType'), mobile: 'sub', render: (r) => <DictTag dict="biz_settle_type" value={r.settleType} /> },
    { key: 'billACode', title: t('finance.field.billACode'), render: (r) => <span className="num">{r.billACode || '-'}</span> },
    { key: 'billBCode', title: t('finance.field.billBCode'), mobile: 'hidden', render: (r) => <span className="num">{r.billBCode || '-'}</span> },
    { key: 'paymentCode', title: t('finance.field.paymentCode'), mobile: 'hidden', render: (r) => <span className="num">{r.paymentCode || '-'}</span> },
    { key: 'amountCent', title: t('finance.field.amountCent'), align: 'end', render: (r) => <Amount cent={r.amountCent} className="font-semibold" /> },
    { key: 'period', title: t('finance.field.period'), mobile: 'hidden', render: (r) => r.period || '-' },
    { key: 'remark', title: t('finance.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span> },
  ]

  const optionLabel = (code: string, extra: string) => `${code} · ${extra}`

  return (
    <PageContainer>
      <PageHeader
        title={t('finance.settleMenu')}
        description={t('finance.settleDescription')}
        actions={
          <Can perm="finance:settle">
            <Button className="h-11 md:h-9" onClick={() => setOpen(true)}>
              <Link2 aria-hidden="true" />
              {t('finance.settle.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => { setFilters(draft); setPage(1) }}
        onReset={() => { setDraft({}); setFilters({}); setPage(1) }}
      >
        <RemoteSelect className="md:w-44" url="/partners" labelKey="name" placeholder={t('finance.field.partnerName')} value={draft.partnerId as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, partnerId: v }))} />
        <DictSelect className="md:w-44" dict="biz_settle_type" placeholder={t('finance.field.settleType')} value={draft.settleType as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, settleType: v }))} />
        <DateRangePicker className="md:w-64" value={{ from: draft.from as string, to: draft.to as string }} onChange={(v) => setDraft((d) => ({ ...d, from: v.from, to: v.to }))} placeholder={t('finance.field.settleDate')} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="finance-settles"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        emptyText={t('finance.settleEmpty')}
        rowActions={(r) => (
          <Can perm="finance:settle">
            <Button
              variant="ghost" size="icon"
              className="h-11 w-11 text-destructive md:h-9 md:w-9"
              aria-label={t('finance.settle.reverse')}
              disabled={reverse.isPending || r.amountCent < 0}
              onClick={() => onReverse(r)}
            >
              <Undo2 aria-hidden="true" />
            </Button>
          </Can>
        )}
      />

      <ResponsiveDialog open={open} onOpenChange={setOpen} size="lg" title={t('finance.settle.add')}>
        <div className="flex flex-col gap-3">
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-xs text-muted-foreground">{t('finance.field.partnerName')}</span>
            <RemoteSelect
              url="/partners" labelKey="name" value={partnerId || undefined}
              onChange={(v) => { setPartnerId(String(v ?? '')); setForm((f) => ({ ...f, billAId: '', billBId: '', paymentId: '' })) }}
            />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-xs text-muted-foreground">{t('finance.field.settleType')}</span>
            <DictSelect
              dict="biz_settle_type" allowClear={false} value={form.settleType}
              onChange={(v) => setForm((f) => ({ ...f, settleType: String(v ?? 'recv_from_pay'), billBId: '', paymentId: '' }))}
            />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-xs text-muted-foreground">{t('finance.field.billACode')}</span>
            <select
              className="h-11 rounded-md border border-input bg-background px-3 text-sm md:h-9"
              value={form.billAId} onChange={(e) => setForm((f) => ({ ...f, billAId: e.target.value }))}
            >
              <option value="">{t('finance.settle.pickBill')}</option>
              {billOptions.map((b) => (
                <option key={b.id} value={b.id}>{optionLabel(b.code, `${t('finance.field.balanceCent')} ${centsToText(b.balanceCent)}`)}</option>
              ))}
            </select>
          </label>
          {rule.billB ? (
            <label className="flex flex-col gap-1 text-sm">
              <span className="text-xs text-muted-foreground">{t('finance.field.billBCode')}</span>
              <select
                className="h-11 rounded-md border border-input bg-background px-3 text-sm md:h-9"
                value={form.billBId} onChange={(e) => setForm((f) => ({ ...f, billBId: e.target.value }))}
              >
                <option value="">{t('finance.settle.pickBill')}</option>
                {billBOptions.map((b) => (
                  <option key={b.id} value={b.id}>{optionLabel(b.code, t(`finance.direction.${b.direction}`))}</option>
                ))}
              </select>
            </label>
          ) : null}
          {rule.payment ? (
            <label className="flex flex-col gap-1 text-sm">
              <span className="text-xs text-muted-foreground">{t('finance.field.paymentCode')}</span>
              <select
                className="h-11 rounded-md border border-input bg-background px-3 text-sm md:h-9"
                value={form.paymentId} onChange={(e) => setForm((f) => ({ ...f, paymentId: e.target.value }))}
              >
                <option value="">{t('finance.settle.pickPayment')}</option>
                {paymentOptions.map((p) => (
                  <option key={p.id} value={p.id}>{optionLabel(p.code, centsToText(p.remainingCent))}</option>
                ))}
              </select>
            </label>
          ) : null}
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-xs text-muted-foreground">{t('finance.field.amountCent')}</span>
            <Input inputMode="decimal" className="h-11 md:h-9" value={amountText} onChange={(e) => setAmountText(e.target.value)} placeholder="0.00" />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-xs text-muted-foreground">{t('finance.field.remark')}</span>
            <Input className="h-11 md:h-9" value={form.remark} onChange={(e) => setForm((f) => ({ ...f, remark: e.target.value }))} />
          </label>
          <p className="text-xs text-muted-foreground">{t('finance.settle.ruleHint')}</p>
          <div className="flex justify-end gap-2">
            <Button variant="outline" className="h-11 md:h-9" onClick={() => setOpen(false)}>{t('common.cancel')}</Button>
            <Button className="h-11 md:h-9" disabled={create.isPending} onClick={submit}>{t('common.confirm')}</Button>
          </div>
        </div>
      </ResponsiveDialog>
    </PageContainer>
  )
}
