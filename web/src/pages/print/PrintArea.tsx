import { useEffect, useState } from 'react'
import { Download, ExternalLink, Eye, Printer, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Link, useSearchParams } from 'react-router-dom'
import { Can } from '@/framework/auth/Can'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/framework/ui/card'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { touchInput } from '../_shared/doc'
import { renderPdf, useBatchPrint, useDocTypes, useTemplateList } from './api'
import { DocCandidateTable } from './DocCandidateTable'
import { hasDocSource } from './docPicker'
import { FormSelect } from './FormSelect'
import { safeName, usePdfBlob } from './pdf'

const errMsg = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback)

/** 模板列表页点「用它打印」带过来的预选；nonce 变一次套用一次。 */
export interface PrintAreaProps {
  preset?: { docType: string; templateId: string; nonce: number }
}

export function PrintArea({ preset }: PrintAreaProps) {
  const { t } = useTranslation()
  const docTypes = useDocTypes()
  const batch = useBatchPrint()
  const { pdf, show, clear } = usePdfBlob()
  // 单据详情页的「打印」按钮带着 ?docType=&docId= 进来：一次读入，之后用户改单据类型就不再套用。
  const [searchParams] = useSearchParams()
  const [fromDoc, setFromDoc] = useState<{ docType: string; docId: string } | null>(null)
  const [docType, setDocType] = useState('')
  const [templateId, setTemplateId] = useState('')
  const [copies, setCopies] = useState('1')
  const [input, setInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [manualDocId, setManualDocId] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    const dt = (searchParams.get('docType') ?? '').trim()
    const id = (searchParams.get('docId') ?? '').trim()
    if (!dt || !id) return
    setFromDoc({ docType: dt, docId: id })
    setDocType(dt)
  }, [searchParams])

  useEffect(() => {
    if (!docType && docTypes.data?.length) setDocType(docTypes.data[0].docType)
  }, [docTypes.data, docType])

  useEffect(() => {
    if (!preset) return
    setDocType(preset.docType)
    setTemplateId(preset.templateId)
    clear()
  }, [preset]) // eslint-disable-line react-hooks/exhaustive-deps -- clear 每次渲染都是新函数，进依赖表会变成每帧重跑

  const templates = useTemplateList({ docType, enabled: '1', page: 1, pageSize: 100 })
  // 从单据页进来时默认选中第一份启用模板：用户仍可在下拉里换；没有模板时下面会提示先建模板。
  useEffect(() => {
    if (!fromDoc || docType !== fromDoc.docType || templateId) return
    const first = templates.data?.list?.[0]
    if (first) setTemplateId(first.id)
  }, [fromDoc, docType, templateId, templates.data])
  const browsable = hasDocSource(docType)
  const copiesNum = Math.min(20, Math.max(1, Math.trunc(Number(copies) || 1)))

  const print = async (docId: string, code: string, preview: boolean) => {
    if (!templateId) return toast.error(t('docprint.printArea.needTemplate'))
    if (!docId) return toast.error(t('docprint.printArea.needDoc'))
    setBusy(true)
    try {
      const blob = await renderPdf({ templateId, docType, docId, copies: copiesNum, preview })
      show(blob, safeName(`${docType}-${code || docId}.pdf`))
      toast.success(preview ? t('docprint.printArea.previewOk') : t('docprint.printArea.printed'))
    } catch (e) {
      toast.error(errMsg(e, t('common.operateFailed')))
    } finally {
      setBusy(false)
    }
  }

  const runBatch = async (ids: string[]) => {
    if (!templateId) return toast.error(t('docprint.printArea.needTemplate'))
    if (!ids.length) return toast.error(t('docprint.printArea.needDoc'))
    try {
      const r = await batch.mutateAsync({ templateId, docType, docIds: ids, copies: copiesNum })
      toast.success(t('docprint.printArea.queued', { jobId: r.jobId }))
    } catch (e) {
      toast.error(errMsg(e, t('common.operateFailed')))
    }
  }

  const pickDocType = (v: string) => {
    setDocType(v)
    setTemplateId('')
    setManualDocId('')
    clear()
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('docprint.printArea.title')}</CardTitle>
        <CardDescription>{t('docprint.printArea.description')}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-4">
          <FormSelect
            id="print-doctype"
            label={t('docprint.field.docType')}
            value={docType}
            options={(docTypes.data ?? []).map((d) => ({ value: d.docType, label: d.title }))}
            onChange={pickDocType}
          />
          <FormSelect
            id="print-template"
            label={t('docprint.printArea.template')}
            placeholder={t('common.pleaseSelect')}
            value={templateId}
            options={(templates.data?.list ?? []).map((x) => ({ value: x.id, label: `${x.name}（${x.code}）` }))}
            onChange={setTemplateId}
          />
          <div className="space-y-2">
            <Label htmlFor="print-copies">{t('docprint.printArea.copies')}</Label>
            <Input id="print-copies" type="number" min={1} max={20} inputMode="numeric" className={touchInput} value={copies} onChange={(e) => setCopies(e.target.value)} />
          </div>
          <div className="flex items-end gap-2">
            <Input
              className={touchInput}
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder={t('docprint.printArea.docSearch')}
              aria-label={t('common.keyword')}
            />
            <Button type="button" variant="outline" size="icon" className="h-11 w-11 shrink-0 md:h-9 md:w-9" aria-label={t('common.search')} onClick={() => setKeyword(input.trim())}>
              <Search aria-hidden="true" />
            </Button>
          </div>
        </div>

        {fromDoc && docType === fromDoc.docType ? (
          <div className="flex flex-col gap-3 rounded-md border border-primary/40 bg-primary/5 p-3 md:flex-row md:items-center">
            <div className="min-w-0 flex-1">
              <p className="text-sm font-medium text-foreground">{t('docprint.printArea.presetDoc')}</p>
              <p className="num text-xs text-muted-foreground">{fromDoc.docId}</p>
            </div>
            <Can perm="docprint:list">
              <div className="flex flex-wrap gap-2">
                <Button type="button" variant="outline" className="h-11 md:h-9" disabled={busy || !templateId} onClick={() => print(fromDoc.docId, '', true)}>
                  <Eye aria-hidden="true" />
                  {t('common.preview')}
                </Button>
                <Button type="button" className="h-11 md:h-9" disabled={busy || !templateId} onClick={() => print(fromDoc.docId, '', false)}>
                  <Printer aria-hidden="true" />
                  {t('docprint.action.print')}
                </Button>
              </div>
            </Can>
          </div>
        ) : null}

        {browsable ? (
          <DocCandidateTable docType={docType} keyword={keyword} busy={busy} batchPending={batch.isPending} onPrint={print} onBatch={runBatch} />
        ) : (
          <div className="flex flex-col gap-3 rounded-md border border-border p-3 md:flex-row md:items-end">
            <div className="min-w-0 flex-1 space-y-2">
              <Label htmlFor="print-docid">{t('docprint.printArea.docId')}</Label>
              <Input id="print-docid" className={touchInput} value={manualDocId} onChange={(e) => setManualDocId(e.target.value)} placeholder={t('docprint.printArea.docIdPlaceholder')} />
              <p className="text-xs text-muted-foreground">{t('docprint.printArea.noSource')}</p>
            </div>
            <Can perm="docprint:design">
              <div className="flex flex-wrap gap-2">
                <Button type="button" variant="outline" className="h-11 md:h-9" disabled={busy} onClick={() => print(manualDocId.trim(), '', true)}>
                  <Eye aria-hidden="true" />
                  {t('common.preview')}
                </Button>
                <Button type="button" className="h-11 md:h-9" disabled={busy} onClick={() => print(manualDocId.trim(), '', false)}>
                  <Printer aria-hidden="true" />
                  {t('docprint.action.print')}
                </Button>
              </div>
            </Can>
          </div>
        )}

        {pdf ? (
          <div className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-muted/40 p-3">
            <span className="me-auto text-sm text-foreground">
              {pdf.name}
              <span className="ms-2 text-xs text-muted-foreground">{Math.round(pdf.size / 1024)} KB</span>
            </span>
            <Button asChild variant="outline" size="sm" className="h-11 md:h-9">
              <a href={pdf.url} target="_blank" rel="noreferrer">
                <ExternalLink aria-hidden="true" />
                {t('docprint.action.open')}
              </a>
            </Button>
            <Button asChild size="sm" className="h-11 md:h-9">
              <a href={pdf.url} download={pdf.name}>
                <Download aria-hidden="true" />
                {t('common.download')}
              </a>
            </Button>
          </div>
        ) : null}

        <p className="text-xs text-muted-foreground">
          {t('docprint.printArea.batchHint')}
          <Link to="/docprint/logs" className="ms-1 text-primary underline">
            {t('docprint.menuLogs')}
          </Link>
          <Link to="/jobs" className="ms-2 text-primary underline">
            {t('docprint.printArea.jobs')}
          </Link>
        </p>
      </CardContent>
    </Card>
  )
}
