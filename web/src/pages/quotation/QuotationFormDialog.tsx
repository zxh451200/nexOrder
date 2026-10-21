import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DatePicker } from '@/framework/components/DatePicker'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { datePart } from '@/pages/_shared/doc'
import { centsToText } from '@/pages/_shared/money'
import {
  LineItemsEditor,
  lineFromItem,
  newLine,
  parseDiscountInput,
  parseLines,
  type LineRow,
} from '@/pages/_shared/lineItems'
import { useQuotation, useSaveQuotation, type QuotationForm } from './api'

interface FormValues {
  code: string
  docDate: string
  validUntil: string
  customerId: string
  warehouseId: string
  ownerId: string
  discount: string
  remark: string
}

const empty: FormValues = { code: '', docDate: '', validUntil: '', customerId: '', warehouseId: '', ownerId: '', discount: '', remark: '' }

export function QuotationFormDialog({
  open,
  onOpenChange,
  editingId,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  editingId?: string | null
}) {
  const { t } = useTranslation()
  const save = useSaveQuotation()
  const { data: detail, isLoading } = useQuotation(open && editingId ? editingId : undefined)
  const [lines, setLines] = useState<LineRow[]>([newLine()])

  const schema = useMemo(
    () =>
      z.object({
        code: z.string().trim().max(64),
        docDate: z.string().min(1, t('quotation.validation.docDateRequired')),
        validUntil: z.string(),
        customerId: z.string().min(1, t('quotation.validation.customerRequired')),
        warehouseId: z.string(),
        ownerId: z.string(),
        discount: z.string(),
        remark: z.string(),
      }),
    [t],
  )
  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (!open) return
    if (!editingId) {
      form.reset(empty)
      setLines([newLine()])
      return
    }
    if (!detail) return
    form.reset({
      code: detail.code,
      docDate: datePart(detail.docDate),
      validUntil: detail.validUntil ? datePart(detail.validUntil) : '',
      customerId: detail.customerId,
      warehouseId: detail.warehouseId,
      ownerId: detail.ownerId,
      discount: centsToText(detail.discountCent),
      remark: detail.remark,
    })
    setLines(
      detail.items.map((it) =>
        lineFromItem({
          id: it.id, goodsId: it.goodsId, skuId: it.skuId, batchId: it.batchId, uom: it.uom,
          qtyMilli: it.qtyMilli, uom2: it.uom2, qty2Milli: it.qty2Milli,
          unitPriceMicro: it.unitPriceMicro, discountCent: it.discountCent,
          taxRateMicro: it.taxRateMicro, costMicro: 0, remark: it.remark,
        }),
      ),
    )
  }, [open, editingId, detail, form])

  const onSubmit = form.handleSubmit(async (values) => {
    const parsed = parseLines(lines, 'quotation')
    if (parsed.errorKey) {
      toast.error(t(parsed.errorKey))
      return
    }
    const body: QuotationForm = {
      code: values.code.trim(),
      docDate: values.docDate || null,
      validUntil: values.validUntil || null,
      customerId: values.customerId,
      warehouseId: values.warehouseId || undefined,
      ownerId: values.ownerId || undefined,
      discountCent: parseDiscountInput(values.discount) ?? 0,
      remark: values.remark,
      items: parsed.items ?? [],
    }
    try {
      await save.mutateAsync({ id: editingId ?? undefined, data: body })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch {
      // 后端给出原因
    }
  })

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editingId ? t('quotation.action.edit') : t('quotation.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="submit" form="quotation-form" disabled={save.isPending || (!!editingId && isLoading)}>{t('common.save')}</Button>
        </>
      }
    >
      <Form {...form}>
        <form id="quotation-form" onSubmit={onSubmit}>
          <FormLayout showRequiredHint>
            <FormGrid cols={2}>
              <FormField control={form.control} name="code" render={({ field }) => (
                <FormItem><FormLabel>{t('quotation.field.code')}</FormLabel><FormControl><Input {...field} placeholder={t('quotation.codePlaceholder')} /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="docDate" render={({ field }) => (
                <FormItem><FormLabel>{t('quotation.field.docDate')}</FormLabel><FormControl><DatePicker value={field.value} onChange={field.onChange} /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="validUntil" render={({ field }) => (
                <FormItem><FormLabel>{t('quotation.field.validUntil')}</FormLabel><FormControl><DatePicker value={field.value} onChange={field.onChange} /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="customerId" render={({ field }) => (
                <FormItem><FormLabel>{t('quotation.field.customerName')}</FormLabel><FormControl>
                  <RemoteSelect url="/partners" labelKey="name" params={{ roles: 'customer' }} value={field.value} onChange={field.onChange} />
                </FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="warehouseId" render={({ field }) => (
                <FormItem><FormLabel>{t('quotation.field.warehouseName')}</FormLabel><FormControl>
                  <RemoteSelect url="/warehouses" labelKey="name" value={field.value} onChange={field.onChange} />
                </FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="ownerId" render={({ field }) => (
                <FormItem><FormLabel>{t('quotation.field.ownerName')}</FormLabel><FormControl>
                  <RemoteSelect url="/users" labelKey="nickname" value={field.value} onChange={field.onChange} />
                </FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="discount" render={({ field }) => (
                <FormItem><FormLabel>{t('quotation.field.discountCent')}</FormLabel><FormControl><Input inputMode="decimal" {...field} value={field.value} placeholder="0.00" /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="remark" render={({ field }) => (
                <FormItem className="md:col-span-2"><FormLabel>{t('quotation.field.remark')}</FormLabel><FormControl><Textarea rows={2} {...field} value={field.value} /></FormControl><FormMessage /></FormItem>
              )} />
            </FormGrid>
            <LineItemsEditor ns="quotation" lines={lines} onChange={setLines} disabled={!!editingId && isLoading} />
          </FormLayout>
        </form>
      </Form>
    </ResponsiveDialog>
  )
}
