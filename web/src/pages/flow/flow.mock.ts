import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Page } from '@/framework/request/types'
import type { DecideResult, Flow, FlowDoc, FlowForm, FlowNode, FlowRequired, FlowTask, SubmitResult } from './api'

/**
 * 契约与 internal/modules/flow 对齐：路径、字段名、取值都按 dto.go / module.go 抄，
 * 接上真接口时页面不用改一行。单据类型取自后端 docMetas，状态推进口径与 docflow 一致。
 */

const DOC_TYPES = ['sales_order', 'sales_return', 'purchase_order', 'purchase_return', 'sales_out', 'purchase_in', 'bill', 'payment']
const NOW = '2025-03-01 09:00:00'

interface Doc {
  docType: string
  docId: string
  code: string
  docDate: string
  status: string
  ownerId: string
  ownerName: string
  amountCent: number
}

let docs: Doc[] = [
  { docType: 'sales_order', docId: '1880000000000000101', code: 'SO20250301001', docDate: '2025-03-01', status: 'submitted', ownerId: '1', ownerName: '张三', amountCent: 1280000 },
  { docType: 'purchase_order', docId: '1880000000000000102', code: 'PO20250228007', docDate: '2025-02-28', status: 'approved', ownerId: '1', ownerName: '张三', amountCent: 4500000 },
  { docType: 'bill', docId: '1880000000000000103', code: 'BL20250220003', docDate: '2025-02-20', status: 'rejected', ownerId: '1', ownerName: '张三', amountCent: 320000 },
]

const node = (nodeNo: number, name: string, mode: string, source: string, refs: string[], names: string[], from: number, to: number): FlowNode => ({
  id: genId(), nodeNo, name, mode, approverSource: source, approverRefs: refs, approverNames: names,
  amountFromCent: from, amountToCent: to, timeoutHours: 24, remark: '',
})

let flows: Flow[] = [
  {
    id: '1880000000000000001', code: 'FLOW_SALES', name: '销售订单审批', docType: 'sales_order', enabled: true, remark: '按金额分级', nodeCount: 2,
    nodes: [node(1, '主管审批', 'or_sign', 'role', ['3'], ['部门主管'], 0, 0), node(2, '总经理审批', 'countersign', 'user', ['7', '8'], ['李总', '王总'], 1000000, 0)],
  },
  {
    id: '1880000000000000002', code: 'FLOW_PURCHASE', name: '采购订单审批', docType: 'purchase_order', enabled: true, remark: '', nodeCount: 1,
    nodes: [node(1, '采购经理审批', 'or_sign', 'dept', ['2'], ['采购部'], 0, 0)],
  },
]

let tasks: FlowTask[] = [
  { id: '1880000000000000201', flowId: '1880000000000000001', flowName: '销售订单审批', nodeNo: 1, nodeName: '主管审批', mode: 'or_sign', docType: 'sales_order', docId: '1880000000000000101', docCode: 'SO20250301001', docAmountCent: 1280000, docStatus: 'submitted', approverId: '1', approverName: '张三', status: 'pending', comment: '', originApproverId: '0', addedBy: '0', transferNote: '', decidedAt: null, createdAt: NOW, isCurrent: true },
  { id: '1880000000000000202', flowId: '1880000000000000001', flowName: '销售订单审批', nodeNo: 2, nodeName: '总经理审批', mode: 'countersign', docType: 'sales_order', docId: '1880000000000000101', docCode: 'SO20250301001', docAmountCent: 1280000, docStatus: 'submitted', approverId: '1', approverName: '张三', status: 'pending', comment: '', originApproverId: '0', addedBy: '0', transferNote: '', decidedAt: null, createdAt: NOW, isCurrent: false },
  { id: '1880000000000000203', flowId: '1880000000000000002', flowName: '采购订单审批', nodeNo: 1, nodeName: '采购经理审批', mode: 'or_sign', docType: 'purchase_order', docId: '1880000000000000102', docCode: 'PO20250228007', docAmountCent: 4500000, docStatus: 'approved', approverId: '1', approverName: '张三', status: 'approved', comment: '同意', originApproverId: '0', addedBy: '0', transferNote: '', decidedAt: NOW, createdAt: NOW, isCurrent: false },
]

const findFlow = (id: string) => flows.find((f) => f.id === id) ?? mockError(404, 'flow not found')
const findTask = (id: string) => tasks.find((t) => t.id === id) ?? mockError(404, 'task not found')
const flowOf = (docType: string) => flows.find((f) => f.docType === docType && f.enabled)
const docOf = (docType: string, docId: string) => docs.find((d) => d.docType === docType && d.docId === docId)
const openOf = (docType: string, docId: string) => tasks.filter((t) => t.docType === docType && t.docId === docId && t.status === 'pending')
const chainOf = (docType: string, amount: number) => (flowOf(docType)?.nodes ?? []).filter((n) => amount >= n.amountFromCent && (n.amountToCent === 0 || amount <= n.amountToCent)).sort((a, b) => a.nodeNo - b.nodeNo)

function paged<T>(rows: T[], q: Record<string, unknown>): Page<T> {
  const page = Math.max(1, Number(q.page) || 1)
  const pageSize = Math.max(1, Number(q.pageSize) || 10)
  return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
}

const asDocView = (d: Doc): FlowDoc => {
  const open = openOf(d.docType, d.docId)
  const names = [...new Set(open.map((t) => t.nodeName))]
  const flow = flowOf(d.docType)
  return { ...d, flowName: flow?.name ?? '', currentNodeNo: open.reduce((m, t) => Math.min(m, t.nodeNo), Number.MAX_SAFE_INTEGER) || 0, currentNodes: names }
}

function refreshCurrent() {
  for (const t of tasks) {
    const open = openOf(t.docType, t.docId)
    const min = open.length ? Math.min(...open.map((x) => x.nodeNo)) : 0
    t.isCurrent = t.status === 'pending' && t.nodeNo === min
  }
}

defineMock([
  { method: 'GET', url: '/flow/doc-types', handler: () => ({ docTypes: DOC_TYPES }) },
  {
    method: 'GET',
    url: '/flow/required',
    handler: ({ query }): FlowRequired => {
      const docType = String(query.docType ?? '')
      const amountCent = Number(query.amountCent ?? 0)
      const flow = flowOf(docType)
      const nodes = chainOf(docType, amountCent)
      return { docType, amountCent, required: !!flow && nodes.length > 0, reason: flow ? '' : 'no enabled flow for this document type', flowId: flow?.id ?? '0', flowName: flow?.name ?? '', nodes }
    },
  },
  {
    method: 'POST',
    url: '/flow/submit',
    handler: ({ body }): SubmitResult => {
      const doc = docOf(String(body.docType), String(body.docId))
      if (!doc) mockError(404, 'doc not found')
      const chain = chainOf(doc.docType, doc.amountCent)
      const flow = flowOf(doc.docType)
      doc.status = chain.length ? 'submitted' : 'approved'
      const first = chain[0]
      if (first) {
        for (const ref of first.approverRefs ?? []) {
          tasks = [...tasks, { id: genId(), flowId: flow?.id ?? '0', flowName: flow?.name ?? '', nodeNo: first.nodeNo, nodeName: first.name, mode: first.mode, docType: doc.docType, docId: doc.docId, docCode: doc.code, docAmountCent: doc.amountCent, docStatus: doc.status, approverId: ref, approverName: first.approverNames?.[first.approverRefs.indexOf(ref)] ?? ref, status: 'pending', comment: '', originApproverId: '0', addedBy: '0', transferNote: '', decidedAt: null, createdAt: NOW, isCurrent: true }]
        }
      }
      refreshCurrent()
      return { required: chain.length > 0, reason: '', docType: doc.docType, docId: doc.docId, status: doc.status, flowName: flow?.name ?? '', tasks: tasks.filter((t) => t.docId === doc.docId && t.status === 'pending') }
    },
  },
  {
    method: 'GET',
    url: '/flow/tasks',
    handler: ({ query }) => {
      const all = String(query.scope) === 'all'
      let rows = tasks.filter((t) => (all ? true : t.approverId === '1'))
      if (query.status) rows = rows.filter((t) => t.status === query.status)
      if (!query.status && !all) rows = rows.filter((t) => t.status === 'pending')
      if (query.docType) rows = rows.filter((t) => t.docType === query.docType)
      return paged(rows, query)
    },
  },
  { method: 'GET', url: '/flow/tasks/all', handler: ({ query }) => paged(tasks, query) },
  {
    method: 'POST',
    url: '/flow/tasks/:id/decide',
    handler: ({ params, body }): DecideResult => {
      const t = findTask(params.id)
      t.status = body.approve ? 'approved' : 'rejected'
      t.comment = String(body.comment ?? '')
      t.decidedAt = NOW
      const doc = docOf(t.docType, t.docId)
      const open = openOf(t.docType, t.docId)
      const min = open.length ? Math.min(...open.map((x) => x.nodeNo)) : 0
      const nodeOpen = open.filter((x) => x.nodeNo === min).length
      if (doc) doc.status = !body.approve ? 'rejected' : nodeOpen === 0 ? 'approved' : 'submitted'
      for (const x of tasks) if (x.docType === t.docType && x.docId === t.docId) x.docStatus = doc?.status ?? ''
      refreshCurrent()
      return { taskId: t.id, nodePassed: nodeOpen === 0, docStatus: doc?.status ?? '', nextNodeNo: min, remainingInNode: nodeOpen }
    },
  },
  {
    method: 'POST',
    url: '/flow/tasks/:id/transfer',
    handler: ({ params, body }): FlowTask => {
      const t = findTask(params.id)
      if (t.status !== 'pending') mockError(409, 'task already decided')
      t.originApproverId = t.approverId
      t.approverId = String(body.toUserId ?? '')
      t.approverName = t.approverId
      t.transferNote = String(body.comment ?? '')
      refreshCurrent()
      return t
    },
  },
  {
    method: 'POST',
    url: '/flow/tasks/:id/add-sign',
    handler: ({ params, body }): FlowTask => {
      const t = findTask(params.id)
      if (t.status !== 'pending') mockError(409, 'task already decided')
      const row: FlowTask = {
        ...t, id: genId(), approverId: String(body.userId ?? ''), approverName: String(body.userId ?? ''),
        addedBy: t.approverId, comment: '', transferNote: String(body.comment ?? ''), decidedAt: null, createdAt: NOW,
      }
      tasks = [...tasks, row]
      refreshCurrent()
      return row
    },
  },
  {
    method: 'POST',
    url: '/flow/docs/:docType/:docId/withdraw',
    handler: ({ params }) => {
      const doc = docOf(params.docType, params.docId)
      if (!doc) mockError(404, 'doc not found')
      if (doc.status !== 'submitted') mockError(409, 'not submitted')
      for (const t of tasks) {
        if (t.docType === doc.docType && t.docId === doc.docId && t.status === 'pending') {
          t.status = 'skipped'
          t.comment = '发起人撤回'
          t.decidedAt = NOW
        }
      }
      doc.status = 'draft'
      for (const t of tasks) if (t.docType === doc.docType && t.docId === doc.docId) t.docStatus = 'draft'
      refreshCurrent()
      return { status: 'draft' }
    },
  },
  { method: 'GET', url: '/flow/docs', handler: ({ query }) => paged(docs.map(asDocView), query) },  {
    method: 'GET',
    url: '/flow/trace/:id',
    handler: ({ params, query }) => {
      const doc = docOf(String(query.docType), params.id)
      if (!doc) mockError(404, 'doc not found')
      const rows = tasks.filter((t) => t.docType === doc.docType && t.docId === doc.docId).sort((a, b) => a.nodeNo - b.nodeNo || a.createdAt.localeCompare(b.createdAt))
      return { ...asDocView(doc), tasks: rows }
    },
  },
  {
    method: 'GET',
    url: '/flows',
    handler: ({ query }) => {
      let rows = flows.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((f) => f.code.toLowerCase().includes(kw) || f.name.toLowerCase().includes(kw))
      if (query.docType) rows = rows.filter((f) => f.docType === query.docType)
      return paged(rows.map((f) => ({ ...f, nodes: undefined, nodeCount: (f.nodes ?? []).length })), query)
    },
  },
  { method: 'GET', url: '/flows/:id', handler: ({ params }) => findFlow(params.id) },
  {
    method: 'POST',
    url: '/flows',
    handler: ({ body }) => {
      const f = body as FlowForm
      const row: Flow = { id: genId(), code: f.code, name: f.name, docType: f.docType, enabled: f.enabled, remark: f.remark, nodeCount: f.nodes.length, nodes: f.nodes.map((n, i) => node(n.nodeNo || i + 1, n.name, n.mode, n.approverSource, n.approverRefs, n.approverRefs, n.amountFromCent, n.amountToCent)) }
      flows = [...flows, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/flows/:id',
    handler: ({ params, body }) => {
      const cur = findFlow(params.id)
      const f = body as FlowForm
      Object.assign(cur, { ...f, nodeCount: f.nodes.length, nodes: f.nodes.map((n, i) => node(n.nodeNo || i + 1, n.name, n.mode, n.approverSource, n.approverRefs, n.approverRefs, n.amountFromCent, n.amountToCent)) })
      return cur
    },
  },
  {
    method: 'DELETE',
    url: '/flows/:id',
    handler: ({ params }) => {
      // 与后端 DeleteFlow 同一口径：还有 pending 任务在跑的流程不许删，否则待办变孤任务
      if (tasks.some((t) => t.flowId === params.id && t.status === 'pending')) mockError(409, 'flow still has pending tasks')
      flows = flows.filter((f) => f.id !== params.id)
      return null
    },
  },
])
