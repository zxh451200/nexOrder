import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DictSelect } from '@/framework/components/DictSelect'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { DatePicker } from '@/framework/components/DatePicker'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveFinance, type Finance, type FinanceForm } from './api'

export interface FinanceFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Finance | null
}

interface FormValues {
  code: string
  partnerId: string
  direction: string
  billDate: string
  dueDate: string
  ownerId: string
  status: string
  remark: string
}

const empty: FormValues = {
  code: '',
  partnerId: '',
  direction: '',
  billDate: '',
  dueDate: '',
  ownerId: '',
  status: '',
  remark: '',
}

function toValues(r: Finance): FormValues {
  return {
    code: r.code,
    partnerId: r.partnerId,
    direction: r.direction,
    billDate: r.billDate ?? '',
    dueDate: r.dueDate ?? '',
    ownerId: r.ownerId,
    status: r.status,
    remark: r.remark,
  }
}

function toBody(v: FormValues): FinanceForm {
  return {
    code: v.code.trim(),
    partnerId: v.partnerId,
    direction: v.direction,
    billDate: v.billDate || null,
    dueDate: v.dueDate || null,
    ownerId: v.ownerId,
    status: v.status,
    remark: v.remark,
  }
}

export function FinanceFormDialog({ open, onOpenChange, editing }: FinanceFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveFinance()

  const schema = useMemo(
    () =>
      z.object({
        code: z.string().trim().max(255).min(1, t('finance.validation.codeRequired')),
        partnerId: z.string(),
        direction: z.string(),
        billDate: z.string(),
        dueDate: z.string(),
        ownerId: z.string(),
        status: z.string(),
        remark: z.string(),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) form.reset(editing ? toValues(editing) : empty)
  }, [open, editing, form])

  const onSubmit = form.handleSubmit(async (v) => {
    try {
      await save.mutateAsync({ id: editing?.id, data: toBody(v) })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'finance-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('finance.action.edit') : t('finance.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          <FormGrid cols={1}>
            <FormField
              control={form.control}
              name="code"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.code')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="partnerId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.partnerId')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/partners" labelKey="name" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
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
                  <FormControl>
                    <DictSelect dict="biz_finance_direction" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="billDate"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.billDate')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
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
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="ownerId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.ownerId')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/users" labelKey="nickname" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="status"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.status')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="biz_doc_status" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="remark"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('finance.field.remark')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
                  </FormControl>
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
