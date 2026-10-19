/**
 * 定义表单的取值与提交前校验：放在组件外面，编辑器文件只管渲染。
 *
 * 这里只做「明显不成立」的拦截（空名、空数据集、没选度量、条件填一半），
 * 真正的把关仍是后端：白名单与两个引擎的编译都在 Save 里跑，
 * 前端绝不代替 reportset 判断某个字段名能不能用。
 */
import type { FilterInfo, ReportForm, ReportView } from './api'
import { condComplete, normalizeCond } from './FilterEditor'

type T = (key: string) => string

/** 编码会作为运行接口的路径段，格式与后端 internal/modules/report/util.go 的 codeRe 一致。 */
const codeRe = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/

export const emptyForm: ReportForm = {
  code: '',
  name: '',
  dataset: '',
  groupBy: [],
  metrics: [],
  filters: [],
  chart: 'table',
  shared: false,
  enabled: true,
  remark: '',
}

/** View 的三组标识符后端已解析成数组，直接拿来回填表单。 */
export function fromView(v: ReportView): ReportForm {
  return {
    code: v.code,
    name: v.name,
    dataset: v.dataset,
    groupBy: v.groupBy ?? [],
    metrics: v.metrics ?? [],
    filters: (v.filters ?? []).map((c) => ({ field: c.field, op: c.op, values: c.values ?? [] })),
    chart: v.chart || 'table',
    shared: v.shared,
    enabled: v.enabled,
    remark: v.remark ?? '',
  }
}

/** 返回要显示的错误文案；空串表示可以提交。 */
export function validateFormValues(f: ReportForm, fields: FilterInfo[], t: T): string {
  if (!f.name.trim()) return t('report.error.nameRequired')
  if (!f.dataset) return t('report.error.datasetRequired')
  if (f.code.trim() && !codeRe.test(f.code.trim())) return t('report.error.codePattern')
  if (f.metrics.length === 0) return t('report.error.metricRequired')
  if (f.filters.some((c) => !condComplete(c, fields))) return t('report.error.filterIncomplete')
  return ''
}

/** 提交体：文本去首尾空格，条件按操作符收敛值数组（与后端 trim + 白名单同一口径）。 */
export function toBody(f: ReportForm): ReportForm {
  return {
    ...f,
    name: f.name.trim(),
    code: f.code.trim(),
    remark: f.remark.trim(),
    filters: f.filters.map((c) => normalizeCond(c)),
  }
}
