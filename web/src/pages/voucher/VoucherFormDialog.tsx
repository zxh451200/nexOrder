import { useEffect, useMemo, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DatePicker } from '@/framework/components/DatePicker'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import { useAccounts } from '@/pages/gl/api'
import { centsToText, textToCents } from '@/pages/_shared/money'
import { useSaveManualVoucher, type ManualForm, type ManualItem, type Voucher } from './api'

interface Row {
  key: string
  accountCode: string
  summary: string
  debit: string
  credit: string
}

let seq = 0
const newRow = (): Row => ({ key: `l${++seq}`, accountCode: '', summary: '', debit: '', credit: '' })

export function VoucherFormDialog({
  open,
  onOpenChange,
  editing,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Voucher | null
}) {
  const { t } = useTranslation()
  const { data: accounts } = useAccounts()
  const save = useSaveManualVoucher()
  const [voucherDate, setVoucherDate] = useState(new Date().toISOString().slice(0, 10))
  const [summary, setSummary] = useState('')
  const [remark, setRemark] = useState('')
  const [rows, setRows] = useState<Row[]>([newRow(), newRow()])

  useEffect(() => {
    if (!open) return
    if (editing) {
      setVoucherDate(editing.voucherDate)
      setSummary(editing.summary)
      setRemark(editing.remark ?? '')
      setRows(editing.items.map((it) => ({
        key: it.id,
        accountCode: it.accountCode,
        summary: it.summary,
        debit: it.debitCent ? centsToText(it.debitCent) : '',
        credit: it.creditCent ? centsToText(it.creditCent) : '',
      })))
    } else {
      setVoucherDate(new Date().toISOString().slice(0, 10))
      setSummary('')
      setRemark('')
      setRows([newRow(), newRow()])
    }
  }, [open, editing])

  const total = useMemo(() => {
    let debit = 0
    let credit = 0
    for (const r of rows) {
      debit += textToCents(r.debit) ?? 0
      credit += textToCents(r.credit) ?? 0
    }
    return { debit, credit }
  }, [rows])

  const patch = (key: string, part: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...part } : r)))

  const submit = async () => {
    if (!voucherDate) return toast.error(t('voucher.validation.dateRequired'))
    const items: ManualItem[] = []
    for (const r of rows) {
      if (!r.accountCode) return toast.error(t('voucher.validation.accountRequired'))
      const debit = textToCents(r.debit) ?? 0
      const credit = textToCents(r.credit) ?? 0
      if ((debit > 0) === (credit > 0)) return toast.error(t('voucher.validation.oneSide'))
      if (debit || credit) {
        const name = accounts?.find((a) => a.code === r.accountCode)?.name
        items.push({ accountCode: r.accountCode, accountName: name, debitCent: debit, creditCent: credit, summary: r.summary })
      }
    }
    if (items.length < 2) return toast.error(t('voucher.validation.linesRequired'))
    if (total.debit !== total.credit) return toast.error(t('voucher.validation.unbalanced'))
    const data: ManualForm = { voucherDate, summary, remark, items }
    try {
      await save.mutateAsync({ id: editing?.id, data })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editing ? t('voucher.edit') : t('voucher.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="button" onClick={submit} disabled={save.isPending}>{t('common.save')}</Button>
        </>
      }
    >
      <FormLayout>
        <FormGrid cols={3}>
          <div className="flex flex-col gap-2"><Label>{t('voucher.field.date')}</Label><DatePicker value={voucherDate} onChange={setVoucherDate} /></div>
          <div className="flex flex-col gap-2"><Label>{t('voucher.field.summary')}</Label><Input value={summary} onChange={(e) => setSummary(e.target.value)} /></div>
          <div className="flex flex-col gap-2"><Label>{t('voucher.field.remark')}</Label><Textarea rows={1} value={remark} onChange={(e) => setRemark(e.target.value)} /></div>
        </FormGrid>
        <div className="mt-4 flex flex-col gap-2">
          {rows.map((r) => (
            <div key={r.key} className="grid grid-cols-1 gap-2 rounded-md border p-3 md:grid-cols-12">
              <div className="flex flex-col gap-1 md:col-span-4">
                <Label className="text-xs text-muted-foreground">{t('voucher.field.account')}</Label>
                <select
                  className="h-11 w-full rounded-md border border-input bg-background px-3 text-base md:h-9 md:text-sm"
                  value={r.accountCode}
                  onChange={(e) => patch(r.key, { accountCode: e.target.value })}
                >
                  <option value="">{t('common.pleaseSelect')}</option>
                  {(accounts ?? []).map((a) => (
                    <option key={a.code} value={a.code}>{a.code} {a.name}</option>
                  ))}
                </select>
              </div>
              <div className="flex flex-col gap-1 md:col-span-3"><Label className="text-xs text-muted-foreground">{t('voucher.field.summary')}</Label><Input value={r.summary} onChange={(e) => patch(r.key, { summary: e.target.value })} /></div>
              <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground">{t('voucher.field.debit')}</Label><Input className="num" inputMode="decimal" value={r.debit} onChange={(e) => patch(r.key, { debit: e.target.value, credit: '' })} /></div>
              <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground">{t('voucher.field.credit')}</Label><Input className="num" inputMode="decimal" value={r.credit} onChange={(e) => patch(r.key, { credit: e.target.value, debit: '' })} /></div>
              <div className="flex items-end md:col-span-1"><Button type="button" variant="ghost" size="icon" className="size-11 text-destructive md:size-9" aria-label={t('common.delete')} disabled={rows.length <= 2} onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}><Trash2 aria-hidden="true" /></Button></div>
            </div>
          ))}
          <Button type="button" variant="outline" className="self-start" onClick={() => setRows((rs) => [...rs, newRow()])}><Plus aria-hidden="true" />{t('voucher.addLine')}</Button>
          <div className="flex flex-wrap justify-end gap-6 rounded-md border bg-muted/40 p-3 text-sm">
            <span>{t('voucher.field.debit')}：<span className="num font-medium">{centsToText(total.debit)}</span></span>
            <span>{t('voucher.field.credit')}：<span className="num font-medium">{centsToText(total.credit)}</span></span>
          </div>
        </div>
      </FormLayout>
    </ResponsiveDialog>
  )
}
