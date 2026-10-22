import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DatePicker } from '@/framework/components/DatePicker'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Label } from '@/framework/ui/label'
import { useGenerateVouchers, type GenerateResult } from './api'

const SOURCE_TYPES = ['purchase_in', 'sales_out', 'sales_return', 'purchase_return', 'payment', 'expense', 'invoice_adjust']

function monthStart() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-01`
}
function today() {
  return new Date().toISOString().slice(0, 10)
}

export function GenerateDialog({
  open,
  onOpenChange,
  onDone,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onDone?: () => void
}) {
  const { t } = useTranslation()
  const generate = useGenerateVouchers()
  const [docType, setDocType] = useState('sales_out')
  const [from, setFrom] = useState(monthStart())
  const [to, setTo] = useState(today())
  const [result, setResult] = useState<GenerateResult | null>(null)

  useEffect(() => {
    if (!open) return
    setResult(null)
  }, [open])

  const submit = async () => {
    if (!from || !to) return toast.error(t('voucher.validation.dateRange'))
    if (from > to) return toast.error(t('voucher.validation.dateOrder'))
    try {
      const res = await generate.mutateAsync({ docType, from, to })
      setResult(res)
      onDone?.()
      if (res.generated.length) toast.success(t('voucher.generateSuccess', { n: res.generated.length }))
      else toast.info(t('voucher.generateNone'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('voucher.generate')}
      description={t('voucher.generateHint')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>
          <Button type="button" onClick={submit} disabled={generate.isPending}>{t('voucher.generate')}</Button>
        </>
      }
    >
      <FormLayout>
        <FormGrid cols={2}>
          <div className="flex flex-col gap-2">
            <Label htmlFor="vch-type">{t('voucher.field.source')}</Label>
            <select
              id="vch-type"
              className="h-11 w-full rounded-md border border-input bg-background px-3 text-base md:h-9 md:text-sm"
              value={docType}
              onChange={(e) => setDocType(e.target.value)}
            >
              {SOURCE_TYPES.map((s) => (
                <option key={s} value={s}>{t(`voucher.source.${s}`)}</option>
              ))}
            </select>
          </div>
          <div className="flex flex-col gap-2">
            <Label>{t('voucher.field.range')}</Label>
            <div className="flex items-center gap-2">
              <DatePicker value={from} onChange={setFrom} />
              <span className="text-muted-foreground">—</span>
              <DatePicker value={to} onChange={setTo} />
            </div>
          </div>
        </FormGrid>
        {result ? (
          <div className="mt-4 flex flex-col gap-2 text-sm">
            <p className="text-foreground">{t('voucher.generateResult', { generated: result.generated.length, skipped: result.skipped.length })}</p>
            {result.skipped.length ? (
              <ul className="max-h-48 overflow-auto rounded-md border p-2 text-xs text-muted-foreground">
                {result.skipped.map((s, i) => (
                  <li key={`${s.sourceCode}-${i}`} className="num">{s.sourceCode}：{s.reason}</li>
                ))}
              </ul>
            ) : null}
          </div>
        ) : null}
      </FormLayout>
    </ResponsiveDialog>
  )
}
