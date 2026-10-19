/**
 * 报表定义编辑器。
 *
 * 数据集 / 维度 / 度量 / 过滤列全部来自 GET /report-datasets 的元数据（下拉选择，
 * 不允许手输字段名）：后端 reportset 是白名单，手输的名字只会换来一句 400。
 *
 * 「保存前调后端校验」这一条由保存本身承担：POST/PUT /reports 在写库之前会跑
 * Service.Check（两个引擎各编译一遍），所以校验与保存是同一次请求，
 * 编译不过时后端返回的原文会被原样显示在表单里（不翻译、不改写，方便对账）。
 */
import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DictSelect } from '@/framework/components/DictSelect'
import { FormGrid, FormGridFull, FormLayout, FormSection } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Switch } from '@/framework/ui/switch'
import { Textarea } from '@/framework/ui/textarea'
import { useDataset, useSaveReport, type ReportForm, type ReportView } from './api'
import { EnumPicker } from './EnumPicker'
import { FilterEditor } from './FilterEditor'
import { datasetLabel, fieldLabel } from './format'
import { emptyForm, fromView, toBody, validateFormValues } from './formModel'

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** 传入即编辑（列表页的 View 已含全部配置，不必再 GET 一次） */
  editing: ReportView | null
}

export function ReportFormDialog({ open, onOpenChange, editing }: Props) {
  const { t } = useTranslation()
  const save = useSaveReport()
  const { datasets, ds } = useDataset(editing?.dataset)
  const [form, setForm] = useState<ReportForm>(emptyForm)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!open) return
    setError('')
    setForm(editing ? fromView(editing) : emptyForm)
  }, [open, editing])

  const patch = (next: Partial<ReportForm>) => setForm((cur) => ({ ...cur, ...next }))

  // 换数据集等于换一套白名单，旧数据集里选的维度/度量/过滤列必须清空
  const onDataset = (name: string) => {
    if (name === form.dataset) return
    patch({ dataset: name, groupBy: [], metrics: [], filters: [] })
  }

  const onSubmit = async () => {
    const msg = validateFormValues(form, ds?.filters ?? [], t)
    setError(msg)
    if (msg) return
    try {
      await save.mutateAsync({ code: editing?.code, data: toBody(form) })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      // 白名单/编译错误原文直接显示：这是后端唯一的把关处，前端不重复解释
      setError(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  // FormLayout 渲染的是真 form：拦住原生提交，否则在输入框按回车会刷新整页
  const handleSubmit = (e: { preventDefault: () => void }) => {
    e.preventDefault()
    void onSubmit()
  }

  const field = (key: keyof ReportForm, node: ReactNode) => (
    <div className="flex flex-col gap-1">
      <span className="text-xs text-muted-foreground">{t(`report.field.${key}`)}</span>
      {node}
    </div>
  )

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editing ? t('report.action.edit') : t('report.action.add')}
      description={t('report.formDescription')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" onClick={onSubmit} disabled={save.isPending}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <FormLayout onSubmit={handleSubmit} className="md:pt-1">
        <FormSection title={t('report.section.basic')}>
          <FormGrid>
            {field('name', <Input value={form.name} onChange={(e) => patch({ name: e.target.value })} maxLength={120} />)}
            {field('code', <Input value={form.code} onChange={(e) => patch({ code: e.target.value })} maxLength={64} placeholder={t('report.placeholder.codeAuto')} />)}
            {field(
              'dataset',
              <EnumPicker
                options={datasets.map((d) => ({ value: d.name, label: datasetLabel(t, d.name, d.title) }))}
                value={form.dataset ? [form.dataset] : []}
                onChange={(v) => onDataset(v[0] ?? '')}
                title={t('report.field.dataset')}
              />,
            )}
            {field('chart', <DictSelect dict="biz_chart_type" value={form.chart} onChange={(v) => patch({ chart: String(v ?? '') })} allowClear={false} />)}
            <FormGridFull>{field('remark', <Textarea className="min-h-24 text-base md:text-sm" value={form.remark} onChange={(e) => patch({ remark: e.target.value })} maxLength={2000} />)}</FormGridFull>
          </FormGrid>
          <div className="flex flex-col gap-3 md:flex-row md:gap-6">
            <label className="flex min-h-11 items-center gap-2 text-sm">
              <Switch checked={form.enabled} onCheckedChange={(v) => patch({ enabled: v })} />
              {t('report.field.enabled')}
            </label>
            <label className="flex min-h-11 items-center gap-2 text-sm">
              <Switch checked={form.shared} onCheckedChange={(v) => patch({ shared: v })} />
              {t('report.field.shared')}
            </label>
          </div>
        </FormSection>

        <FormSection title={t('report.section.fields')} description={form.dataset ? t('report.section.fieldsHint') : t('report.pickDatasetFirst')}>
          <FormGrid>
            {field(
              'groupBy',
              <EnumPicker
                options={(ds?.dims ?? []).map((d) => ({ value: d.name, label: fieldLabel(t, d.label) }))}
                value={form.groupBy}
                onChange={(v) => patch({ groupBy: v })}
                multiple
                disabled={!ds}
                searchable
                title={t('report.field.groupBy')}
              />,
            )}
            {field(
              'metrics',
              <EnumPicker
                options={(ds?.metrics ?? []).map((m) => ({ value: m.name, label: fieldLabel(t, m.label) }))}
                value={form.metrics}
                onChange={(v) => patch({ metrics: v })}
                multiple
                disabled={!ds}
                searchable
                title={t('report.field.metrics')}
              />,
            )}
          </FormGrid>
        </FormSection>

        <FormSection title={t('report.section.filters')}>
          <FilterEditor fields={ds?.filters ?? []} value={form.filters} onChange={(v) => patch({ filters: v })} />
        </FormSection>

        {error ? (
          <p role="alert" className="rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
            {error}
          </p>
        ) : null}
      </FormLayout>
    </ResponsiveDialog>
  )
}
