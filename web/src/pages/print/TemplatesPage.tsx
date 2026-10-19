import { useState } from 'react'
import { Pencil, Plus, Printer, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { fmtDate, touchInput } from '../_shared/doc'
import { useDeleteTemplates, useDocTypes, useTemplateList, type PrintTemplate, type TemplateQuery } from './api'
import { PrintArea, type PrintAreaProps } from './PrintArea'
import { TemplateFormDialog } from './TemplateFormDialog'

const errMsg = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback)

/** Radix 的 SelectItem 不接受空串值，用星号表示「不筛」。 */
const ALL = '*'

export default function TemplatesPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const docTypes = useDocTypes()
  const remove = useDeleteTemplates()
  const [draft, setDraft] = useState<TemplateQuery>({ docType: ALL })
  const [filters, setFilters] = useState<TemplateQuery>({ docType: ALL })
  const [selected, setSelected] = useState<string[]>([])
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<PrintTemplate | null>(null)
  const [preset, setPreset] = useState<PrintAreaProps['preset']>()

  const query = (q: TemplateQuery): TemplateQuery => ({
    keyword: q.keyword ?? '',
    ...(q.docType && q.docType !== ALL ? { docType: String(q.docType) } : {}),
  })

  const { data, isLoading } = useTemplateList({ ...query(filters), page, pageSize })

  const openForm = (row: PrintTemplate | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      // 后端只有单条 DELETE，批量删除就逐条发（数量受页面分页上限约束）
      for (const id of ids) await remove.mutateAsync([id])
      setSelected([])
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(errMsg(e, t('common.operateFailed')))
    }
  }

  const columns: Column<PrintTemplate>[] = [
    { key: 'code', title: t('docprint.field.code'), mobile: 'title' },
    { key: 'name', title: t('docprint.field.name'), mobile: 'sub' },
    { key: 'docTitle', title: t('docprint.field.docType'), render: (r) => r.docTitle || r.docType },
    {
      key: 'pageSize',
      title: t('docprint.field.pageSize'),
      render: (r) => `${r.pageSize} · ${t(`docprint.orientation.${r.orientation}`)}`,
    },
    { key: 'enabled', title: t('docprint.field.enabled'), render: (r) => (r.enabled ? t('common.yes') : t('common.no')) },
    { key: 'updatedAt', title: t('common.updatedAt'), render: (r) => fmtDate(r.updatedAt, i18n.language) },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('docprint.menuTemplates')}
        description={t('docprint.templates.description')}
        actions={
          <Can perm="docprint:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('docprint.action.add')}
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
          setDraft({ docType: ALL })
          setFilters({ docType: ALL })
          setPage(1)
          setSelected([])
        }}
      >
        <Input
          className="md:w-56"
          value={String(draft.keyword ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('docprint.templates.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <div className="flex flex-col gap-1.5 md:w-52">
          <Label htmlFor="tpl-doctype">{t('docprint.field.docType')}</Label>
          <Select value={String(draft.docType ?? ALL)} onValueChange={(v) => setDraft((d) => ({ ...d, docType: v }))}>
            <SelectTrigger id="tpl-doctype" className={touchInput}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>{t('docprint.filter.allDocTypes')}</SelectItem>
              {(docTypes.data ?? []).map((d) => (
                <SelectItem key={d.docType} value={d.docType}>
                  {d.title}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="docprint-templates"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        selection={{ selected, onChange: setSelected }}
        emptyText={t('docprint.templates.empty')}
        rowActions={(r) => (
          <>
            <Can perm="docprint:design">
              <Button
                variant="ghost"
                size="icon"
                className="h-11 w-11 md:h-9 md:w-9"
                aria-label={t('docprint.action.useForPrint')}
                onClick={() => setPreset({ docType: r.docType, templateId: r.id, nonce: Date.now() })}
              >
                <Printer aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="docprint:edit">
              <Button variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="docprint:edit">
              <Button variant="ghost" size="icon" className="h-11 w-11 text-destructive md:h-9 md:w-9" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <PrintArea preset={preset} />

      <TemplateFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
