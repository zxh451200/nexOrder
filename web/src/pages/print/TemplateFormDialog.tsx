import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Alert, AlertDescription } from '@/framework/ui/alert'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Switch } from '@/framework/ui/switch'
import { Textarea } from '@/framework/ui/textarea'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { touchInput } from '../_shared/doc'
import { useDocTypes, useSaveTemplate, useValidateTemplate, type PrintTemplate } from './api'
import { FieldCheatSheet } from './FieldCheatSheet'
import { FormSelect } from './FormSelect'
import { MARGIN_FIELDS, PAGE_SIZES, blank, parseElements, toBody, toValues, type Values } from './formModel'

export interface TemplateFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: PrintTemplate | null
}

const errMsg = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback)

export function TemplateFormDialog({ open, onOpenChange, editing }: TemplateFormDialogProps) {
  const { t } = useTranslation()
  const validate = useValidateTemplate()
  const save = useSaveTemplate()
  const docTypes = useDocTypes()
  // 后端校验原文（含元素级报错）逐字显示在这里，前端不另写一套模板语法校验
  const [serverError, setServerError] = useState('')
  const { register, handleSubmit, watch, reset, setValue, formState } = useForm<Values>({ defaultValues: blank })
  const errors = formState.errors

  useEffect(() => {
    if (!open) return
    setServerError('')
    reset(editing ? toValues(editing) : blank)
  }, [open, editing, reset])

  const values = watch()
  const meta = (docTypes.data ?? []).find((d) => d.docType === values.docType)
  const docTypeOptions = (docTypes.data ?? []).map((d) => ({ value: d.docType, label: `${d.title}（${d.docType}）` }))

  const onValid = async (v: Values) => {
    if (!v.docType) {
      setServerError(t('docprint.validation.required'))
      return
    }
    let elements
    try {
      elements = parseElements(v.elementsText)
    } catch {
      setServerError(t('docprint.elements.invalidJson'))
      return
    }
    const body = toBody(v, elements)
    setServerError('')
    // 先校验再保存：校验不过就不写库，报错原文留在弹窗里
    try {
      await validate.mutateAsync(body)
    } catch (e) {
      setServerError(errMsg(e, t('common.operateFailed')))
      return
    }
    try {
      await save.mutateAsync({ id: editing?.id, data: body })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      setServerError(errMsg(e, t('common.operateFailed')))
    }
  }

  const required = { required: t('docprint.validation.required') }
  const show = (name: keyof Values) => {
    const e = errors[name]
    return e ? <p className="text-[0.8rem] font-medium text-destructive">{String(e.message ?? t('docprint.validation.required'))}</p> : null
  }
  const formId = 'docprint-template-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editing ? t('docprint.action.edit') : t('docprint.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending || validate.isPending}>
            {validate.isPending ? t('common.loading') : t('common.save')}
          </Button>
        </>
      }
    >
      <FormLayout id={formId} onSubmit={handleSubmit(onValid)}>
        {serverError ? (
          <Alert variant="destructive">
            <AlertDescription className="whitespace-pre-wrap break-words">{serverError}</AlertDescription>
          </Alert>
        ) : null}

        <FormGrid cols={2}>
          <div className="space-y-2">
            <Label htmlFor="code">{t('docprint.field.code')}</Label>
            <Input id="code" className={touchInput} {...register('code', required)} />
            {show('code')}
          </div>
          <div className="space-y-2">
            <Label htmlFor="name">{t('docprint.field.name')}</Label>
            <Input id="name" className={touchInput} {...register('name', required)} />
            {show('name')}
          </div>
          <FormSelect
            id="docType"
            label={t('docprint.field.docType')}
            placeholder={t('common.pleaseSelect')}
            value={values.docType}
            options={docTypeOptions}
            onChange={(v) => setValue('docType', v, { shouldValidate: true })}
          />
          <FormSelect
            id="pageSize"
            label={t('docprint.field.pageSize')}
            value={values.pageSize}
            options={PAGE_SIZES.map((s) => ({ value: s, label: s }))}
            onChange={(v) => setValue('pageSize', v)}
          />
          <FormSelect
            id="orientation"
            label={t('docprint.field.orientation')}
            value={values.orientation}
            options={[
              { value: 'portrait', label: t('docprint.orientation.portrait') },
              { value: 'landscape', label: t('docprint.orientation.landscape') },
            ]}
            onChange={(v) => setValue('orientation', v)}
          />
          <div className="grid grid-cols-2 gap-3 md:col-span-2">
            {MARGIN_FIELDS.map((k) => (
              <div key={k} className="space-y-2">
                <Label htmlFor={k}>{t(`docprint.field.${k}`)}</Label>
                <Input id={k} type="number" inputMode="decimal" min={0} max={50} className={touchInput} {...register(k)} />
              </div>
            ))}
          </div>
          <div className="space-y-2">
            <Label htmlFor="headerText">{t('docprint.field.headerText')}</Label>
            <Input id="headerText" className={touchInput} {...register('headerText')} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="footerText">{t('docprint.field.footerText')}</Label>
            <Input id="footerText" className={touchInput} {...register('footerText')} />
          </div>
          <div className="flex min-h-11 items-center justify-between gap-3 md:col-span-2">
            <Label htmlFor="showLogo">{t('docprint.field.showLogo')}</Label>
            <Switch id="showLogo" className="h-7 w-12" checked={values.showLogo} onCheckedChange={(v) => setValue('showLogo', v)} />
          </div>
          <div className="flex min-h-11 items-center justify-between gap-3 md:col-span-2">
            <Label htmlFor="enabled">{t('docprint.field.enabled')}</Label>
            <Switch id="enabled" className="h-7 w-12" checked={values.enabled} onCheckedChange={(v) => setValue('enabled', v)} />
          </div>
        </FormGrid>

        <div className="space-y-2">
          <Label htmlFor="elementsText">{t('docprint.field.elements')}</Label>
          <Textarea id="elementsText" rows={10} className="font-mono text-xs" {...register('elementsText')} />
          <FieldCheatSheet meta={meta} />
        </div>

        <div className="space-y-2">
          <Label htmlFor="remark">{t('common.remark')}</Label>
          <Textarea id="remark" rows={2} {...register('remark')} />
        </div>
      </FormLayout>
    </ResponsiveDialog>
  )
}
