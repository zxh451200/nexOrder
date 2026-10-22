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
import { useInvoice, useSaveInvoice, type InvoiceDirection } from './api'

interface FormValues {
  direction: InvoiceDirection
  invoiceNo: string
  partnerId: string
  docDate: string
  amount: string
  tax: string
  remark: string
}

/** 本地日期（不是 UTC）：录单日期按用户所在时区带出今天。 */
function today(): string {
  const d = new Date()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${d.getFullYear()}-${m}-${day}`
}

const emptyValues = (): FormValues => ({
  direction: 'input', invoiceNo: '', partnerId: '', docDate: today(), amount: '', tax: '', remark: '',
})

export function InvoiceFormDialog({
  open,
  onOpenChange,
  editingId,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  editingId?: string | null
}) {
  const { t } = useTranslation()
  const save = useSaveInvoice()
  const { data: detail, isLoading } = useInvoice(open && editingId ? editingId : undefined)

  const schema = useMemo(
    () =>
      z.object({
        direction: z.enum(['input', 'output']),
        invoiceNo: z.string().max(64, t('invoice.validation.invoiceNoTooLong')),
        partnerId: z.string().min(1, t('invoice.validation.partnerRequired')),
        docDate: z.string().min(1, t('invoice.validation.docDateRequired')),
        amount: z.string().refine((v) => (textToCents(v) ?? 0) > 0, t('invoice.validation.amountPositive')),
        tax: z.string().refine((v) => v.trim() === '' || (textToCents(v) ?? -1) >= 0, t('invoice.validation.taxNonNegative')),
        remark: z.string().max(500, t('invoice.validation.remarkTooLong')),
      }),
    [t],
  )
  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: emptyValues() })

  useEffect(() => {
    if (!open) return
    if (!editingId) {
      form.reset(emptyValues())
      return
    }
    if (!detail) return
    form.reset({
      direction: detail.direction,
      invoiceNo: detail.invoiceNo,
      partnerId: detail.partnerId,
      docDate: datePart(detail.docDate),
      amount: centsToText(detail.amountCent),
      tax: centsToText(detail.taxCent),
      remark: detail.remark ?? '',
    })
  }, [open, editingId, detail, form])

  // 已有勾稽时后端禁止改方向/往来单位（否则勾稽双方对不上），表单直接锁住。
  const linked = (detail?.linkCount ?? 0) > 0

  const onSubmit = form.handleSubmit(async (v) => {
    try {
      await save.mutateAsync({
        id: editingId ?? undefined,
        data: {
          direction: v.direction,
          invoiceNo: v.invoiceNo.trim(),
          partnerId: v.partnerId,
          docDate: v.docDate || null,
          amountCent: textToCents(v.amount) ?? 0,
          taxCent: v.tax.trim() === '' ? 0 : (textToCents(v.tax) ?? 0),
          remark: v.remark,
        },
      })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'invoice-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editingId ? t('invoice.edit') : t('invoice.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="submit" form={formId} disabled={save.isPending || (!!editingId && isLoading)}>{t('common.save')}</Button>
        </>
      }
    >
      <Form {...form}>
        <form id={formId} onSubmit={onSubmit}>
          <FormLayout showRequiredHint>
            <p className="text-xs text-muted-foreground">{t('invoice.formHint')}</p>
            <FormGrid cols={2}>
              <FormField control={form.control} name="direction" render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('invoice.field.direction')}</FormLabel>
                  <FormControl>
                    <DictSelect
                      dict="biz_invoice_direction"
                      value={field.value}
                      onChange={field.onChange}
                      allowClear={false}
                      disabled={!!editingId && linked}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )} />
              <FormField control={form.control} name="partnerId" render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('invoice.field.partnerName')}</FormLabel>
                  <FormControl>
                    <RemoteSelect
                      url="/partners"
                      labelKey="name"
                      value={field.value}
                      onChange={field.onChange}
                      disabled={!!editingId && linked}
                      placeholder={t('invoice.placeholder.partner')}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )} />
              <FormField control={form.control} name="docDate" render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('invoice.field.docDate')}</FormLabel>
                  <FormControl><DatePicker value={field.value} onChange={field.onChange} /></FormControl>
                  <FormMessage />
                </FormItem>
              )} />
              <FormField control={form.control} name="invoiceNo" render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('invoice.field.invoiceNo')}</FormLabel>
                  <FormControl><Input {...field} value={field.value} maxLength={64} placeholder={t('invoice.placeholder.invoiceNo')} /></FormControl>
                  <FormMessage />
                </FormItem>
              )} />
              <FormField control={form.control} name="amount" render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('invoice.field.amountCent')}</FormLabel>
                  <FormControl><Input inputMode="decimal" {...field} value={field.value} placeholder="0.00" /></FormControl>
                  <FormMessage />
                </FormItem>
              )} />
              <FormField control={form.control} name="tax" render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('invoice.field.taxCent')}</FormLabel>
                  <FormControl><Input inputMode="decimal" {...field} value={field.value} placeholder="0.00" /></FormControl>
                  <FormMessage />
                </FormItem>
              )} />
              <FormField control={form.control} name="remark" render={({ field }) => (
                <FormItem className="md:col-span-2">
                  <FormLabel>{t('invoice.field.remark')}</FormLabel>
                  <FormControl><Textarea rows={2} {...field} value={field.value} maxLength={500} /></FormControl>
                  <FormMessage />
                </FormItem>
              )} />
            </FormGrid>
          </FormLayout>
        </form>
      </Form>
    </ResponsiveDialog>
  )
}
