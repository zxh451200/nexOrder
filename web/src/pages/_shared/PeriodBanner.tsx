import { useQuery } from '@tanstack/react-query'
import { CalendarClock } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { api } from '@/framework/request/http'

interface CurrentPeriod {
  period: string
}

/**
 * 当前开账期间横幅（录单页顶部）。
 *
 * 为什么要有：单据日期落进已结账的期间，后端会在保存/审核时 403，
 * 但录单的人（销售/采购/仓管）往往没有财务权限，看不到财务页面上的期间状态，
 * 只会在点保存的那一刻被打回。横幅把这件事提前说明。
 *
 * 数据来自 GET /finance/periods/current（登录即可读，只返回一个月，不含财务数据）；
 * 这里只做「单据日期与开账期间是否一致」的提示，不判断能不能保存——那仍由后端决定。
 */
export function PeriodBanner({ docDate }: { docDate?: string | null }) {
  const { t } = useTranslation()
  const { data } = useQuery({
    queryKey: ['finance', 'period', 'current'],
    queryFn: () => api.get<CurrentPeriod>('/finance/periods/current'),
    staleTime: 5 * 60_000,
    retry: false,
  })
  if (!data) return null

  const period = data.period
  const docPeriod = (docDate ?? '').slice(0, 7)
  const closed = period === ''
  const mismatch = !closed && docPeriod !== '' && docPeriod !== period

  const tone = closed || mismatch
    ? 'border-destructive/40 bg-destructive/10 text-destructive'
    : 'border-border bg-muted text-muted-foreground'

  return (
    <p role="status" className={`flex items-center gap-2 rounded-lg border px-3 py-2 text-xs ${tone}`}>
      <CalendarClock className="h-4 w-4 shrink-0" aria-hidden="true" />
      <span>
        {closed ? t('period.closed') : t('period.current', { period })}
        {mismatch ? ` · ${t('period.mismatch', { docPeriod, period })}` : null}
      </span>
    </p>
  )
}
