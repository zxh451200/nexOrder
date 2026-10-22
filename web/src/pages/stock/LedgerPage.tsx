import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { DatePicker } from '@/framework/components/DatePicker'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import type { PageQuery } from '@/framework/request/types'
import { fmtDate } from '@/pages/_shared/doc'
import { moneyText, priceText, qtyText } from '@/pages/_shared/money'
import { useLedgerList, type Ledger } from './api'

/**
 * 出入库流水：GET /stock/ledger（权限 stock:list）。只读——流水由单据审核后写入，
 * 页面没有新增/修改入口，也只有查看权（stock:list）能进。
 * 后端的流水查询不接受 keyword，所以筛选条只给真正生效的条件：
 * 单据类型、商品、仓库、批次、日期区间（from / to 为 YYYY-MM-DD）。
 */
export default function LedgerPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const [draft, setDraft] = useState<PageQuery>({})
  const [filters, setFilters] = useState<PageQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)

  const { data, isLoading } = useLedgerList({ ...filters, page, pageSize })

  const columns: Column<Ledger>[] = [
    {
      key: 'createdAt',
      title: t('stock.field.createdAt'),
      mobile: 'sub',
      render: (r) => <span className="num text-muted-foreground">{fmtDate(r.createdAt, i18n.language, true)}</span>,
    },
    { key: 'docType', title: t('stock.field.docType'), mobile: 'hidden', render: (r) => <DictTag dict="biz_stock_doc_type" value={r.docType} /> },
    {
      key: 'docCode',
      title: t('stock.field.docCode'),
      mobile: 'title',
      render: (r) =>
        r.docId ? (
          <Button
            variant="link"
            className="h-auto p-0 text-sm"
            onClick={(e) => {
              e.stopPropagation()
              navigate(`/stock/${r.docId}`)
            }}
          >
            <span className="num">{r.docCode || r.docId}</span>
          </Button>
        ) : (
          <span className="num">{r.docCode || '-'}</span>
        ),
    },
    { key: 'goodsName', title: t('stock.field.goods'), render: (r) => <span className="line-clamp-1">{r.goodsName || '-'}</span> },
    { key: 'warehouseName', title: t('stock.field.warehouse'), mobile: 'hidden', render: (r) => r.warehouseName || '-' },
    { key: 'batchNo', title: t('stock.field.batchNo'), mobile: 'hidden', render: (r) => r.batchNo || '-' },
    { key: 'locationName', title: t('stock.field.location'), mobile: 'hidden', render: (r) => r.locationName || '-' },
    {
      key: 'qtyMilli',
      title: t('stock.field.qtyChange'),
      align: 'end',
      mobile: 'sub',
      render: (r) => <span className={r.qtyMilli < 0 ? 'num font-medium text-destructive' : 'num font-medium'}>{qtyText(r.qtyMilli)}</span>,
    },
    { key: 'beforeMilli', title: t('stock.field.beforeQty'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{qtyText(r.beforeMilli)}</span> },
    { key: 'afterMilli', title: t('stock.field.afterQty'), align: 'end', mobile: 'hidden', render: (r) => <span className="num">{qtyText(r.afterMilli)}</span> },
    {
      key: 'unitCostMicro',
      title: t('stock.field.unitCost'),
      align: 'end',
      mobile: 'hidden',
      render: (r) => <span className="num">{priceText(r.unitCostMicro)}</span>,
    },
    {
      key: 'amountCent',
      title: t('stock.field.amount'),
      align: 'end',
      render: (r) => <span className="num">{moneyText(r.amountCent, i18n.language)}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('stock.ledgerMenu')} description={t('stock.ledgerDescription')} />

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
        <DictSelect
          className="md:w-40"
          dict="biz_stock_doc_type"
          placeholder={t('stock.field.docType')}
          value={draft.docType as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, docType: v }))}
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
        <RemoteSelect
          className="md:w-40"
          url="/stock/batches"
          labelKey="batchNo"
          placeholder={t('stock.field.batch')}
          value={draft.batchId as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, batchId: v }))}
        />
        <div className="flex flex-col gap-1">
          <span className="text-xs text-muted-foreground">{t('stock.field.from')}</span>
          <DatePicker
            className="md:w-40"
            value={draft.from as string | undefined}
            onChange={(v) => setDraft((d) => ({ ...d, from: v }))}
          />
        </div>
        <div className="flex flex-col gap-1">
          <span className="text-xs text-muted-foreground">{t('stock.field.to')}</span>
          <DatePicker className="md:w-40" value={draft.to as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, to: v }))} />
        </div>
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="stock-ledger-list"
        onRowClick={(r) => r.docId && navigate(`/stock/${r.docId}`)}
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('stock.empty')}
      />
    </PageContainer>
  )
}
