import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { fmtDate } from '@/pages/_shared/doc'
import { useGenerateBills } from './api'
import { useSourceDocs, type SourceDoc } from './settleApi'
import { Amount } from './ui'
import { generateDocTypes, type GenerateResult } from './types'

/**
 * 从单据生成账单（POST /finance/bills/generate）。
 *
 * 生成结果逐单交代：created 给新单号与来源单号，skipped 给「已生成过」的源单号，
 * rejected 给后端算出来的原因（未审核 / 没有往来单位 / 金额为 0），一个都不隐藏。
 *
 * 源单据的候选列表：出入库单借库存模块的 GET /stock/docs（权限码 stock:list）；
 * 退货两类走财务自己的 GET /finance/source-docs（退货单在销售/采购模块没有全局列表）。
 * 退货生成的是红字账单（金额为负），界面上单独提示一句，避免看到负数时以为算错。
 */
export function GenerateBillsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t, i18n } = useTranslation()
  const [docType, setDocType] = useState<string>('sales_out')
  const [partnerId, setPartnerId] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const gen = useGenerateBills()
  const docs = useSourceDocs(docType, partnerId)
  const isReturn = docType === 'sales_return' || docType === 'purchase_return'

  const pickType = (v: string) => {
    setDocType(v)
    setSelected([])
  }

  const run = async () => {
    if (selected.length === 0) {
      toast.error(t('finance.generate.pickDocs'))
      return
    }
    try {
      const res = await gen.mutateAsync({ docType, docIds: selected })
      setSelected([])
      toast.success(t('finance.generate.done', { created: res.created.length, skipped: res.skipped.length, rejected: res.rejected.length }))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<SourceDoc>[] = [
    { key: 'code', title: t('finance.field.code'), mobile: 'title', render: (r) => <span className="num font-medium">{r.code}</span> },
    { key: 'docDate', title: t('finance.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'partnerName', title: t('finance.field.partnerName'), render: (r) => r.partnerName || '-' },
    { key: 'status', title: t('finance.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'totalAmountCent', title: t('finance.field.totalAmountCent'), align: 'end', render: (r) => <Amount cent={r.totalAmountCent} /> },
  ]

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('finance.generate.entry')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>
          <Can perm="finance:edit">
            <Button type="button" disabled={gen.isPending || docs.isLoading} onClick={run}>
              {gen.isPending ? t('common.loading') : t('finance.generate.submit')}
            </Button>
          </Can>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-2">
          <span className="text-xs text-muted-foreground">{t('finance.generate.docTypeLabel')}</span>
          <div className="flex flex-wrap gap-2">
            {generateDocTypes.map((dt) => (
              <Button
                key={dt}
                type="button"
                size="sm"
                variant={docType === dt ? 'default' : 'outline'}
                className="h-11 px-4 md:h-9"
                aria-pressed={docType === dt}
                onClick={() => pickType(dt)}
              >
                {t(`finance.generate.types.${dt}`)}
              </Button>
            ))}
          </div>
        </div>

        <RemoteSelect
          className="md:w-56"
          url="/partners"
          labelKey="name"
          placeholder={t('finance.field.partnerName')}
          value={partnerId || undefined}
          onChange={(v) => setPartnerId(String(v ?? ''))}
        />

        <DataTable
          columns={columns}
          data={docs.data?.list ?? []}
          rowKey="id"
          loading={docs.isLoading}
          pagination={false}
          selection={{ selected, onChange: setSelected }}
          emptyText={t('finance.generate.empty')}
        />
        {isReturn ? (
          <p className="rounded-lg border border-border bg-muted p-3 text-sm text-muted-foreground">{t('finance.generate.returnHint')}</p>
        ) : null}

        <ResultBlock result={gen.data} />
      </div>
    </ResponsiveDialog>
  )
}

/** 三个名单分栏显示，被拒的单子连同原因逐条列出。 */
function ResultBlock({ result }: { result?: GenerateResult }) {
  const { t } = useTranslation()
  if (!result) return null
  return (
    <section className="flex flex-col gap-3 rounded-lg border border-border p-3">
      <h3 className="text-sm font-semibold text-foreground">{t('finance.generate.resultTitle')}</h3>
      <NameList title={t('finance.generate.created', { n: result.created.length })} items={result.created.map((x) => `${x.code}${x.originCode ? ` ← ${x.originCode}` : ''}`)} />
      <NameList title={t('finance.generate.skipped', { n: result.skipped.length })} items={result.skipped} />
      <NameList title={t('finance.generate.rejected', { n: result.rejected.length })} items={result.rejected} destructive />
    </section>
  )
}

function NameList({ title, items, destructive }: { title: string; items: string[]; destructive?: boolean }) {
  const { t } = useTranslation()
  return (
    <div className="min-w-0">
      <p className={`text-xs font-medium ${destructive ? 'text-destructive' : 'text-muted-foreground'}`}>{title}</p>
      {items.length === 0 ? (
        <p className="text-xs text-muted-foreground">{t('finance.generate.none')}</p>
      ) : (
        <ul className="mt-1 flex flex-col gap-1">
          {items.map((x) => (
            <li key={x} className="num truncate text-sm text-foreground">{x}</li>
          ))}
        </ul>
      )}
    </div>
  )
}
