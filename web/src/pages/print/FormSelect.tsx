import { Label } from '@/framework/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { touchInput } from '../_shared/doc'

export interface FormSelectProps {
  id: string
  label: string
  value: string
  /** 空值时的占位（Radix 的选项值不能是空串，所以「不选」由调用方用占位值表达） */
  placeholder?: string
  options: { value: string; label: string }[]
  onChange: (value: string) => void
}

/** 带 label 的下拉：单据类型、纸张、方向都用它，触控高度走 _shared 的 44px 口径。 */
export function FormSelect({ id, label, value, placeholder, options, onChange }: FormSelectProps) {
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger id={id} className={touchInput}>
          <SelectValue placeholder={placeholder} />
        </SelectTrigger>
        <SelectContent>
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  )
}
