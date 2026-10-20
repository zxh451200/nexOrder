import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Checkbox } from '@/framework/ui/checkbox'
import { DictSelect } from '@/framework/components/DictSelect'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { DatePicker } from '@/framework/components/DatePicker'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { useCreateSalesReturn, type ReturnForm, type Sales } from './api'
import { datePart, touchInput } from '@/pages/_shared/doc'
import { moneyText, previewLine, qtyText, textToQtyMilli } from '@/pages/_shared/money'

export interface SalesReturnDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  doc: Sales
}

/** 一行的退货录入状态：勾选 + 数量文本。默认把剩余可退全部填上。 */
interface Row {
  lineId: string
  goodsName: string
  remaining: number
  checked: boolean
  qty: string
}

/**
 * 从原单发起退货。
 *
 * 数量框默认填「剩余可退」，但上限也由后端兜底：超退会被 400 拒绝，
 * 这里的前端上限只是让人少点一次报错，不是规则本身（规则只有一份，在服务层）。
 */
export function SalesReturnDialog({ open, onOpenChange, doc }: SalesReturnDialogProps) {
  const { t, i18n } = useTranslation()
  const create = useCreateSalesReturn(doc.id)
  const [reasonCode, setReasonCode] = useState('')
  const [reason, setReason] = useState('')
  const [remark, setRemark] = useState('')
  const [date, setDate] = useState('')
  const [rows, setRows] = useState<Row[]>([])

  useEffect(() => {
    if (!open) return
    setReason('')
    setRemark('')
    setDate(datePart(doc.docDate))
    setRows(
      (doc.items ?? [])
        .filter((it) => it.remainingQtyMilli > 0)
        .map((it) => ({
          lineId: it.id,
          goodsName: it.goodsName || it.goodsCode || '',
          remaining: it.remainingQtyMilli,
          checked: true,
          qty: qtyText(it.remainingQtyMilli),
        })),
    )
  }, [open, doc])

  const picked = useMemo(() => rows.filter((r) => r.checked), [rows])

  const submit = async () => {
    if (picked.length === 0) {
      toast.error(t('sales.return.pickLines'))
      return
    }
    const lines = []
    for (const r of picked) {
      const qty = textToQtyMilli(r.qty)
      if (qty === null || qty <= 0) {
        toast.error(t('sales.return.qtyPositive'))
        return
      }
      if (qty > r.remaining) {
        toast.error(t('sales.return.exceedsRemaining', { max: qtyText(r.remaining) }))
        return
      }
      lines.push({ lineId: r.lineId, qtyMilli: qty })
    }
    const body: ReturnForm = { docDate: date || null, reason, reasonCode, remark, customerId: '', warehouseId: '', lines }
    try {
      await create.mutateAsync(body)
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('sales.return.title')}
      size="lg"
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" disabled={create.isPending} onClick={submit}>
            {t('common.confirm')}
          </Button>
        </>
      }
    >
      <FormLayout onSubmit={(e) => e.preventDefault()}>
        <FormGrid cols={2}>
          <div className="flex flex-col gap-1">
            <label className="text-sm text-foreground" htmlFor="sales-return-date">
              {t('sales.field.docDate')}
            </label>
            <DatePicker id="sales-return-date" value={date} onChange={setDate} />
          </div>
          <div className="flex flex-col gap-1">
            <label className="text-sm text-foreground" htmlFor="sales-return-reason-code">
              {t('sales.field.reason')}
            </label>
            <DictSelect dict="biz_return_reason" value={reasonCode} onChange={(v) => setReasonCode(String(v ?? ''))} />
            <Input id="sales-return-reason" value={reason} maxLength={255} onChange={(e) => setReason(e.target.value)} placeholder={t('sales.field.reasonDetail')} />
          </div>
          <div className="flex flex-col gap-1 md:col-span-2">
            <label className="text-sm text-foreground" htmlFor="sales-return-remark">
              {t('sales.field.remark')}
            </label>
            <Textarea id="sales-return-remark" rows={2} value={remark} onChange={(e) => setRemark(e.target.value)} />
          </div>
        </FormGrid>

        <section className="flex flex-col gap-2">
          <h3 className="border-b border-border pb-2 text-sm font-semibold text-foreground">{t('sales.return.lines')}</h3>
          {rows.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('sales.return.noReturnable')}</p>
          ) : (
            <ul className="flex flex-col gap-2">
              {rows.map((r) => (
                <li key={r.lineId} className="flex flex-wrap items-center gap-3 rounded-lg border border-border p-3">
                  <Checkbox
                    checked={r.checked}
                    aria-label={r.goodsName}
                    onCheckedChange={(v) => setRows((rs) => rs.map((x) => (x.lineId === r.lineId ? { ...x, checked: v === true } : x)))}
                  />
                  <span className="min-w-0 flex-1 truncate text-sm text-foreground">{r.goodsName || '-'}</span>
                  <span className="text-xs text-muted-foreground">
                    {t('sales.return.remaining')} {qtyText(r.remaining)}
                  </span>
                  <Input
                    className={`w-24 ${touchInput}`}
                    inputMode="decimal"
                    aria-label={t('sales.return.qty')}
                    value={r.qty}
                    disabled={!r.checked}
                    onChange={(e) => setRows((rs) => rs.map((x) => (x.lineId === r.lineId ? { ...x, qty: e.target.value } : x)))}
                  />
                </li>
              ))}
            </ul>
          )}
          <p className="text-sm text-muted-foreground">
            {t('sales.return.previewTotal')}{' '}
            <span className="num text-foreground">
              {moneyText(
                picked.reduce((acc, r) => {
                  const item = (doc.items ?? []).find((it) => it.id === r.lineId)
                  if (!item) return acc
                  const qty = textToQtyMilli(r.qty) ?? 0
                  // 预览走 _shared 的同一个行公式；真正的退货金额仍由后端重算
                  return acc + previewLine(qty, item.unitPriceMicro, 0, item.taxRateMicro).total
                }, 0),
                i18n.language,
              )}
            </span>
          </p>
          <p className="text-xs text-muted-foreground">{t('sales.return.amountHint')}</p>
        </section>
      </FormLayout>
    </ResponsiveDialog>
  )
}
