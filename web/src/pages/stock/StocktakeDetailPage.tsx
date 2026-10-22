import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { Download, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DatePicker } from '@/framework/components/DatePicker'
import { FormGrid, FormLayout, FormSection } from '@/framework/components/FormLayout'
import { Attachments } from '@/pages/_shared/Attachments'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Switch } from '@/framework/ui/switch'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import { datePart, fmtDate, touchInput } from '@/pages/_shared/doc'
import { moneyText, priceText, qtyText, textToQtyMilli } from '@/pages/_shared/money'
import { canEdit, useSaveStocktake, useStocktake, useStocktakeAction, useStocktakeCandidates, type StocktakeForm, type StocktakeItemForm } from './api'

// 账面数量、差异、差异金额都由后端算（保存时对 biz_stock 快照），
// 所以行里只有「实盘数量」这一个输入框，其余只读回显。
interface Row {
  key: string
  id?: string
  goodsId: string
  batchId: string
  batchNo?: string
  locationId: string
  locationName?: string
  actual: string
  remark: string
  bookMilli?: number
  diffMilli?: number
  unitCostMicro?: number
  diffAmountCent?: number
}

let seq = 0
const newRow = (): Row => ({ key: `s${++seq}`, goodsId: '', batchId: '', locationId: '', actual: '', remark: '' })

// 只读指标：值都是后端算好的定点整数（差异、成本、差异金额），前端只换算显示。
const Stat = ({ label, value, warn }: { label: string; value: string; warn?: boolean }) => <span className="text-muted-foreground">{label}：<span className={warn ? 'num font-medium text-warning' : 'num text-foreground'}>{value}</span></span>

export default function StocktakeDetailPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const params = useParams()
  const confirm = useConfirm()
  const isNew = !params.id || params.id === 'new'
  const id = isNew ? undefined : params.id
  const { data: doc, isLoading } = useStocktake(id)
  const save = useSaveStocktake()
  const act = useStocktakeAction()
  const candidates = useStocktakeCandidates()

  const [docDate, setDocDate] = useState(datePart(new Date().toISOString()))
  const [warehouseId, setWarehouseId] = useState('')
  const [ownerId, setOwnerId] = useState('')
  const [remark, setRemark] = useState('')
  const [blind, setBlind] = useState(false)
  const [scopeType, setScopeType] = useState('all')
  const [categoryId, setCategoryId] = useState('')
  const [candidateKeyword, setCandidateKeyword] = useState('')
  const [rows, setRows] = useState<Row[]>([newRow()])
  // 库存的 View 没有 editable 字段，按后端那条状态规则（draft/rejected 可改）置灰输入，
  // 真判定仍在后端：越界保存会拿到 409。
  const editable = isNew || !doc || canEdit(doc.status)
  // 盲盘未审核：后端已把账面/差异清零，页面不渲染这几项，只留实盘数量。
  const masked = !!doc?.blindHidden

  useEffect(() => {
    if (!doc) return
    setDocDate(datePart(doc.docDate))
    setWarehouseId(doc.warehouseId)
    setOwnerId(doc.ownerId)
    setRemark(doc.remark)
    setBlind(!!doc.blind)
    setScopeType(doc.scopeType || 'all')
    setCategoryId(doc.categoryId || '')
    const list = doc.items ?? []
    setRows(
      list.length
        ? list.map((it, i) => ({
            key: `${it.id}-${i}`, id: it.id, goodsId: it.goodsId, batchId: it.batchId, batchNo: it.batchNo,
            locationId: it.locationId || '', locationName: it.locationName,
            actual: qtyText(it.actualMilli), remark: it.remark ?? '',
            bookMilli: it.bookMilli, diffMilli: it.diffMilli, unitCostMicro: it.unitCostMicro, diffAmountCent: it.diffAmountCent,
          }))
        : [newRow()],
    )
  }, [doc])

  const patch = (key: string, part: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...part } : r)))

  const loadFromStock = async () => {
    if (!warehouseId) return toast.error(t('stock.validation.warehouseRequired'))
    if (scopeType === 'category' && !categoryId) return toast.error(t('stock.stocktake.categoryRequired'))
    try {
      const list = await candidates.mutateAsync({
        warehouseId,
        scopeType,
        categoryId: categoryId || undefined,
        keyword: candidateKeyword || undefined,
      })
      if (!list.length) {
        toast.info(t('stock.stocktake.noCandidates'))
        return
      }
      const existing = new Set(rows.filter((r) => r.goodsId).map((r) => `${r.goodsId}:${r.batchId}`))
      const next = rows.filter((r) => r.goodsId)
      for (const c of list) {
        const key = `${c.goodsId}:${c.batchId}`
        if (existing.has(key)) continue
        existing.add(key)
        next.push({
          key: `c${++seq}`,
          goodsId: c.goodsId,
          batchId: c.batchId,
          batchNo: c.batchNo,
          locationId: '',
          actual: '',
          remark: '',
        })
      }
      setRows(next.length ? next : [newRow()])
      toast.success(t('stock.stocktake.loaded', { n: list.length }))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onSave = async () => {
    if (!docDate) return toast.error(t('stock.validation.dateRequired'))
    if (!warehouseId) return toast.error(t('stock.validation.warehouseRequired'))
    if (!rows.length) return toast.error(t('stock.validation.itemsRequired'))
    const items: StocktakeItemForm[] = []
    for (const r of rows) {
      if (!r.goodsId) return toast.error(t('stock.validation.goodsRequired'))
      const actualMilli = textToQtyMilli(r.actual)
      if (actualMilli === null || actualMilli < 0) return toast.error(t('stock.validation.actualNonNegative'))
      items.push({ id: r.id, goodsId: r.goodsId, batchId: r.batchId || undefined, locationId: r.locationId || undefined, actualMilli, remark: r.remark || undefined })
    }
    const form: StocktakeForm = { docDate, warehouseId, ownerId: ownerId || undefined, blind, scopeType, categoryId: categoryId || undefined, remark, items }
    try {
      const res = await save.mutateAsync({ id, data: form })
      toast.success(t('common.operateSuccess'))
      navigate(`/stock/stocktake/${res.id}`, { replace: true })
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const runAction = async (action: string) => {
    if (!id) return
    const label = t(`stock.action.${action}`)
    if (!(await confirm({ title: label, description: t('stock.confirm.action', { action: label }) }))) return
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
      <PageHeader
        title={isNew ? t('stock.action.add') : doc?.code || t('stock.stocktakeMenu')}
        description={isNew ? t('stock.stocktake.newHint') : `${t('stock.field.status')}: ${doc?.status ?? ''} · ${t('stock.field.period')}: ${doc?.period ?? ''} · ${t('stock.field.docDate')}: ${fmtDate(doc?.docDate, i18n.language)}`}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {editable ? (
              <Can perm="stock:edit">
                <Button onClick={onSave} disabled={save.isPending}>
                  {t('common.save')}
                </Button>
              </Can>
            ) : null}
            <Button variant="outline" onClick={() => navigate('/stock/stocktake')}>
              {t('common.back')}
            </Button>
          </div>
        }
      />

      {!isNew && doc ? (
        <div className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-card p-3">
          <span className="text-sm text-muted-foreground">{t('stock.detail.actions')}</span>
          <DocActionButtons ns="stock" actions={doc.allowedActions} onRun={runAction} disabled={act.isPending} />
          {!doc.allowedActions?.length ? <span className="text-sm text-muted-foreground">{t('stock.detail.noActions')}</span> : null}
        </div>
      ) : null}

      <FormLayout showRequiredHint>
        <FormSection title={t('stock.detail.section.head')}>
          <FormGrid cols={3}>
            <div className="flex flex-col gap-2"><Label htmlFor="st-date">{t('stock.field.docDate')}</Label><DatePicker id="st-date" value={docDate} disabled={!editable} onChange={setDocDate} /></div>
            <div className="flex flex-col gap-2"><Label htmlFor="st-wh">{t('stock.field.warehouse')}</Label><RemoteSelect id="st-wh" url="/warehouses" labelKey="name" value={warehouseId || null} disabled={!editable} onChange={(v) => setWarehouseId(String(v ?? ''))} /></div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="st-scope">{t('stock.stocktake.scope')}</Label>
              <select
                id="st-scope"
                className={touchInput + ' w-full rounded-md border border-input bg-background px-3 text-base md:text-sm'}
                value={scopeType}
                disabled={!editable}
                onChange={(e) => setScopeType(e.target.value)}
              >
                <option value="all">{t('stock.stocktake.scopeAll')}</option>
                <option value="category">{t('stock.stocktake.scopeCategory')}</option>
                <option value="goods">{t('stock.stocktake.scopeGoods')}</option>
              </select>
            </div>
            {scopeType === 'category' ? (
              <div className="flex flex-col gap-2"><Label htmlFor="st-cat">{t('stock.field.category')}</Label><RemoteSelect id="st-cat" url="/categories" labelKey="name" value={categoryId || null} disabled={!editable} onChange={(v) => setCategoryId(String(v ?? ''))} /></div>
            ) : null}
            {scopeType === 'goods' ? (
              <div className="flex flex-col gap-2"><Label htmlFor="st-kw">{t('stock.stocktake.goodsKeyword')}</Label><Input id="st-kw" value={candidateKeyword} disabled={!editable} onChange={(e) => setCandidateKeyword(e.target.value)} placeholder={t('stock.stocktake.goodsKeywordHint')} /></div>
            ) : null}
            <div className="flex flex-col gap-2"><Label htmlFor="st-owner">{t('stock.field.owner')}</Label><RemoteSelect id="st-owner" url="/users" labelKey="nickname" value={ownerId || null} disabled={!editable} onChange={(v) => setOwnerId(String(v ?? ''))} /></div>
            {editable ? (
              <div className="flex items-end">
                <Button type="button" variant="outline" className={touchInput} disabled={candidates.isPending || !warehouseId} onClick={loadFromStock}>
                  <Download aria-hidden="true" />
                  {t('stock.stocktake.loadCandidates')}
                </Button>
              </div>
            ) : null}
            <div className="flex flex-col gap-2">
              <Label htmlFor="st-blind">{t('stock.stocktake.blind')}</Label>
              <div className="flex min-h-11 items-center gap-3 md:min-h-9">
                <Switch id="st-blind" checked={blind} disabled={!editable} onCheckedChange={setBlind} />
                <span className="text-sm text-muted-foreground">{t('stock.stocktake.blindSwitchHint')}</span>
              </div>
            </div>
            <div className="flex flex-col gap-2 md:col-span-3"><Label htmlFor="st-remark">{t('stock.field.remark')}</Label><Input id="st-remark" value={remark} disabled={!editable} onChange={(e) => setRemark(e.target.value)} /></div>
          </FormGrid>
        </FormSection>

        <FormSection title={t('stock.stocktake.section.lines')} description={t('stock.stocktake.actualHint')}>
          {masked ? (
            <div className="rounded-md border border-border bg-muted/40 p-3 text-sm text-muted-foreground">
              {t('stock.stocktake.blindHint')}
            </div>
          ) : null}
          <ul className="flex flex-col gap-3">
            {rows.map((r, i) => (
              <li key={r.key} className="rounded-lg border border-border bg-card p-3">
                <div className="grid grid-cols-1 gap-3 md:grid-cols-12">
                  <div className="flex flex-col gap-1 md:col-span-4"><Label className="text-xs text-muted-foreground" htmlFor={`${r.key}-goods`}>{t('stock.detail.lineNo', { no: i + 1 })} · {t('stock.field.goods')}</Label><RemoteSelect id={`${r.key}-goods`} className={touchInput} url="/goodses" labelKey="name" value={r.goodsId || null} disabled={!editable} onChange={(v) => patch(r.key, { goodsId: String(v ?? '') })} /></div>
                  <div className="flex flex-col gap-1 md:col-span-3"><Label className="text-xs text-muted-foreground" htmlFor={`${r.key}-batch`}>{t('stock.field.batch')}</Label><RemoteSelect id={`${r.key}-batch`} className={touchInput} url="/stock/batches" labelKey="batchNo" params={r.goodsId ? { goodsId: r.goodsId } : undefined} value={r.batchId || null} disabled={!editable} onChange={(v) => patch(r.key, { batchId: String(v ?? '') })} /></div>
                  <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground" htmlFor={`${r.key}-loc`}>{t('stock.field.location')}</Label><RemoteSelect id={`${r.key}-loc`} className={touchInput} url="/warehouse-locations" labelKey="name" params={warehouseId ? { warehouseId } : undefined} value={r.locationId || null} disabled={!editable || !warehouseId} onChange={(v) => patch(r.key, { locationId: String(v ?? '') })} /></div>
                  <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground" htmlFor={`${r.key}-actual`}>{t('stock.field.actual')}</Label><Input id={`${r.key}-actual`} className={`${touchInput} num`} inputMode="decimal" value={r.actual} disabled={!editable} onChange={(e) => patch(r.key, { actual: e.target.value })} /></div>
                  <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground" htmlFor={`${r.key}-remark`}>{t('stock.field.remark')}</Label><Input id={`${r.key}-remark`} className={touchInput} value={r.remark} disabled={!editable} onChange={(e) => patch(r.key, { remark: e.target.value })} /></div>
                  {editable && rows.length > 1 ? (
                    <div className="flex items-end md:col-span-1"><Button variant="ghost" size="icon" className="size-11 text-destructive md:size-9" aria-label={t('common.delete')} onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}><Trash2 aria-hidden="true" /></Button></div>
                  ) : null}
                  {!isNew ? (
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm md:col-span-12">
                      {masked ? null : <Stat label={t('stock.field.book')} value={qtyText(r.bookMilli ?? 0)} />}
                      {masked ? null : <Stat label={t('stock.field.diff')} value={qtyText(r.diffMilli ?? 0)} warn={!!r.diffMilli} />}
                      <Stat label={t('stock.field.unitCost')} value={priceText(r.unitCostMicro ?? 0)} />
                      {masked ? null : (
                        <Stat label={t('stock.stocktake.diffAmount')} value={moneyText(r.diffAmountCent ?? 0, i18n.language)} warn={Number(r.diffAmountCent ?? 0) < 0} />
                      )}
                      {r.batchNo ? <Stat label={t('stock.field.batchNo')} value={r.batchNo} /> : null}
                      {r.locationName ? <Stat label={t('stock.field.location')} value={r.locationName} /> : null}
                    </div>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
          {editable ? (
            <Button type="button" variant="outline" className="self-start" onClick={() => setRows((rs) => [...rs, newRow()])}>
              <Plus aria-hidden="true" />
              {t('stock.detail.addLine')}
            </Button>
          ) : null}
          {!isNew && doc ? (
            <div className="flex flex-wrap items-center gap-4 rounded-md border border-border bg-muted/40 p-3 text-sm">
              <Stat label={t('stock.stocktake.counted')} value={qtyText(doc.totalQtyMilli)} />
              {masked ? null : <Stat label={t('stock.stocktake.diffLines')} value={String(doc.diffLines)} warn={doc.diffLines > 0} />}
              {masked ? null : (
                <Stat label={t('stock.stocktake.diffAmount')} value={moneyText(doc.diffAmountCent, i18n.language)} warn={doc.diffAmountCent < 0} />
              )}
              <Stat label={t('stock.stocktake.amountNote')} value={moneyText(doc.totalAmountCent, i18n.language)} />
            </div>
          ) : null}
        </FormSection>
      </FormLayout>
      {!isNew && doc ? <Attachments docType="stocktake" docId={doc.id} /> : null}
    </PageContainer>
  )
}
