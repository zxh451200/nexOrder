import { useTranslation } from 'react-i18next'
import { Plus, Trash2 } from 'lucide-react'
import { DictSelect } from '@/framework/components/DictSelect'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { touchInput } from './doc'
import {
  centsToText,
  parseScaled,
  previewLine,
  priceText,
  qtyText,
  rateText,
  textToCents,
  textToPriceMicro,
  textToQtyMilli,
  textToRateMicro,
} from './money'

// md 以上表头与明细行共用同一套列宽（含税率列），否则两行各排各的会错位。
const GRID_COLS = 'md:grid-cols-[minmax(9rem,1fr)_6rem_4.5rem_6.5rem_4.5rem_4.5rem_5.5rem_2.5rem]'

/**
 * 单据明细的可增删行编辑器（sales / purchase 共用）。
 *
 * 为什么不用 DataTable：DataTable 是「只读 + 分页」的列表骨架，没有表内编辑，
 * 而它的 sortable 与分页互斥，硬套进来只会得到一个不能用的编辑区。
 * 这里用最小化的网格自己画：手机上每行一张卡片（字段上下排，触控高度 44px），
 * md 以上才收成一行多列。
 *
 * 行里的金额只是「边输边看」的预览，提交后一律以后端重算的返回值为准。
 *
 * 文案按 `ns`（'sales' / 'purchase'）拼 key，两个模块各自维护自己的 locale，
 * 组件本身只有一份实现。
 */

/** 明细行的请求体形状：与后端 sales.ItemForm / purchase.ItemForm 完全一致。 */
export interface LineItemForm {
  id: string
  goodsId: string
  skuId: string
  batchId: string
  uom: string
  qtyMilli: number
  uom2: string
  qty2Milli: number
  unitPriceMicro: number
  discountCent: number
  taxRateMicro: number
  costMicro: number
  remark: string
}

export interface LineRow {
  key: string
  id: string
  goodsId: string
  goodsName: string
  skuId: string
  uom: string
  qty: string
  price: string
  discount: string
  rate: string
  remark: string
}

/** 协议价阶梯：数量达到 minQtyMilli 且当天在有效期内时适用；空日期表示不限。 */
export interface AgreedPriceTier {
  minQtyMilli: number
  priceMicro: number
  validFrom?: string | null
  validTo?: string | null
}

/** 选出当前行可用的协议价：数量达到阶梯、当天在有效期内，取 min_qty 最大的一档。 */
export function pickAgreedTier(
  tiers: AgreedPriceTier[] | undefined,
  qtyMilli: number,
  onDate: string,
): AgreedPriceTier | undefined {
  if (!tiers?.length) return undefined
  let best: AgreedPriceTier | undefined
  for (const tier of tiers) {
    if ((tier.minQtyMilli ?? 0) > qtyMilli) continue
    if (tier.validFrom && tier.validFrom > onDate) continue
    if (tier.validTo && tier.validTo < onDate) continue
    if (!best || (tier.minQtyMilli ?? 0) > (best.minQtyMilli ?? 0)) best = tier
  }
  return best
}

/** 本地日期 YYYY-MM-DD（用本地时区，避免 UTC 在东八区把「今天」算成昨天）。 */
function todayYmd(): string {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

let seq = 0
export function newLine(): LineRow {
  seq += 1
  return { key: `l${Date.now()}-${seq}`, id: '', goodsId: '', goodsName: '', skuId: '', uom: '', qty: '', price: '', discount: '', rate: '', remark: '' }
}

export function lineFromItem(it: LineItemForm): LineRow {
  return {
    key: it.id || `l${it.goodsId}${it.qtyMilli}`,
    id: it.id,
    goodsId: it.goodsId,
    goodsName: '',
    skuId: it.skuId,
    uom: it.uom,
    qty: qtyText(it.qtyMilli),
    price: priceText(it.unitPriceMicro),
    discount: centsToText(it.discountCent),
    rate: rateText(it.taxRateMicro),
    remark: it.remark,
  }
}

export interface ParseResult {
  items?: LineItemForm[]
  /** 校验失败时的 i18n key，由调用方 t() 后提示 */
  errorKey?: string
}

/** 把输入行转成请求体。校验口径与后端一致：商品必选、数量>0、金额与税率非负。 */
export function parseLines(rows: LineRow[], ns: string): ParseResult {
  if (rows.length === 0) return { errorKey: `${ns}.validation.linesRequired` }
  const items: LineItemForm[] = []
  for (const r of rows) {
    if (!r.goodsId) return { errorKey: `${ns}.validation.goodsRequired` }
    const qty = textToQtyMilli(r.qty)
    if (qty === null || qty <= 0) return { errorKey: `${ns}.validation.qtyPositive` }
    const price = textToPriceMicro(r.price)
    if (price === null || price < 0) return { errorKey: `${ns}.validation.priceNonNegative` }
    const discount = r.discount.trim() === '' ? 0 : textToCents(r.discount)
    if (discount === null || discount < 0) return { errorKey: `${ns}.validation.discountNonNegative` }
    const rate = r.rate.trim() === '' ? 0 : textToRateMicro(r.rate)
    if (rate === null || rate < 0 || rate > 1000000) return { errorKey: `${ns}.validation.rateRange` }
    items.push({
      id: r.id, goodsId: r.goodsId, skuId: r.skuId || '', batchId: '', uom: r.uom, qtyMilli: qty,
      uom2: '', qty2Milli: 0, unitPriceMicro: price, discountCent: discount, taxRateMicro: rate,
      costMicro: 0, remark: r.remark,
    })
  }
  return { items }
}

/** 单据表头的总折扣（元文本 -> 分）；非法或留空返回 0 / null 由调用方判定。 */
export const parseDiscountInput = (text: string): number | null =>
  text.trim() === '' ? 0 : parseScaled(text, 2)

export interface LineItemsEditorProps {
  /** locale 命名空间：'sales' | 'purchase' */
  ns: string
  lines: LineRow[]
  onChange: (next: LineRow[]) => void
  disabled?: boolean
  /** 商品数据源，默认 /goodses */
  goodsUrl?: string
  /** 单位字典，默认 biz_unit */
  uomDict?: string
  /** 每个商品上次的成交价（key = goodsId）：显示为可点的小字，点了就填进单价 */
  priceHints?: Record<string, { priceMicro: number; docDate: string }>
  /** 每个商品的价格阶梯（key = goodsId）：按行内数量与当天日期选档，优先于上次成交价显示 */
  agreedTiers?: Record<string, AgreedPriceTier[]>
  /** 每个商品可选的规格（key = goodsId）；没有规格的商品不显示选择框 */
  skus?: Record<string, { id: string; code: string; spec: string }[]>
}

export function LineItemsEditor({
  ns,
  lines,
  onChange,
  disabled,
  goodsUrl = '/goodses',
  uomDict = 'biz_unit',
  priceHints,
  agreedTiers,
  skus,
}: LineItemsEditorProps) {
  const { t } = useTranslation()
  // 行内按「今天」判断有效期；数量变化时只在本行重算，不为每行发请求。
  const onDate = todayYmd()

  const patch = (key: string, part: Partial<LineRow>) => onChange(lines.map((l) => (l.key === key ? { ...l, ...part } : l)))
  const remove = (key: string) => onChange(lines.filter((l) => l.key !== key))

  const lineTotal = (l: LineRow) =>
    previewLine(
      textToQtyMilli(l.qty) ?? 0,
      textToPriceMicro(l.price) ?? 0,
      textToCents(l.discount) ?? 0,
      textToRateMicro(l.rate) ?? 0,
    )

  return (
    <section className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2 border-b border-border pb-2">
        <h3 className="text-sm font-semibold text-foreground">{t(`${ns}.items.title`)}</h3>
        <Button type="button" variant="outline" size="sm" className="h-11 px-4 md:h-8" disabled={disabled} onClick={() => onChange([...lines, newLine()])}>
          <Plus aria-hidden="true" />
          {t(`${ns}.items.add`)}
        </Button>
      </div>

      {lines.length === 0 ? <p className="py-3 text-sm text-muted-foreground">{t(`${ns}.items.empty`)}</p> : null}

      {/* 桌面表头：手机上不显示，字段自带 label */}
      <div className={`hidden items-center gap-2 text-xs text-muted-foreground md:grid md:px-3 ${GRID_COLS}`}>
        <span>{t(`${ns}.items.goods`)}</span>
        <span className="text-end">{t(`${ns}.field.uom`)}</span>
        <span className="text-end">{t(`${ns}.field.qtyMilli`)}</span>
        <span className="text-end">{t(`${ns}.field.unitPriceMicro`)}</span>
        <span className="text-end">{t(`${ns}.field.discountCent`)}</span>
        <span className="text-end">{t(`${ns}.field.taxRateMicro`)}</span>
        <span className="text-end">{t(`${ns}.field.amountCent`)}</span>
        <span />
      </div>

      <ul className="flex flex-col gap-3">
        {lines.map((l, i) => {
          const p = lineTotal(l)
          const agreed = pickAgreedTier(agreedTiers?.[l.goodsId], textToQtyMilli(l.qty) ?? 0, onDate)
          return (
            <li key={l.key} className={`flex flex-col gap-3 rounded-lg border border-border p-3 md:grid md:items-center md:gap-2 ${GRID_COLS}`}>
              <div className="flex min-w-0 flex-col gap-1">
                <span className="text-xs text-muted-foreground md:hidden">
                  {t(`${ns}.items.rowNo`, { no: i + 1 })}
                </span>
                <label className="text-xs text-muted-foreground md:sr-only">{t(`${ns}.items.goods`)}</label>
                <RemoteSelect
                  className={touchInput}
                  url={goodsUrl}
                  labelKey="name"
                  value={l.goodsId}
                  disabled={disabled}
                  onChange={(v: string) => patch(l.key, { goodsId: String(v ?? ''), skuId: '' })}
                />
                {skus?.[l.goodsId]?.length ? (
                  <select
                    className={touchInput}
                    aria-label={t('goodsSku.pick')}
                    value={l.skuId}
                    disabled={disabled}
                    onChange={(e) => patch(l.key, { skuId: e.target.value })}
                  >
                    <option value="">{t('goodsSku.none')}</option>
                    {skus[l.goodsId].map((s) => (
                      <option key={s.id} value={s.id}>{s.spec ? `${s.code} / ${s.spec}` : s.code}</option>
                    ))}
                  </select>
                ) : null}
              </div>
              <div className="flex min-w-0 flex-col gap-1">
                <label className="text-xs text-muted-foreground md:sr-only">{t(`${ns}.field.uom`)}</label>
                <DictSelect className={touchInput} dict={uomDict} value={l.uom} disabled={disabled} onChange={(v: string) => patch(l.key, { uom: String(v ?? '') })} />
              </div>
              <div className="flex min-w-0 flex-col gap-1">
                <label className="text-xs text-muted-foreground md:sr-only">{t(`${ns}.field.qtyMilli`)}</label>
                <Input className={touchInput} inputMode="decimal" value={l.qty} disabled={disabled} onChange={(e) => patch(l.key, { qty: e.target.value })} />
              </div>
              <div className="flex min-w-0 flex-col gap-1">
                <label className="text-xs text-muted-foreground md:sr-only">{t(`${ns}.field.unitPriceMicro`)}</label>
                <Input className={touchInput} inputMode="decimal" value={l.price} disabled={disabled} onChange={(e) => patch(l.key, { price: e.target.value })} />
                {!disabled && agreed ? (
                  <button
                    type="button"
                    className="text-start text-[11px] leading-tight text-primary underline-offset-2 hover:underline"
                    onClick={() => patch(l.key, { price: priceText(agreed.priceMicro) })}
                  >
                    {t('agreedPrice.hint', { price: priceText(agreed.priceMicro) })}
                  </button>
                ) : !disabled && priceHints?.[l.goodsId] ? (
                  <button
                    type="button"
                    className="text-start text-[11px] leading-tight text-primary underline-offset-2 hover:underline"
                    onClick={() => patch(l.key, { price: priceText(priceHints[l.goodsId].priceMicro) })}
                  >
                    {t(`${ns}.priceHint.last`, { price: priceText(priceHints[l.goodsId].priceMicro), date: priceHints[l.goodsId].docDate })}
                  </button>
                ) : null}
              </div>
              <div className="flex min-w-0 flex-col gap-1">
                <label className="text-xs text-muted-foreground md:sr-only">{t(`${ns}.field.discountCent`)}</label>
                <Input className={touchInput} inputMode="decimal" value={l.discount} disabled={disabled} onChange={(e) => patch(l.key, { discount: e.target.value })} />
              </div>
              <div className="flex min-w-0 flex-col gap-1">
                <label className="text-xs text-muted-foreground md:sr-only">{t(`${ns}.field.taxRateMicro`)}</label>
                <Input className={touchInput} inputMode="decimal" value={l.rate} disabled={disabled} onChange={(e) => patch(l.key, { rate: e.target.value })} />
              </div>
              <div className="flex min-w-0 flex-col gap-1">
                <span className="text-xs text-muted-foreground">{t(`${ns}.items.lineTotal`)}</span>
                <span className="num text-sm text-foreground">{centsToText(p.total)}</span>
                <span className="text-[11px] text-muted-foreground">
                  {t(`${ns}.items.tax`)} {centsToText(p.tax)}
                </span>
              </div>
              <div className="flex items-center gap-1 md:justify-center">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="text-destructive"
                  disabled={disabled}
                  aria-label={t(`${ns}.items.remove`)}
                  onClick={() => remove(l.key)}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </div>
            </li>
          )
        })}
      </ul>

      {lines.length > 0 ? (
        <p className="text-sm text-muted-foreground">
          {t(`${ns}.items.previewTotal`)}{' '}
          <span className="num text-foreground">{centsToText(lines.reduce((acc, l) => acc + lineTotal(l).total, 0))}</span>
        </p>
      ) : null}
    </section>
  )
}
