import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Eye, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { DatePicker } from '@/framework/components/DatePicker'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import type { PageQuery } from '@/framework/request/types'
import { DocActionButtons } from '@/pages/_shared/DocActionButtons'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText, qtyText } from '@/pages/_shared/money'
import { canDelete, canEdit, useDeleteStocktakes, useStocktakeAction, useStocktakeList, type Stocktake } from './api'

/**
 * 盘点单列表：GET /stock/stocktakes（权限 stock:list）。
 * 差异行数与差异金额由后端在保存时算好（账面数量是后端的快照，前端传不进去），
 * 这里只显示。可用动作仍取自每行的 allowedActions（docflow 矩阵的结果），
 * 页面不复制一份「什么状态能做什么」的规则。
 */
export default function StocktakePage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PageQuery>({})
  const [filters, setFilters] = useState<PageQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState<string[]>([])

  const { data, isLoading } = useStocktakeList({ ...filters, page, pageSize })
  const remove = useDeleteStocktakes()
  const act = useStocktakeAction()

  const run = async (row: Stocktake, action: string) => {
    const label = t(`stock.action.${action}`)
    if (!(await confirm({ title: label, description: t('stock.confirm.action', { action: label }) }))) return
    try {
      await act.mutateAsync({ id: row.id, action })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onDelete = async (id: string) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync([id])
      setSelected((s) => s.filter((x) => x !== id))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Stocktake>[] = [
    {
      key: 'code',
      title: t('stock.field.code'),
      mobile: 'title',
      render: (r) => (
        <span className="inline-flex items-center gap-2">
          <span className="num font-medium">{r.code || '-'}</span>
          {r.blind ? (
            <span className="rounded border border-border px-1.5 py-0.5 text-xs text-muted-foreground">
              {t('stock.stocktake.blind')}
            </span>
          ) : null}
        </span>
      ),
    },
    { key: 'docDate', title: t('stock.field.docDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.docDate, i18n.language)}</span> },
    { key: 'warehouseName', title: t('stock.field.warehouse'), render: (r) => r.warehouseName || '-' },
    { key: 'totalQtyMilli', title: t('stock.field.totalQty'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{qtyText(r.totalQtyMilli)}</span> },
    {
      key: 'diffLines',
      title: t('stock.stocktake.diffLines'),
      align: 'end',
      mobile: 'sub',
      // 盲盘未审核时后端把差异清零并置 blindHidden，这里显示占位符而不是 0，
      // 避免把「不告诉你」误读成「没有差异」。
      render: (r) => (
        <span className={r.blindHidden ? 'text-muted-foreground' : r.diffLines > 0 ? 'num font-medium text-warning' : 'num'}>
          {r.blindHidden ? '—' : r.diffLines}
        </span>
      ),
    },
    {
      key: 'diffAmountCent',
      title: t('stock.stocktake.diffAmount'),
      align: 'end',
      render: (r) =>
        r.blindHidden ? (
          <span className="text-muted-foreground">—</span>
        ) : (
          <span className={r.diffAmountCent < 0 ? 'num text-destructive' : 'num'}>{moneyText(r.diffAmountCent, i18n.language)}</span>
        ),
    },
    { key: 'status', title: t('stock.field.status'), mobile: 'sub', render: (r) => <DictTag dict="biz_doc_status" value={r.status} /> },
    { key: 'period', title: t('stock.field.period'), mobile: 'hidden', render: (r) => <span className="num">{r.period || '-'}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('stock.stocktakeMenu')}
        description={t('stock.stocktakeDescription')}
        actions={
          <Can perm="stock:edit">
            <Button className="h-11 md:h-9" onClick={() => navigate('/stock/stocktake/new')}>
              <Plus aria-hidden="true" />
              {t('stock.action.add')}
            </Button>
          </Can>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
          setSelected([])
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
          setSelected([])
        }}
      >
        <Input
          className="md:w-56"
          value={String(draft.keyword ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('stock.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect
          className="md:w-36"
          dict="biz_doc_status"
          placeholder={t('stock.field.status')}
          value={draft.status as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
        <RemoteSelect
          className="md:w-44"
          url="/warehouses"
          labelKey="name"
          placeholder={t('stock.field.warehouse')}
          value={draft.warehouseId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, warehouseId: v }))}
        />
        <div className="flex flex-col gap-1"><span className="text-xs text-muted-foreground">{t('stock.field.from')}</span><DatePicker className="md:w-40" value={draft.from as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, from: v }))} /></div>
        <div className="flex flex-col gap-1"><span className="text-xs text-muted-foreground">{t('stock.field.to')}</span><DatePicker className="md:w-40" value={draft.to as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, to: v }))} /></div>
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="stock-stocktake-list"
        onRowClick={(r) => navigate(`/stock/stocktake/${r.id}`)}
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        selection={{ selected, onChange: setSelected }}
        emptyText={t('stock.empty')}
        rowActions={(r) => (
          <>
            <DocActionButtons ns="stock" actions={r.allowedActions} onRun={(a) => run(r, a)} disabled={act.isPending} variant="icon" />
            <Button
              variant="ghost"
              size="icon"
              className="h-11 w-11 md:h-9 md:w-9"
              aria-label={t('stock.action.view')}
              onClick={() => navigate(`/stock/stocktake/${r.id}`)}
            >
              <Eye aria-hidden="true" />
            </Button>
            <Can perm="stock:edit">
              <Button
                variant="ghost"
                size="icon"
                className="h-11 w-11 md:h-9 md:w-9"
                aria-label={t('common.edit')}
                // 库存的 View 没有 editable 字段，只能按后端那条状态规则把按钮置灰；真判定仍在后端（越界 409）。
                disabled={!canEdit(r.status)}
                onClick={() => navigate(`/stock/stocktake/${r.id}`)}
              >
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="stock:delete">
              <Button
                variant="ghost"
                size="icon"
                className="h-11 w-11 text-destructive md:h-9 md:w-9"
                aria-label={t('common.delete')}
                disabled={!canDelete(r.status)}
                onClick={() => onDelete(r.id)}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />
    </PageContainer>
  )
}
