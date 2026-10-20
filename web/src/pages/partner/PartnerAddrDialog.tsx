import { useEffect, useState } from 'react'
import { Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Switch } from '@/framework/ui/switch'
import {
  useDeletePartnerAddr,
  usePartnerAddrs,
  useSavePartnerAddr,
  type Partner,
  type PartnerAddr,
} from './api'

/** 往来单位多地址：默认地址唯一，列表默认显示在最前。 */
export function PartnerAddrDialog({
  partner,
  open,
  onOpenChange,
}: {
  partner: Partner | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const { data, isLoading } = usePartnerAddrs(open ? partner?.id : undefined)
  const save = useSavePartnerAddr()
  const del = useDeletePartnerAddr()
  const [editing, setEditing] = useState<PartnerAddr | null>(null)
  const [label, setLabel] = useState('')
  const [contact, setContact] = useState('')
  const [phone, setPhone] = useState('')
  const [province, setProvince] = useState('')
  const [city, setCity] = useState('')
  const [district, setDistrict] = useState('')
  const [detail, setDetail] = useState('')
  const [isDefault, setIsDefault] = useState(false)

  const reset = () => {
    setEditing(null)
    setLabel('')
    setContact('')
    setPhone('')
    setProvince('')
    setCity('')
    setDistrict('')
    setDetail('')
    setIsDefault(false)
  }

  useEffect(() => {
    if (open) reset()
  }, [open, partner?.id])

  const startEdit = (a: PartnerAddr) => {
    setEditing(a)
    setLabel(a.label)
    setContact(a.contact)
    setPhone(a.phone)
    setProvince(a.province)
    setCity(a.city)
    setDistrict(a.district)
    setDetail(a.detail)
    setIsDefault(a.isDefault)
  }

  const submit = async () => {
    if (!partner) return
    if (!label.trim()) return toast.error(t('partnerAddr.labelRequired'))
    if (!detail.trim()) return toast.error(t('partnerAddr.detailRequired'))
    try {
      await save.mutateAsync({
        id: editing?.id,
        body: {
          partnerId: partner.id,
          label: label.trim(), contact: contact.trim(), phone: phone.trim(),
          province: province.trim(), city: city.trim(), district: district.trim(),
          detail: detail.trim(), isDefault,
        },
      })
      toast.success(t('partnerAddr.saved'))
      reset()
    } catch {
      // 长度/归属校验由后端给出原因
    }
  }

  const rows = data ?? []
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('partnerAddr.title')}
      description={partner?.name}
      footer={<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>{t('common.close')}</Button>}
    >
      <div className="flex flex-col gap-4">
        <div className="grid grid-cols-1 gap-2 rounded-lg border border-border p-3 md:grid-cols-2">
          <div className="flex flex-col gap-1">
            <Label htmlFor="addr-label">{t('partnerAddr.label')}</Label>
            <Input id="addr-label" value={label} onChange={(e) => setLabel(e.target.value)} placeholder={t('partnerAddr.labelPlaceholder')} />
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="addr-contact">{t('partnerAddr.contact')}</Label>
            <Input id="addr-contact" value={contact} onChange={(e) => setContact(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="addr-phone">{t('partnerAddr.phone')}</Label>
            <Input id="addr-phone" value={phone} onChange={(e) => setPhone(e.target.value)} />
          </div>
          <div className="flex items-center gap-2 pt-5">
            <Switch id="addr-default" checked={isDefault} onCheckedChange={setIsDefault} />
            <Label htmlFor="addr-default">{t('partnerAddr.isDefault')}</Label>
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="addr-province">{t('partnerAddr.province')}</Label>
            <Input id="addr-province" value={province} onChange={(e) => setProvince(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="addr-city">{t('partnerAddr.city')}</Label>
            <Input id="addr-city" value={city} onChange={(e) => setCity(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor="addr-district">{t('partnerAddr.district')}</Label>
            <Input id="addr-district" value={district} onChange={(e) => setDistrict(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1 md:col-span-2">
            <Label htmlFor="addr-detail">{t('partnerAddr.detail')}</Label>
            <Input id="addr-detail" value={detail} onChange={(e) => setDetail(e.target.value)} />
          </div>
          <div className="flex gap-2 md:col-span-2">
            <Button type="button" disabled={save.isPending} onClick={submit}>
              {editing ? t('common.save') : t('partnerAddr.add')}
            </Button>
            {editing ? (
              <Button type="button" variant="outline" onClick={reset}>{t('common.cancel')}</Button>
            ) : null}
          </div>
        </div>

        {isLoading ? <p className="text-sm text-muted-foreground">{t('common.loading')}</p> : null}
        {!isLoading && rows.length === 0 ? <p className="text-sm text-muted-foreground">{t('partnerAddr.empty')}</p> : null}
        {rows.length > 0 ? (
          <ul className="flex flex-col gap-2">
            {rows.map((a) => (
              <li key={a.id} className="flex items-start gap-2 rounded-lg border border-border p-2">
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium text-foreground">
                    {a.label}
                    {a.isDefault ? <span className="ms-2 rounded bg-primary/10 px-1.5 py-0.5 text-xs text-primary">{t('partnerAddr.defaultTag')}</span> : null}
                  </p>
                  <p className="text-xs text-muted-foreground">
                    {[a.province, a.city, a.district, a.detail].filter(Boolean).join(' ')}
                  </p>
                  {a.contact || a.phone ? <p className="text-xs text-muted-foreground">{[a.contact, a.phone].filter(Boolean).join(' · ')}</p> : null}
                </div>
                <Button type="button" variant="ghost" size="icon" className="size-11 md:size-8" aria-label={t('common.edit')} onClick={() => startEdit(a)}>
                  <Pencil aria-hidden="true" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-11 text-destructive md:size-8"
                  aria-label={t('common.delete')}
                  disabled={del.isPending}
                  onClick={async () => {
                    if (await confirm({ destructive: true, description: t('partnerAddr.deleteConfirm', { name: a.label }) })) del.mutate(a.id)
                  }}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
