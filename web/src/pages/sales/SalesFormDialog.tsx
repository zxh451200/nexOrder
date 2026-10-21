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
import { Button } from '@/framework/ui/button'
import { api } from '@/framework/request/http'
import type { PartnerPrice } from '@/pages/partner/api'
import type { GoodsSku } from '@/pages/goods/api'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { fetchPriceHint, useSaveSales, useSales, type SalesForm } from './api'
import {
  LineItemsEditor,
  lineFromItem,
  newLine,
  parseDiscountInput,
  parseLines,
  type LineRow,
} from '@/pages/_shared/lineItems'
import { datePart } from '@/pages/_shared/doc'
import { centsToText } from '@/pages/_shared/money'

export interface SalesFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** 编辑哪张单；为空就是新建。明细只有详情接口才有，所以这里按 id 回读而不是用列表行。 */
  editingId?: string | null
}

interface FormValues {
  code: string
  docDate: string
  customerId: string
  warehouseId: string
  ownerId: string
  discount: string
  remark: string
}

const empty: FormValues = { code: '', docDate: '', customerId: '', warehouseId: '', ownerId: '', discount: '', remark: '' }

export function SalesFormDialog({ open, onOpenChange, editingId }: SalesFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveSales()
  const { data: detail, isLoading } = useSales(open && editingId ? editingId : undefined)
  const [lines, setLines] = useState<LineRow[]>([newLine()])

  const schema = useMemo(
    () =>
      z.object({
        code: z.string().trim().max(64),
        docDate: z.string().min(1, t('sales.validation.docDateRequired')),
        customerId: z.string().min(1, t('sales.validation.customerRequired')),
        warehouseId: z.string(),
        ownerId: z.string(),
        discount: z.string(),
        remark: z.string(),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  // 最近成交价：按「客户 + 商品」拉参考价，点了才填进单价，不自动覆盖用户输入。
  const customerId = form.watch('customerId')
  const goodsIds = useMemo(() => [...new Set(lines.map((l) => l.goodsId).filter(Boolean))], [lines])
  const hintQueries = useQueries({
    queries: goodsIds.map((gid) => ({
      queryKey: ['sales', 'price-hint', customerId, gid],
      queryFn: () => fetchPriceHint(customerId, gid),
      enabled: !!customerId,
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

  // 协议价优先于「上次成交」：按客户 + 商品取全部阶梯，具体用哪一档由行编辑器
  // 按当前行数量与当天日期选出（不在前端按单条查询锁死价格）。
  const agreedQueries = useQueries({
    queries: goodsIds.map((gid) => ({
      queryKey: ['sales', 'agreed-price', customerId, gid],
      queryFn: () => api.get<PartnerPrice[]>('/partner-prices', { partnerId: customerId, goodsId: gid }),
      enabled: !!customerId,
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
      docDate: datePart(detail.docDate),
      customerId: detail.customerId,
      warehouseId: detail.warehouseId,
      ownerId: detail.ownerId,
      discount: detail.discountCent ? centsToText(detail.discountCent) : '',
      remark: detail.remark ?? '',
    })
    setLines((detail.items ?? []).map(lineFromItem))
  }, [open, editingId, detail, form])

  const onSubmit = form.handleSubmit(async (v) => {
    const parsed = parseLines(lines, 'sales')
    if (parsed.errorKey) {
      toast.error(t(parsed.errorKey))
      return
    }
    const discount = parseDiscountInput(v.discount)
    if (discount === null || discount < 0) {
      toast.error(t('sales.validation.discountNonNegative'))
      return
    }
    const body: SalesForm = {
      // 编辑时单号由后端保持不变，这里传过去也只是原样
      code: v.code.trim(),
      docDate: v.docDate || null,
      customerId: v.customerId,
      warehouseId: v.warehouseId,
      ownerId: v.ownerId,
      discountCent: discount,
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

  const formId = 'sales-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editingId ? t('sales.action.edit') : t('sales.action.add')}
      size="xl"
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
                  <FormLabel>{t('sales.field.code')}</FormLabel>
                  <FormControl>
                    {/* 编辑时单号只读：它是打印件与往来台账的引用键，后端也会忽略这个字段 */}
                    <Input {...field} value={field.value as string} readOnly={!!editingId} placeholder={t('sales.codeAuto')} />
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
                  <FormLabel>{t('sales.field.docDate')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="customerId"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('sales.field.customerName')}</FormLabel>
                  <FormControl>
                    <RemoteSelect url="/partners" labelKey="name" params={{ roles: 'customer' }} value={field.value as string} onChange={field.onChange} />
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
                  <FormLabel>{t('sales.field.warehouseName')}</FormLabel>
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
                  <FormLabel>{t('sales.field.ownerName')}</FormLabel>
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
                  <FormLabel>{t('sales.field.discountLabel')}</FormLabel>
                  <FormControl>
                    <Input inputMode="decimal" {...field} value={field.value as string} placeholder="0.00" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="remark"
              render={({ field }) => (
                <FormItem className="md:col-span-2">
                  <FormLabel>{t('sales.field.remark')}</FormLabel>
                  <FormControl>
                    <Textarea rows={2} {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>

          <LineItemsEditor ns="sales" lines={lines} onChange={setLines} disabled={!!editingId && isLoading} priceHints={priceHints} agreedTiers={agreedTiers} skus={skuOptions} />
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
