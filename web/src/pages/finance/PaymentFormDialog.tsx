import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DatePicker } from '@/framework/components/DatePicker'
import { DictSelect } from '@/framework/components/DictSelect'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { datePart } from '@/pages/_shared/doc'
import { centsToText, textToCents } from '@/pages/_shared/money'
import { usePayment, useSavePayment } from './api'
import type { PaymentFormBody } from './types'

interface FormValues {
  partnerId: string
  direction: string
  docDate: string
  amount: string
  method: string
  account: string
  remark: string
}

const empty: FormValues = { partnerId: '', direction: 'receivable', docDate: '', amount: '', method: 'transfer', account: '', remark: '' }

/**
 * 收付款单表单（POST/PUT /finance/payments）。
 * 已核销额与剩余额度是后端算出来的（Σbiz_settle），表单里只读不回传；
 * 只有草稿单能被修改，这一点由后端判定并把原因返回给操作者。
 */
export function PaymentFormDialog({ open, onOpenChange, editingId }: { open: boolean; onOpenChange: (o: boolean) => void; editingId?: string | null }) {
  const { t } = useTranslation()
  const save = useSavePayment()
  const { data: detail, isLoading } = usePayment(open && editingId ? editingId : undefined)

  const schema = useMemo(
    () =>
      z.object({
        partnerId: z.string().min(1, t('finance.validation.partnerRequired')),
        direction: z.string().min(1, t('finance.validation.directionRequired')),
        docDate: z.string().min(1, t('finance.validation.docDateRequired')),
        amount: z.string().min(1, t('finance.validation.amountRequired')),
        method: z.string().min(1, t('finance.validation.methodRequired')),
        account: z.string(),
        remark: z.string(),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (!open) return
    if (!editingId) {
      form.reset(empty)
      return
    }
    if (!detail) return
    form.reset({
      partnerId: detail.partnerId,
      direction: detail.direction,
      docDate: datePart(detail.docDate),
      amount: centsToText(detail.amountCent),
      method: detail.method,
      account: detail.account ?? '',
      remark: detail.remark ?? '',
    })
  }, [open, editingId, detail, form])

  const onSubmit = form.handleSubmit(async (v) => {
    const amountCent = textToCents(v.amount)
    if (amountCent === null || amountCent <= 0) {
      toast.error(t('finance.validation.amountPositive'))
      return
    }
    const body: PaymentFormBody = {
      partnerId: v.partnerId,
      direction: v.direction,
      docDate: v.docDate || null,
      amountCent,
      method: v.method,
      account: v.account.trim(),
      remark: v.remark,
    }
    try {
      await save.mutateAsync({ id: editingId ?? undefined, data: body })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'finance-payment-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editingId ? t('finance.payment.edit') : t('finance.payment.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="submit" form={formId} disabled={save.isPending || (!!editingId && isLoading)}>{t('common.save')}</Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          {editingId && detail ? (
            <p className="rounded-lg border border-border bg-muted p-2 text-xs text-muted-foreground">
              {t('finance.payment.settledHint', { settled: centsToText(detail.settledCent), remaining: centsToText(detail.remainingCent) })}
            </p>
          ) : null}
          <FormGrid cols={2}>
            <FormField
              control={form.control}
              name="partnerId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.partnerName')}</FormLabel>
                  <FormControl><RemoteSelect url="/partners" labelKey="name" value={field.value as string} onChange={field.onChange} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="direction"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.direction')}</FormLabel>
                  <FormControl><DictSelect dict="biz_finance_direction" value={field.value as string} onChange={field.onChange} allowClear={false} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="docDate"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.docDate')}</FormLabel>
                  <FormControl><DatePicker value={field.value as string} onChange={field.onChange} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="amount"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.amountLabel')}</FormLabel>
                  <FormControl><Input inputMode="decimal" placeholder="0.00" {...field} value={field.value as string} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="method"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.method')}</FormLabel>
                  <FormControl><DictSelect dict="biz_pay_method" value={field.value as string} onChange={field.onChange} allowClear={false} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="account"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.account')}</FormLabel>
                  <FormControl><Input {...field} value={field.value as string} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="remark"
              render={({ field }) => (
                <FormItem className="md:col-span-2">
                  <FormLabel>{t('finance.field.remark')}</FormLabel>
                  <FormControl><Textarea rows={2} {...field} value={field.value as string} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
