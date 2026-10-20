import { useEffect, useMemo, useState } from 'react'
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
import { Switch } from '@/framework/ui/switch'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { datePart } from '@/pages/_shared/doc'
import { LineItemsEditor, newLine, parseLines, type LineRow } from '@/pages/_shared/lineItems'
import { centsToText, priceText, qtyText, rateText, textToCents } from '@/pages/_shared/money'
import { useBill, useSaveBill } from './api'
import type { BillFormBody, BillItem, BillItemFormBody } from './types'

interface FormValues {
  partnerId: string
  direction: string
  docDate: string
  dueDate: string
  currency: string
  amount: string
  isOpening: boolean
  remark: string
}

const empty: FormValues = { partnerId: '', direction: 'receivable', docDate: '', dueDate: '', currency: 'CNY', amount: '', isOpening: false, remark: '' }

/** 明细行回显：账单明细的定点口径与销售一致，但字段更少，所以只做一次本地映射。 */
function lineFromBillItem(it: BillItem): LineRow {
  return {
    key: it.id || `b${it.lineNo}`,
    id: it.id,
    goodsId: it.goodsId,
    goodsName: '',
    skuId: '',
    uom: it.uom,
    qty: qtyText(it.qtyMilli),
    price: priceText(it.unitPriceMicro),
    discount: centsToText(it.discountCent),
    rate: rateText(it.taxRateMicro),
    remark: it.remark,
  }
}

export function BillFormDialog({ open, onOpenChange, editingId }: { open: boolean; onOpenChange: (o: boolean) => void; editingId?: string | null }) {
  const { t } = useTranslation()
  const save = useSaveBill()
  const { data: detail, isLoading } = useBill(open && editingId ? editingId : undefined)
  const [lines, setLines] = useState<LineRow[]>([])

  const schema = useMemo(
    () =>
      z.object({
        partnerId: z.string().min(1, t('finance.validation.partnerRequired')),
        direction: z.string().min(1, t('finance.validation.directionRequired')),
        docDate: z.string().min(1, t('finance.validation.docDateRequired')),
        dueDate: z.string(),
        currency: z.string().trim().max(3),
        amount: z.string().min(1, t('finance.validation.amountRequired')),
        isOpening: z.boolean(),
        remark: z.string(),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (!open) return
    if (!editingId) {
      form.reset(empty)
      setLines([])
      return
    }
    if (!detail) return
    form.reset({
      partnerId: detail.partnerId,
      direction: detail.direction,
      docDate: datePart(detail.docDate),
      dueDate: datePart(detail.dueDate),
      currency: detail.currency || 'CNY',
      amount: centsToText(detail.amountCent),
      isOpening: !!detail.isOpening,
      remark: detail.remark ?? '',
    })
    setLines((detail.items ?? []).map(lineFromBillItem))
  }, [open, editingId, detail, form])

  const onSubmit = form.handleSubmit(async (v) => {
    const amountCent = textToCents(v.amount)
    if (amountCent === null || amountCent === 0) {
      toast.error(t('finance.validation.amountNonZero'))
      return
    }
    // 明细行可选：整行没填商品也没填数量的空行不提交，避免后端按「每行都要有商品」拒绝。
    const filled = lines.filter((l) => l.goodsId || l.qty.trim() || l.price.trim())
    let items: BillItemFormBody[] = []
    if (filled.length > 0) {
      const parsed = parseLines(filled, 'finance')
      if (parsed.errorKey) {
        toast.error(t(parsed.errorKey))
        return
      }
      items = (parsed.items ?? []).map((x) => ({
        goodsId: x.goodsId, skuId: x.skuId, uom: x.uom, qtyMilli: x.qtyMilli,
        unitPriceMicro: x.unitPriceMicro, discountCent: x.discountCent, taxRateMicro: x.taxRateMicro, remark: x.remark,
      }))
    }
    const body: BillFormBody = {
      partnerId: v.partnerId,
      direction: v.direction,
      docDate: v.docDate || null,
      dueDate: v.dueDate || null,
      currency: v.currency.trim().toUpperCase() || 'CNY',
      amountCent,
      isOpening: v.isOpening,
      remark: v.remark,
      items,
    }
    try {
      await save.mutateAsync({ id: editingId ?? undefined, data: body })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'finance-bill-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editingId ? t('finance.bill.edit') : t('finance.bill.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="submit" form={formId} disabled={save.isPending || (!!editingId && isLoading)}>{t('common.save')}</Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint className="pb-2">
          <p className="text-xs text-muted-foreground">{t('finance.bill.periodHint')}</p>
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
              name="dueDate"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.dueDate')}</FormLabel>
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
              name="currency"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.currency')}</FormLabel>
                  <FormControl><Input maxLength={3} {...field} value={field.value as string} /></FormControl>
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

          <label className="flex min-h-11 items-center gap-2 text-sm text-foreground">
            <Switch checked={form.watch('isOpening')} onCheckedChange={(v) => form.setValue('isOpening', v, { shouldDirty: true })} />
            {t('finance.field.isOpening')}
          </label>

          <LineItemsEditor ns="finance" lines={lines} onChange={setLines} disabled={!!editingId && isLoading} />
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
