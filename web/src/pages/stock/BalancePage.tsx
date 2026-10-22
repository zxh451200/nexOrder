import { useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Checkbox } from '@/framework/ui/checkbox'
import { Input } from '@/framework/ui/input'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText, priceText, qtyText } from '@/pages/_shared/money'
import type { PageQuery } from '@/framework/request/types'
import { useBalanceCheck, useBalanceList, useLocationBalanceList, type Balance, type BalanceDiff, type LocationBalance } from './api'

/**
 * 库存结存：GET /stock/balances（权限 stock:list）。
 * 现存量、平均成本与金额全部后端算好（avg_cost_micro / amount_cent 是定点整数），
 * 这里只做显示换算，不参与任何合计。
 * 附带的「对账」走 GET /stock/balance/check：Σ流水 == 台账，是记账没漏没重的最终判据，
 * 全表扫描所以默认不跑，点一次查一次。
 */
export default function BalancePage() {
  const { t, i18n } = useTranslation()
  const [draft, setDraft] = useState<PageQuery>({})
  const [filters, setFilters] = useState<PageQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [nonce, setNonce] = useState(0)
  const [mode, setMode] = useState<'warehouse' | 'location'>('warehouse')

  // 后端只认 onlyWithQty=1（其它取值一律当作没勾选），所以把勾选框的布尔换成 '1' 再发。
  const warehouseQ = useBalanceList({
    ...filters,
    page,
    pageSize,
    onlyWithQty: filters.onlyWithQty === true ? '1' : undefined,
  }, mode === 'warehouse')
  const locationQ = useLocationBalanceList({
    ...filters,
    page,
    pageSize,
    onlyWithQty: filters.onlyWithQty === true ? '1' : undefined,
  }, mode === 'location')
  const total = mode === 'warehouse' ? warehouseQ.data?.total ?? 0 : locationQ.data?.total ?? 0
  const isLoading = mode === 'warehouse' ? warehouseQ.isLoading : locationQ.isLoading
  const check = useBalanceCheck(nonce > 0, nonce)

  const columns: Column<Balance>[] = [
    {
      key: 'goodsName',
      title: t('stock.field.goods'),
      mobile: 'title',
      render: (r) => <span className="line-clamp-1">{r.goodsName || '-'}</span>,
    },
    { key: 'warehouseName', title: t('stock.field.warehouse'), mobile: 'sub', render: (r) => r.warehouseName || '-' },
    { key: 'batchNo', title: t('stock.field.batchNo'), mobile: 'hidden', render: (r) => r.batchNo || '-' },
    {
      key: 'qtyMilli',
      title: t('stock.field.qty'),
      align: 'end',
      mobile: 'sub',
      render: (r) => (
        <span className={r.qtyMilli < 0 ? 'num text-destructive' : 'num'}>{qtyText(r.qtyMilli)}</span>
      ),
    },
    {
      key: 'avgCostMicro',
      title: t('stock.field.avgCost'),
      align: 'end',
      mobile: 'hidden',
      render: (r) => <span className="num">{priceText(r.avgCostMicro)}</span>,
    },
    {
      key: 'amountCent',
      title: t('stock.field.amount'),
      align: 'end',
      render: (r) => <span className="num font-medium">{moneyText(r.amountCent, i18n.language)}</span>,
    },
    {
      key: 'updatedAt',
      title: t('stock.field.updatedAt'),
      mobile: 'hidden',
      render: (r) => <span className="num text-muted-foreground">{fmtDate(r.updatedAt, i18n.language, true)}</span>,
    },
  ]

  // 按库位结存：由流水聚合，数量与金额都带符号；行键是四个 ID 的组合。
  const locationColumns: Column<LocationBalance>[] = [
    { key: 'goodsName', title: t('stock.field.goods'), mobile: 'title', render: (r) => <span className="line-clamp-1">{r.goodsName || '-'}</span> },
    { key: 'warehouseName', title: t('stock.field.warehouse'), mobile: 'sub', render: (r) => r.warehouseName || '-' },
    { key: 'locationName', title: t('stock.field.location'), mobile: 'sub', render: (r) => r.locationName || '-' },
    { key: 'batchNo', title: t('stock.field.batchNo'), mobile: 'hidden', render: (r) => r.batchNo || '-' },
    { key: 'qtyMilli', title: t('stock.field.qty'), align: 'end', render: (r) => <span className={r.qtyMilli < 0 ? 'num text-destructive' : 'num'}>{qtyText(r.qtyMilli)}</span> },
    { key: 'amountCent', title: t('stock.field.amount'), align: 'end', mobile: 'hidden', render: (r) => <span className="num font-medium">{moneyText(r.amountCent, i18n.language)}</span> },
  ]

  // 对账结果只给库存键的三个 ID（后端 BalanceDiff 没带名称），所以按裸 ID 展示：
  // 这是排查用的运维视图，拿 ID 去列表里反查是预期用法，不是给业务人员看的。
  const diffColumns: Column<BalanceDiff>[] = [
    { key: 'goodsId', title: t('stock.field.goods'), render: (r) => <span className="num text-xs">{r.goodsId || '0'}</span> },
    { key: 'warehouseId', title: t('stock.field.warehouse'), mobile: 'hidden', render: (r) => <span className="num text-xs">{r.warehouseId || '0'}</span> },
    { key: 'batchId', title: t('stock.field.batch'), mobile: 'hidden', render: (r) => <span className="num text-xs">{r.batchId || '0'}</span> },
    { key: 'ledgerSum', title: t('stock.balance.ledgerSum'), align: 'end', render: (r) => <span className="num">{qtyText(r.ledgerSum)}</span> },
    { key: 'stockQty', title: t('stock.balance.stockQty'), align: 'end', render: (r) => <span className="num">{qtyText(r.stockQty)}</span> },
    { key: 'diff', title: t('stock.field.diff'), align: 'end', mobile: 'sub', render: (r) => <span className="num font-medium text-destructive">{qtyText(r.diff)}</span> },
  ]

  const result = check.data

  return (
    <PageContainer>
      <PageHeader title={t('stock.balanceMenu')} description={t('stock.balanceDescription')} />

      <div className="flex flex-wrap items-center gap-2">
        <Button
          size="sm"
          variant={mode === 'warehouse' ? 'default' : 'outline'}
          className="h-11 px-4 md:h-8"
          onClick={() => { setMode('warehouse'); setPage(1) }}
        >
          {t('stock.balance.byWarehouse')}
        </Button>
        <Button
          size="sm"
          variant={mode === 'location' ? 'default' : 'outline'}
          className="h-11 px-4 md:h-8"
          onClick={() => { setMode('location'); setPage(1) }}
        >
          {t('stock.balance.byLocation')}
        </Button>
      </div>

      <section className="flex flex-col gap-3 rounded-xl border border-border bg-card p-3 md:p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-sm font-semibold text-foreground">{t('stock.balance.checkTitle')}</h2>
            {check.isFetching ? <span className="text-xs text-muted-foreground">{t('common.loading')}</span> : null}
            {!check.isFetching && result ? (
              result.balanced ? (
                <Badge variant="success">{t('stock.balance.balanced')}</Badge>
              ) : (
                <Badge variant="destructive">{t('stock.balance.unbalanced', { n: result.diffs.length })}</Badge>
              )
            ) : null}
          </div>
          <Button variant="outline" size="sm" className="h-11 px-4 md:h-8" onClick={() => setNonce((n) => n + 1)} disabled={check.isFetching}>
            <RefreshCw aria-hidden="true" />
            {nonce === 0 ? t('stock.balance.checkRun') : t('stock.balance.checkAgain')}
          </Button>
        </div>
        <p className="text-xs text-muted-foreground">{t('stock.balance.checkHint')}</p>
        {result && !result.balanced ? (
          <DataTable
            columns={diffColumns}
            data={result.diffs}
            rowKey={(r) => `${r.goodsId}-${r.warehouseId}-${r.batchId}`}
            emptyText={t('stock.empty')}
          />
        ) : null}
      </section>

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
        <Input
          className="md:w-56"
          value={String(draft.keyword ?? '')}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('stock.balanceSearchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <RemoteSelect
          className="md:w-48"
          url="/goodses"
          labelKey="name"
          placeholder={t('stock.field.goods')}
          value={draft.goodsId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, goodsId: v }))}
        />
        <RemoteSelect
          className="md:w-44"
          url="/warehouses"
          labelKey="name"
          placeholder={t('stock.field.warehouse')}
          value={draft.warehouseId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, warehouseId: v }))}
        />
        {mode === 'location' ? (
          <RemoteSelect
            className="md:w-44"
            url="/warehouse-locations"
            labelKey="name"
            placeholder={t('stock.field.location')}
            params={draft.warehouseId ? { warehouseId: draft.warehouseId } : undefined}
            value={draft.locationId as string | undefined}
            onChange={(v) => setDraft((d) => ({ ...d, locationId: v }))}
          />
        ) : null}
        <label className="flex h-11 min-h-11 items-center gap-2 text-sm text-foreground md:h-9">
          <Checkbox
            checked={draft.onlyWithQty === true}
            aria-label={t('stock.balance.onlyWithQty')}
            onCheckedChange={(v) => setDraft((d) => ({ ...d, onlyWithQty: v === true }))}
          />
          {t('stock.balance.onlyWithQty')}
        </label>
      </FilterBar>

      {mode === 'warehouse' ? (
        <DataTable
          columns={columns}
          data={(warehouseQ.data?.list ?? []) as Balance[]}
          rowKey="id"
          loading={isLoading}
          columnSettingsKey="stock-balance-list"
          pagination={{
            page,
            pageSize,
            total,
            onChange: (p, s) => {
              setPage(p)
              setPageSize(s)
            },
          }}
          emptyText={t('stock.empty')}
        />
      ) : (
        <DataTable
          columns={locationColumns}
          data={(locationQ.data?.list ?? []) as LocationBalance[]}
          rowKey={(r: LocationBalance) => `${r.goodsId}-${r.warehouseId}-${r.locationId}-${r.batchId}`}
          loading={isLoading}
          columnSettingsKey="stock-location-balance-list"
          pagination={{
            page,
            pageSize,
            total,
            onChange: (p, s) => {
              setPage(p)
              setPageSize(s)
            },
          }}
          emptyText={t('stock.empty')}
        />
      )}
    </PageContainer>
  )
}
