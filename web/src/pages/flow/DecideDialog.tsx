import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DictTag } from '@/framework/components/DictTag'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import { moneyText } from '@/pages/_shared/money'
import { useDecideTask, type FlowTask } from './api'
import { DocTypeTag } from './DocTypePicker'

/**
 * 审批裁决（POST /flow/tasks/:id/decide，body 是 dto.DecideForm：approve + comment）。
 *
 * 驳回后单据回到哪个状态由后端 docflow 转移矩阵决定，这里只写「以后端结果为准」的说明，
 * 前端不判状态机、也不根据状态自己猜能不能点（能不能点看后端给的 isCurrent）。
 */

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-3 border-b border-border py-2 last:border-b-0">
      <span className="shrink-0 text-sm text-muted-foreground">{label}</span>
      <span className="min-w-0 flex-1 text-end text-sm text-foreground">{children}</span>
    </div>
  )
}

export interface DecideDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  task: FlowTask | null
  /** true = 通过，false = 驳回 */
  approve: boolean
}

export function DecideDialog({ open, onOpenChange, task, approve }: DecideDialogProps) {
  const { t, i18n } = useTranslation()
  const decide = useDecideTask()
  const [comment, setComment] = useState('')

  useEffect(() => {
    if (open) setComment('')
  }, [open, task?.id])

  const run = async () => {
    if (!task) return
    if (!approve && !comment.trim()) {
      toast.error(t('flow.validation.commentRequired'))
      return
    }
    try {
      const res = await decide.mutateAsync({ id: task.id, approve, comment: comment.trim() })
      toast.success(
        res.nodePassed
          ? t('flow.decide.nodePassed', { next: res.nextNodeNo })
          : t('flow.decide.nodeWaiting', { left: res.remainingInNode }),
      )
      onOpenChange(false)
    } catch {
      // 任务不属于我 / 不是当前节点 / 状态推不动，都由后端拒绝并给出文案
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={approve ? t('flow.decide.approveTitle') : t('flow.decide.rejectTitle')}
      description={task?.docCode}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" variant={approve ? 'default' : 'destructive'} disabled={decide.isPending} onClick={run}>
            {approve ? t('flow.action.approve') : t('flow.action.reject')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <div className="rounded-lg border border-border bg-muted/40 px-3">
          <Row label={t('flow.field.docCode')}>
            <span className="num">{task?.docCode || '-'}</span>
          </Row>
          <Row label={t('flow.field.docType')}>
            <DocTypeTag value={task?.docType} />
          </Row>
          <Row label={t('flow.field.amount')}>{moneyText(task?.docAmountCent ?? 0, i18n.language)}</Row>
          <Row label={t('flow.field.flowName')}>{task?.flowName || '-'}</Row>
          <Row label={t('flow.field.nodeName')}>
            {task?.nodeName || '-'}
            <DictTag dict="biz_flow_mode" value={task?.mode} className="ms-2" />
          </Row>
          <Row label={t('flow.field.approverName')}>{task?.approverName || '-'}</Row>
        </div>

        <p className="text-xs text-muted-foreground">{approve ? t('flow.decide.approveHint') : t('flow.decide.rejectHint')}</p>

        <div className="flex flex-col gap-2">
          <Label htmlFor="flow-decide-comment">
            {t('flow.field.comment')}
            {!approve ? <span className="ms-1 text-destructive">*</span> : null}
          </Label>
          <Textarea
            id="flow-decide-comment"
            rows={3}
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder={approve ? t('flow.decide.commentOptional') : t('flow.decide.commentRequired')}
          />
        </div>
      </div>
    </ResponsiveDialog>
  )
}
