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
import { useSaveCategory, type Category, type CategoryForm } from './api'

export interface CategoryFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Category | null
}

interface FormValues {
  name: string
  kind: string
  parentId: string
  status: string
}

const empty: FormValues = {
  name: '',
  kind: '',
  parentId: '',
  status: '',
}

function toValues(r: Category): FormValues {
  return {
    name: r.name,
    kind: r.kind,
    parentId: r.parentId,
    status: r.status,
  }
}

function toBody(v: FormValues): CategoryForm {
  return {
    name: v.name.trim(),
    kind: v.kind,
    parentId: v.parentId,
    status: v.status,
  }
}

export function CategoryFormDialog({ open, onOpenChange, editing }: CategoryFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveCategory()

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().trim().max(255).min(1, t('category.validation.nameRequired')),
        kind: z.string(),
        parentId: z.string(),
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

  const formId = 'category-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('category.action.edit') : t('category.action.add')}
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
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('category.field.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="kind"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('category.field.kind')}</FormLabel>
                  <FormControl>
                    <DictSelect dict="biz_category_kind" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="parentId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('category.field.parentId')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/categories" labelKey="name" value={field.value as string} onChange={field.onChange} />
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
                  <FormLabel>{t('category.field.status')}</FormLabel>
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
