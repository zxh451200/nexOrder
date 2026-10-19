import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Switch } from '@/framework/ui/switch'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useFlow, useSaveFlow, type Flow, type FlowForm } from './api'
import { DocTypeSelect } from './DocTypePicker'
import { draftToForm, FlowNodeEditor, newNodeDraft, nodeToDraft, validateNodes, type NodeDraft } from './FlowNodeEditor'

interface BasicValues {
  code: string
  name: string
  docType: string
  enabled: boolean
  remark: string
}

const empty: BasicValues = { code: '', name: '', docType: '', enabled: true, remark: '' }

export interface FlowFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** 列表行（只有 code/name/docType/enabled/remark/nodeCount）；节点在打开时按 id 取详情 */
  editing?: Flow | null
}

export function FlowFormDialog({ open, onOpenChange, editing }: FlowFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveFlow()
  const detail = useFlow(open ? editing?.id : undefined)
  const [nodes, setNodes] = useState<NodeDraft[]>([newNodeDraft(1)])

  const schema = useMemo(
    () =>
      z.object({
        code: z.string().trim().max(120).min(1, t('flow.validation.codeRequired')),
        name: z.string().trim().max(120).min(1, t('flow.validation.nameRequired')),
        docType: z.string().min(1, t('flow.validation.docTypeRequired')),
        enabled: z.boolean(),
        remark: z.string().max(500),
      }),
    [t],
  )

  const form = useForm<BasicValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (!open) return
    form.reset(editing ? { code: editing.code, name: editing.name, docType: editing.docType, enabled: editing.enabled, remark: editing.remark } : empty)
  }, [open, editing, form])

  // 节点只在详情回来后覆盖，避免每次渲染都把用户已经编辑过的行冲掉
  useEffect(() => {
    if (!open) return
    const list = detail.data?.nodes ?? []
    setNodes(list.length ? list.map(nodeToDraft) : [newNodeDraft(1)])
  }, [open, detail.data])

  const onSubmit = form.handleSubmit(async (v) => {
    const err = validateNodes(nodes, t)
    if (err) {
      toast.error(err)
      return
    }
    const body: FlowForm = {
      code: v.code.trim(),
      name: v.name.trim(),
      docType: v.docType,
      enabled: v.enabled,
      remark: v.remark.trim(),
      nodes: nodes.map((d, i) => draftToForm(d, i)),
    }
    try {
      await save.mutateAsync({ id: editing?.id, data: body })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch {
      // 编码重复 / 有待办在跑不许改节点 / 解析不出在职审批人，错误文案由后端给并已弹 toast
    }
  })

  const formId = 'flow-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={editing ? t('flow.action.edit') : t('flow.action.add')}
      description={t('flow.form.description')}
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
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint className="gap-5">
          <FormGrid cols={2}>
            <FormField
              control={form.control}
              name="code"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('flow.field.code')}</FormLabel>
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
                  <FormLabel>{t('flow.field.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="docType"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('flow.field.docType')}</FormLabel>
                  <FormControl>
                    <DocTypeSelect value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <FormItem className="flex items-center justify-between gap-3">
                  <FormLabel>{t('flow.field.enabled')}</FormLabel>
                  <FormControl>
                    <Switch checked={field.value as boolean} onCheckedChange={field.onChange} />
                  </FormControl>
                </FormItem>
              )}
            />
            <div className="md:col-span-full">
              <FormField
                control={form.control}
                name="remark"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('flow.field.remark')}</FormLabel>
                    <FormControl>
                      <Textarea rows={2} {...field} value={field.value as string} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
          </FormGrid>

          <FlowNodeEditor nodes={nodes} onChange={setNodes} />
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
