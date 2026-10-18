import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DictSelect } from '@/framework/components/DictSelect'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveWarehouse, type Warehouse, type WarehouseForm } from './api'

export interface WarehouseFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Warehouse | null
}

interface FormValues {
  code: string
  name: string
  managerId: string
  address: string
  status: string
}

const empty: FormValues = {
  code: '',
  name: '',
  managerId: '',
  address: '',
  status: '',
}

function toValues(r: Warehouse): FormValues {
  return {
    code: r.code,
    name: r.name,
    managerId: r.managerId,
    address: r.address,
    status: r.status,
  }
}

function toBody(v: FormValues): WarehouseForm {
  return {
    code: v.code.trim(),
    name: v.name.trim(),
    managerId: v.managerId,
    address: v.address.trim(),
    status: v.status,
  }
}

export function WarehouseFormDialog({ open, onOpenChange, editing }: WarehouseFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveWarehouse()

  const schema = useMemo(
    () =>
      z.object({
        code: z.string().trim().max(255).min(1, t('warehouse.validation.codeRequired')),
        name: z.string().trim().max(255),
        managerId: z.string(),
        address: z.string().trim().max(255),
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

  const formId = 'warehouse-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('warehouse.action.edit') : t('warehouse.action.add')}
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
                  <FormLabel>{t('warehouse.field.code')}</FormLabel>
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
                  <FormLabel>{t('warehouse.field.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="managerId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('warehouse.field.managerId')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/users" labelKey="nickname" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="address"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('warehouse.field.address')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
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
                  <FormLabel>{t('warehouse.field.status')}</FormLabel>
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
