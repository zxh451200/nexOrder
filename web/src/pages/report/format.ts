/**
 * 报表显示层的换算与翻译。
 *
 * 三条口径来自后端，前端只能配合、不能自作主张：
 *  1. 度量恒为定点整数（分 / 1e-3 数量 / 1e-4 单价），换算只在显示时做，且统一用 _shared/money；
 *  2. 维度与过滤的标签是后端给的 i18n key（report.dim.* / report.metric.* / report.filter.*），
 *     名称列与编码列的标签是这些 key 再加 .name / .code；缺翻译就退回可读片段，不显示空；
 *  3. 裸雪花 ID 维度会被后端补出 _name / _code 列，所以 ID 原值列不再单独占一列表头。
 */
import { moneyText, priceText, qtyText } from '@/pages/_shared/money'
import type { MetricUnit, ResultColumn } from './api'

type T = (key: string, options?: Record<string, unknown>) => string

const NAME_SUFFIX = '.name'
const CODE_SUFFIX = '.code'

/** 最后一跳没命中翻译时退回 key 末段，避免界面上出现 "report.dim.xxx" 这种内部标识。 */
function readable(key: string): string {
  const seg = key.split('.').filter(Boolean)
  return seg[seg.length - 1] ?? key
}

export function columnLabel(t: T, label: string): string {
  if (label.endsWith(CODE_SUFFIX)) {
    return t('report.suffix.code', { label: columnLabel(t, label.slice(0, -CODE_SUFFIX.length)) })
  }
  if (label.endsWith(NAME_SUFFIX)) {
    return t('report.suffix.name', { label: columnLabel(t, label.slice(0, -NAME_SUFFIX.length)) })
  }
  const hit = t(label)
  return hit === label ? readable(label) : hit
}

/** 数据集标题：优先本地翻译，退回后端给的标题（后端是中文原文）。 */
export function datasetLabel(t: T, name: string, fallback?: string): string {
  const key = `report.dataset.${name}`
  const hit = t(key)
  if (hit !== key) return hit
  return fallback || name
}

export function fieldLabel(t: T, label: string): string {
  const hit = t(label)
  return hit === label ? readable(label) : hit
}

export function opLabel(t: T, op: string): string {
  const key = `report.op.${op}`
  const hit = t(key)
  return hit === key ? op : hit
}

/** 操作符需要几个值：-1 表示任意多个（in / nin）。与后端 opTable 的 n 一致。 */
export function opArity(op: string): number {
  if (op === 'between') return 2
  if (op === 'in' || op === 'nin') return -1
  return 1
}

export function intText(value: number, locale: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 0 }).format(Number.isFinite(value) ? value : 0)
}

/** 按量纲把一个定点整数渲染成显示值。 */
export function formatByUnit(unit: MetricUnit | undefined, value: number, locale: string): string {
  switch (unit) {
    case 'cent':
      return moneyText(value, locale)
    case 'milli':
      return qtyText(value)
    case 'micro':
      return priceText(value)
    default:
      return intText(value, locale)
  }
}

function toNumber(value: unknown): number {
  if (typeof value === 'number') return value
  if (typeof value === 'string' && value.trim() !== '') {
    const n = Number(value)
    return Number.isFinite(n) ? n : 0
  }
  return 0
}

/** 结果单元格的显示文本（后端值只可能是 int64 / string / null）。 */
export function formatCell(col: ResultColumn, value: unknown, locale: string): string {
  if (value === null || value === undefined || value === '') return ''
  if (col.role === 'metric') return formatByUnit(col.unit, toNumber(value), locale)
  if (col.kind === 'int' || col.kind === 'num') {
    return col.kind === 'num' ? formatByUnit(metricGuess(col), toNumber(value), locale) : intText(toNumber(value), locale)
  }
  return String(value)
}

/** 数值类维度没有量纲字段，按 key 后缀猜单位（*_cent / *_milli / *_micro）。 */
function metricGuess(col: { key: string; unit?: MetricUnit }): MetricUnit {
  if (col.unit) return col.unit
  if (col.key.endsWith('_cent')) return 'cent'
  if (col.key.endsWith('_milli')) return 'milli'
  if (col.key.endsWith('_micro')) return 'micro'
  return 'int'
}

/** 合计行：整表合计按度量列的 key 取，绝不用当页数据相加冒充。 */
export function formatTotal(col: ResultColumn, totals: Record<string, number> | undefined, locale: string): string {
  if (col.role !== 'metric' || !totals) return ''
  const v = totals[col.key]
  if (v === undefined || v === null) return ''
  return formatByUnit(col.unit, Number(v), locale)
}
