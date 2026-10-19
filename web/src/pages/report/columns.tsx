/**
 * 列表列定义单独一处：列本身只是展示，业务判断（能不能跑、能删哪些）都在页面里按权限走。
 *
 * 「不裁剪范围」这个标记必须显示出来：库存结存这类快照表没有单据归属列，
 * 后端会如实回 scoped=false，界面上不说，用户就会以为这张表也按自己的范围裁过。
 */
import { useTranslation } from 'react-i18next'
import { DictTag } from '@/framework/components/DictTag'
import type { Column } from '@/framework/components/DataTable'
import { Badge } from '@/framework/ui/badge'
import { fmtDate } from '@/pages/_shared/doc'
import type { ReportView } from './api'
import { datasetLabel } from './format'

export function useReportColumns(): Column<ReportView>[] {
  const { t, i18n } = useTranslation()
  return [
    {
      key: 'name',
      title: t('report.field.name'),
      mobile: 'title',
      render: (r) => <span className="font-medium">{r.name}</span>,
    },
    {
      key: 'code',
      title: t('report.field.code'),
      mobile: 'sub',
      render: (r) => <span className="num text-muted-foreground">{r.code}</span>,
    },
    {
      key: 'dataset',
      title: t('report.field.dataset'),
      mobile: 'normal',
      render: (r) => (
        <span className="flex items-center gap-1">
          {datasetLabel(t, r.dataset, r.datasetTitle)}
          {!r.scoped ? <Badge variant="outline">{t('report.unscoped')}</Badge> : null}
        </span>
      ),
    },
    {
      key: 'chart',
      title: t('report.field.chart'),
      mobile: 'hidden',
      render: (r) => (r.chart ? <DictTag dict="biz_chart_type" value={r.chart} /> : '-'),
    },
    {
      key: 'enabled',
      title: t('report.field.enabled'),
      mobile: 'hidden',
      render: (r) => <Badge variant={r.enabled ? 'success' : 'secondary'}>{r.enabled ? t('report.yes') : t('report.no')}</Badge>,
    },
    {
      key: 'shared',
      title: t('report.field.shared'),
      mobile: 'hidden',
      render: (r) => (r.shared ? t('report.yes') : t('report.no')),
    },
    { key: 'ownerName', title: t('report.field.ownerName'), mobile: 'hidden', render: (r) => r.ownerName || '-' },
    {
      key: 'updatedAt',
      title: t('report.field.updatedAt'),
      mobile: 'sub',
      render: (r) => <span className="num">{fmtDate(r.updatedAt, i18n.language, true)}</span>,
    },
  ]
}
