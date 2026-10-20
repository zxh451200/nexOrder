import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import { useAddSignTask, useTransferTask, type FlowTask } from './api'

export type DelegateMode = 'transfer' | 'addSign'

/**
 * 转签 / 加签：选一个在职用户（后端校验在职与同节点去重），原因可选。
 * 两者只是接口与文案不同，表单相同。
 */
export function DelegateDialog({
  open,
  onOpenChange,
  task,
  mode,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  task: FlowTask | null
  mode: DelegateMode
}) {
  const { t } = useTranslation()
  const transfer = useTransferTask()
  const addSign = useAddSignTask()
  const [userId, setUserId] = useState('')
  const [comment, setComment] = useState('')
  const pending = transfer.isPending || addSign.isPending

  useEffect(() => {
    if (open) {
      setUserId('')
      setComment('')
    }
  }, [open, task?.id, mode])

  const run = async () => {
    if (!task) return
    if (!userId) {
      toast.error(t('flow.validation.delegateUserRequired'))
      return
    }
    try {
      if (mode === 'transfer') {
        await transfer.mutateAsync({ id: task.id, toUserId: userId, comment: comment.trim() })
      } else {
        await addSign.mutateAsync({ id: task.id, userId, comment: comment.trim() })
      }
      toast.success(mode === 'transfer' ? t('flow.delegate.transferred') : t('flow.delegate.added'))
      onOpenChange(false)
    } catch {
      // 非本人 / 不是当前节点 / 目标已停用，都由后端拒绝并给出文案
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={mode === 'transfer' ? t('flow.delegate.transferTitle') : t('flow.delegate.addSignTitle')}
      description={task?.docCode}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" disabled={pending} onClick={run}>
            {mode === 'transfer' ? t('flow.action.transfer') : t('flow.action.addSign')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-xs text-muted-foreground">
          {mode === 'transfer' ? t('flow.delegate.transferHint') : t('flow.delegate.addSignHint')}
        </p>
        <div className="flex flex-col gap-2">
          <Label>{mode === 'transfer' ? t('flow.delegate.toUser') : t('flow.delegate.addUser')}</Label>
          <RemoteSelect url="/users" labelKey="nickname" value={userId} onChange={(v: string) => setUserId(v)} />
        </div>
        <div className="flex flex-col gap-2">
          <Label htmlFor="flow-delegate-comment">{t('flow.field.comment')}</Label>
          <Textarea
            id="flow-delegate-comment"
            rows={2}
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder={t('flow.delegate.commentPlaceholder')}
          />
        </div>
      </div>
    </ResponsiveDialog>
  )
}
