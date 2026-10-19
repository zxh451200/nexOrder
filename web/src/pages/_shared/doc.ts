/**
 * 单据类页面（sales / purchase）共用的动作词汇表与日期显示。
 *
 * 动作名单与顺序对齐后端 internal/pkg/docflow 的矩阵，以及
 * internal/modules/<模块>/module.go 里注册的动作路由：
 * submit / approve / reject / unapprove / void / reverse / finish。
 *
 * 这里只放「有哪几个动作、怎么排序、哪个算危险动作」这类展示信息。
 * 「某状态能不能做某动作」一律以后端返回的 actions / editable / returnable 为准：
 * 状态机只有一份，写在服务层，前端再抄一遍就会变成第二份规则，改一处漏一处。
 */

export type DocAction = 'submit' | 'approve' | 'reject' | 'unapprove' | 'void' | 'reverse' | 'finish'

/** 全部动作（与后端 POST /<资源>/:id/<动作> 及权限码 <模块>:<动作> 同名）。 */
export const docActions: DocAction[] = ['submit', 'approve', 'reject', 'unapprove', 'void', 'reverse', 'finish']

/** 详情页按钮的渲染顺序：常规动作在前，危险动作（作废、红冲）放最后。 */
export const actionOrder: DocAction[] = ['submit', 'approve', 'reject', 'unapprove', 'finish', 'void', 'reverse']

/** 视觉上需要强调风险的动作用 destructive 样式。 */
export const destructiveActions: DocAction[] = ['reject', 'void', 'reverse']

/** 动作名 -> 该模块 locales 里的 `sales.action.submit` 之类 key。 */
export const actionKey = (ns: string, a: DocAction) => `${ns}.action.${a}`

const dateFmtCache = new Map<string, Intl.DateTimeFormat>()
const dateTimeFmtCache = new Map<string, Intl.DateTimeFormat>()

function dateFormat(lang: string, withTime: boolean) {
  const cache = withTime ? dateTimeFmtCache : dateFmtCache
  const hit = cache.get(lang)
  if (hit) return hit
  const f = new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' })
  cache.set(lang, f)
  return f
}

/**
 * 后端时间字段在不同引擎/接口下可能是 `2025-03-01`、`2025-03-01 10:00:00` 或 ISO 串，
 * 这里统一成当前语言的日期显示；解析不出来就原样显示，不抛错。
 */
export function fmtDate(value: string | null | undefined, lang: string, withTime = false): string {
  if (!value) return ''
  const raw = String(value)
  const d = new Date(raw.length === 10 ? `${raw}T00:00:00` : raw.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return raw
  return dateFormat(lang, withTime).format(d)
}

/** 只取yyyy-mm-dd 原样部分（用于表单回填 DatePicker）。 */
export const datePart = (value: string | null | undefined): string => (value ? String(value).slice(0, 10) : '')

/**
 * 触控目标补高：框架的 Input / Button 在移动端是 h-10（40px），
 * 单据行里要点删行、又要连续输入数量与单价，40px 的手指命中率不够。
 * 这里只覆盖我们自己画的那几个控件（桌面维持框架的 md:h-9 不变），
 * 框架骨架本身是只读的，不去动它。
 */
export const touchInput = 'h-11 md:h-9'
