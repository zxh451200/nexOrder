/**
 * 目录驱动的枚举选择器：选项只能来自后端 /report-datasets 给出的注册名，
 * 界面上没有「自己敲一个字段名」的入口——报表的白名单是唯一的安全边界，
 * 前端把可选值锁死在下拉里，用户就不会撞进 400。
 */
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { OptionList, type Option } from '@/framework/components/pickers/OptionList'
import { PickerShell } from '@/framework/components/pickers/PickerShell'
import { PickerTrigger } from '@/framework/components/pickers/PickerTrigger'

export interface EnumPickerProps {
  options: Option[]
  /** 统一用数组：单选传长度 1，清空传空数组 */
  value: string[]
  onChange: (value: string[]) => void
  multiple?: boolean
  placeholder?: string
  /** 手机抽屉标题（无障碍必需） */
  title?: string
  disabled?: boolean
  className?: string
  /** 选项较多时给搜索框 */
  searchable?: boolean
  emptyText?: string
}

export function EnumPicker({
  options,
  value,
  onChange,
  multiple,
  placeholder,
  title,
  disabled,
  className,
  searchable,
  emptyText,
}: EnumPickerProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')

  const shown = useMemo(() => {
    const kw = search.trim().toLowerCase()
    if (!kw) return options
    return options.filter((o) => o.label.toLowerCase().includes(kw) || o.value.toLowerCase().includes(kw))
  }, [options, search])

  const labels = value.map((v) => options.find((o) => o.value === v)?.label ?? v)

  const pick = (v: string) => {
    if (multiple) {
      onChange(value.includes(v) ? value.filter((x) => x !== v) : [...value, v])
      return
    }
    onChange([v])
    setOpen(false)
  }

  return (
    <PickerShell
      open={open}
      onOpenChange={setOpen}
      disabled={disabled}
      title={title ?? placeholder ?? t('common.pleaseSelect')}
      trigger={
        <PickerTrigger
          className={className}
          disabled={disabled}
          placeholder={placeholder ?? t('common.pleaseSelect')}
          hasValue={value.length > 0}
          allowClear={!disabled}
          onClear={() => onChange([])}
          display={labels.join('、')}
        />
      }
    >
      <OptionList
        options={shown}
        value={value}
        multiple={multiple}
        onSelect={pick}
        emptyText={emptyText ?? t('report.emptyOption')}
        {...(searchable ? { search, onSearchChange: setSearch } : {})}
      />
    </PickerShell>
  )
}
