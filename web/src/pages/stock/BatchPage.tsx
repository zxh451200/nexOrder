import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Checkbox } from '@/framework/ui/checkbox'
import { Input } from '@/framework/ui/input'
import type { PageQuery } from '@/framework/request/types'
import { fmtDate } from '@/pages/_shared/doc'
import { qtyText } from '@/pages/_shared/money'
import { useBatchList, useExpiringList, type Batch } from './api'

/**
 * 批次与保质期。两个视图共用一套列：
 * - 全部批次：GET /stock/batches（keyword 命中的是批次号，另可按商品筛）
 * - 近效期：GET /stock/batches/expiring（warningDays / warehouseId / onlyWithQty，按到期日升序）
 * 后端不接受这两个视图各自没有的条件，所以查询参数按 mode 分开组，别把无效条件发过去。
 */
export default function BatchPage() {
  const { t, i18n } = useTranslation()
  const [mode, setMode] = useState<'all' | 'expiring'>('all')
  const [draft, setDraft] = useState<PageQuery>({})
  const [filters, setFilters] = useState<PageQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)

  const allQuery = { keyword: filters.keyword, goodsId: filters.goodsId, page, pageSize }
  const expQuery = {
    goodsId: filters.goodsId,
    warehouseId: filters.warehouseId,
    warningDays: filters.warningDays || undefined,
    onlyWithQty: filters.onlyWithQty === false ? '0' : '1',
    page,
    pageSize,
  }
  const all = useBatchList(allQuery, mode === 'all')
  const expiring = useExpiringList(expQuery, mode === 'expiring')
  const active = mode === 'all' ? all : expiring

  const columns: Column<Batch>[] = [
    { key: 'batchNo', title: t('stock.field.batchNo'), mobile: 'title', render: (r) => <span className="num font-medium">{r.batchNo || '-'}</span> },
    { key: 'goodsName', title: t('stock.field.goods'), mobile: 'sub', render: (r) => <span className="line-clamp-1">{r.goodsName || '-'}</span> },
    { key: 'prodDate', title: t('stock.field.prodDate'), mobile: 'hidden', render: (r) => <span className="num">{fmtDate(r.prodDate, i18n.language) || '-'}</span> },
    { key: 'expireDate', title: t('stock.field.expireDate'), mobile: 'sub', render: (r) => <span className="num">{fmtDate(r.expireDate, i18n.language) || '-'}</span> },
    { key: 'qtyMilli', title: t('stock.field.qty'), align: 'end', render: (r) => <span className="num">{qtyText(r.qtyMilli)}</span> },
    {
      key: 'expireInDays',
      title: t('stock.batch.daysLeft'),
      align: 'end',
      mobile: 'sub',
      render: (r) => (r.expireDate ? <span className="num">{r.expired ? t('stock.batch.expired') : r.expireInDays}</span> : <span className="text-muted-foreground">-</span>),
    },
    {
      key: 'status',
      title: t('stock.field.status'),
      mobile: 'sub',
      render: (r) =>
        !r.expireDate ? (
          <Badge variant="outline">{t('stock.batch.noExpiry')}</Badge>
        ) : r.expired ? (
          <Badge variant="destructive">{t('stock.batch.expired')}</Badge>
        ) : r.warning ? (
          <Badge variant="warning">{t('stock.batch.warning')}</Badge>
        ) : (
          <Badge variant="success">{t('stock.batch.normal')}</Badge>
        ),
    },
    { key: 'srcDocType', title: t('stock.field.origin'), mobile: 'hidden', render: (r) => <DictTag dict="biz_stock_doc_type" value={r.srcDocType} /> },
    { key: 'remark', title: t('stock.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-xs">{r.remark || '-'}</span> },
  ]

  const applyMode = (next: 'all' | 'expiring') => {
    setMode(next)
    setPage(1)
    setDraft({})
    setFilters({})
  }

  return (
    <PageContainer>
      <PageHeader
        title={t('stock.batchMenu')}
        description={t('stock.batchDescription')}
        actions={
          <div className="flex items-center gap-2" role="group" aria-label={t('stock.batch.tabs')}>
            <Button variant={mode === 'all' ? 'default' : 'outline'} className="h-11 md:h-9" onClick={() => applyMode('all')}>
              {t('stock.batch.tabAll')}
            </Button>
            <Button variant={mode === 'expiring' ? 'default' : 'outline'} className="h-11 md:h-9" onClick={() => applyMode('expiring')}>
              {t('stock.batch.tabExpiring')}
            </Button>
          </div>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
        }}
      >
        {mode === 'all' ? (
          <Input
            className="md:w-56"
            value={String(draft.keyword ?? '')}
            onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
            placeholder={t('stock.batchSearchPlaceholder')}
            aria-label={t('stock.field.batchNo')}
          />
        ) : null}
        <RemoteSelect
          className="md:w-48"
          url="/goodses"
          labelKey="name"
          placeholder={t('stock.field.goods')}
          value={draft.goodsId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, goodsId: v }))}
        />
        {mode === 'expiring' ? (
          <>
            <RemoteSelect
              className="md:w-44"
              url="/warehouses"
              labelKey="name"
              placeholder={t('stock.field.warehouse')}
              value={draft.warehouseId as string | undefined}
              onChange={(v) => setDraft((d) => ({ ...d, warehouseId: v }))}
            />
            <Input
              className="md:w-36"
              type="number"
              min={1}
              inputMode="numeric"
              aria-label={t('stock.batch.warningDays')}
              placeholder={t('stock.batch.warningDays')}
              value={String(draft.warningDays ?? '')}
              onChange={(e) => setDraft((d) => ({ ...d, warningDays: e.target.value }))}
            />
          </>
        ) : null}
        <label className="flex h-11 min-h-11 items-center gap-2 text-sm text-foreground md:h-9">
          <Checkbox
            checked={mode === 'expiring' ? draft.onlyWithQty !== false : draft.onlyWithQty === true}
            aria-label={t('stock.balance.onlyWithQty')}
            onCheckedChange={(v) => setDraft((d) => ({ ...d, onlyWithQty: v === true }))}
          />
          {t('stock.balance.onlyWithQty')}
        </label>
      </FilterBar>

      <DataTable
        columns={columns}
        data={active.data?.list ?? []}
        rowKey="id"
        loading={active.isLoading}
        columnSettingsKey={`stock-batch-${mode}`}
        pagination={{
          page,
          pageSize,
          total: active.data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={mode === 'expiring' ? t('stock.batch.emptyExpiring') : t('stock.empty')}
      />
    </PageContainer>
  )
}
