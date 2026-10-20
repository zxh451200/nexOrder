import { useRef, useState } from 'react'
import { Download, FileSpreadsheet, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { downloadGoodsTemplate, useImportGoods, type GoodsImportResult } from './api'

/**
 * 商品 Excel 导入：与往来单位同一套语义（按编码新建或更新、空单元格不覆盖、逐行报错带行号）。
 * 分类按名称匹配——分类表没有编码列，重名分类会明确报错而不是替用户猜。
 */
export function GoodsImportDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t } = useTranslation()
  const importMut = useImportGoods()
  const inputRef = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [result, setResult] = useState<GoodsImportResult | null>(null)

  const download = async () => {
    try {
      await downloadGoodsTemplate()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const submit = async () => {
    if (!file) {
      toast.error(t('goods.import.fileRequired'))
      return
    }
    try {
      const res = await importMut.mutateAsync(file)
      setResult(res)
      toast.success(t('goods.import.done', { created: res.created, updated: res.updated, skipped: res.skipped }))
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
      title={t('goods.import.title')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => close(false)}>{t('common.close')}</Button>
          <Button type="button" disabled={importMut.isPending} onClick={submit}>
            <Upload aria-hidden="true" />
            {importMut.isPending ? t('common.loading') : t('goods.import.submit')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">{t('goods.import.desc')}</p>
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" className="h-11 md:h-9" onClick={download}>
            <Download aria-hidden="true" />
            {t('goods.import.template')}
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
            aria-label={t('goods.import.choose')}
          />
        </div>
        <p className="text-xs text-muted-foreground">{t('goods.import.hint')}</p>

        {result ? (
          <section className="flex flex-col gap-2 rounded-lg border border-border p-3">
            <p className="flex items-center gap-2 text-sm font-medium text-foreground">
              <FileSpreadsheet aria-hidden="true" className="h-4 w-4" />
              {t('goods.import.done', { created: result.created, updated: result.updated, skipped: result.skipped })}
            </p>
            {result.errors.length > 0 ? (
              <div className="flex flex-col gap-1">
                <p className="text-xs font-medium text-destructive">{t('goods.import.errors', { n: result.errors.length })}</p>
                <ul className="max-h-56 overflow-auto text-xs text-muted-foreground">
                  {result.errors.slice(0, 20).map((e, i) => (
                    <li key={i} className="py-0.5">
                      {t('goods.import.row', { row: e.row })}：{e.message}
                    </li>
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
