import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { DictSelect } from '@/framework/components/DictSelect'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { TreeSelect } from '@/framework/components/TreeSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import { touchInput } from '@/pages/_shared/doc'
import { centsToText, textToCents } from '@/pages/_shared/money'
import type { FlowNode, NodeForm } from './api'

/**
 * 审批节点的编辑器（流程定义脱离节点没有意义，所以节点随流程整体提交）。
 *
 * 审批方式 / 审批人来源的取值来自字典 biz_flow_mode / biz_approver_source：
 * 这里只渲染 DictSelect，选项由后端字典给，前端不写死取值数组。
 * 金额区间以「分」落库（dto.NodeForm.amountFromCent / amountToCent），
 * 录入时按元换算（@/pages/_shared/money），上限留空 = 不限（后端把 0 当无上限）。
 */

export interface NodeDraft {
  key: string
  nodeNo: number
  name: string
  mode: string
  approverSource: string
  approverRefs: string[]
  amountFromText: string
  amountToText: string
  timeoutHours: string
  remark: string
}

export const newNodeDraft = (nodeNo: number): NodeDraft => ({
  key: `n${nodeNo}-${Math.random().toString(36).slice(2, 8)}`,
  nodeNo,
  name: '',
  mode: '',
  approverSource: '',
  approverRefs: [],
  amountFromText: '0',
  amountToText: '',
  timeoutHours: '0',
  remark: '',
})

export const nodeToDraft = (n: FlowNode): NodeDraft => ({
  key: n.id,
  nodeNo: n.nodeNo,
  name: n.name,
  mode: n.mode,
  approverSource: n.approverSource,
  approverRefs: n.approverRefs ?? [],
  amountFromText: centsToText(n.amountFromCent),
  amountToText: n.amountToCent > 0 ? centsToText(n.amountToCent) : '',
  timeoutHours: String(n.timeoutHours ?? 0),
  remark: n.remark ?? '',
})

export function draftToForm(d: NodeDraft, index: number): NodeForm {
  return {
    nodeNo: d.nodeNo > 0 ? d.nodeNo : index + 1,
    name: d.name.trim(),
    mode: d.mode,
    approverSource: d.approverSource,
    approverRefs: d.approverRefs,
    amountFromCent: textToCents(d.amountFromText) ?? 0,
    amountToCent: d.amountToText.trim() === '' ? 0 : (textToCents(d.amountToText) ?? 0),
    timeoutHours: Number.parseInt(d.timeoutHours, 10) > 0 ? Number.parseInt(d.timeoutHours, 10) : 0,
    remark: d.remark.trim(),
  }
}

/** 返回第一条不合法的提示（已翻译）；全部合法返回 null。后端还会做同一套校验，这里只是少跑一次空请求。 */
export function validateNodes(nodes: NodeDraft[], t: (key: string, options?: Record<string, unknown>) => string): string | null {
  for (let i = 0; i < nodes.length; i += 1) {
    const d = nodes[i]
    if (!d.name.trim()) return t('flow.validation.nodeName', { no: i + 1 })
    if (!d.mode) return t('flow.validation.nodeMode', { no: i + 1 })
    if (!d.approverSource) return t('flow.validation.nodeSource', { no: i + 1 })
    if (d.approverRefs.length === 0) return t('flow.validation.nodeApprover', { no: i + 1 })
    const from = textToCents(d.amountFromText)
    const to = d.amountToText.trim() === '' ? 0 : textToCents(d.amountToText)
    if (from === null || from < 0) return t('flow.validation.nodeAmountFrom', { no: i + 1 })
    if (to === null || to < 0) return t('flow.validation.nodeAmountTo', { no: i + 1 })
    if (to !== 0 && to < from) return t('flow.validation.nodeAmountRange', { no: i + 1 })
  }
  return null
}

function Field({ label, htmlFor, children }: { label: string; htmlFor?: string; children: React.ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Label htmlFor={htmlFor}>{label}</Label>
      {children}
    </div>
  )
}

export interface FlowNodeEditorProps {
  nodes: NodeDraft[]
  onChange: (nodes: NodeDraft[]) => void
}

export function FlowNodeEditor({ nodes, onChange }: FlowNodeEditorProps) {
  const { t } = useTranslation()
  const patch = (key: string, p: Partial<NodeDraft>) => onChange(nodes.map((n) => (n.key === key ? { ...n, ...p } : n)))
  const removeAt = (key: string) => onChange(nodes.filter((n) => n.key !== key))

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-foreground">{t('flow.node.section')}</h3>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-11 px-3 md:h-9"
          onClick={() => onChange([...nodes, newNodeDraft(nodes.length + 1)])}
        >
          <Plus aria-hidden="true" />
          {t('flow.node.add')}
        </Button>
      </div>

      <p className="text-xs text-muted-foreground">{t('flow.node.hint')}</p>

      {nodes.length === 0 ? <p className="rounded-md border border-dashed border-border p-3 text-sm text-muted-foreground">{t('flow.node.empty')}</p> : null}

      {nodes.map((n, i) => (
        <div key={n.key} className="flex flex-col gap-3 rounded-lg border border-border bg-card p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-medium text-foreground">{t('flow.node.title', { no: i + 1 })}</span>
            <Button type="button" variant="ghost" size="icon" className="h-11 w-11 text-destructive md:h-9 md:w-9" aria-label={t('common.delete')} onClick={() => removeAt(n.key)}>
              <Trash2 aria-hidden="true" />
            </Button>
          </div>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label={t('flow.field.nodeNo')}>
              <Input className={touchInput} type="number" min={1} value={String(n.nodeNo)} onChange={(e) => patch(n.key, { nodeNo: Number(e.target.value) || 0 })} />
            </Field>
            <Field label={t('flow.field.nodeName')}>
              <Input className={touchInput} value={n.name} onChange={(e) => patch(n.key, { name: e.target.value })} />
            </Field>
            <Field label={t('flow.field.mode')}>
              <DictSelect dict="biz_flow_mode" value={n.mode} onChange={(v) => patch(n.key, { mode: String(v ?? '') })} placeholder={t('common.pleaseSelect')} />
            </Field>
            <Field label={t('flow.field.approverSource')}>
              <DictSelect dict="biz_approver_source" value={n.approverSource} onChange={(v) => patch(n.key, { approverSource: String(v ?? ''), approverRefs: [] })} placeholder={t('common.pleaseSelect')} />
            </Field>
            <Field label={t('flow.field.approvers')}>
              {n.approverSource === 'role' ? (
                <RemoteSelect url="/roles" labelKey="name" multiple value={n.approverRefs} onChange={(v) => patch(n.key, { approverRefs: (v as string[]) ?? [] })} placeholder={t('common.pleaseSelect')} />
              ) : null}
              {n.approverSource === 'dept' ? (
                <TreeSelect url="/depts/tree" labelKey="name" multiple value={n.approverRefs} onChange={(v) => patch(n.key, { approverRefs: (v as string[]) ?? [] })} placeholder={t('common.pleaseSelect')} />
              ) : null}
              {n.approverSource === 'user' ? (
                <RemoteSelect url="/users" labelKey="nickname" multiple value={n.approverRefs} onChange={(v) => patch(n.key, { approverRefs: (v as string[]) ?? [] })} placeholder={t('common.pleaseSelect')} />
              ) : null}
              {!n.approverSource ? <Input disabled placeholder={t('flow.field.approverSource')} className={touchInput} /> : null}
            </Field>
            <Field label={t('flow.field.timeoutHours')}>
              <Input className={touchInput} type="number" min={0} value={n.timeoutHours} onChange={(e) => patch(n.key, { timeoutHours: e.target.value })} />
            </Field>
            <Field label={t('flow.field.amountFrom')}>
              <Input className={touchInput} inputMode="decimal" value={n.amountFromText} onChange={(e) => patch(n.key, { amountFromText: e.target.value })} />
            </Field>
            <Field label={t('flow.field.amountTo')}>
              <Input className={touchInput} inputMode="decimal" value={n.amountToText} placeholder={t('flow.field.amountUnlimited')} onChange={(e) => patch(n.key, { amountToText: e.target.value })} />
            </Field>
            <div className="md:col-span-full">
              <Field label={t('flow.field.nodeRemark')}>
                <Textarea rows={2} value={n.remark} onChange={(e) => patch(n.key, { remark: e.target.value })} />
              </Field>
            </div>
          </div>
        </div>
      ))}
    </div>
  )
}
