import { useState } from 'react'
import { CalendarCheck, LockOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useClosePeriod, usePeriods, useReopenPeriod } from './settleApi'
import type { Period } from './types'

/**
 * 结账期间。结账 = 封账：该期间内的单据状态流转与财务写入都会被后端拦下（403）。
 * 反结账把封账的数据重新打开，所以它是独立权限（finance:reopen）+ 二次确认；
 * 前端不判断「能不能反结账」，后端 period.go 的状态机说了算。
 */
export default function PeriodPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const { data, isLoading } = usePeriods()
  const close = useClosePeriod()
  const reopen = useReopenPeriod()
  const [target, setTarget] = useState<Period | null>(null)
  const [remark, setRemark] = useState('')

  const onClose = async () => {
    if (!target) return
    try {
      await close.mutateAsync({ period: target.period, remark })
      toast.success(t('finance.period.closed', { period: target.period }))
      setTarget(null)
      setRemark('')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onReopen = async (row: Period) => {
    if (!(await confirm({ destructive: true, title: t('finance.period.reopen'), description: t('finance.period.reopenConfirm', { period: row.period }) }))) return
    try {
      await reopen.mutateAsync(row.period)
      toast.success(t('finance.period.reopened', { period: row.period }))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Period>[] = [
    { key: 'period', title: t('finance.field.period'), mobile: 'title', render: (r) => <span className="num font-medium">{r.period}</span> },
    { key: 'status', title: t('finance.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_period_status" value={r.status} /> },
    { key: 'closedByName', title: t('finance.period.closedBy'), mobile: 'hidden', render: (r) => r.closedByName || '-' },
    {
      key: 'closedAt', title: t('finance.period.closedAt'), mobile: 'hidden',
      render: (r) => (r.closedAt ? <span className="num">{new Date(r.closedAt).toLocaleString(i18n.language)}</span> : '-'),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('finance.periodMenu')}
        description={t('finance.periodDescription', { period: data?.openPeriod ?? '-' })}
      />

      <DataTable
        columns={columns}
        data={data?.rows ?? []}
        rowKey="period"
        loading={isLoading}
        columnSettingsKey="finance-periods"
        pagination={false}
        emptyText={t('finance.period.empty')}
        rowActions={(r) => (
          r.status === 'closed' ? (
            <Can perm="finance:reopen">
              <Button variant="outline" size="sm" className="h-11 px-3 md:h-8" disabled={reopen.isPending} onClick={() => onReopen(r)}>
                <LockOpen aria-hidden="true" />
                {t('finance.period.reopen')}
              </Button>
            </Can>
          ) : (
            <Can perm="finance:close">
              <Button variant="outline" size="sm" className="h-11 px-3 md:h-8" disabled={close.isPending} onClick={() => setTarget(r)}>
                <CalendarCheck aria-hidden="true" />
                {t('finance.period.close')}
              </Button>
            </Can>
          )
        )}
      />

      <ResponsiveDialog open={!!target} onOpenChange={() => setTarget(null)} title={t('finance.period.closeTitle', { period: target?.period ?? '' })}>
        <div className="flex flex-col gap-3">
          <p className="text-sm text-muted-foreground">{t('finance.period.closeHint')}</p>
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-xs text-muted-foreground">{t('finance.field.remark')}</span>
            <Input className="h-11 md:h-9" value={remark} onChange={(e) => setRemark(e.target.value)} placeholder={t('finance.period.remarkPlaceholder')} />
          </label>
          <div className="flex justify-end gap-2">
            <Button variant="outline" className="h-11 md:h-9" onClick={() => setTarget(null)}>{t('common.cancel')}</Button>
            <Button className="h-11 md:h-9" disabled={close.isPending} onClick={onClose}>{t('finance.period.close')}</Button>
          </div>
        </div>
      </ResponsiveDialog>
    </PageContainer>
  )
}
