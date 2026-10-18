import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DictSelect } from '@/framework/components/DictSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSavePartner, type Partner, type PartnerForm } from './api'

export interface PartnerFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Partner | null
}

interface FormValues {
  code: string
  name: string
  roles: string
  contact: string
  phone: string
  taxNo: string
  creditCode: string
  termDays: string
  status: string
}

const empty: FormValues = {
  code: '',
  name: '',
  roles: '',
  contact: '',
  phone: '',
  taxNo: '',
  creditCode: '',
  termDays: '',
  status: '',
}

function toValues(r: Partner): FormValues {
  return {
    code: r.code,
    name: r.name,
    roles: r.roles,
    contact: r.contact,
    phone: r.phone,
    taxNo: r.taxNo,
    creditCode: r.creditCode,
    termDays: String(r.termDays),
    status: r.status,
  }
}

function toBody(v: FormValues): PartnerForm {
  return {
    code: v.code.trim(),
    name: v.name.trim(),
    roles: v.roles,
    contact: v.contact.trim(),
    phone: v.phone.trim(),
    taxNo: v.taxNo.trim(),
    creditCode: v.creditCode.trim(),
    termDays: Math.trunc(Number(v.termDays) || 0),
    status: v.status,
  }
}

export function PartnerFormDialog({ open, onOpenChange, editing }: PartnerFormDialogProps) {
  const { t } = useTranslation()
  const save = useSavePartner()

  const schema = useMemo(
    () =>
      z.object({
        code: z.string().trim().max(255).min(1, t('partner.validation.codeRequired')),
        name: z.string().trim().max(255),
        roles: z.string(),
        contact: z.string().trim().max(255),
        phone: z.string().trim().max(255),
        taxNo: z.string().trim().max(255),
        creditCode: z.string().trim().max(255),
        termDays: z.string().regex(/^-?\d*$/),
        status: z.string(),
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

  const formId = 'partner-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('partner.action.edit') : t('partner.action.add')}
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
                  <FormLabel>{t('partner.field.code')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('partner.field.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="roles"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('partner.field.roles')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="biz_partner_role" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="contact"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('partner.field.contact')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="phone"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('partner.field.phone')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="taxNo"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('partner.field.taxNo')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="creditCode"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('partner.field.creditCode')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="termDays"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('partner.field.termDays')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="numeric" step={1} />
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
                  <FormLabel>{t('partner.field.status')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="sys_status" value={field.value as string} onChange={field.onChange} />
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
