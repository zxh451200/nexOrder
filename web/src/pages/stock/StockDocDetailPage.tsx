import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { Plus, Printer, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DictTag } from '@/framework/components/DictTag'
import { FormGrid, FormLayout, FormSection } from '@/framework/components/FormLayout'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { PeriodBanner } from '@/pages/_shared/PeriodBanner'
import { Attachments } from '@/pages/_shared/Attachments'
import { WithdrawButton } from '@/pages/_shared/WithdrawButton'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { DatePicker } from '@/framework/components/DatePicker'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import {
  fmtMoney,
  fmtPrice,
  fmtQty,
  toMicro,
  toMilli,
  useDoc,
  useDocAction,
  useSaveDoc,
  type DocForm,
  type DocItemForm,
} from './api'
import { Badge } from '@/framework/ui/badge'
import { Switch } from '@/framework/ui/switch'

// 明细编辑器是自绘的，不用 DataTable：DataTable 是只读列表骨架（分页、列设置、卡片视图），
// 拿它做行内编辑会把「输入框 + 校验 + 增删行」全塞进 render 里，既不好读也丢触控高度。
interface RowState {
  key: string
  id?: string
  goodsId: string
  goodsName?: string
  skuText?: string
  qtyText: string
  priceText: string
  batchNo: string
  locationId: string
  targetLocationId: string
  prodDate: string
  expireDate: string
  serialsText: string
  remark: string
}

let rowSeq = 0
const newRow = (): RowState => ({
  key: `r${++rowSeq}`,
  goodsId: '',
  qtyText: '1',
  priceText: '0',
  batchNo: '',
  locationId: '',
  targetLocationId: '',
  prodDate: '',
  expireDate: '',
  serialsText: '',
  remark: '',
})

const DOC_TYPES = ['purchase_in', 'sales_out', 'transfer', 'other_in', 'other_out', 'loss', 'gain', 'opening']
const INBOUND = new Set(['purchase_in', 'other_in', 'gain', 'opening'])

export default function StockDocDetailPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const params = useParams()
  const confirm = useConfirm()
  const isNew = !params.id || params.id === 'new'
  const id = isNew ? undefined : params.id
  const { data: doc, isLoading } = useDoc(id)
  const save = useSaveDoc()
  const act = useDocAction()

  const [docType, setDocType] = useState('purchase_in')
  const [docDate, setDocDate] = useState(new Date().toISOString().slice(0, 10))
  const [warehouseId, setWarehouseId] = useState('')
  const [targetWarehouseId, setTargetWarehouseId] = useState('')
  const [partnerId, setPartnerId] = useState('')
  const [estimated, setEstimated] = useState(false)
  const [remark, setRemark] = useState('')
  const [rows, setRows] = useState<RowState[]>([newRow()])
  // 出库序列号只在审核那一刻提交（发货扫码），所以不进保存载荷。
  const [approveSerials, setApproveSerials] = useState<Record<string, string>>({})

  useEffect(() => {
    if (!doc) return
    setDocType(doc.docType)
    setDocDate(doc.docDate ?? new Date().toISOString().slice(0, 10))
    setWarehouseId(doc.warehouseId)
    setTargetWarehouseId(doc.targetWarehouseId)
    setPartnerId(doc.partnerId)
    setEstimated(!!doc.estimated)
    setRemark(doc.remark)
    const list = doc.items ?? []
    setRows(
      list.length
        ? list.map((it, i) => ({
            key: `${it.id}-${i}`,
            id: it.id,
            goodsId: it.goodsId,
            goodsName: it.goodsName,
            skuText: [it.skuCode, it.skuSpec].filter(Boolean).join(' / '),
            qtyText: (it.qtyMilli / 1000).toString(),
            priceText: (it.unitPriceMicro / 10000).toString(),
            batchNo: it.batchNo ?? '',
            locationId: it.locationId ?? '',
            targetLocationId: it.targetLocationId ?? '',
            prodDate: '',
            expireDate: '',
            serialsText: '',
            remark: it.remark ?? '',
          }))
        : [newRow()],
    )
  }, [doc])

  const isTransfer = docType === 'transfer'
  const isOutbound = !INBOUND.has(docType) && !isTransfer
  const editable = isNew || doc?.status === 'draft' || doc?.status === 'rejected'

  const preview = useMemo(() => {
    let qty = 0
    let amount = 0
    for (const r of rows) {
      qty += toMilli(r.qtyText)
      amount += Math.round((toMilli(r.qtyText) * toMicro(r.priceText)) / 100000)
    }
    return { qty, amount }
  }, [rows])

  const patch = (key: string, next: Partial<RowState>) =>
    setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...next } : r)))

  const buildForm = (): DocForm | null => {
    if (!docDate) {
      toast.error(t('stock.validation.dateRequired'))
      return null
    }
    if (!warehouseId) {
      toast.error(t('stock.validation.warehouseRequired'))
      return null
    }
    if (isTransfer && (!targetWarehouseId || targetWarehouseId === warehouseId)) {
      toast.error(t('stock.validation.targetRequired'))
      return null
    }
    const items: DocItemForm[] = []
    for (const r of rows) {
      if (!r.goodsId) {
        toast.error(t('stock.validation.goodsRequired'))
        return null
      }
      const qtyMilli = toMilli(r.qtyText)
      if (qtyMilli === 0) {
        toast.error(t('stock.validation.qtyNonZero'))
        return null
      }
      const serials = r.serialsText
        .split(/[\s,;、，]+/)
        .map((s) => s.trim())
        .filter(Boolean)
      const it: DocItemForm = {
        id: r.id,
        goodsId: r.goodsId,
        qtyMilli,
        unitPriceMicro: toMicro(r.priceText),
        batchNo: r.batchNo || undefined,
        locationId: r.locationId || undefined,
        targetLocationId: isTransfer ? r.targetLocationId || undefined : undefined,
        prodDate: r.prodDate || undefined,
        expireDate: r.expireDate || undefined,
        remark: r.remark,
      }
      // 出库单的序列号由审核接口带，保存时不能提交（后端会拒）
      if (serials.length && !isOutbound) it.serials = serials
      items.push(it)
    }
    if (!items.length) {
      toast.error(t('stock.validation.itemsRequired'))
      return null
    }
    return {
      docDate,
      docType,
      warehouseId,
      targetWarehouseId: isTransfer ? targetWarehouseId : undefined,
      partnerId: partnerId || undefined,
      estimated: docType === 'purchase_in' ? estimated : undefined,
      remark,
      items,
    }
  }

  const onSave = async () => {
    const form = buildForm()
    if (!form) return
    try {
      const res = await save.mutateAsync({ id, data: form })
      toast.success(t('common.operateSuccess'))
      navigate(`/stock/${res.id}`, { replace: true })
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const runAction = async (action: string) => {
    if (action === 'reverse' || action === 'unapprove' || action === 'void') {
      if (!(await confirm({ destructive: true, description: t('stock.confirm.action', { action: t(`stock.action.${action}`) }) }))) return
    }
    const body: Record<string, unknown> = {}
    if (action === 'approve' && isOutbound) {
      const list = Object.entries(approveSerials)
        .filter(([, v]) => v.trim() !== '')
        .map(([lineId, v]) => ({
          lineId,
          serials: v
            .split(/[\s,;、，]+/)
            .map((s) => s.trim())
            .filter(Boolean),
        }))
      if (list.length) body.serials = list
    }
    if (!id) return
    try {
      await act.mutateAsync({ id, action, body })
      toast.success(t('common.operateSuccess'))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  if (!isNew && isLoading) {
    return <PageContainer><p className="text-muted-foreground">{t('common.loading')}</p></PageContainer>
  }

  const allowed = doc?.allowedActions ?? []
  const inTransit = doc?.inTransitQtyMilli ?? 0

  return (
    <PageContainer>
      <PeriodBanner docDate={docDate} />
      <PageHeader
        title={isNew ? t('stock.action.add') : doc?.code || t('stock.docMenu')}
        description={
          isNew
            ? t('stock.detail.newHint')
            : `${t('stock.field.status')}: ${doc?.status ?? ''} · ${t('stock.field.period')}: ${doc?.period ?? ''}`
        }
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {!isNew && doc ? <DictTag dict="biz_doc_status" value={doc.status} /> : null}
            {!isNew && doc?.estimated ? <Badge variant="warning">{t('stock.estimatedTag')}</Badge> : null}
            {!isNew && doc ? (
              <Can perm="docprint:list">
                <Button variant="outline" onClick={() => navigate(`/docprint?docType=${doc.docType}&docId=${doc.id}`)}>
                  <Printer aria-hidden="true" />
                  {t('common.print')}
                </Button>
              </Can>
            ) : null}
            {!isNew && doc && doc.status === 'submitted' && (doc.docType === 'sales_out' || doc.docType === 'purchase_in') ? (
              <WithdrawButton docType={doc.docType} docId={doc.id} code={doc.code} invalidateKey={['stock']} />
            ) : null}
            {editable ? (
              <Can perm="stock:edit">
                <Button onClick={onSave} disabled={save.isPending}>
                  {t('common.save')}
                </Button>
              </Can>
            ) : null}
            <Button variant="outline" onClick={() => navigate('/stock')}>
              {t('common.back')}
            </Button>
          </div>
        }
      />

      {!isNew && doc ? (
        <div className="flex flex-wrap items-center gap-2 rounded-md border p-3">
          <span className="text-sm text-muted-foreground">{t('stock.detail.actions')}</span>
          {allowed.filter((a) => !(isTransfer && a === 'finish')).map((a) => (
            <Can key={a} perm={`stock:${a}`}>
              <Button
                size="sm"
                variant={a === 'reverse' || a === 'unapprove' || a === 'void' ? 'destructive' : 'outline'}
                onClick={() => runAction(a)}
                disabled={act.isPending}
              >
                {t(`stock.action.${a}`)}
              </Button>
            </Can>
          ))}
          {isTransfer && doc?.status === 'approved' && inTransit > 0 ? (
            <Can perm="stock:receive">
              <Button size="sm" onClick={() => runAction('receive')} disabled={act.isPending}>
                {t('stock.detail.receive')}
              </Button>
            </Can>
          ) : null}
          {allowed.length === 0 ? <span className="text-sm text-muted-foreground">{t('stock.detail.noActions')}</span> : null}
        </div>
      ) : null}

      {isTransfer && doc?.status === 'approved' && inTransit > 0 ? (
        <p className="rounded-md border border-border bg-muted/40 px-3 py-2 text-sm text-foreground">
          {t('stock.detail.inTransitHint', { qty: fmtQty(inTransit) })}
        </p>
      ) : null}

      <FormLayout showRequiredHint>
        <FormSection title={t('stock.detail.section.head')}>
          <FormGrid cols={3}>
            <div className="flex flex-col gap-2">
              <Label htmlFor="sd-type">{t('stock.field.docType')}</Label>
              {isNew ? (
                <select
                  id="sd-type"
                  className="h-11 w-full rounded-md border border-input bg-background px-3 text-base md:h-9 md:text-sm"
                  value={docType}
                  onChange={(e) => setDocType(e.target.value)}
                >
                  {DOC_TYPES.map((dt) => (
                    <option key={dt} value={dt}>
                      {t(`stock.docType.${dt}`)}
                    </option>
                  ))}
                </select>
              ) : (
                <div className="flex h-11 items-center md:h-9">
                  <DictTag dict="biz_stock_doc_type" value={docType} />
                </div>
              )}
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="sd-date">{t('stock.field.docDate')}</Label>
              <DatePicker id="sd-date" value={docDate} onChange={(v) => setDocDate(v)} disabled={!editable} />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="sd-wh">{t('stock.field.warehouse')}</Label>
              <RemoteSelect
                id="sd-wh"
                url="/warehouses"
                labelKey="name"
                value={warehouseId || null}
                disabled={!editable}
                onChange={(v) => {
                  setWarehouseId(String(v ?? ''))
                  setRows((rs) => rs.map((r) => ({ ...r, locationId: '', targetLocationId: '' })))
                }}
              />
            </div>
            {isTransfer ? (
              <div className="flex flex-col gap-2">
                <Label htmlFor="sd-twh">{t('stock.field.targetWarehouse')}</Label>
                <RemoteSelect
                  id="sd-twh"
                  url="/warehouses"
                  labelKey="name"
                  value={targetWarehouseId || null}
                  disabled={!editable}
                  onChange={(v) => {
                    setTargetWarehouseId(String(v ?? ''))
                    setRows((rs) => rs.map((r) => ({ ...r, targetLocationId: '' })))
                  }}
                />
              </div>
            ) : null}
            <div className="flex flex-col gap-2">
              <Label htmlFor="sd-partner">{t('stock.field.partner')}</Label>
              <RemoteSelect
                id="sd-partner"
                url="/partners"
                labelKey="name"
                value={partnerId || null}
                disabled={!editable}
                onChange={(v) => setPartnerId(String(v ?? ''))}
              />
            </div>
            {docType === 'purchase_in' ? (
              <div className="flex flex-col gap-2">
                <Label htmlFor="sd-estimated">{t('stock.field.estimated')}</Label>
                <div className="flex min-h-11 items-center gap-3 md:min-h-9">
                  <Switch id="sd-estimated" checked={estimated} disabled={!editable} onCheckedChange={setEstimated} />
                  <span className="text-sm text-muted-foreground">{t('stock.estimatedHint')}</span>
                </div>
              </div>
            ) : null}
            <div className="flex flex-col gap-2 md:col-span-1">
              <Label htmlFor="sd-remark">{t('stock.field.remark')}</Label>
              <Input
                id="sd-remark"
                value={remark}
                disabled={!editable}
                onChange={(e) => setRemark(e.target.value)}
              />
            </div>
          </FormGrid>
        </FormSection>

        <FormSection
          title={t('stock.detail.section.items')}
          description={
            isOutbound ? t('stock.detail.items.outboundHint') : t('stock.detail.items.inboundHint')
          }
        >
          <div className="flex flex-col gap-3">
            {rows.map((r, idx) => (
              <div key={r.key} className="rounded-md border bg-card p-3">
                <div className="mb-2 flex items-center justify-between gap-2">
                  <span className="text-sm font-medium text-muted-foreground">
                    {t('stock.detail.lineNo', { no: idx + 1 })}
                  </span>
                  {editable && rows.length > 1 ? (
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-11 text-destructive md:size-9"
                      aria-label={t('common.delete')}
                      onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}
                    >
                      <Trash2 aria-hidden="true" />
                    </Button>
                  ) : null}
                </div>
                <div className="grid grid-cols-1 gap-3 md:grid-cols-12">
                  <div className="flex flex-col gap-1 md:col-span-4">
                    <Label htmlFor={`${r.key}-goods`}>{t('stock.field.goods')}</Label>
                    <RemoteSelect
                      id={`${r.key}-goods`}
                      url="/goodses"
                      labelKey="name"
                      value={r.goodsId || null}
                      disabled={!editable}
                      onChange={(v) => patch(r.key, { goodsId: String(v ?? '') })}
                    />
                    {r.skuText ? <span className="text-xs text-muted-foreground">{r.skuText}</span> : null}
                  </div>
                  <div className="flex flex-col gap-1 md:col-span-2">
                    <Label htmlFor={`${r.key}-qty`}>{t('stock.field.qty')}</Label>
                    <Input
                      id={`${r.key}-qty`}
                      inputMode="decimal"
                      className="num"
                      value={r.qtyText}
                      disabled={!editable}
                      onChange={(e) => patch(r.key, { qtyText: e.target.value })}
                    />
                  </div>
                  <div className="flex flex-col gap-1 md:col-span-2">
                    <Label htmlFor={`${r.key}-price`}>{t('stock.field.unitPrice')}</Label>
                    <Input
                      id={`${r.key}-price`}
                      inputMode="decimal"
                      className="num"
                      value={r.priceText}
                      disabled={!editable}
                      onChange={(e) => patch(r.key, { priceText: e.target.value })}
                    />
                  </div>
                  <div className="flex flex-col gap-1 md:col-span-2">
                    <Label htmlFor={`${r.key}-batch`}>{t('stock.field.batchNo')}</Label>
                    <Input
                      id={`${r.key}-batch`}
                      value={r.batchNo}
                      disabled={!editable}
                      onChange={(e) => patch(r.key, { batchNo: e.target.value })}
                    />
                  </div>
                  <div className="flex flex-col gap-1 md:col-span-2">
                    <Label htmlFor={`${r.key}-loc`}>{t('stock.field.location')}</Label>
                    <RemoteSelect
                      id={`${r.key}-loc`}
                      url="/warehouse-locations"
                      labelKey="name"
                      params={warehouseId ? { warehouseId } : undefined}
                      value={r.locationId || null}
                      disabled={!editable || !warehouseId}
                      onChange={(v) => patch(r.key, { locationId: String(v ?? '') })}
                    />
                  </div>
                  {isTransfer ? (
                    <div className="flex flex-col gap-1 md:col-span-2">
                      <Label htmlFor={`${r.key}-tloc`}>{t('stock.field.targetLocation')}</Label>
                      <RemoteSelect
                        id={`${r.key}-tloc`}
                        url="/warehouse-locations"
                        labelKey="name"
                        params={targetWarehouseId ? { warehouseId: targetWarehouseId } : undefined}
                        value={r.targetLocationId || null}
                        disabled={!editable || !targetWarehouseId}
                        onChange={(v) => patch(r.key, { targetLocationId: String(v ?? '') })}
                      />
                    </div>
                  ) : null}
                  <div className="flex flex-col gap-1 md:col-span-2">
                    <Label htmlFor={`${r.key}-amount`}>{t('stock.field.amount')}</Label>
                    <div className="flex h-11 items-center text-sm md:h-9">
                      <span className="num text-muted-foreground">
                        {fmtMoney(
                          Math.round((toMilli(r.qtyText) * toMicro(r.priceText)) / 100000),
                        )}
                      </span>
                    </div>
                  </div>
                  <div className="flex flex-col gap-1 md:col-span-4">
                    <Label htmlFor={`${r.key}-serials`}>
                      {isOutbound ? t('stock.field.serialsAtAudit') : t('stock.field.serials')}
                    </Label>
                    <Input
                      id={`${r.key}-serials`}
                      value={isOutbound ? (approveSerials[r.id ?? r.key] ?? '') : r.serialsText}
                      disabled={!editable && !(isOutbound && allowed.includes('approve'))}
                      onChange={(e) =>
                        isOutbound
                          ? setApproveSerials((m) => ({ ...m, [r.id ?? r.key]: e.target.value }))
                          : patch(r.key, { serialsText: e.target.value })
                      }
                    />
                  </div>
                  {!isOutbound ? (
                    <>
                      <div className="flex flex-col gap-1 md:col-span-2">
                        <Label htmlFor={`${r.key}-prod`}>{t('stock.field.prodDate')}</Label>
                        <DatePicker
                          id={`${r.key}-prod`}
                          value={r.prodDate}
                          disabled={!editable}
                          onChange={(v) => patch(r.key, { prodDate: v })}
                        />
                      </div>
                      <div className="flex flex-col gap-1 md:col-span-2">
                        <Label htmlFor={`${r.key}-expire`}>{t('stock.field.expireDate')}</Label>
                        <DatePicker
                          id={`${r.key}-expire`}
                          value={r.expireDate}
                          disabled={!editable}
                          onChange={(v) => patch(r.key, { expireDate: v })}
                        />
                      </div>
                    </>
                  ) : null}
                  <div className="flex flex-col gap-1 md:col-span-4">
                    <Label htmlFor={`${r.key}-remark`}>{t('stock.field.remark')}</Label>
                    <Textarea
                      id={`${r.key}-remark`}
                      rows={1}
                      value={r.remark}
                      disabled={!editable}
                      onChange={(e) => patch(r.key, { remark: e.target.value })}
                    />
                  </div>
                </div>
              </div>
            ))}

            {editable ? (
              <Button type="button" variant="outline" className="self-start" onClick={() => setRows((rs) => [...rs, newRow()])}>
                <Plus aria-hidden="true" />
                {t('stock.detail.addLine')}
              </Button>
            ) : null}

            <div className="flex flex-wrap items-center justify-end gap-4 rounded-md border bg-muted/40 p-3 text-sm">
              <span>
                {t('stock.field.totalQty')}：<span className="num font-medium">{fmtQty(preview.qty)}</span>
              </span>
              <span>
                {t('stock.field.totalAmount')}：<span className="num font-medium">{fmtMoney(preview.amount)}</span>
              </span>
              {!isNew && doc ? (
                <span className="text-muted-foreground">
                  {t('stock.detail.savedTotals')}：{fmtQty(doc.totalQtyMilli)} / {fmtMoney(doc.totalAmountCent)}
                </span>
              ) : null}
              {!isNew && doc && doc.items?.length
                ? (
                    <span className="text-muted-foreground">
                      {t('stock.detail.costNote')}：{fmtPrice(doc.items[0]?.costMicro ?? 0)}
                    </span>
                  )
                : null}
            </div>
          </div>
        </FormSection>
      </FormLayout>
      {doc ? <Attachments docType="stock" docId={doc.id} /> : null}
    </PageContainer>
  )
}
