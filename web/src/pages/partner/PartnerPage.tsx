import { useState } from 'react'
import { Handshake, MapPin, Pencil, Plus, Trash2, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDeletePartners, usePartnerList, type Partner, type PartnerQuery } from './api'
import { PartnerFormDialog } from './PartnerFormDialog'
import { PartnerImportDialog } from './PartnerImportDialog'
import { PartnerAddrDialog } from './PartnerAddrDialog'
import { PartnerPriceDialog } from './PartnerPriceDialog'

export default function PartnerPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PartnerQuery>({})
  const [filters, setFilters] = useState<PartnerQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = usePartnerList({ ...filters, page, pageSize })
  const remove = useDeletePartners()
  const [importOpen, setImportOpen] = useState(false)
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Partner | null>(null)
  const [pricePartner, setPricePartner] = useState<Partner | null>(null)
  const [addrPartner, setAddrPartner] = useState<Partner | null>(null)

  const openForm = (row: Partner | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const columns: Column<Partner>[] = [
    {
      key: 'code',
      title: t('partner.field.code'),
      mobile: 'title',
    },
    {
      key: 'name',
      title: t('partner.field.name'),
      mobile: 'sub',
    },
    {
      key: 'roles',
      title: t('partner.field.roles'),
      render: (r) => <DictTag dict="biz_partner_role" value={r.roles} />,
    },
    {
      key: 'contact',
      title: t('partner.field.contact'),
    },
    {
      key: 'phone',
      title: t('partner.field.phone'),
    },
    {
      key: 'taxNo',
      title: t('partner.field.taxNo'),
    },
    {
      key: 'creditCode',
      title: t('partner.field.creditCode'),
    },
    {
      key: 'termDays',
      title: t('partner.field.termDays'),
    },
    {
      key: 'status',
      title: t('partner.field.status'),
      render: (r) => <DictTag dict="sys_status" value={r.status} />,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('partner.menu')}
        description={t('partner.description')}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Can perm="partner:edit">
              <Button variant="outline" onClick={() => setImportOpen(true)}>
                <Upload aria-hidden="true" />
                {t('partner.import.button')}
              </Button>
            </Can>
            <Can perm="partner:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('partner.action.add')}
              </Button>
            </Can>
          </div>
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
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('partner.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect className="md:w-36" dict="biz_partner_role" placeholder={t('partner.field.roles')} value={draft.roles as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, roles: v }))} />
        <DictSelect className="md:w-36" dict="sys_status" placeholder={t('partner.field.status')} value={draft.status as string | undefined} onChange={(v) => setDraft((d) => ({ ...d, status: v }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="partner-list"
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
        batchActions={(ids) => (
          <Can perm="partner:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('partner.empty')}
        rowActions={(r) => (
          <>
            <Can perm="partner:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="partner:edit">
              <Button variant="ghost" size="icon" aria-label={t('agreedPrice.title')} onClick={() => setPricePartner(r)}>
                <Handshake aria-hidden="true" />
              </Button>
              <Button variant="ghost" size="icon" aria-label={t('partnerAddr.title')} onClick={() => setAddrPartner(r)}>
                <MapPin aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="partner:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <PartnerFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <PartnerImportDialog open={importOpen} onOpenChange={setImportOpen} />
      <PartnerPriceDialog partner={pricePartner} open={!!pricePartner} onOpenChange={(o) => !o && setPricePartner(null)} />
      <PartnerAddrDialog partner={addrPartner} open={!!addrPartner} onOpenChange={(o) => !o && setAddrPartner(null)} />
    </PageContainer>
  )
}
