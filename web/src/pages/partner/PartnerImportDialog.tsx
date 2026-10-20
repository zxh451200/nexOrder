import { useRef, useState } from 'react'
import { Download, FileSpreadsheet, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { downloadPartnerTemplate, useImportPartners, type PartnerImportResult } from './api'

/**
 * 往来单位 Excel 导入。
 *
 * 两步：先下载模板（第一个 sheet 是空表 + 表头，第二个 sheet 是示例），再上传填写好的文件。
 * 导入是「按编码新建或更新」：空单元格不覆盖已有值——这一点在模板的说明页里也写着，
 * 因为导入最常见的坑就是拿一份只有名字的表格把电话、账期全抹了。
 */
export function PartnerImportDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t } = useTranslation()
  const importMut = useImportPartners()
  const inputRef = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [result, setResult] = useState<PartnerImportResult | null>(null)

  const download = async () => {
    try {
      await downloadPartnerTemplate()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const submit = async () => {
    if (!file) {
      toast.error(t('partner.import.fileRequired'))
      return
    }
    try {
      const res = await importMut.mutateAsync(file)
      setResult(res)
      toast.success(t('partner.import.done', { created: res.created, updated: res.updated, skipped: res.skipped }))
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
      title={t('partner.import.title')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => close(false)}>{t('common.close')}</Button>
          <Button type="button" disabled={importMut.isPending} onClick={submit}>
            <Upload aria-hidden="true" />
            {importMut.isPending ? t('common.loading') : t('partner.import.submit')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">{t('partner.import.desc')}</p>

        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" className="h-11 md:h-9" onClick={download}>
            <Download aria-hidden="true" />
            {t('partner.import.template')}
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
            aria-label={t('partner.import.choose')}
          />
        </div>
        <p className="text-xs text-muted-foreground">{t('partner.import.hint')}</p>

        {result ? (
          <section className="flex flex-col gap-2 rounded-lg border border-border p-3">
            <p className="flex items-center gap-2 text-sm font-medium text-foreground">
              <FileSpreadsheet aria-hidden="true" className="h-4 w-4" />
              {t('partner.import.done', { created: result.created, updated: result.updated, skipped: result.skipped })}
            </p>
            {result.errors.length > 0 ? (
              <div className="flex flex-col gap-1">
                <p className="text-xs font-medium text-destructive">{t('partner.import.errors', { n: result.errors.length })}</p>
                <ul className="max-h-56 overflow-auto text-xs text-muted-foreground">
                  {result.errors.slice(0, 20).map((e, i) => (
                    <li key={i} className="py-0.5">
                      {t('partner.import.row', { row: e.row })}：{e.message}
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
