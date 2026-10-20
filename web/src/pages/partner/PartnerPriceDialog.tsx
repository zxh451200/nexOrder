import { useEffect, useState } from 'react'
import { Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { priceText, textToPriceMicro } from '@/pages/_shared/money'
import {
  useDeletePartnerPrice,
  usePartnerPrices,
  useSavePartnerPrice,
  type Partner,
} from './api'

/** 协议价维护：按往来单位列出商品约定单价，新增/改价走同一条接口（同伙伴商品更新原行）。 */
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
  const [goodsId, setGoodsId] = useState('')
  const [price, setPrice] = useState('')
  const [remark, setRemark] = useState('')

  useEffect(() => {
    if (open) {
      setGoodsId('')
      setPrice('')
      setRemark('')
    }
  }, [open, partner?.id])

  const submit = async () => {
    if (!partner) return
    const micro = textToPriceMicro(price)
    if (!goodsId) {
      toast.error(t('agreedPrice.goodsRequired'))
      return
    }
    if (micro === null || micro < 0) {
      toast.error(t('agreedPrice.priceInvalid'))
      return
    }
    try {
      await save.mutateAsync({ partnerId: partner.id, goodsId, priceMicro: micro, remark: remark.trim() })
      toast.success(t('agreedPrice.saved'))
      setGoodsId('')
      setPrice('')
      setRemark('')
    } catch {
      // 商品不存在 / 参数非法，后端给出原因
    }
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
              <Label htmlFor="agreed-price">{t('agreedPrice.price')}</Label>
              <Input id="agreed-price" inputMode="decimal" className="num" value={price} onChange={(e) => setPrice(e.target.value)} placeholder="0.0000" />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="agreed-remark">{t('agreedPrice.remark')}</Label>
              <Input id="agreed-remark" value={remark} onChange={(e) => setRemark(e.target.value)} />
            </div>
          </div>
          <Button type="button" className="self-start" disabled={save.isPending} onClick={submit}>
            {t('agreedPrice.save')}
          </Button>
        </div>

        {isLoading ? <p className="text-sm text-muted-foreground">{t('common.loading')}</p> : null}
        {!isLoading && rows.length === 0 ? <p className="text-sm text-muted-foreground">{t('agreedPrice.empty')}</p> : null}
        {rows.length > 0 ? (
          <ul className="flex flex-col gap-2">
            {rows.map((r) => (
              <li key={r.id} className="flex items-center gap-2 rounded-lg border border-border p-2">
                <span className="min-w-0 flex-1 truncate text-sm text-foreground">
                  {r.goodsName || r.goodsCode || r.goodsId}
                  <span className="ms-2 text-xs text-muted-foreground">{r.goodsCode}</span>
                </span>
                <span className="num shrink-0 text-sm text-foreground">{priceText(r.priceMicro)}</span>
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
              </li>
            ))}
          </ul>
        ) : null}
        <p className="text-xs text-muted-foreground">{t('agreedPrice.hintAdmin')}</p>
      </div>
    </ResponsiveDialog>
  )
}
