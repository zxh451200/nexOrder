import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DatePicker } from '@/framework/components/DatePicker'
import { DictTag } from '@/framework/components/DictTag'
import { FormGrid, FormLayout, FormSection } from '@/framework/components/FormLayout'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { PeriodBanner } from '@/pages/_shared/PeriodBanner'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import { datePart, fmtDate, touchInput } from '@/pages/_shared/doc'
import { moneyText, priceText, textToPriceMicro, qtyText } from '@/pages/_shared/money'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import {
  canEdit,
  useCostAdjust,
  useCostAdjustAction,
  useSaveCostAdjust,
  type CostAdjustForm,
  type CostAdjustItemForm,
} from './api'

interface Row {
  key: string
  id?: string
  goodsId: string
  batchId: string
  newCostText: string
  remark: string
  qtyMilli?: number
  oldCostMicro?: number
  adjustCent?: number
  batchNo?: string
}

let seq = 0
const newRow = (): Row => ({ key: `ca${++seq}`, goodsId: '', batchId: '', newCostText: '0', remark: '' })

export default function CostAdjustDetailPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const params = useParams()
  const confirm = useConfirm()
  const isNew = !params.id || params.id === 'new'
  const id = isNew ? undefined : params.id
  const { data: doc, isLoading } = useCostAdjust(id)
  const save = useSaveCostAdjust()
  const act = useCostAdjustAction()

  const [docDate, setDocDate] = useState(datePart(new Date().toISOString()))
  const [warehouseId, setWarehouseId] = useState('')
  const [reason, setReason] = useState('')
  const [remark, setRemark] = useState('')
  const [rows, setRows] = useState<Row[]>([newRow()])

  useEffect(() => {
    if (!doc) return
    setDocDate(datePart(doc.docDate))
    setWarehouseId(doc.warehouseId)
    setReason(doc.reason)
    setRemark(doc.remark)
    const list = doc.items ?? []
    setRows(
      list.length
        ? list.map((it) => ({
            key: it.id,
            id: it.id,
            goodsId: it.goodsId,
            batchId: it.batchId,
            batchNo: it.batchNo,
            newCostText: (it.newCostMicro / 10000).toString(),
            remark: it.remark ?? '',
            qtyMilli: it.qtyMilli,
            oldCostMicro: it.oldCostMicro,
            adjustCent: it.adjustCent,
          }))
        : [newRow()],
    )
  }, [doc])

  const editable = isNew || !doc || canEdit(doc.status)
  const patch = (key: string, part: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...part } : r)))

  const onSave = async () => {
    if (!docDate) return toast.error(t('stock.validation.dateRequired'))
    if (!warehouseId) return toast.error(t('stock.validation.warehouseRequired'))
    const items: CostAdjustItemForm[] = []
    for (const r of rows) {
      if (!r.goodsId) return toast.error(t('stock.validation.goodsRequired'))
      const cost = textToPriceMicro(r.newCostText)
      if (cost === null || cost < 0) return toast.error(t('stock.costAdjust.costNonNegative'))
      items.push({ id: r.id, goodsId: r.goodsId, batchId: r.batchId || undefined, newCostMicro: cost, remark: r.remark || undefined })
    }
    const form: CostAdjustForm = { docDate, warehouseId, reason, remark, items }
    try {
      const res = await save.mutateAsync({ id, data: form })
      toast.success(t('common.operateSuccess'))
      navigate(`/stock/cost-adjust/${res.id}`, { replace: true })
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const runAction = async (action: string) => {
    if (!id) return
    if (action === 'reverse' || action === 'unapprove' || action === 'void') {
      if (!(await confirm({ destructive: true, description: t('stock.confirm.action', { action: t(`stock.action.${action}`) }) }))) return
    }
    try {
      await act.mutateAsync({ id, action })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  if (!isNew && isLoading) return <PageContainer><p className="text-muted-foreground">{t('common.loading')}</p></PageContainer>

  return (
    <PageContainer>
      <PeriodBanner docDate={docDate} />
      <PageHeader
        title={isNew ? t('stock.action.add') : doc?.code || t('stock.costAdjustMenu')}
        description={isNew ? t('stock.costAdjust.newHint') : `${t('stock.field.status')}: ${doc?.status ?? ''} · ${fmtDate(doc?.docDate, i18n.language)}`}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {!isNew && doc ? <DictTag dict="biz_doc_status" value={doc.status} /> : null}
            {editable ? (
              <Can perm="stock:edit">
                <Button onClick={onSave} disabled={save.isPending}>{t('common.save')}</Button>
              </Can>
            ) : null}
            <Button variant="outline" onClick={() => navigate('/stock/cost-adjust')}>{t('common.back')}</Button>
          </div>
        }
      />

      {!isNew && doc ? (
        <div className="flex flex-wrap items-center gap-2 rounded-md border p-3">
          <span className="text-sm text-muted-foreground">{t('stock.detail.actions')}</span>
          <DocActionButtons ns="stock" actions={doc.allowedActions} onRun={runAction} disabled={act.isPending} />
          {!doc.allowedActions?.length ? <span className="text-sm text-muted-foreground">{t('stock.detail.noActions')}</span> : null}
        </div>
      ) : null}

      <FormLayout showRequiredHint>
        <FormSection title={t('stock.detail.section.head')}>
          <FormGrid cols={3}>
            <div className="flex flex-col gap-2"><Label htmlFor="ca-date">{t('stock.field.docDate')}</Label><DatePicker id="ca-date" value={docDate} disabled={!editable} onChange={setDocDate} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="ca-wh">{t('stock.field.warehouse')}</Label><RemoteSelect id="ca-wh" url="/warehouses" labelKey="name" value={warehouseId || null} disabled={!editable} onChange={(v) => setWarehouseId(String(v ?? ''))} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="ca-reason">{t('stock.costAdjust.reason')}</Label><Input id="ca-reason" value={reason} disabled={!editable} onChange={(e) => setReason(e.target.value)} /></div>
            <div className="flex flex-col gap-2 md:col-span-3"><Label htmlFor="ca-remark">{t('stock.field.remark')}</Label><Textarea id="ca-remark" rows={2} value={remark} disabled={!editable} onChange={(e) => setRemark(e.target.value)} /></div>
          </FormGrid>
        </FormSection>

        <FormSection title={t('stock.costAdjust.lines')} description={t('stock.costAdjust.linesHint')}>
          <div className="flex flex-col gap-3">
            {rows.map((r, i) => (
              <div key={r.key} className="grid grid-cols-1 gap-2 rounded-md border p-3 md:grid-cols-12">
                <div className="flex flex-col gap-1 md:col-span-4"><Label className="text-xs text-muted-foreground">{t('stock.detail.lineNo', { no: i + 1 })} · {t('stock.field.goods')}</Label><RemoteSelect url="/goodses" labelKey="name" value={r.goodsId || null} disabled={!editable} onChange={(v) => patch(r.key, { goodsId: String(v ?? '') })} /></div>
                <div className="flex flex-col gap-1 md:col-span-3"><Label className="text-xs text-muted-foreground">{t('stock.field.batch')}</Label><RemoteSelect url="/stock/batches" labelKey="batchNo" params={r.goodsId ? { goodsId: r.goodsId } : undefined} value={r.batchId || null} disabled={!editable} onChange={(v) => patch(r.key, { batchId: String(v ?? '') })} /></div>
                <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground">{t('stock.costAdjust.newCost')}</Label><Input className={'num ' + touchInput} inputMode="decimal" value={r.newCostText} disabled={!editable} onChange={(e) => patch(r.key, { newCostText: e.target.value })} /></div>
                <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground">{t('stock.field.remark')}</Label><Input value={r.remark} disabled={!editable} onChange={(e) => patch(r.key, { remark: e.target.value })} /></div>
                {editable && rows.length > 1 ? (
                  <div className="flex items-end md:col-span-1"><Button variant="ghost" size="icon" className="size-11 text-destructive md:size-9" aria-label={t('common.delete')} onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}><Trash2 aria-hidden="true" /></Button></div>
                ) : null}
                {!isNew ? (
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm md:col-span-12">
                    <span className="text-muted-foreground">{t('stock.field.qty')}：<span className="num text-foreground">{qtyText(r.qtyMilli ?? 0)}</span></span>
                    <span className="text-muted-foreground">{t('stock.costAdjust.oldCost')}：<span className="num text-foreground">{priceText(r.oldCostMicro ?? 0)}</span></span>
                    <span className="text-muted-foreground">{t('stock.costAdjust.adjust')}：<span className={Number(r.adjustCent ?? 0) < 0 ? 'num text-destructive' : 'num text-foreground'}>{moneyText(r.adjustCent ?? 0, i18n.language)}</span></span>
                  </div>
                ) : null}
              </div>
            ))}
            {editable ? (
              <Button type="button" variant="outline" className="self-start" onClick={() => setRows((rs) => [...rs, newRow()])}>
                <Plus aria-hidden="true" />
                {t('stock.detail.addLine')}
              </Button>
            ) : null}
            {!isNew && doc ? (
              <div className="flex flex-wrap items-center justify-end gap-4 rounded-md border bg-muted/40 p-3 text-sm">
                <span>{t('stock.costAdjust.total')}：<span className="num font-medium">{moneyText(doc.totalAdjustCent, i18n.language)}</span></span>
                <span className="text-muted-foreground">{t('stock.costAdjust.savedHint')}</span>
              </div>
            ) : null}
          </div>
        </FormSection>
      </FormLayout>
    </PageContainer>
  )
}
