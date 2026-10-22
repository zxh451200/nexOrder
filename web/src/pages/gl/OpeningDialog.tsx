import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Input } from '@/framework/ui/input'
import { Button } from '@/framework/ui/button'
import { centsToText, textToCents } from '@/pages/_shared/money'
import { useAccounts, useOpenings, useSaveOpenings, type OpeningItem } from './api'

export function OpeningDialog({ open, onOpenChange, period }: { open: boolean; onOpenChange: (open: boolean) => void; period: string }) {
  const { t } = useTranslation()
  const { data: accounts } = useAccounts()
  const { data: openings } = useOpenings(period, open)
  const save = useSaveOpenings()
  const [values, setValues] = useState<Record<string, { debit: string; credit: string; remark: string }>>({})

  useEffect(() => {
    if (!open) return
    const next: Record<string, { debit: string; credit: string; remark: string }> = {}
    for (const a of accounts ?? []) {
      const cur = (openings ?? []).find((o) => o.accountCode === a.code)
      next[a.code] = { debit: cur ? centsToText(cur.debitCent) : '', credit: cur ? centsToText(cur.creditCent) : '', remark: cur?.remark ?? '' }
    }
    setValues(next)
  }, [open, accounts, openings])

  const submit = async () => {
    const items: OpeningItem[] = []
    for (const a of accounts ?? []) {
      const v = values[a.code]
      if (!v) continue
      const debit = textToCents(v.debit) ?? 0
      const credit = textToCents(v.credit) ?? 0
      if (debit < 0 || credit < 0) return toast.error(t('gl.validation.nonNegative'))
      if (debit && credit) return toast.error(t('gl.validation.oneSide'))
      if (debit || credit) items.push({ accountCode: a.code, debitCent: debit, creditCent: credit, remark: v.remark })
    }
    try {
      await save.mutateAsync({ period, items })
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
      title={t('gl.openings')}
      description={t('gl.openingsHint', { period })}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="button" onClick={submit} disabled={save.isPending}>{t('common.save')}</Button>
        </>
      }
    >
      <FormLayout>
        <div className="flex flex-col divide-y rounded-md border">
          {(accounts ?? []).map((a) => (
            <FormGrid key={a.code} cols={3}>
              <div className="flex min-h-11 items-center text-sm md:min-h-9">
                <span className="num me-2 text-muted-foreground">{a.code}</span>
                <span className="truncate">{a.name}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="text-xs text-muted-foreground">{t('gl.field.debit')}</span>
                <Input
                  className="num"
                  inputMode="decimal"
                  value={values[a.code]?.debit ?? ''}
                  onChange={(e) => setValues((v) => ({ ...v, [a.code]: { ...(v[a.code] ?? { debit: '', credit: '', remark: '' }), debit: e.target.value } }))}
                />
              </div>
              <div className="flex flex-col gap-1">
                <span className="text-xs text-muted-foreground">{t('gl.field.credit')}</span>
                <Input
                  className="num"
                  inputMode="decimal"
                  value={values[a.code]?.credit ?? ''}
                  onChange={(e) => setValues((v) => ({ ...v, [a.code]: { ...(v[a.code] ?? { debit: '', credit: '', remark: '' }), credit: e.target.value } }))}
                />
              </div>
            </FormGrid>
          ))}
        </div>
      </FormLayout>
    </ResponsiveDialog>
  )
}
