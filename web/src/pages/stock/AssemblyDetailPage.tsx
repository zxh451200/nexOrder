import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { ArrowDown, ArrowUp } from 'lucide-react'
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
import { moneyText, qtyText, textToQtyMilli } from '@/pages/_shared/money'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import {
  canEdit,
  useAssembly,
  useAssemblyAction,
  useBom,
  useSaveAssembly,
  type AssemblyForm,
} from './api'

export default function AssemblyDetailPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const params = useParams()
  const confirm = useConfirm()
  const isNew = !params.id || params.id === 'new'
  const id = isNew ? undefined : params.id
  const { data: doc, isLoading } = useAssembly(id)
  const save = useSaveAssembly()
  const act = useAssemblyAction()

  const [docType, setDocType] = useState('assembly')
  const [docDate, setDocDate] = useState(datePart(new Date().toISOString()))
  const [warehouseId, setWarehouseId] = useState('')
  const [locationId, setLocationId] = useState('')
  const [bomId, setBomId] = useState('')
  const [batchId, setBatchId] = useState('')
  const [qtyInput, setQtyInput] = useState('1')
  const [remark, setRemark] = useState('')
  const { data: bom } = useBom(bomId || undefined)
  const productId = bom?.goodsId ?? doc?.productId ?? ''

  useEffect(() => {
    if (!doc) return
    setDocType(doc.docType)
    setDocDate(datePart(doc.docDate))
    setWarehouseId(doc.warehouseId)
    setLocationId(doc.locationId || '')
    setBomId(doc.bomId)
    setBatchId(doc.batchId || '')
    setQtyInput(qtyTextOf(doc.qtyMilli))
    setRemark(doc.remark)
  }, [doc])

  const editable = isNew || !doc || canEdit(doc.status)
  const preview = useMemo(() => {
    if (!bom) return []
    return (bom.items ?? []).map((it) => {
      const base = Math.round((it.qtyMilli * (textToQtyMilli(qtyInput) ?? 0)) / (bom.outputQtyMilli || 1))
      const qty = base + (it.lossRateMicro ? Math.round((base * it.lossRateMicro) / 1_000_000) : 0)
      return {
        ...it,
        qty,
        dir: docType === 'assembly' ? 'out' : 'in',
      }
    })
  }, [bom, qtyInput, docType])

  const onSave = async () => {
    if (!docDate) return toast.error(t('stock.validation.dateRequired'))
    if (!warehouseId) return toast.error(t('stock.validation.warehouseRequired'))
    if (!bomId) return toast.error(t('stock.assembly.bomRequired'))
    const qty = textToQtyMilli(qtyInput)
    if (!qty || qty <= 0) return toast.error(t('stock.assembly.qtyPositive'))
    const form: AssemblyForm = {
      docDate,
      docType,
      warehouseId,
      locationId: locationId || undefined,
      bomId,
      batchId: batchId || undefined,
      qtyMilli: qty,
      remark,
    }
    try {
      const res = await save.mutateAsync({ id, data: form })
      toast.success(t('common.operateSuccess'))
      navigate(`/stock/assembly/${res.id}`, { replace: true })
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
        title={isNew ? t('stock.assembly.add') : doc?.code || t('stock.assemblyMenu')}
        description={isNew ? t('stock.assembly.newHint') : `${t('stock.field.status')}: ${doc?.status ?? ''} · ${fmtDate(doc?.docDate, i18n.language)}`}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {!isNew && doc ? <DictTag dict="biz_doc_status" value={doc.status} /> : null}
            {editable ? (
              <Can perm="stock:edit">
                <Button onClick={onSave} disabled={save.isPending}>{t('common.save')}</Button>
              </Can>
            ) : null}
            <Button variant="outline" onClick={() => navigate('/stock/assembly')}>{t('common.back')}</Button>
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
            <div className="flex flex-col gap-2">
              <Label htmlFor="asm-type">{t('stock.field.docType')}</Label>
              <select id="asm-type" className={touchInput + ' w-full rounded-md border border-input bg-background px-3 text-base md:text-sm'} value={docType} disabled={!editable || !isNew} onChange={(e) => setDocType(e.target.value)}>
                <option value="assembly">{t('stock.assembly.assembly')}</option>
                <option value="disassembly">{t('stock.assembly.disassembly')}</option>
              </select>
            </div>
            <div className="flex flex-col gap-2"><Label htmlFor="asm-date">{t('stock.field.docDate')}</Label><DatePicker id="asm-date" value={docDate} disabled={!editable} onChange={setDocDate} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="asm-wh">{t('stock.field.warehouse')}</Label><RemoteSelect id="asm-wh" url="/warehouses" labelKey="name" value={warehouseId || null} disabled={!editable} onChange={(v) => { setWarehouseId(String(v ?? '')); setLocationId('') }} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="asm-loc">{t('stock.field.location')}</Label><RemoteSelect id="asm-loc" url="/warehouse-locations" labelKey="name" params={warehouseId ? { warehouseId } : undefined} value={locationId || null} disabled={!editable || !warehouseId} onChange={(v) => setLocationId(String(v ?? ''))} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="asm-bom">{t('stock.assembly.bom')}</Label><RemoteSelect id="asm-bom" url="/stock/boms" labelKey="code" value={bomId || null} disabled={!editable} onChange={(v) => { setBomId(String(v ?? '')); setBatchId('') }} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="asm-batch">{t('stock.field.batch')}</Label><RemoteSelect id="asm-batch" url="/stock/batches" labelKey="batchNo" params={productId ? { goodsId: productId } : undefined} value={batchId || null} disabled={!editable || !productId} onChange={(v) => setBatchId(String(v ?? ''))} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="asm-qty">{t('stock.field.qty')}</Label><Input id="asm-qty" className="num" inputMode="decimal" value={qtyInput} disabled={!editable} onChange={(e) => setQtyInput(e.target.value)} /></div>
            <div className="flex flex-col gap-2 md:col-span-2"><Label htmlFor="asm-remark">{t('stock.field.remark')}</Label><Input id="asm-remark" value={remark} disabled={!editable} onChange={(e) => setRemark(e.target.value)} /></div>
          </FormGrid>
        </FormSection>

        <FormSection title={t('stock.assembly.preview')} description={t('stock.assembly.previewHint')}>
          {bom ? (
            <p className="text-sm text-muted-foreground">
              {t('stock.assembly.product')}：{bom.goodsName} · {t('stock.assembly.outputQty')}：{qtyText(bom.outputQtyMilli)}
            </p>
          ) : null}
          {preview.length ? (
            <ul className="flex flex-col divide-y rounded-md border">
              {preview.map((it) => (
                <li key={it.id} className="flex flex-wrap items-center justify-between gap-2 p-3 text-sm">
                  <span className="flex items-center gap-2">
                    {it.dir === 'out' ? <ArrowUp className="size-4 text-destructive" aria-hidden="true" /> : <ArrowDown className="size-4 text-success" aria-hidden="true" />}
                    {it.goodsName}
                  </span>
                  <span className="num">{qtyText(it.qty)}</span>
                </li>
              ))}
              <li className="flex flex-wrap items-center justify-between gap-2 bg-muted/40 p-3 text-sm">
                <span className="flex items-center gap-2">
                  {docType === 'assembly' ? <ArrowDown className="size-4 text-success" aria-hidden="true" /> : <ArrowUp className="size-4 text-destructive" aria-hidden="true" />}
                  {bom?.goodsName ?? t('stock.assembly.product')}
                </span>
                <span className="num">{qtyText(textToQtyMilli(qtyInput) ?? 0)}</span>
              </li>
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">{t('stock.assembly.pickBom')}</p>
          )}
        </FormSection>

        {!isNew && doc ? (
          <FormSection title={t('stock.assembly.items')}>
            <ul className="flex flex-col divide-y rounded-md border">
              {(doc.items ?? []).map((it) => (
                <li key={it.id} className="grid grid-cols-2 gap-2 p-3 text-sm md:grid-cols-5">
                  <span>{it.direction === 'out' ? t('stock.assembly.out') : t('stock.assembly.in')}</span>
                  <span>{it.goodsName}</span>
                  <span className="num">{qtyText(it.qtyMilli)}</span>
                  <span className="num text-muted-foreground">{moneyText(it.amountCent, i18n.language)}</span>
                  <span className="num text-muted-foreground">{it.batchNo || '-'}</span>
                </li>
              ))}
            </ul>
            <p className="text-sm text-muted-foreground">
              {t('stock.field.totalQty')}：{qtyText(doc.totalQtyMilli)} · {t('stock.field.totalAmount')}：{moneyText(doc.totalAmountCent, i18n.language)}
            </p>
          </FormSection>
        ) : null}
      </FormLayout>
    </PageContainer>
  )
}

function qtyTextOf(milli: number) {
  return (milli / 1000).toString()
}
