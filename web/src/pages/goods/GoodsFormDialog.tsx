import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DictSelect } from '@/framework/components/DictSelect'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Uploader } from '@/framework/components/Uploader'
import type { UploadedFile } from '@/framework/upload/types'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { qtyText, textToQtyMilli } from '@/pages/_shared/money'
import { useSaveGoods, type Goods, type GoodsForm } from './api'

export interface GoodsFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Goods | null
}

interface FormValues {
  code: string
  name: string
  spec: string
  barCode: string
  unit: string
  categoryId: string
  costMethod: string
  shelfLifeDays: string
  safetyStock: string
  status: string
  remark: string
  image: UploadedFile[]
}

const empty: FormValues = {
  code: '',
  name: '',
  spec: '',
  barCode: '',
  unit: '',
  categoryId: '',
  costMethod: '',
  shelfLifeDays: '',
  safetyStock: '',
  status: '',
  remark: '',
  image: [],
}

function toValues(r: Goods): FormValues {
  return {
    code: r.code,
    name: r.name,
    spec: r.spec,
    barCode: r.barCode,
    unit: r.unit,
    categoryId: r.categoryId,
    costMethod: r.costMethod,
    shelfLifeDays: String(r.shelfLifeDays),
    safetyStock: qtyText(r.safetyStockMilli ?? 0),
    status: r.status,
    remark: r.remark,
    image: r.image,
  }
}

function toBody(v: FormValues): GoodsForm {
  return {
    code: v.code.trim(),
    name: v.name.trim(),
    spec: v.spec.trim(),
    barCode: v.barCode.trim(),
    unit: v.unit,
    categoryId: v.categoryId,
    costMethod: v.costMethod,
    shelfLifeDays: Math.trunc(Number(v.shelfLifeDays) || 0),
    safetyStockMilli: textToQtyMilli(v.safetyStock) ?? 0,
    status: v.status,
    remark: v.remark,
    image: v.image,
  }
}

export function GoodsFormDialog({ open, onOpenChange, editing }: GoodsFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveGoods()

  const schema = useMemo(
    () =>
      z.object({
        code: z.string().trim().max(255).min(1, t('goods.validation.codeRequired')),
        name: z.string().trim().max(255),
        spec: z.string().trim().max(255),
        barCode: z.string().trim().max(255),
        unit: z.string(),
        categoryId: z.string(),
        costMethod: z.string(),
        shelfLifeDays: z.string().regex(/^-?\d*$/),
        safetyStock: z.string().regex(/^-?\d*(\.\d{0,3})?$/),
        status: z.string(),
        remark: z.string(),
        image: z.array(z.custom<UploadedFile>()),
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

  const formId = 'goods-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('goods.action.edit') : t('goods.action.add')}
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
                  <FormLabel>{t('goods.field.code')}</FormLabel>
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
                  <FormLabel>{t('goods.field.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="spec"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.spec')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="barCode"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.barCode')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="unit"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.unit')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="biz_unit" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="categoryId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.categoryId')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/categories" labelKey="name" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="costMethod"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.costMethod')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="biz_cost_method" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="shelfLifeDays"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.shelfLifeDays')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="numeric" step={1} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="safetyStock"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.safetyStock')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step={0.001} min={0} />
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
                  <FormLabel>{t('goods.field.status')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="sys_status" value={field.value as string} onChange={field.onChange} />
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
                  <FormLabel>{t('goods.field.remark')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="image"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('goods.field.image')}</FormLabel>
                  <FormControl>
                    <Uploader kind="image" visibility="public" value={field.value as UploadedFile[]} onChange={field.onChange} />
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
