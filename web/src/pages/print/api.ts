import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, api, http } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

/** 打印元素：字段名与后端 element.go 的 json tag 一致（坐标单位 mm，原点左上角）。 */
export interface PrintElement {
  key: string
  x: number
  y: number
  w: number
  h: number
  font_size: number
  bold: boolean
  align: string
  format: string
  source: string
}

export interface PrintTemplate {
  id: string
  code: string
  name: string
  docType: string
  docTitle: string
  pageSize: string
  orientation: string
  marginTopMm: number
  marginBottomMm: number
  marginLeftMm: number
  marginRightMm: number
  headerText: string
  footerText: string
  showLogo: boolean
  elements: PrintElement[]
  enabled: boolean
  remark: string
  createdAt: string
  updatedAt: string
}

/** 新增/修改模板的请求体（TemplateForm）。enabled 后端是 *bool，这里必须带上。 */
export interface PrintTemplateForm {
  code: string
  name: string
  docType: string
  pageSize: string
  orientation: string
  marginTopMm: number
  marginBottomMm: number
  marginLeftMm: number
  marginRightMm: number
  headerText: string
  footerText: string
  showLogo: boolean
  elements: PrintElement[]
  enabled: boolean
  remark: string
}

/** /docprint/doc-types 的一项：可打印单据与其可引用字段。 */
export interface DocField {
  namespace: string
  key: string
  label: string
  kind: string
}

export interface DocTypeMeta {
  docType: string
  title: string
  fields: DocField[]
  formats: string[]
}

export interface PrintLog {
  id: string
  docType: string
  docId: string
  docCode: string
  templateCode: string
  operatorId: string
  copies: number
  /** "0" = 该记录没有产物文件 */
  fileId: string
  printedAt: string
  remark: string
}

export interface RenderRequest {
  templateId: string
  docType: string
  docId: string
  copies: number
  preview: boolean
}

export interface BatchRequest {
  templateId: string
  docType: string
  docIds: string[]
  copies: number
}

export type TemplateQuery = PageQuery
export type LogQuery = PageQuery

const TPL_KEY = ['docprint', 'templates'] as const

export function useDocTypes() {
  return useQuery({
    queryKey: ['docprint', 'doc-types'],
    queryFn: () => api.get<DocTypeMeta[]>('/docprint/doc-types'),
    staleTime: 300_000,
  })
}

export function useTemplateList(query: TemplateQuery) {
  return useQuery({
    queryKey: [...TPL_KEY, 'list', query],
    queryFn: () => api.get<Page<PrintTemplate>>('/docprint/templates', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveTemplate() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: PrintTemplateForm }) =>
      id ? api.put<PrintTemplate>(`/docprint/templates/${id}`, data) : api.post<PrintTemplate>('/docprint/templates', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: TPL_KEY }),
  })
}

export function useDeleteTemplates() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) => api.del(`/docprint/templates/${ids[0]}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: TPL_KEY }),
  })
}

/** 保存前的校验：后端不合法时抛 ApiError，message 就是后端原文。 */
export function useValidateTemplate() {
  return useMutation({
    mutationFn: (data: PrintTemplateForm) => api.post<{ valid: boolean }>('/docprint/validate', data, { silent: true }),
  })
}

export function usePrintLogs(query: LogQuery) {
  return useQuery({
    queryKey: ['docprint', 'logs', query],
    queryFn: () => api.get<Page<PrintLog>>('/docprint/logs', query),
    placeholderData: keepPreviousData,
  })
}

/** 渲染返回的是 PDF 二进制，不是 JSON 包一层：非 PDF 时把后端错误原文抛出去。 */
async function toPdfBlob(data: unknown): Promise<Blob> {
  if (data instanceof Blob) {
    if (data.type.includes('json')) {
      const text = await data.text()
      let message = text
      try {
        const parsed = JSON.parse(text) as { message?: string }
        if (parsed.message) message = parsed.message
      } catch {
        // 不是 JSON 就原样抛出，别把后端的话改写成我们自己的
      }
      throw new ApiError(-1, message)
    }
    return data
  }
  throw new ApiError(-1, String(data ?? ''))
}

export async function renderPdf(req: RenderRequest): Promise<Blob> {
  const res = await http.post('/docprint/render', req, { responseType: 'blob', timeout: 120_000, silent: true })
  return toPdfBlob(res.data)
}

export async function fetchLogFile(id: string): Promise<Blob> {
  const res = await http.get(`/docprint/logs/${id}/file`, { responseType: 'blob', timeout: 120_000, silent: true })
  return toPdfBlob(res.data)
}

/** 批量打印只受理任务，产物去导出中心（路径 jobs）看进度。 */
export function useBatchPrint() {
  return useMutation({
    mutationFn: (req: BatchRequest) => api.post<{ jobId: string }>('/docprint/batch', req, { silent: true }),
  })
}
