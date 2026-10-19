import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Badge } from '@/framework/ui/badge'
import { Input } from '@/framework/ui/input'
import type { PageQuery } from '@/framework/request/types'
import { useSerialList, type Serial } from './api'

/**
 * 序列号台账：GET /stock/serials（权限 stock:list）。只读——SN 由库存单据登记与出入库改写，
 * 本页没有写入口。
 * 状态取字典 biz_serial_status（in_stock / sold / returned）；后端还会有一种空串状态
 * 表示「草稿已登记、还没入库」，字典里没有这一项，所以空串这里自己出文案。
 * saleDocId 后端只给裸 ID（没有单号），所以这一列不摊出来，避免界面上出现没法看懂的雪花串。
 */
export default function SerialPage() {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<PageQuery>({})
  const [filters, setFilters] = useState<PageQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)

  const { data, isLoading } = useSerialList({ ...filters, page, pageSize })

  const columns: Column<Serial>[] = [
    { key: 'sn', title: t('stock.serial.sn'), mobile: 'title', render: (r) => <span className="num font-medium">{r.sn || '-'}</span> },
    { key: 'goodsName', title: t('stock.field.goods'), mobile: 'sub', render: (r) => <span className="line-clamp-1">{r.goodsName || '-'}</span> },
    { key: 'warehouseName', title: t('stock.field.warehouse'), mobile: 'sub', render: (r) => r.warehouseName || '-' },
    { key: 'batchNo', title: t('stock.field.batchNo'), mobile: 'hidden', render: (r) => r.batchNo || '-' },
    {
      key: 'status',
      title: t('stock.field.status'),
      mobile: 'sub',
      render: (r) =>
        r.status ? (
          <DictTag dict="biz_serial_status" value={r.status} />
        ) : (
          <Badge variant="outline">{t('stock.serial.drafting')}</Badge>
        ),
    },
    { key: 'srcDocType', title: t('stock.serial.srcDoc'), mobile: 'hidden', render: (r) => <DictTag dict="biz_stock_doc_type" value={r.srcDocType} /> },
    { key: 'remark', title: t('stock.field.remark'), mobile: 'hidden', render: (r) => <span className="line-clamp-2 max-w-xs">{r.remark || '-'}</span> },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('stock.serialMenu')} description={t('stock.serialDescription')} />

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
          placeholder={t('stock.serialSearchPlaceholder')}
          aria-label={t('stock.serial.sn')}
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
        <DictSelect
          className="md:w-36"
          dict="biz_serial_status"
          placeholder={t('stock.field.status')}
          value={draft.status as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="stock-serial-list"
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
