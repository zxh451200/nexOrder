import { useState } from 'react'
import { Eye, Printer } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Can } from '@/framework/auth/Can'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { Button } from '@/framework/ui/button'
import { fmtDate } from '../_shared/doc'
import { docDateOf, useDocCandidates, type DocCandidate } from './docPicker'

export interface DocCandidateTableProps {
  docType: string
  /** 已应用的搜索词（点搜索后由父组件写入，这里只按它取数） */
  keyword: string
  busy: boolean
  batchPending: boolean
  onPrint: (docId: string, code: string, preview: boolean) => void
  onBatch: (ids: string[]) => void
}

/**
 * 要打印哪张单：候选来自各业务模块已有的列表接口（映射见 docPicker.ts）。
 * 手机上由 DataTable 自动降级成卡片，勾选多张即批量打印。
 */
export function DocCandidateTable({ docType, keyword, busy, batchPending, onPrint, onBatch }: DocCandidateTableProps) {
  const { t, i18n } = useTranslation()
  const [selected, setSelected] = useState<string[]>([])
  const candidates = useDocCandidates(docType, keyword)

  const columns: Column<DocCandidate>[] = [
    { key: 'code', title: t('docprint.printArea.docCode'), mobile: 'title' },
    { key: 'docDate', title: t('docprint.printArea.docDate'), mobile: 'sub', render: (r) => fmtDate(docDateOf(r), i18n.language) },
    { key: 'status', title: t('common.status'), render: (r) => r.status ?? '' },
  ]

  return (
    <DataTable
      columns={columns}
      data={candidates.data?.list ?? []}
      rowKey="id"
      loading={candidates.isFetching}
      selection={{ selected, onChange: setSelected }}
      emptyText={candidates.isError ? t('docprint.printArea.loadFailed') : t('common.empty')}
      rowActions={(r) => (
        <Can perm="docprint:design">
          <Button type="button" variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('common.preview')} disabled={busy} onClick={() => onPrint(r.id, r.code ?? '', true)}>
            <Eye aria-hidden="true" />
          </Button>
          <Button type="button" variant="ghost" size="icon" className="h-11 w-11 md:h-9 md:w-9" aria-label={t('docprint.action.print')} disabled={busy} onClick={() => onPrint(r.id, r.code ?? '', false)}>
            <Printer aria-hidden="true" />
          </Button>
        </Can>
      )}
      batchActions={(ids) => (
        <Can perm="docprint:design">
          <Button type="button" size="sm" variant="outline" className="h-11 md:h-9" disabled={batchPending} onClick={() => onBatch(ids)}>
            {t('docprint.action.batch')}
          </Button>
        </Can>
      )}
    />
  )
}
