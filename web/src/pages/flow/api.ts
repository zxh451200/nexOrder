import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

/**
 * 字段口径逐条对齐 internal/modules/flow 的 dto.go（以 json tag 为准）。
 *
 * 两条约定：
 *  - 雪花 ID 在 JSON 里是字符串，前端只透传，绝不当数值运算。
 *  - 审批方式 / 审批人来源 / 任务状态的取值主人是字典 biz_flow_mode / biz_approver_source /
 *    biz_flow_task_status（后端 define.go 与 bizdict 已有测试把两边焊死）。
 *    所以这里只把值当 string 透传，渲染一律走 DictSelect / DictTag，前端不再抄一份取值数组。
 */

/** dto.NodeView */
export interface FlowNode {
  id: string
  nodeNo: number
  name: string
  mode: string
  approverSource: string
  approverRefs: string[]
  approverNames: string[]
  amountFromCent: number
  amountToCent: number
  timeoutHours: number
  remark: string
}

/** dto.FlowView（列表行只有 nodeCount，nodes 只在详情里返回） */
export interface Flow {
  id: string
  code: string
  name: string
  docType: string
  enabled: boolean
  remark: string
  nodeCount: number
  nodes?: FlowNode[]
}

/** dto.NodeForm */
export interface NodeForm {
  nodeNo: number
  name: string
  mode: string
  approverSource: string
  approverRefs: string[]
  amountFromCent: number
  amountToCent: number
  timeoutHours: number
  remark: string
}

/** dto.FlowForm（节点随流程一起整体提交） */
export interface FlowForm {
  code: string
  name: string
  docType: string
  enabled: boolean
  remark: string
  nodes: NodeForm[]
}

/** dto.TaskView */
export interface FlowTask {
  id: string
  flowId: string
  flowName: string
  nodeNo: number
  nodeName: string
  mode: string
  docType: string
  docId: string
  docCode: string
  docAmountCent: number
  docStatus: string
  approverId: string
  approverName: string
  status: string
  comment: string
  originApproverId: string
  addedBy: string
  transferNote: string
  decidedAt: string | null
  createdAt: string
  /** 后端给出的「是否属于当前待办节点」：能不能处理它只看这个字段，前端不判状态机 */
  isCurrent: boolean
}

/** dto.DocView（我的申请 / 审批轨迹共用） */
export interface FlowDoc {
  docType: string
  docId: string
  code: string
  docDate: string
  status: string
  ownerId: string
  ownerName: string
  amountCent: number
  flowName: string
  currentNodeNo: number
  currentNodes?: string[]
  tasks?: FlowTask[]
}

/** dto.RequiredView */
export interface FlowRequired {
  docType: string
  amountCent: number
  required: boolean
  reason: string
  flowId: string
  flowName: string
  nodes: FlowNode[]
}

/** dto.SubmitResult */
export interface SubmitResult {
  required: boolean
  reason: string
  docType: string
  docId: string
  status: string
  flowName: string
  tasks: FlowTask[]
}

/** dto.DecideResult */
export interface DecideResult {
  taskId: string
  nodePassed: boolean
  docStatus: string
  nextNodeNo: number
  remainingInNode: number
}

/** GET /flow/doc-types 的返回体（本模块认识的单据类型，取值来自后端常量表） */
export interface DocTypeResult {
  docTypes: string[]
}

/** 列表条件：keyword / docType / page / pageSize（后端 handler.listQuery） */
export type FlowQuery = PageQuery

/** 待办条件：再加 status（任务状态字典值）与 scope=all */
export type TaskQuery = PageQuery & { status?: string; scope?: string }

/** 我的申请条件：keyword=单号 / docType / scope */
export type MyDocQuery = PageQuery

const KEY = ['flow'] as const

export function useFlowList(query: FlowQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Flow>>('/flows', query),
    placeholderData: keepPreviousData,
  })
}

/** 详情带节点（GET /flows/:id） */
export function useFlow(id: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'detail', id ?? ''],
    queryFn: () => api.get<Flow>(`/flows/${id}`),
    enabled: !!id,
  })
}

export function useSaveFlow() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: FlowForm }) =>
      id ? api.put<Flow>(`/flows/${id}`, data) : api.post<Flow>('/flows', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 后端只有 DELETE /flows/:id，没有批量删除，所以一次只删一条 */
export function useDeleteFlow() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del<null>(`/flows/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDocTypes() {
  return useQuery({
    queryKey: [...KEY, 'doc-types'],
    queryFn: () => api.get<DocTypeResult>('/flow/doc-types'),
    staleTime: 5 * 60 * 1000,
  })
}

/** 某单据类型（可选金额）是否存在可用流程：GET /flow/required */
export function useRequired(docType: string | undefined, amountCent: number | undefined, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'required', docType ?? '', amountCent ?? 0],
    queryFn: () => api.get<FlowRequired>('/flow/required', { docType, amountCent: String(amountCent ?? 0) }),
    enabled: enabled && !!docType,
  })
}

/** POST /flow/submit：提交送审（驳回后重新送审也走它，新起一轮待办） */
export function useSubmitDoc() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { docType: string; docId: string }) => api.post<SubmitResult>('/flow/submit', body),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** POST /flow/tasks/:id/decide：body 是 dto.DecideForm（approve 布尔 + comment） */
export function useDecideTask() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, approve, comment }: { id: string; approve: boolean; comment: string }) =>
      api.post<DecideResult>(`/flow/tasks/${id}/decide`, { approve, comment }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** POST /flow/tasks/:id/transfer：把当前待办改派给别的在职用户 */
export function useTransferTask() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, toUserId, comment }: { id: string; toUserId: string; comment: string }) =>
      api.post<FlowTask>(`/flow/tasks/${id}/transfer`, { toUserId, comment }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** POST /flow/tasks/:id/add-sign：在当前节点追加一个审批人 */
export function useAddSignTask() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, userId, comment }: { id: string; userId: string; comment: string }) =>
      api.post<FlowTask>(`/flow/tasks/${id}/add-sign`, { userId, comment }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** POST /flow/docs/:docType/:docId/withdraw：发起人撤回审批中的单据 */
export function useWithdrawDoc() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ docType, docId }: { docType: string; docId: string }) =>
      api.post<{ status: string }>(`/flow/docs/${docType}/${docId}/withdraw`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/**
 * 待办列表。
 * 我的待办 = GET /flow/tasks；全部待办 = GET /flow/tasks/all 且必须带 scope=all，
 * 因为后端 handler.listQuery 是按查询参数 scope 决定「只看自己」还是「全租户」的。
 */
export function useTaskList(scope: 'mine' | 'all', query: TaskQuery) {
  const all = scope === 'all'
  return useQuery({
    queryKey: [...KEY, 'tasks', scope, query],
    queryFn: () => api.get<Page<FlowTask>>(all ? '/flow/tasks/all' : '/flow/tasks', { ...query, scope: all ? 'all' : undefined }),
    placeholderData: keepPreviousData,
  })
}

/** 我提交的单据（后端按单据归属人 + 数据范围裁剪）：GET /flow/docs */
export function useMyDocs(query: MyDocQuery) {
  return useQuery({
    queryKey: [...KEY, 'docs', query],
    queryFn: () => api.get<Page<FlowDoc>>('/flow/docs', query),
    placeholderData: keepPreviousData,
  })
}

/** 审批轨迹：GET /flow/trace/:id?docType=（:id 是单据 ID，docType 必带） */
export function useTrace(docType: string | undefined, docId: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'trace', docType ?? '', docId ?? ''],
    queryFn: () => api.get<FlowDoc>(`/flow/trace/${docId}`, { docType }),
    enabled: !!docType && !!docId,
    gcTime: 0,
  })
}
