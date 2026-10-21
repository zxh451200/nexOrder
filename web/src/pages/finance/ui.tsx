import { useTranslation } from 'react-i18next'
import { DictTag } from '@/framework/components/DictTag'
import { Button } from '@/framework/ui/button'
import { moneyText } from '@/pages/_shared/money'
import { families } from './types'

/**
 * 财务页面自己的小构件。
 *
 * _shared 里没有「往来侧切换」与「合计卡片」这两种形态，就地补一份最小的实现，
 * 不去改共享文件；金额显示仍然只走 _shared/money 的一处换算，页面里不出现 /100。
 */

/** 金额（分）的分位显示；负数（红字账单、反冲行）用语义色标出来。 */
export function Amount({ cent, className = '' }: { cent: number; className?: string }) {
  const { i18n } = useTranslation()
  const v = cent ?? 0
  return (
    <span className={`num ${v < 0 ? 'text-destructive' : ''} ${className}`}>{moneyText(v, i18n.language)}</span>
  )
}

/** 往来方向标签（应收 / 应付 / 预收 / 预付）。 */
export function DirectionTag({ value }: { value?: string | null }) {
  return <DictTag dict="biz_finance_direction" value={value} />
}

/** 合计块：一个口径一个格子，手机上两列一排，桌面自动加宽。 */
export function SummaryBox({ label, cent, text, hint }: { label: string; cent?: number; text?: string; hint?: string }) {
  return (
    <div className="min-w-0 rounded-lg border border-border bg-card p-3">
      <div className="truncate text-xs text-muted-foreground">{label}</div>
      {text ? <div className="num text-base font-semibold md:text-lg">{text}</div> : <Amount cent={cent ?? 0} className="text-base font-semibold md:text-lg" />}
      {hint ? <div className="mt-1 text-[11px] text-muted-foreground">{hint}</div> : null}
    </div>
  )
}

export function SummaryGrid({ children }: { children: React.ReactNode }) {
  return <div className="grid grid-cols-2 gap-2 md:grid-cols-4 md:gap-3">{children}</div>
}

/**
 * 应收侧 / 应付侧切换：账龄与对账单的口径来自后端（aging.go 的 familyOf），
 * 这里只负责把两个取值做成 44px 高的触控按钮，不判断哪张单属于哪一侧。
 */
export function FamilyPicker({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-wrap gap-2" role="group" aria-label={t('finance.family.label')}>
      {families.map((f) => (
        <Button
          key={f}
          type="button"
          size="sm"
          variant={value === f ? 'default' : 'outline'}
          className="h-11 min-w-24 px-4 md:h-9"
          aria-pressed={value === f}
          onClick={() => onChange(f)}
        >
          {t(`finance.family.${f}`)}
        </Button>
      ))}
    </div>
  )
}
