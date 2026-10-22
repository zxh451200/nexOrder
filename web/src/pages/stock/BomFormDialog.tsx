import { useEffect, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Switch } from '@/framework/ui/switch'
import { Textarea } from '@/framework/ui/textarea'
import { qtyText, textToQtyMilli } from '@/pages/_shared/money'
import { useSaveBom, type Bom, type BomItemForm } from './api'

interface Row extends BomItemForm {
  key: string
  qtyText: string
  lossText: string
}

let seq = 0
const newRow = (): Row => ({ key: `b${++seq}`, goodsId: '', qtyMilli: 0, qtyText: '1', lossText: '0', remark: '' })

export function BomFormDialog({
  open,
  onOpenChange,
  editing,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Bom | null
}) {
  const { t } = useTranslation()
  const save = useSaveBom()
  const [code, setCode] = useState('')
  const [goodsId, setGoodsId] = useState('')
  const [name, setName] = useState('')
  const [outputQty, setOutputQty] = useState('1')
  const [enabled, setEnabled] = useState(true)
  const [remark, setRemark] = useState('')
  const [rows, setRows] = useState<Row[]>([newRow()])

  useEffect(() => {
    if (!open) return
    if (!editing) {
      setCode('')
      setGoodsId('')
      setName('')
      setOutputQty('1')
      setEnabled(true)
      setRemark('')
      setRows([newRow()])
      return
    }
    setCode(editing.code)
    setGoodsId(editing.goodsId)
    setName(editing.name ?? '')
    setOutputQty(String(editing.outputQtyMilli / 1000))
    setEnabled(!!editing.enabled)
    setRemark(editing.remark ?? '')
    setRows(
      (editing.items ?? []).map((it) => ({
        key: it.id,
        id: it.id,
        goodsId: it.goodsId,
        qtyMilli: it.qtyMilli,
        qtyText: qtyText(it.qtyMilli),
        lossText: String((it.lossRateMicro ?? 0) / 10000),
        remark: it.remark ?? '',
      })),
    )
  }, [open, editing])

  const patch = (key: string, part: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...part } : r)))

  const onSubmit = async () => {
    if (!code.trim()) return toast.error(t('stock.assembly.codeRequired'))
    if (!goodsId) return toast.error(t('stock.assembly.productRequired'))
    const out = textToQtyMilli(outputQty)
    if (!out || out <= 0) return toast.error(t('stock.assembly.outputPositive'))
    const items: BomItemForm[] = []
    for (const r of rows) {
      if (!r.goodsId) return toast.error(t('stock.validation.goodsRequired'))
      const qty = textToQtyMilli(r.qtyText)
      if (!qty || qty <= 0) return toast.error(t('stock.assembly.qtyPositive'))
      const loss = Number(r.lossText)
      if (!Number.isFinite(loss) || loss < 0 || loss > 100) return toast.error(t('stock.assembly.lossRange'))
      items.push({ id: r.id, goodsId: r.goodsId, qtyMilli: qty, lossRateMicro: Math.round(loss * 10000), remark: r.remark })
    }
    try {
      await save.mutateAsync({
        id: editing?.id,
        data: { code: code.trim(), goodsId, name, outputQtyMilli: out, enabled, remark, items },
      })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const formId = 'bom-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editing ? t('stock.assembly.editBom') : t('stock.assembly.addBom')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="submit" form={formId} disabled={save.isPending}>{t('common.save')}</Button>
        </>
      }
    >
      <FormLayout id={formId} onSubmit={(e) => { e.preventDefault(); onSubmit() }} showRequiredHint>
        <FormGrid cols={2}>
          <div className="flex flex-col gap-2"><Label htmlFor="bom-code">{t('stock.field.code')}</Label><Input id="bom-code" value={code} onChange={(e) => setCode(e.target.value)} /></div>
          <div className="flex flex-col gap-2"><Label htmlFor="bom-goods">{t('stock.assembly.product')}</Label><RemoteSelect id="bom-goods" url="/goodses" labelKey="name" value={goodsId || null} onChange={(v) => setGoodsId(String(v ?? ''))} /></div>
          <div className="flex flex-col gap-2"><Label htmlFor="bom-name">{t('stock.assembly.bomName')}</Label><Input id="bom-name" value={name} onChange={(e) => setName(e.target.value)} /></div>
          <div className="flex flex-col gap-2"><Label htmlFor="bom-out">{t('stock.assembly.outputQty')}</Label><Input id="bom-out" className="num" inputMode="decimal" value={outputQty} onChange={(e) => setOutputQty(e.target.value)} /></div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="bom-enabled">{t('stock.assembly.enabled')}</Label>
            <div className="flex min-h-11 items-center gap-3 md:min-h-9"><Switch id="bom-enabled" checked={enabled} onCheckedChange={setEnabled} /></div>
          </div>
          <div className="flex flex-col gap-2"><Label htmlFor="bom-remark">{t('stock.field.remark')}</Label><Textarea id="bom-remark" rows={2} value={remark} onChange={(e) => setRemark(e.target.value)} /></div>
        </FormGrid>

        <div className="mt-4 flex flex-col gap-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold">{t('stock.assembly.components')}</h3>
            <Button type="button" variant="outline" size="sm" onClick={() => setRows((rs) => [...rs, newRow()])}>
              <Plus aria-hidden="true" />
              {t('stock.assembly.addComponent')}
            </Button>
          </div>
          {rows.map((r) => (
            <div key={r.key} className="grid grid-cols-1 gap-2 rounded-md border p-3 md:grid-cols-12">
              <div className="flex flex-col gap-1 md:col-span-5"><Label className="text-xs text-muted-foreground">{t('stock.field.goods')}</Label><RemoteSelect url="/goodses" labelKey="name" value={r.goodsId || null} onChange={(v) => patch(r.key, { goodsId: String(v ?? '') })} /></div>
              <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground">{t('stock.field.qty')}</Label><Input className="num" inputMode="decimal" value={r.qtyText} onChange={(e) => patch(r.key, { qtyText: e.target.value })} /></div>
              <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground">{t('stock.assembly.lossRate')}</Label><Input className="num" inputMode="decimal" value={r.lossText} onChange={(e) => patch(r.key, { lossText: e.target.value })} /></div>
              <div className="flex flex-col gap-1 md:col-span-2"><Label className="text-xs text-muted-foreground">{t('stock.field.remark')}</Label><Input value={r.remark ?? ''} onChange={(e) => patch(r.key, { remark: e.target.value })} /></div>
              <div className="flex items-end md:col-span-1">
                <Button type="button" variant="ghost" size="icon" className="size-11 text-destructive md:size-9" aria-label={t('common.delete')} disabled={rows.length <= 1} onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}>
                  <Trash2 aria-hidden="true" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      </FormLayout>
    </ResponsiveDialog>
  )
}
