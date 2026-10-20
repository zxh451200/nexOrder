import { useEffect, useState } from 'react'
import { Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Switch } from '@/framework/ui/switch'
import {
  useDeleteGoodsSku,
  useGoodsSkus,
  useSaveGoodsSku,
  type Goods,
  type GoodsSku,
} from './api'

/** 商品多规格：同一商品下编码唯一；停用的规格不会出现在录单下拉里。 */
export function GoodsSkuDialog({
  goods,
  open,
  onOpenChange,
}: {
  goods: Goods | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const { data, isLoading } = useGoodsSkus(open ? goods?.id : undefined)
  const save = useSaveGoodsSku()
  const del = useDeleteGoodsSku()
  const [editing, setEditing] = useState<GoodsSku | null>(null)
  const [code, setCode] = useState('')
  const [spec, setSpec] = useState('')
  const [barCode, setBarCode] = useState('')
  const [enabled, setEnabled] = useState(true)

  const reset = () => {
    setEditing(null)
    setCode('')
    setSpec('')
    setBarCode('')
    setEnabled(true)
  }

  useEffect(() => {
    if (open) reset()
  }, [open, goods?.id])

  const startEdit = (s: GoodsSku) => {
    setEditing(s)
    setCode(s.code)
    setSpec(s.spec)
    setBarCode(s.barCode)
    setEnabled(s.status === '1')
  }

  const submit = async () => {
    if (!goods) return
    if (!code.trim()) return toast.error(t('goodsSku.codeRequired'))
    try {
      await save.mutateAsync({
        id: editing?.id,
        body: {
          goodsId: goods.id,
          code: code.trim(),
          spec: spec.trim(),
          barCode: barCode.trim(),
          status: enabled ? '1' : '0',
        },
      })
      toast.success(t('goodsSku.saved'))
      reset()
    } catch {
      // 编码重复/长度由后端给出原因
    }
  }

  const rows = data ?? []
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('goodsSku.title')}
      description={goods ? `${goods.code} · ${goods.name}` : undefined}
      footer={<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>}
    >
      <div className="flex flex-col gap-4">
        <div className="grid grid-cols-1 gap-2 rounded-lg border border-border p-3 md:grid-cols-2">
          <div className="flex flex-col gap-1">
            <Label htmlFor="sku-code">{t('goodsSku.code')}</Label>
            <Input id="sku-code" value={code} onChange={(e) => setCode(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="sku-spec">{t('goodsSku.spec')}</Label>
            <Input id="sku-spec" value={spec} onChange={(e) => setSpec(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="sku-bar">{t('goodsSku.barCode')}</Label>
            <Input id="sku-bar" value={barCode} onChange={(e) => setBarCode(e.target.value)} />
          </div>
          <div className="flex items-center gap-2 pt-5">
            <Switch id="sku-enabled" checked={enabled} onCheckedChange={setEnabled} />
            <Label htmlFor="sku-enabled">{t('goodsSku.enabled')}</Label>
          </div>
          <div className="flex gap-2 md:col-span-2">
            <Button type="button" disabled={save.isPending} onClick={submit}>
              {editing ? t('common.save') : t('goodsSku.add')}
            </Button>
            {editing ? <Button type="button" variant="outline" onClick={reset}>{t('common.cancel')}</Button> : null}
          </div>
        </div>

        {isLoading ? <p className="text-sm text-muted-foreground">{t('common.loading')}</p> : null}
        {!isLoading && rows.length === 0 ? <p className="text-sm text-muted-foreground">{t('goodsSku.empty')}</p> : null}
        {rows.length > 0 ? (
          <ul className="flex flex-col gap-2">
            {rows.map((s) => (
              <li key={s.id} className="flex items-center gap-2 rounded-lg border border-border p-2">
                <span className="min-w-0 flex-1 truncate text-sm text-foreground">
                  <span className="num font-medium">{s.code}</span>
                  {s.spec ? <span className="ms-2 text-muted-foreground">{s.spec}</span> : null}
                  {s.barCode ? <span className="num ms-2 text-xs text-muted-foreground">{s.barCode}</span> : null}
                </span>
                <span className={`text-xs ${s.status === '1' ? 'text-primary' : 'text-muted-foreground'}`}>
                  {s.status === '1' ? t('goodsSku.enabledOn') : t('goodsSku.enabledOff')}
                </span>
                <Button type="button" variant="ghost" size="icon" className="size-11 md:size-8" aria-label={t('common.edit')} onClick={() => startEdit(s)}>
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
                    if (await confirm({ destructive: true, description: t('goodsSku.deleteConfirm', { code: s.code }) })) del.mutate(s.id)
                  }}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
