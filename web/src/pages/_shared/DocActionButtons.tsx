import { useTranslation } from 'react-i18next'
import { Can } from '@/framework/auth/Can'
import { Button } from '@/framework/ui/button'
import { actionOrder, destructiveActions, type DocAction } from './doc'

/**
 * 单据动作按钮组（sales / purchase 共用）。
 *
 * 显示哪些按钮完全由后端决定：View.actions 就是 docflow.Allowed(status) 的结果，
 * 这里只做两件事——按固定顺序渲染、再用 <Can> 按权限码 <模块>:<动作> 过滤。
 * 前端不写状态机：照抄一份「draft 才能提交」的判断就等于第二份规则，
 * 后端改了矩阵前端不会跟着改，最后出现按钮能点但接口 409 的界面。
 */

export interface DocActionButtonsProps {
  /** 模块命名空间，同时用作 locale 前缀与权限码前缀：'sales' | 'purchase' */
  ns: string
  /** 后端返回的当前可用动作（View.actions） */
  actions?: string[]
  onRun: (action: DocAction) => void
  disabled?: boolean
  /** icon：列表行内的紧凑按钮；text：详情页的文字按钮 */
  variant?: 'icon' | 'text'
  /** 只在 actions 里挑选这几个动作（列表页可以不显示红冲之类高危动作） */
  only?: DocAction[]
}

export function DocActionButtons({ ns, actions, onRun, disabled, variant = 'text', only }: DocActionButtonsProps) {
  const { t } = useTranslation()
  const available = actions ?? []
  const list = actionOrder.filter((a) => available.includes(a) && (!only || only.includes(a)))
  if (list.length === 0) return null

  return (
    <>
      {list.map((a) => (
        <Can key={a} perm={`${ns}:${a}`}>
          {variant === 'icon' ? (
            <Button
              variant="ghost"
              size="sm"
              className="h-11 min-w-11 px-3 md:h-9"
              disabled={disabled}
              // 高危动作（驳回/作废/红冲）在图标形态下也用文字标出来，只靠图标容易误点
              onClick={() => onRun(a)}
            >
              {t(`${ns}.action.${a}`)}
            </Button>
          ) : (
            <Button
              variant={destructiveActions.includes(a) ? 'destructive' : 'default'}
              disabled={disabled}
              onClick={() => onRun(a)}
            >
              {t(`${ns}.action.${a}`)}
            </Button>
          )}
        </Can>
      ))}
    </>
  )
}
