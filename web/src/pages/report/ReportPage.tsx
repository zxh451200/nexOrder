/**
 * 报表定义列表页。
 *
 * 一行就是一张能反复运行的报表：点行进结果页（POST /reports/:code/run），
 * 铅笔打开定义编辑器，垃圾桶删除（单条按 code、批量按 id，两套接口不同）。
 * 「数据集」筛选项也来自 /report-datasets，不让人手打数据集名。
 */
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Pencil, Play, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDataset, useDeleteReport, useDeleteReports, useReportList, type ReportQuery, type ReportView } from './api'
import { useReportColumns } from './columns'
import { EnumPicker } from './EnumPicker'
import { ReportFormDialog } from './ReportFormDialog'
import { datasetLabel } from './format'

export default function ReportPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<ReportQuery>({})
  const [filters, setFilters] = useState<ReportQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<ReportView | null>(null)
  const { datasets } = useDataset()
  const { data, isLoading } = useReportList({ ...filters, page, pageSize })
  const dropOne = useDeleteReport()
  const dropMany = useDeleteReports()

  const openForm = (row: ReportView | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const removeOne = async (row: ReportView) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await dropOne.mutateAsync(row.code)
      setSelected((s) => s.filter((x) => x !== row.id))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const removeBatch = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await dropMany.mutateAsync(ids)
      setSelected([])
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns = useReportColumns()

  return (
    <PageContainer>
      <PageHeader
        title={t('report.menu')}
        description={t('report.description')}
        actions={
          <Can perm="report:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('report.action.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
          setSelected([])
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
          setSelected([])
        }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('report.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <div className="md:w-52">
          <EnumPicker
            options={datasets.map((d) => ({ value: d.name, label: datasetLabel(t, d.name, d.title) }))}
            value={draft.dataset ? [draft.dataset] : []}
            onChange={(v) => setDraft((d) => ({ ...d, dataset: v[0] ?? '' }))}
            title={t('report.field.dataset')}
          />
        </div>
        <DictSelect
          className="md:w-36"
          dict="biz_chart_type"
          placeholder={t('report.field.chart')}
          value={draft.chart as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, chart: String(v ?? '') }))}
        />
        <EnumPicker
          className="md:w-36"
          options={[
            { value: 'true', label: t('report.enabledOn') },
            { value: 'false', label: t('report.enabledOff') },
          ]}
          value={draft.enabled ? [draft.enabled] : []}
          onChange={(v) => setDraft((d) => ({ ...d, enabled: v[0] ?? '' }))}
          title={t('report.field.enabled')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="report-list"
        pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="report:delete">
            <Button variant="destructive" size="sm" onClick={() => removeBatch(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('report.empty')}
        onRowClick={(r) => navigate(`/report/${encodeURIComponent(r.code)}/run`)}
        rowActions={(r) => (
          <>
            <Can perm="report:run">
              <Button variant="ghost" size="icon" aria-label={t('report.btn.run')} onClick={() => navigate(`/report/${encodeURIComponent(r.code)}/run`)}>
                <Play aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="report:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="report:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => removeOne(r)}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <ReportFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
