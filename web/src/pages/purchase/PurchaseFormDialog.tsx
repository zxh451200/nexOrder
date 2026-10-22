import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useQueries } from '@tanstack/react-query'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DatePicker } from '@/framework/components/DatePicker'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Checkbox } from '@/framework/ui/checkbox'
import { Button } from '@/framework/ui/button'
import { api } from '@/framework/request/http'
import type { PartnerPrice } from '@/pages/partner/api'
import type { GoodsSku } from '@/pages/goods/api'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { datePart } from '@/pages/_shared/doc'
import { centsToText } from '@/pages/_shared/money'
import {
  LineItemsEditor,
  lineFromItem,
  newLine,
  parseDiscountInput,
  parseLines,
  type LineRow,
} from '@/pages/_shared/lineItems'
import { fetchPriceHint, usePurchase, useSavePurchase, type PurchaseForm } from './api'

export interface PurchaseFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** 编辑哪张单；为空就是新建。明细只有详情接口才有，所以按 id 回读而不是用列表行。 */
  editingId?: string | null
}

interface FormValues {
  code: string
  supplierId: string
  docDate: string
  warehouseId: string
  ownerId: string
  discount: string
  estimated: boolean
  remark: string
}

const empty: FormValues = { code: '', supplierId: '', docDate: '', warehouseId: '', ownerId: '', discount: '', estimated: false, remark: '' }

export function PurchaseFormDialog({ open, onOpenChange, editingId }: PurchaseFormDialogProps) {
  const { t } = useTranslation()
  const save = useSavePurchase()
  const { data: detail, isLoading } = usePurchase(open && editingId ? editingId : undefined)
  const [lines, setLines] = useState<LineRow[]>([newLine()])

  const schema = useMemo(
    () =>
      z.object({
        // 单号可以留空：新建时由后端在同一事务里取号，避免前端自己编号撞车
        code: z.string().trim().max(64),
        docDate: z.string().min(1, t('purchase.validation.docDateRequired')),
        supplierId: z.string().min(1, t('purchase.validation.supplierRequired')),
        warehouseId: z.string(),
        ownerId: z.string(),
        discount: z.string(),
        estimated: z.boolean(),
        remark: z.string(),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  // 最近采购价：按「供应商 + 商品」拉参考价，点了才填进单价。
  const supplierId = form.watch('supplierId')
  const goodsIds = useMemo(() => [...new Set(lines.map((l) => l.goodsId).filter(Boolean))], [lines])
  const hintQueries = useQueries({
    queries: goodsIds.map((gid) => ({
      queryKey: ['purchase', 'price-hint', supplierId, gid],
      queryFn: () => fetchPriceHint(supplierId, gid),
      enabled: !!supplierId,
      staleTime: 5 * 60_000,
    })),
  })
  const priceHints = useMemo(() => {
    const out: Record<string, { priceMicro: number; docDate: string }> = {}
    hintQueries.forEach((q, i) => {
      if (q.data) out[goodsIds[i]] = q.data
    })
    return out
  }, [hintQueries, goodsIds])

  // 协议价优先于「上次采购价」：按供应商 + 商品取全部阶梯，具体用哪一档由行编辑器
  // 按当前行数量与当天日期选出（不在前端按单条查询锁死价格）。
  const agreedQueries = useQueries({
    queries: goodsIds.map((gid) => ({
      queryKey: ['purchase', 'agreed-price', supplierId, gid],
      queryFn: () => api.get<PartnerPrice[]>('/partner-prices', { partnerId: supplierId, goodsId: gid }),
      enabled: !!supplierId,
      staleTime: 5 * 60_000,
    })),
  })
  const agreedTiers = useMemo(() => {
    const out: Record<string, PartnerPrice[]> = {}
    agreedQueries.forEach((q, i) => {
      if (q.data?.length) out[goodsIds[i]] = q.data
    })
    return out
  }, [agreedQueries, goodsIds])

  // 商品规格：有规格的商品在明细行里多一个下拉；库存仍按 商品+仓库+批次。
  const skuQueries = useQueries({
    queries: goodsIds.map((gid) => ({
      queryKey: ['goods', 'skus', gid],
      queryFn: () => api.get<GoodsSku[]>('/goods-skus', { goodsId: gid, enabled: '1' }),
      staleTime: 5 * 60_000,
    })),
  })
  const skuOptions = useMemo(() => {
    const out: Record<string, { id: string; code: string; spec: string }[]> = {}
    skuQueries.forEach((q, i) => {
      if (q.data?.length) out[goodsIds[i]] = q.data.map((s) => ({ id: s.id, code: s.code, spec: s.spec }))
    })
    return out
  }, [skuQueries, goodsIds])

  // 打开时初始化：新建给一行空明细，编辑回读详情后带出行。
  useEffect(() => {
    if (!open) return
    if (!editingId) {
      form.reset(empty)
      setLines([newLine()])
      return
    }
    if (!detail) return
    form.reset({
      code: detail.code,
      supplierId: detail.supplierId,
      docDate: datePart(detail.docDate),
      warehouseId: detail.warehouseId,
      ownerId: detail.ownerId,
      discount: detail.discountCent ? centsToText(detail.discountCent) : '',
      estimated: detail.estimated ?? false,
      remark: detail.remark ?? '',
    })
    setLines((detail.items ?? []).map(lineFromItem))
  }, [open, editingId, detail, form])

  const onSubmit = form.handleSubmit(async (v) => {
    const parsed = parseLines(lines, 'purchase')
    if (parsed.errorKey) {
      toast.error(t(parsed.errorKey))
      return
    }
    const discount = parseDiscountInput(v.discount)
    if (discount === null || discount < 0) {
      toast.error(t('purchase.validation.discountNonNegative'))
      return
    }
    const body: PurchaseForm = {
      // 编辑时单号由后端保持不变，这里传过去也只是原样
      code: v.code.trim(),
      docDate: v.docDate || null,
      supplierId: v.supplierId,
      warehouseId: v.warehouseId,
      ownerId: v.ownerId,
      discountCent: discount,
      estimated: v.estimated,
      remark: v.remark,
      items: parsed.items ?? [],
    }
    try {
      const saved = await save.mutateAsync({ id: editingId ?? undefined, data: body })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
      // 合计与行金额以后端返回为准，页面不再自己算
      void saved
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'purchase-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editingId ? t('purchase.action.edit') : t('purchase.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending || (!!editingId && isLoading)}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint className="pb-2">
          <FormGrid cols={2}>
            <FormField
              control={form.control}
              name="code"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('purchase.field.code')}</FormLabel>
                  <FormControl>
                    {/* 编辑时单号只读：它是打印件与往来台账的引用键，后端也会忽略这个字段 */}
                    <Input {...field} value={field.value as string} readOnly={!!editingId} placeholder={t('purchase.codeAuto')} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="supplierId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('purchase.field.supplierName')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/partners" labelKey="name" params={{ roles: 'supplier' }} value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="docDate"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('purchase.field.docDate')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="warehouseId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('purchase.field.warehouseName')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/warehouses" labelKey="name" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="ownerId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('purchase.field.ownerName')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/users" labelKey="nickname" value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="discount"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('purchase.field.discountLabel')}</FormLabel>
                  <FormControl>
                    <Input inputMode="decimal" {...field} value={field.value as string} placeholder="0.00" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="estimated"
              render={({ field }) => (
                <FormItem className="md:col-span-2">
                  <div className="flex min-h-11 items-center gap-3">
                    <FormControl>
                      <Checkbox
                        id="purchase-estimated"
                        checked={field.value}
                        onCheckedChange={(v) => field.onChange(v === true)}
                      />
                    </FormControl>
                    <div className="flex flex-col gap-0.5">
                      <FormLabel htmlFor="purchase-estimated" className="leading-none">
                        {t('purchase.estimated')}
                      </FormLabel>
                      <p className="text-xs text-muted-foreground">{t('purchase.estimatedHint')}</p>
                    </div>
                  </div>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="remark"
              render={({ field }) => (
                <FormItem className="md:col-span-2">
                  <FormLabel>{t('purchase.field.remark')}</FormLabel>
                  <FormControl>
                    <Textarea rows={2} {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>

          <LineItemsEditor ns="purchase" lines={lines} onChange={setLines} disabled={!!editingId && isLoading} priceHints={priceHints} agreedTiers={agreedTiers} skus={skuOptions} />
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
