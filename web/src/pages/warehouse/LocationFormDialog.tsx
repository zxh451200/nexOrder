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
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveLocation, type WarehouseLocation, type WarehouseLocationForm } from './locationApi'

export interface LocationFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: WarehouseLocation | null
}

interface FormValues {
  warehouseId: string
  code: string
  name: string
  zone: string
  sort: string
  status: string
  remark: string
}

const empty: FormValues = {
  warehouseId: '',
  code: '',
  name: '',
  zone: '',
  sort: '0',
  status: '1',
  remark: '',
}

function toValues(r: WarehouseLocation): FormValues {
  return {
    warehouseId: r.warehouseId,
    code: r.code,
    name: r.name,
    zone: r.zone,
    sort: String(r.sort),
    status: r.status || '1',
    remark: r.remark,
  }
}

function toBody(v: FormValues): WarehouseLocationForm {
  return {
    warehouseId: v.warehouseId,
    code: v.code.trim(),
    name: v.name.trim(),
    zone: v.zone.trim(),
    sort: Number(v.sort) || 0,
    status: v.status,
    remark: v.remark.trim(),
  }
}

export function LocationFormDialog({ open, onOpenChange, editing }: LocationFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveLocation()

  const schema = useMemo(
    () =>
      z.object({
        warehouseId: z.string().min(1, t('warehouse.locationValidation.warehouseRequired')),
        code: z.string().trim().min(1, t('warehouse.locationValidation.codeRequired')).max(64),
        name: z.string().trim().min(1, t('warehouse.locationValidation.nameRequired')).max(120),
        zone: z.string().trim().max(64),
        sort: z.string().regex(/^-?\d*$/, t('warehouse.locationValidation.sortInvalid')),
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

  const formId = 'warehouse-location-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('warehouse.location.action.edit') : t('warehouse.location.action.add')}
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
          <FormGrid cols={2}>
            <FormField
              control={form.control}
              name="warehouseId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('warehouse.locationField.warehouseId')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/warehouses" labelKey="name" value={field.value as string} onChange={field.onChange} />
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
                  <FormLabel>{t('warehouse.locationField.status')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="sys_status" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="code"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('warehouse.locationField.code')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} maxLength={64} />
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
                  <FormLabel>{t('warehouse.locationField.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} maxLength={120} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="zone"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('warehouse.locationField.zone')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} maxLength={64} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="sort"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('warehouse.locationField.sort')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="numeric" step={1} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="remark"
              render={({ field }) => (
                <FormItem className="md:col-span-2">
                  <FormLabel>{t('warehouse.locationField.remark')}</FormLabel>
                  <FormControl>
                    <Textarea {...field} value={field.value as string} rows={3} />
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
