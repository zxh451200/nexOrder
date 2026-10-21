import { useEffect, useState } from 'react'
import { Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DatePicker } from '@/framework/components/DatePicker'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { priceText, qtyText, textToPriceMicro, textToQtyMilli } from '@/pages/_shared/money'
import {
  useDeletePartnerPrice,
  usePartnerPrices,
  useSavePartnerPrice,
  type Partner,
  type PartnerPrice,
} from './api'

/** 协议价维护：按往来单位列出商品的价格阶梯（最小数量 + 有效期），新增/修改都走同一接口。 */
export function PartnerPriceDialog({
  partner,
  open,
  onOpenChange,
}: {
  partner: Partner | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const { data, isLoading } = usePartnerPrices(open ? partner?.id : undefined)
  const save = useSavePartnerPrice()
  const del = useDeletePartnerPrice()
  const [editingId, setEditingId] = useState('')
  const [goodsId, setGoodsId] = useState('')
  const [minQty, setMinQty] = useState('')
  const [price, setPrice] = useState('')
  const [validFrom, setValidFrom] = useState('')
  const [validTo, setValidTo] = useState('')
  const [remark, setRemark] = useState('')

  const resetForm = () => {
    setEditingId('')
    setGoodsId('')
    setMinQty('')
    setPrice('')
    setValidFrom('')
    setValidTo('')
    setRemark('')
  }

  useEffect(() => {
    if (open) resetForm()
  }, [open, partner?.id])

  const startEdit = (r: PartnerPrice) => {
    setEditingId(r.id)
    setGoodsId(r.goodsId)
    setMinQty(r.minQtyMilli ? qtyText(r.minQtyMilli) : '')
    setPrice(priceText(r.priceMicro))
    setValidFrom(r.validFrom || '')
    setValidTo(r.validTo || '')
    setRemark(r.remark || '')
  }

  const submit = async () => {
    if (!partner) return
    if (!goodsId) {
      toast.error(t('agreedPrice.goodsRequired'))
      return
    }
    const micro = textToPriceMicro(price)
    if (micro === null || micro < 0) {
      toast.error(t('agreedPrice.priceInvalid'))
      return
    }
    const qty = minQty.trim() === '' ? 0 : textToQtyMilli(minQty)
    if (qty === null || qty < 0) {
      toast.error(t('agreedPrice.minQtyInvalid'))
      return
    }
    if (validFrom && validTo && validFrom > validTo) {
      toast.error(t('agreedPrice.periodInvalid'))
      return
    }
    try {
      await save.mutateAsync({
        id: editingId || undefined,
        partnerId: partner.id,
        goodsId,
        minQtyMilli: qty,
        priceMicro: micro,
        validFrom,
        validTo,
        remark: remark.trim(),
      })
      toast.success(t('agreedPrice.saved'))
      resetForm()
    } catch {
      // 商品不存在 / 参数非法，后端给出原因
    }
  }

  const validityText = (r: PartnerPrice) => {
    if (!r.validFrom && !r.validTo) return t('agreedPrice.validForever')
    return t('agreedPrice.validRange', {
      from: r.validFrom || t('agreedPrice.noLimit'),
      to: r.validTo || t('agreedPrice.noLimit'),
    })
  }

  const rows = data ?? []
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('agreedPrice.title')}
      description={partner?.name}
      footer={<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>}
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-2 rounded-lg border border-border p-3">
          <Label>{t('agreedPrice.goods')}</Label>
          <RemoteSelect url="/goodses" labelKey="name" value={goodsId} onChange={(v: string) => setGoodsId(v)} />
          <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
            <div className="flex flex-col gap-1">
              <Label htmlFor="agreed-min-qty">{t('agreedPrice.minQty')}</Label>
              <Input
                id="agreed-min-qty"
                inputMode="decimal"
                className="num"
                value={minQty}
                onChange={(e) => setMinQty(e.target.value)}
                placeholder="0"
              />
              <span className="text-xs text-muted-foreground">{t('agreedPrice.minQtyHint')}</span>
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="agreed-price">{t('agreedPrice.price')}</Label>
              <Input id="agreed-price" inputMode="decimal" className="num" value={price} onChange={(e) => setPrice(e.target.value)} placeholder="0.0000" />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="agreed-valid-from">{t('agreedPrice.validFrom')}</Label>
              <DatePicker id="agreed-valid-from" value={validFrom} onChange={setValidFrom} />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="agreed-valid-to">{t('agreedPrice.validTo')}</Label>
              <DatePicker id="agreed-valid-to" value={validTo} onChange={setValidTo} />
            </div>
            <div className="flex flex-col gap-1 md:col-span-2">
              <Label htmlFor="agreed-remark">{t('agreedPrice.remark')}</Label>
              <Input id="agreed-remark" value={remark} onChange={(e) => setRemark(e.target.value)} />
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" disabled={save.isPending} onClick={submit}>
              {editingId ? t('agreedPrice.update') : t('agreedPrice.save')}
            </Button>
            {editingId ? (
              <Button type="button" variant="outline" onClick={resetForm}>
                {t('agreedPrice.cancelEdit')}
              </Button>
            ) : null}
          </div>
        </div>

        {isLoading ? <p className="text-sm text-muted-foreground">{t('common.loading')}</p> : null}
        {!isLoading && rows.length === 0 ? <p className="text-sm text-muted-foreground">{t('agreedPrice.empty')}</p> : null}
        {rows.length > 0 ? (
          <ul className="flex flex-col gap-2">
            {rows.map((r) => (
              <li
                key={r.id}
                className={`flex flex-col gap-2 rounded-lg border p-2 md:flex-row md:items-center ${
                  editingId === r.id ? 'border-primary' : 'border-border'
                }`}
              >
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm text-foreground">
                    {r.goodsName || r.goodsCode || r.goodsId}
                    <span className="ms-2 text-xs text-muted-foreground">{r.goodsCode}</span>
                  </div>
                  <div className="text-xs text-muted-foreground">
                    {r.minQtyMilli > 0
                      ? t('agreedPrice.tierFrom', { qty: qtyText(r.minQtyMilli) })
                      : t('agreedPrice.tierAny')}
                    {' · '}
                    {validityText(r)}
                  </div>
                </div>
                <span className="num shrink-0 text-sm text-foreground">{priceText(r.priceMicro)}</span>
                <div className="flex shrink-0 items-center">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-11 md:size-8"
                    aria-label={t('common.edit')}
                    onClick={() => startEdit(r)}
                  >
                    <Pencil aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-11 text-destructive md:size-8"
                    aria-label={t('common.delete')}
                    disabled={del.isPending}
                    onClick={async () => {
                      if (await confirm({ destructive: true, description: t('agreedPrice.deleteConfirm', { name: r.goodsName || r.goodsCode }) })) del.mutate(r.id)
                    }}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        ) : null}
        <p className="text-xs text-muted-foreground">{t('agreedPrice.hintAdmin')}</p>
      </div>
    </ResponsiveDialog>
  )
}
