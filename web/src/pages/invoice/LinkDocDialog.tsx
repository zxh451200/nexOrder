import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Checkbox } from '@/framework/ui/checkbox'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { centsToText, moneyText, textToCents } from '@/pages/_shared/money'
import { useAddLink, useAvailableDocs, type AvailableDoc, type Invoice } from './api'

/**
 * 勾稽单据选择弹窗。
 *
 * 候选由后端 /invoices/available-docs 给：已生效、方向与往来单位匹配、仍有余额。
 * 前端只负责展示剩余额度并做一次明显错误的即时提示，最终额度校验仍在服务层。
 */
export function LinkDocDialog({
  open,
  onOpenChange,
  invoice,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  invoice: Invoice | null
}) {
  const { t, i18n } = useTranslation()
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [picked, setPicked] = useState<AvailableDoc | null>(null)
  const [amount, setAmount] = useState('')
  const [settle, setSettle] = useState(false)
  const add = useAddLink()

  const { data, isLoading } = useAvailableDocs({
    direction: open ? invoice?.direction : undefined,
    partnerId: invoice?.partnerId,
    keyword: keyword.trim() || undefined,
    page,
    pageSize,
  })

  useEffect(() => {
    if (!open) return
    setKeyword('')
    setPage(1)
    setPicked(null)
    setAmount('')
    setSettle(false)
  }, [open, invoice?.id])

  const linkedIds = useMemo(() => new Set((invoice?.links ?? []).map((l) => l.docId)), [invoice?.links])
  const rows = (data?.list ?? []).filter((d) => !linkedIds.has(d.id))

  const invoiceRemaining = Math.max(0, (invoice?.amountCent ?? 0) - (invoice?.linkedCent ?? 0))
  const canSettle = !!picked?.estimated
  const maxCent = picked ? (settle && canSettle ? invoiceRemaining : Math.min(picked.remainingCent, invoiceRemaining)) : 0
  const amountCent = textToCents(amount) ?? 0
  const valid = !!picked && amountCent > 0 && amountCent <= maxCent

  const pick = (doc: AvailableDoc) => {
    setPicked(doc)
    setAmount(centsToText(doc.remainingCent))
    setSettle(false)
  }

  const columns: Column<AvailableDoc>[] = [
    { key: 'code', title: t('invoice.link.docCode'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code}</span> },
    { key: 'docDate', title: t('invoice.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'docType', title: t('invoice.link.docType'), mobile: 'sub', render: (r) => <DictTag dict="biz_stock_doc_type" value={r.docType} /> },
    { key: 'totalAmountCent', title: t('invoice.link.total'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.totalAmountCent, i18n.language)}</span> },
    { key: 'invoicedCent', title: t('invoice.link.invoiced'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{moneyText(r.invoicedCent, i18n.language)}</span> },
    { key: 'remainingCent', title: t('invoice.link.remaining'), align: 'end', render: (r) => <span className="num font-medium">{moneyText(r.remainingCent, i18n.language)}</span> },
    {
      key: 'estimated',
      title: t('invoice.link.estimated'),
      align: 'center',
      render: (r) => (r.estimated ? <span className="text-foreground">{t('common.yes')}</span> : <span className="text-muted-foreground">{t('common.no')}</span>),
    },
  ]

  const submit = async () => {
    if (!invoice || !picked) return
    if (!valid) {
      toast.error(amountCent > maxCent ? t('invoice.link.exceedsRemaining') : t('invoice.link.amountInvalid'))
      return
    }
    try {
      await add.mutateAsync({
        id: invoice.id,
        data: { docType: picked.docType, docId: picked.id, amountCent, settle: settle && canSettle },
      })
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
      size="xl"
      title={t('invoice.link.add')}
      description={t('invoice.link.hint')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.cancel')}</Button>
          <Button type="button" onClick={submit} disabled={!valid || add.isPending}>{t('invoice.link.confirm')}</Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <Input
          className="md:w-72"
          value={keyword}
          onChange={(e) => {
            setKeyword(e.target.value)
            setPage(1)
          }}
          placeholder={t('invoice.link.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DataTable
          columns={columns}
          data={rows}
          rowKey="id"
          loading={isLoading}
          pagination={{ page, pageSize, total: data?.total ?? 0, onChange: (p, s) => { setPage(p); setPageSize(s) } }}
          onRowClick={pick}
          emptyText={t('invoice.link.empty')}
          rowActions={(r) => (
            <Button variant="ghost" size="sm" className="h-11 min-w-11 px-3 md:h-9" onClick={() => pick(r)}>
              {t('invoice.link.choose')}
            </Button>
          )}
        />
        <div className="rounded-lg border border-border bg-muted/30 p-3 text-sm">
          {picked ? (
            <div className="flex flex-col gap-2 md:flex-row md:items-end">
              <div className="min-w-0 flex-1">
                <div className="text-xs text-muted-foreground">{t('invoice.link.selected')}</div>
                <div className="num truncate font-medium text-foreground">{picked.code}</div>
                <div className="text-xs text-muted-foreground">
                  {t('invoice.link.remainingOf', {
                    remaining: moneyText(picked.remainingCent, i18n.language),
                    invoice: moneyText(invoiceRemaining, i18n.language),
                  })}
                </div>
              </div>
              <div className="md:w-48">
                <label className="mb-1 block text-xs text-muted-foreground" htmlFor="invoice-link-amount">
                  {t('invoice.link.amount')}
                </label>
                <Input
                  id="invoice-link-amount"
                  inputMode="decimal"
                  value={amount}
                  onChange={(e) => setAmount(e.target.value)}
                  placeholder="0.00"
                />
              </div>
              {canSettle ? (
                <label className="flex min-h-11 items-center gap-2 text-sm text-foreground md:min-h-9">
                  <Checkbox checked={settle} onCheckedChange={(v) => setSettle(v === true)} />
                  <span>{t('invoice.link.settle')}</span>
                </label>
              ) : null}
            </div>
          ) : (
            <p className="text-muted-foreground">{t('invoice.link.pickHint')}</p>
          )}
        </div>
      </div>
    </ResponsiveDialog>
  )
}
