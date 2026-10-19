import { useTranslation } from 'react-i18next'
import type { DocTypeMeta } from './api'

/**
 * 把 /docprint/doc-types 返回的可引用字段与元素类型列出来，供 elements 文本框对照。
 * 只做展示：字段是否合法由后端 /docprint/validate 判定，前端不重复实现注册表校验。
 */
export function FieldCheatSheet({ meta }: { meta?: DocTypeMeta }) {
  const { t } = useTranslation()

  if (!meta) return <p className="text-xs text-muted-foreground">{t('docprint.cheatsheet.pickDocType')}</p>

  return (
    <details className="rounded-md border border-border bg-muted/40 p-3 text-xs">
      <summary className="cursor-pointer select-none font-medium text-foreground">{t('docprint.cheatsheet.title')}</summary>
      <p className="mt-2 text-muted-foreground">
        {t('docprint.cheatsheet.formats')}: <span className="font-mono text-foreground">{meta.formats.join(' / ')}</span>
      </p>
      <ul className="mt-2 grid gap-1 md:grid-cols-2">
        {meta.fields.map((f) => (
          <li key={`${f.namespace}.${f.key}`} className="truncate">
            <span className="font-mono text-foreground">
              {f.namespace}.{f.key}
            </span>
            <span className="text-muted-foreground"> — {f.label}</span>
          </li>
        ))}
      </ul>
    </details>
  )
}
