import type { PrintElement, PrintTemplate, PrintTemplateForm } from './api'

/** 模板表单的取值：数字与布尔都按控件需要存成字符串，提交时再转。 */
export interface Values {
  code: string
  name: string
  docType: string
  pageSize: string
  orientation: string
  marginTopMm: string
  marginBottomMm: string
  marginLeftMm: string
  marginRightMm: string
  headerText: string
  footerText: string
  showLogo: boolean
  elementsText: string
  enabled: boolean
  remark: string
}

export const PAGE_SIZES = ['A3', 'A4', 'A5', 'LETTER', '100x60', '60x40']
export const MARGIN_FIELDS = ['marginTopMm', 'marginBottomMm', 'marginLeftMm', 'marginRightMm'] as const

export const blank: Values = {
  code: '',
  name: '',
  docType: '',
  pageSize: 'A4',
  orientation: 'portrait',
  marginTopMm: '10',
  marginBottomMm: '10',
  marginLeftMm: '10',
  marginRightMm: '10',
  headerText: '',
  footerText: '',
  showLogo: false,
  elementsText: '[]',
  enabled: true,
  remark: '',
}

const int = (v: string) => Math.trunc(Number(v) || 0)

export function toValues(r: PrintTemplate): Values {
  return {
    ...blank,
    code: r.code,
    name: r.name,
    docType: r.docType,
    pageSize: r.pageSize || 'A4',
    orientation: r.orientation || 'portrait',
    marginTopMm: String(r.marginTopMm ?? 10),
    marginBottomMm: String(r.marginBottomMm ?? 10),
    marginLeftMm: String(r.marginLeftMm ?? 10),
    marginRightMm: String(r.marginRightMm ?? 10),
    headerText: r.headerText ?? '',
    footerText: r.footerText ?? '',
    showLogo: !!r.showLogo,
    elementsText: JSON.stringify(r.elements ?? [], null, 2),
    enabled: !!r.enabled,
    remark: r.remark ?? '',
  }
}

/**
 * elements 文本转数组。只拦「解析不出数组」这一前端必须拦的形态：
 * 元素字段、坐标、类型是否合法都交给 /docprint/validate，前端不复制后端的注册表校验。
 */
export function parseElements(text: string): PrintElement[] {
  const trimmed = text.trim()
  if (!trimmed) return []
  const parsed: unknown = JSON.parse(trimmed)
  if (!Array.isArray(parsed)) throw new Error('elements must be an array')
  return parsed as PrintElement[]
}

export function toBody(v: Values, elements: PrintElement[]): PrintTemplateForm {
  return {
    code: v.code.trim(),
    name: v.name.trim(),
    docType: v.docType,
    pageSize: v.pageSize,
    orientation: v.orientation,
    marginTopMm: int(v.marginTopMm),
    marginBottomMm: int(v.marginBottomMm),
    marginLeftMm: int(v.marginLeftMm),
    marginRightMm: int(v.marginRightMm),
    headerText: v.headerText,
    footerText: v.footerText,
    showLogo: v.showLogo,
    elements,
    enabled: v.enabled,
    remark: v.remark,
  }
}
