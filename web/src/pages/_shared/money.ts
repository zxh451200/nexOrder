/**
 * 定点数 <-> 显示值 的换算（sales / purchase 等单据类页面共用）。
 *
 * 后端存的全是整数（分 / 1e-3 数量 / 1e-4 元单价 / 1e-6 税率），
 * 这里只做显示与录入的换算，绝不参与合计：合计一律后端按明细重算，
 * 否则前端一次四舍五入就会让「合计」和「明细相加」在页面上自相矛盾。
 *
 * 换算走十进制字符串而不是浮点：0.1 * 100 在 double 里不等于 10，
 * 用 number 直接乘除会偶发少一分。
 *
 * 这份助手原先在 pages/sales/money.ts，现在提到 _shared 作为唯一实现：
 * 采购与销售用的是同一套后端定点口径，各留一份迟早会算出两个结果。
 */

/** 按小数位把十进制字符串放大成整数（超出位数按四舍五入补齐）。非法输入返回 null。 */
export function parseScaled(text: string, decimals: number): number | null {
  const s = String(text ?? '').trim().replace(/[,\s]/g, '')
  if (!s) return null
  const m = /^(-?)(\d*)(?:\.(\d*))?$/.exec(s)
  if (!m) return null
  const sign = m[1] === '-' ? -1 : 1
  const intPart = m[2] || '0'
  let frac = m[3] ?? ''
  if (frac.length > decimals) {
    // 多出来的位要四舍五入掉：先补齐到 decimals+1 位，再看末位进不进。
    const keep = frac.slice(0, decimals)
    const next = Number(frac[decimals])
    frac = keep
    const base = BigInt(intPart) * BigInt(10 ** decimals) + BigInt(frac || '0')
    const rounded = Number(base) + (next >= 5 ? 1 : 0)
    return sign * rounded
  }
  frac = frac.padEnd(decimals, '0')
  const value = Number(intPart) * 10 ** decimals + Number(frac || 0)
  return sign * value
}

/** 把后端整数缩小成固定小数位的字符串（用于输入框回显，不四舍五入、不截断）。 */
export function formatScaled(value: number, decimals: number): string {
  const n = Number.isFinite(value) ? Math.trunc(value) : 0
  const neg = n < 0
  const abs = Math.abs(n)
  const d = decimals > 0 ? 10 ** decimals : 1
  const whole = Math.floor(abs / d)
  const frac = String(abs % d).padStart(decimals, '0')
  const s = decimals > 0 ? `${whole}.${frac}` : String(whole)
  return neg ? `-${s}` : s
}

/** 金额（分）。 */
export const centsToText = (cent: number) => formatScaled(cent, 2)
export const textToCents = (t: string) => parseScaled(t, 2)

/** 金额（分）的千分位显示。 */
export function moneyText(cent: number, locale = 'zh-CN'): string {
  return new Intl.NumberFormat(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format((cent ?? 0) / 100)
}

/** 数量（1e-3）：去掉尾零，1.500 -> 1.5，避免表格被无意义的零撑宽。 */
export function qtyText(milli: number): string {
  const s = formatScaled(milli ?? 0, 3)
  return s.includes('.') ? s.replace(/\.?0+$/, '') || '0' : s
}
export const textToQtyMilli = (t: string) => parseScaled(t, 3)

/** 单价（1e-4 元）。 */
export const priceText = (micro: number) => formatScaled(micro ?? 0, 4)
export const textToPriceMicro = (t: string) => parseScaled(t, 4)

/** 税率：后端存 1e-6 的比率（13% = 130000），界面按百分数录入。 */
export const rateText = (micro: number) => {
  const s = formatScaled((micro ?? 0) / 100, 2) // 130000 -> 1300 -> "13.00"
  return s.replace(/\.?0+$/, '') || '0'
}
export const textToRateMicro = (t: string) => {
  const pct = parseScaled(t, 2)
  return pct === null ? null : pct * 100
}

/**
 * 行金额预览（分）。与 internal/pkg 里的后端公式同一口径，只用于「边输边看」，
 * 提交后仍以返回值为准：后端才是合计的唯一主人。
 */
export function previewLine(qtyMilli: number, priceMicro: number, discountCent: number, taxRateMicro: number) {
  const product = Math.round(qtyMilli * priceMicro) // 两位都在 int64 安全区，且此处只用于预览
  const amount = Math.round(product / 100000 + Number.EPSILON)
  const net = amount - discountCent
  const tax = Math.round((net * taxRateMicro) / 1e6 + Number.EPSILON)
  return { amount, net, tax, total: net + tax }
}
