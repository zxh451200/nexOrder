import { useQueryClient } from '@tanstack/react-query'
import { Undo2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { Button } from '@/framework/ui/button'
import { useWithdrawDoc } from '@/pages/flow/api'

/**
 * 详情页的「撤回审批」：单据已提交（submitted）时由发起人收回草稿。
 * 是否允许（本人/管理员、本轮无裁决）由后端判定；成功后刷新对应模块的详情查询。
 */
export function WithdrawButton({
  docType,
  docId,
  code,
  invalidateKey,
}: {
  docType: string
  docId: string
  code: string
  invalidateKey: string[]
}) {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const qc = useQueryClient()
  const withdraw = useWithdrawDoc()

  const run = async () => {
    if (!(await confirm({ destructive: true, description: t('flow.delegate.withdrawConfirm', { code }) }))) return
    try {
      await withdraw.mutateAsync({ docType, docId })
      await qc.invalidateQueries({ queryKey: invalidateKey })
      toast.success(t('flow.delegate.withdrawn'))
    } catch {
      // 非本人 / 已有裁决 / 状态已变，后端给出原因
    }
  }

  return (
    <Can perm="flow:withdraw">
      <Button variant="outline" className="h-11 md:h-9" disabled={withdraw.isPending} onClick={run}>
        <Undo2 aria-hidden="true" />
        {t('flow.action.withdraw')}
      </Button>
    </Can>
  )
}
