import { useState } from 'react'
import { Badge } from '@/framework/ui/badge'
import { tagVariant } from '@/framework/components/DictTag'
import { useDictItems } from '@/framework/components/pickers/useDictItems'
import { PickerShell } from '@/framework/components/pickers/PickerShell'
import { PickerTrigger } from '@/framework/components/pickers/PickerTrigger'
import { OptionList, toArray, type Option } from '@/framework/components/pickers/OptionList'
import { useDocTypes } from './api'

/**
 * 单据类型的选择与展示。
 *
 * 可选取值只认后端 GET /flow/doc-types（service.go 的 docMetas 是唯一主人），不是手输也不是前端数组；
 * 显示名走字典 biz_doc_type，库存类单据（sales_out / purchase_in）落在 biz_stock_doc_type，
 * 两个字典都查一遍，查不到就原样显示编码，绝不自己造名字。
 */

const DOC_TYPE_DICTS = ['biz_doc_type', 'biz_stock_doc_type']

export function useDocTypeLabels(): Record<string, string> {
  const a = useDictItems(DOC_TYPE_DICTS[0]).data ?? []
  const b = useDictItems(DOC_TYPE_DICTS[1]).data ?? []
  const map: Record<string, string> = {}
  for (const item of [...a, ...b]) map[item.value] = item.label
  return map
}

/** 列表 / 详情里的单据类型标签：优先用字典的 tag 配色，取不到字典项就退化为纯文本 */
export function DocTypeTag({ value }: { value?: string }) {
  const labels = useDocTypeLabels()
  const items = useDictItems(DOC_TYPE_DICTS[0]).data ?? []
  if (!value) return <span className="text-muted-foreground">-</span>
  const hit = items.find((d) => d.value === value)
  const label = labels[value] ?? value
  if (hit) return <Badge variant={tagVariant(hit.tag)}>{label}</Badge>
  return <Badge variant="outline">{label}</Badge>
}

export interface DocTypeSelectProps {
  value?: string | string[] | null
  onChange?: (value: string) => void
  placeholder?: string
  className?: string
  id?: string
  disabled?: boolean
}

/** 单选下拉，选项来自 GET /flow/doc-types */
export function DocTypeSelect({ value, onChange, placeholder, className, id, disabled }: DocTypeSelectProps) {
  const [open, setOpen] = useState(false)
  const { data, isLoading } = useDocTypes()
  const labels = useDocTypeLabels()
  const selected = toArray(value)
  const options: Option[] = (data?.docTypes ?? []).map((code) => ({ value: code, label: labels[code] ?? code }))

  return (
    <PickerShell
      open={open}
      onOpenChange={setOpen}
      disabled={disabled}
      title={placeholder ?? ' '}
      trigger={
        <PickerTrigger
          id={id}
          className={className}
          disabled={disabled}
          placeholder={placeholder}
          hasValue={selected.length > 0}
          allowClear
          onClear={() => onChange?.('')}
          display={selected.map((v) => labels[v] ?? v).join(', ')}
        />
      }
    >
      <OptionList
        options={options}
        value={selected}
        loading={isLoading}
        onSelect={(v) => {
          onChange?.(v)
          setOpen(false)
        }}
      />
    </PickerShell>
  )
}
