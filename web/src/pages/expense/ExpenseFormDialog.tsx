import { useEffect, useMemo } from 'react'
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { datePart } from '@/pages/_shared/doc'
import { centsToText, textToCents } from '@/pages/_shared/money'
import { useExpense, useSaveExpense, type ExpenseForm, type ExpenseKind } from './api'

interface FormValues {
  kind: ExpenseKind
  category: string
  partnerId: string
  docDate: string
  amount: string
  method: string
  account: string
  remark: string
}

/** 本地日期（不是 UTC）：录单日期应当按用户所在时区的「今天」带出。 */
function today(): string {
  const d = new Date()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${d.getFullYear()}-${m}-${day}`
}

const emptyValues = (): FormValues => ({
  kind: 'expense', category: '', partnerId: '', docDate: today(), amount: '', method: '', account: '', remark: '',
})

export function ExpenseFormDialog({
  open,
  onOpenChange,
  editingId,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  editingId?: string | null
}) {
  const { t } = useTranslation()
  const save = useSaveExpense()
  const { data: detail, isLoading } = useExpense(open && editingId ? editingId : undefined)

  const schema = useMemo(
    () =>
      z.object({
        kind: z.enum(['expense', 'income']),
        category: z.string().trim().min(1, t('expense.validation.categoryRequired')).max(64, t('expense.validation.categoryTooLong')),
        partnerId: z.string(),
        docDate: z.string().min(1, t('expense.validation.docDateRequired')),
        amount: z.string().refine((v) => (textToCents(v) ?? 0) > 0, t('expense.validation.amountPositive')),
        method: z.string().max(64),
        account: z.string().max(128),
        remark: z.string().max(500, t('expense.validation.remarkTooLong')),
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
      kind: detail.kind,
      category: detail.category,
      // 后端把空往来单位序列化成 "0"，回填时要还原成空串，否则远程选择器会显示一个裸 0。
      partnerId: detail.partnerId && detail.partnerId !== '0' ? detail.partnerId : '',
      docDate: datePart(detail.docDate),
      amount: centsToText(detail.amountCent),
      method: detail.method,
      account: detail.account,
      remark: detail.remark,
    })
  }, [open, editingId, detail, form])

  const onSubmit = form.handleSubmit(async (values) => {
    const body: ExpenseForm = {
      kind: values.kind,
      category: values.category.trim(),
      partnerId: values.partnerId && values.partnerId !== '0' ? values.partnerId : undefined,
      docDate: values.docDate || null,
      amountCent: textToCents(values.amount) ?? 0,
      method: values.method.trim(),
      account: values.account.trim(),
      remark: values.remark,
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
      title={editingId ? t('expense.action.edit') : t('expense.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="submit" form="expense-form" disabled={save.isPending || (!!editingId && isLoading)}>{t('common.save')}</Button>
        </>
      }
    >
      <Form {...form}>
        <form id="expense-form" onSubmit={onSubmit}>
          <FormLayout showRequiredHint>
            <FormGrid cols={2}>
              <FormField control={form.control} name="kind" render={({ field }) => (
                <FormItem><FormLabel>{t('expense.field.kind')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger className="h-11 md:h-9"><SelectValue /></SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      <SelectItem value="expense">{t('expense.kind.expense')}</SelectItem>
                      <SelectItem value="income">{t('expense.kind.income')}</SelectItem>
                    </SelectContent>
                  </Select>
                  <FormMessage />
                </FormItem>
              )} />
              <FormField control={form.control} name="docDate" render={({ field }) => (
                <FormItem><FormLabel>{t('expense.field.docDate')}</FormLabel><FormControl><DatePicker value={field.value} onChange={field.onChange} /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="category" render={({ field }) => (
                <FormItem><FormLabel>{t('expense.field.category')}</FormLabel><FormControl><Input {...field} placeholder={t('expense.placeholder.category')} maxLength={64} /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="partnerId" render={({ field }) => (
                <FormItem><FormLabel>{t('expense.field.partnerName')}</FormLabel><FormControl>
                  <RemoteSelect url="/partners" labelKey="name" placeholder={t('expense.placeholder.partner')} value={field.value} onChange={field.onChange} />
                </FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="amount" render={({ field }) => (
                <FormItem><FormLabel>{t('expense.field.amountCent')}</FormLabel><FormControl><Input inputMode="decimal" {...field} value={field.value} placeholder="0.00" /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="method" render={({ field }) => (
                <FormItem><FormLabel>{t('expense.field.method')}</FormLabel><FormControl><Input {...field} placeholder={t('expense.placeholder.method')} maxLength={64} /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="account" render={({ field }) => (
                <FormItem><FormLabel>{t('expense.field.account')}</FormLabel><FormControl><Input {...field} placeholder={t('expense.placeholder.account')} maxLength={128} /></FormControl><FormMessage /></FormItem>
              )} />
              <FormField control={form.control} name="remark" render={({ field }) => (
                <FormItem className="md:col-span-2"><FormLabel>{t('expense.field.remark')}</FormLabel><FormControl><Textarea rows={2} {...field} value={field.value} maxLength={500} /></FormControl><FormMessage /></FormItem>
              )} />
            </FormGrid>
          </FormLayout>
        </form>
      </Form>
    </ResponsiveDialog>
  )
}
