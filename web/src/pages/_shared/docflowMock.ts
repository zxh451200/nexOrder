/**
 * mock 用的单据状态机，逐条对齐后端 internal/pkg/docflow 的 matrix。
 *
 * 只给 *.mock.ts 用：后端不可用时页面也要能演出「这个状态下有哪些按钮可点」，
 * 否则 mock 出来的界面和真接口是两回事，接上后端就全塌。
 *
 * sales 与 purchase 走的是同一个 docflow 实例，所以这份矩阵两边共用一份，
 * 后端改了矩阵时只需要跟着改这一个文件。
 */

export const DOC_STATUS = {
  draft: 'draft',
  submitted: 'submitted',
  approved: 'approved',
  rejected: 'rejected',
  partiallyDone: 'partially_done',
  done: 'done',
  reversed: 'reversed',
  voided: 'voided',
} as const

interface Rule {
  from: string
  action: string
  to: string
}

/** 与 docflow.go 的 matrix 一一对应，顺序也保持一致便于比对。 */
const matrix: Rule[] = [
  { from: DOC_STATUS.draft, action: 'submit', to: DOC_STATUS.submitted },
  { from: DOC_STATUS.submitted, action: 'approve', to: DOC_STATUS.approved },
  { from: DOC_STATUS.submitted, action: 'reject', to: DOC_STATUS.rejected },
  { from: DOC_STATUS.rejected, action: 'submit', to: DOC_STATUS.submitted },
  { from: DOC_STATUS.approved, action: 'unapprove', to: DOC_STATUS.draft },
  { from: DOC_STATUS.approved, action: 'finish', to: DOC_STATUS.done },
  { from: DOC_STATUS.approved, action: 'reverse', to: DOC_STATUS.reversed },
  { from: DOC_STATUS.done, action: 'reverse', to: DOC_STATUS.reversed },
  { from: DOC_STATUS.draft, action: 'void', to: DOC_STATUS.voided },
  { from: DOC_STATUS.rejected, action: 'void', to: DOC_STATUS.voided },
  { from: DOC_STATUS.partiallyDone, action: 'finish', to: DOC_STATUS.done },
]

/** 某状态下可做的动作，等价于 docflow.Allowed(from)。 */
export function mockAllowedActions(from: string): string[] {
  return matrix.filter((r) => r.from === from).map((r) => r.action)
}

/** 执行动作后的目标状态；不在矩阵里返回 null，等价于后端的 ErrIllegalTransition。 */
export function mockNextStatus(from: string, action: string): string | null {
  const hit = matrix.find((r) => r.from === from && r.action === action)
  return hit ? hit.to : null
}

/** 哪些状态还能改内容：与后端 editableStatus 一致（草稿、已驳回）。 */
export const mockEditable = (status: string) => status === DOC_STATUS.draft || status === DOC_STATUS.rejected

/** 哪些状态能退货：已审核/部分完成/已完成才可能有可退量，等价于后端 returnableStatus。 */
export const mockReturnable = (status: string) =>
  status === DOC_STATUS.approved || status === DOC_STATUS.partiallyDone || status === DOC_STATUS.done
