import { useState } from 'react'
import { Download } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { fmtDate, touchInput } from '../_shared/doc'
import { fetchLogFile, useDocTypes, usePrintLogs, type PrintLog } from './api'
import { safeName, saveBlob } from './pdf'

const errMsg = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback)
const ALL = '*'

const hasFile = (r: PrintLog) => !!r.fileId && r.fileId !== '0'

export default function LogsPage() {
  const { t, i18n } = useTranslation()
  const docTypes = useDocTypes()
  const [draft, setDraft] = useState({ docType: ALL, templateCode: '' })
  const [filters, setFilters] = useState({ docType: ALL, templateCode: '' })
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [downloading, setDownloading] = useState('')

  const { data, isLoading } = usePrintLogs({
    page,
    pageSize,
    ...(filters.docType !== ALL ? { docType: filters.docType } : {}),
    ...(filters.templateCode ? { templateCode: filters.templateCode } : {}),
  })

  const titleOf = (code: string) => (docTypes.data ?? []).find((d) => d.docType === code)?.title ?? code

  const download = async (r: PrintLog) => {
    setDownloading(r.id)
    try {
      const blob = await fetchLogFile(r.id)
      // 产物文件名与后端留痕命名一致：单据类型-单据编号.pdf
      saveBlob(blob, safeName(`${r.docType}-${r.docCode}.pdf`))
    } catch (e) {
      toast.error(errMsg(e, t('common.operateFailed')))
    } finally {
      setDownloading('')
    }
  }

  const columns: Column<PrintLog>[] = [
    { key: 'docCode', title: t('docprint.logs.docCode'), mobile: 'title' },
    { key: 'docType', title: t('docprint.field.docType'), mobile: 'sub', render: (r) => titleOf(r.docType) },
    { key: 'templateCode', title: t('docprint.logs.templateCode'), mobile: 'normal' },
    { key: 'copies', title: t('docprint.logs.copies'), mobile: 'normal' },
    { key: 'printedAt', title: t('docprint.logs.printedAt'), mobile: 'normal', render: (r) => fmtDate(r.printedAt, i18n.language, true) },
    { key: 'remark', title: t('common.remark'), mobile: 'normal' },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('docprint.menuLogs')} description={t('docprint.logs.description')} />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
        }}
        onReset={() => {
          setDraft({ docType: ALL, templateCode: '' })
          setFilters({ docType: ALL, templateCode: '' })
          setPage(1)
        }}
      >
        <div className="flex flex-col gap-1.5 md:w-52">
          <Label htmlFor="log-doctype">{t('docprint.field.docType')}</Label>
          <Select value={draft.docType} onValueChange={(v) => setDraft((d) => ({ ...d, docType: v }))}>
            <SelectTrigger id="log-doctype" className={touchInput}>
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
        <Input
          className="md:w-52"
          value={draft.templateCode}
          onChange={(e) => setDraft((d) => ({ ...d, templateCode: e.target.value }))}
          placeholder={t('docprint.logs.templateCode')}
          aria-label={t('docprint.logs.templateCode')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="docprint-logs"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('docprint.logs.empty')}
        rowActions={(r) =>
          hasFile(r) ? (
            <Button
              variant="ghost"
              size="icon"
              className="h-11 w-11 md:h-9 md:w-9"
              aria-label={t('common.download')}
              disabled={downloading === r.id}
              onClick={() => download(r)}
            >
              <Download aria-hidden="true" />
            </Button>
          ) : (
            <span className="text-xs text-muted-foreground">{t('docprint.logs.noFile')}</span>
          )
        }
      />
    </PageContainer>
  )
}
