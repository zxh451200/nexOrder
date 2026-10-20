import { useRef, useState } from 'react'
import { Download, FileSpreadsheet, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { downloadOpeningTemplate, useImportOpening, type OpeningImportResult } from './api'

/**
 * 期初库存导入：按「仓库 + 业务日期」合并成期初建账单，导入即提交并审核。
 * 同一 (仓库, 商品) 只能导入一次——后端按库存流水判重，重复导入会逐行报错而不是把数量叠上去。
 */
export function StockOpeningImportDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t } = useTranslation()
  const importMut = useImportOpening()
  const inputRef = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [result, setResult] = useState<OpeningImportResult | null>(null)

  const download = async () => {
    try {
      await downloadOpeningTemplate()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const submit = async () => {
    if (!file) {
      toast.error(t('stock.openingImport.fileRequired'))
      return
    }
    try {
      const res = await importMut.mutateAsync(file)
      setResult(res)
      const ok = res.docs.filter((d) => d.approved).length
      if (res.errors.length === 0) toast.success(t('stock.openingImport.done', { docs: ok }))
      else toast.warning(t('stock.openingImport.partial', { docs: ok, errors: res.errors.length }))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const close = (o: boolean) => {
    if (!o) {
      setFile(null)
      setResult(null)
      if (inputRef.current) inputRef.current.value = ''
    }
    onOpenChange(o)
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={close}
      size="lg"
      title={t('stock.openingImport.title')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => close(false)}>{t('common.close')}</Button>
          <Button type="button" disabled={importMut.isPending} onClick={submit}>
            <Upload aria-hidden="true" />
            {importMut.isPending ? t('common.loading') : t('stock.openingImport.submit')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">{t('stock.openingImport.desc')}</p>
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" className="h-11 md:h-9" onClick={download}>
            <Download aria-hidden="true" />
            {t('stock.openingImport.template')}
          </Button>
          <input
            ref={inputRef}
            type="file"
            accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            className="block w-full max-w-sm text-sm file:me-3 file:h-11 file:rounded-md file:border file:border-input file:bg-background file:px-3 file:text-sm md:file:h-9"
            onChange={(e) => {
              setFile(e.target.files?.[0] ?? null)
              setResult(null)
            }}
            aria-label={t('stock.openingImport.choose')}
          />
        </div>
        <p className="text-xs text-muted-foreground">{t('stock.openingImport.hint')}</p>

        {result ? (
          <section className="flex flex-col gap-2 rounded-lg border border-border p-3">
            <p className="flex items-center gap-2 text-sm font-medium text-foreground">
              <FileSpreadsheet aria-hidden="true" className="h-4 w-4" />
              {t('stock.openingImport.done', { docs: result.docs.filter((d) => d.approved).length })}
            </p>
            {result.docs.length > 0 ? (
              <ul className="text-xs text-muted-foreground">
                {result.docs.slice(0, 10).map((d) => (
                  <li key={d.code} className="py-0.5">
                    <span className="num">{d.code}</span> · {d.lines} {t('stock.openingImport.lines')} · {d.approved ? t('stock.openingImport.approved') : t('stock.openingImport.draft')}
                  </li>
                ))}
              </ul>
            ) : null}
            {result.errors.length > 0 ? (
              <div className="flex flex-col gap-1">
                <p className="text-xs font-medium text-destructive">{t('stock.openingImport.errors', { n: result.errors.length })}</p>
                <ul className="max-h-56 overflow-auto text-xs text-muted-foreground">
                  {result.errors.slice(0, 20).map((e, i) => (
                    <li key={i} className="py-0.5">{t('stock.openingImport.row', { row: e.row })}：{e.message}</li>
                  ))}
                </ul>
              </div>
            ) : null}
          </section>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
