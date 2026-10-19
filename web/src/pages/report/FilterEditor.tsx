/**
 * 过滤条件编辑器。
 *
 * 字段与操作符都只能从 /report-datasets 的元数据里选（ops 由后端按字段种类给出），
 * 只有「值」是输入的：值永远走后端占位符，不是标识符，不存在注入面。
 * 值的个数由操作符决定（between 两个、in/nin 多个），与后端 opTable 一致，
 * 不完整的条件会在保存前被拦下，否则后端只会回一句「需要 2 个值，收到 1 个」。
 */
import { Plus, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { DatePicker } from '@/framework/components/DatePicker'
import { DictSelect } from '@/framework/components/DictSelect'
import { RemoteSelect } from '@/framework/components/RemoteSelect'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { touchInput } from '@/pages/_shared/doc'
import type { Cond, FilterInfo } from './api'
import { EnumPicker } from './EnumPicker'
import { fieldLabel, opArity, opLabel } from './format'

/**
 * 名称解析种类 → 列表接口。种类名单由后端 DimInfo.Lookup 决定（partner/warehouse/goods/user/dept/batch），
 * 这里只登记「去哪里取候选」；哪个字段用哪种解析由接口返回的 lookup 决定，
 * 前端不写「哪个字段该用哪个字典/接口」的映射——那是第二个主人。
 */
const LOOKUP_SOURCES: Record<string, { url: string; labelKey: string }> = {
  partner: { url: '/partners', labelKey: 'name' },
  warehouse: { url: '/warehouses', labelKey: 'name' },
  goods: { url: '/goodses', labelKey: 'name' },
  user: { url: '/users', labelKey: 'nickname' },
  batch: { url: '/stock/batches', labelKey: 'batchNo' },
}

/** 把输入框里的原始文本收敛成后端要的值数组：多值操作符（in/nin）按逗号拆；
 *  定长操作符不拆，否则「名称,含逗号」这类文本值会被曲解，交给后端按种类校验。 */
export function normalizeCond(c: Cond): Cond {
  const n = opArity(c.op)
  const cleaned = c.values.map((v) => String(v ?? '').trim()).filter((v) => v !== '')
  if (n < 0) return { field: c.field, op: c.op, values: cleaned.flatMap((v) => v.split(',').map((x) => x.trim()).filter((x) => x !== '')) }
  return { field: c.field, op: c.op, values: cleaned.slice(0, n) }
}

/** 条件是否可以提交：字段与操作符已选，且值的个数符合操作符要求。 */
export function condComplete(c: Cond, fields: FilterInfo[]): boolean {
  const f = fields.find((x) => x.name === c.field)
  if (!f || !c.op) return false
  const vals = normalizeCond(c).values
  const n = opArity(c.op)
  return n < 0 ? vals.length > 0 : vals.length === n
}

interface Props {
  fields: FilterInfo[]
  value: Cond[]
  onChange: (next: Cond[]) => void
}

export function FilterEditor({ fields, value, onChange }: Props) {
  const { t } = useTranslation()
  const fieldOptions = fields.map((f) => ({ value: f.name, label: fieldLabel(t, f.label) }))
  const infoOf = (name?: string) => fields.find((f) => f.name === name)

  const patch = (index: number, next: Cond) => onChange(value.map((c, i) => (i === index ? next : c)))
  const remove = (index: number) => onChange(value.filter((_, i) => i !== index))

  const onField = (index: number, name: string) => {
    const f = infoOf(name)
    patch(index, { field: name, op: f?.ops?.[0] ?? 'eq', values: [''] })
  }
  const onOp = (index: number, op: string) => {
    const cur = value[index]
    const n = opArity(op)
    const size = n < 0 ? 1 : n
    const values = Array.from({ length: size }, (_, i) => cur.values[i] ?? '')
    patch(index, { ...cur, op, values })
  }
  const onValue = (index: number, slot: number, text: string) => {
    const cur = value[index]
    const values = cur.values.slice()
    values[slot] = text
    patch(index, { ...cur, values })
  }

  return (
    <div className="flex flex-col gap-2">
      {value.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('report.hint.noFilter')}</p>
      ) : null}

      {value.map((c, index) => {
        const f = infoOf(c.field)
        const arity = opArity(c.op)
        const complete = !c.field || condComplete(c, fields)
        return (
          <div key={index} className="rounded-lg border border-border bg-card p-3">
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 md:items-end">
              <div className="flex flex-col gap-1">
                <span className="text-xs text-muted-foreground">{t('report.field.filterField')}</span>
                <EnumPicker
                  options={fieldOptions}
                  value={c.field ? [c.field] : []}
                  onChange={(v) => onField(index, v[0] ?? '')}
                  title={t('report.field.filterField')}
                  searchable={fieldOptions.length > 8}
                />
              </div>
              <div className="flex flex-col gap-1">
                <span className="text-xs text-muted-foreground">{t('report.field.op')}</span>
                <EnumPicker
                  options={(f?.ops ?? []).map((op) => ({ value: op, label: opLabel(t, op) }))}
                  value={c.op ? [c.op] : []}
                  onChange={(v) => v[0] && onOp(index, v[0])}
                  disabled={!f}
                  title={t('report.field.op')}
                />
              </div>

              <div className="flex flex-col gap-1 md:col-span-2">
                <span className="text-xs text-muted-foreground">{t('report.field.filterValue')}</span>
                {f?.kind === 'date' ? (
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="flex-1 min-w-36">
                      <DatePicker value={c.values[0] ?? ''} onChange={(v) => onValue(index, 0, v)} />
                    </span>
                    {arity === 2 ? (
                      <span className="flex-1 min-w-36">
                        <DatePicker value={c.values[1] ?? ''} onChange={(v) => onValue(index, 1, v)} />
                      </span>
                    ) : null}
                  </div>
                ) : f?.dict ? (
                  <DictSelect
                    dict={f.dict}
                    multiple={arity < 0}
                    value={arity < 0 ? c.values.filter((v) => v !== '') : (c.values[0] ?? '')}
                    onChange={(v) => patch(index, { ...c, values: Array.isArray(v) ? v.map(String) : v ? [String(v)] : [] })}
                  />
                ) : f?.lookup && LOOKUP_SOURCES[f.lookup] ? (
                  <RemoteSelect
                    url={LOOKUP_SOURCES[f.lookup].url}
                    labelKey={LOOKUP_SOURCES[f.lookup].labelKey}
                    multiple={arity < 0}
                    value={arity < 0 ? c.values.filter((v) => v !== '') : (c.values[0] ?? '')}
                    onChange={(v) => patch(index, { ...c, values: Array.isArray(v) ? v.map(String) : v ? [String(v)] : [] })}
                  />
                ) : (
                  <Input
                    className={touchInput}
                    value={c.values.join(',')}
                    onChange={(e) => onValue(index, 0, e.target.value)}
                    placeholder={
                      arity < 0
                        ? t('report.placeholder.multiValue')
                        : arity === 2
                          ? t('report.placeholder.range')
                          : f?.lookup
                            ? t('report.placeholder.lookupUnavailable')
                            : t('report.placeholder.value')
                    }
                    aria-label={t('report.field.filterValue')}
                    inputMode={f && (f.kind === 'int' || f.kind === 'num') ? 'numeric' : 'text'}
                  />
                )}
                {!complete ? <p className="text-xs text-destructive">{t('report.error.filterIncomplete')}</p> : null}
              </div>
            </div>
            <div className="mt-2 flex justify-end">
              <Button type="button" variant="ghost" size="sm" className="min-h-11 text-destructive md:min-h-8" onClick={() => remove(index)}>
                <X aria-hidden="true" />
                {t('common.delete')}
              </Button>
            </div>
          </div>
        )
      })}

      <Button
        type="button"
        variant="outline"
        className="min-h-11 w-full md:w-auto"
        disabled={fields.length === 0}
        onClick={() => onChange([...value, { field: '', op: '', values: [''] }])}
      >
        <Plus aria-hidden="true" />
        {t('report.action.addFilter')}
      </Button>
    </div>
  )
}
