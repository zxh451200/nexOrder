import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { DocTypeMeta, PrintTemplate } from './api'

const T = '2025-03-01T10:00:00.000Z'

/** 最小可打开的 PDF（仅 mock 用；真实产物由后端 gopdf 渲染）。 */
const MOCK_PDF = [
  '%PDF-1.4',
  '1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj',
  '2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj',
  '3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>endobj',
  'trailer<</Root 1 0 R>>',
  '%%EOF',
].join('\n')

const pdfBlob = () => new Blob([MOCK_PDF], { type: 'application/pdf' })

const fields = (ns: string, list: [string, string][]) => list.map(([key, label]) => ({ namespace: ns, key, label, kind: 'text' }))

const docTypes: DocTypeMeta[] = [
  {
    docType: 'sales_order',
    title: '销售订单',
    formats: ['text', 'number', 'date', 'money', 'money_cn_upper', 'barcode', 'qrcode', 'table_rows'],
    fields: [
      ...fields('main', [
        ['code', '单据编号'],
        ['doc_date', '单据日期'],
        ['status', '状态'],
        ['customer_name', '客户'],
        ['warehouse_name', '仓库'],
        ['total_amount', '合计金额'],
      ]),
      ...fields('lines', [
        ['line_no', '行号'],
        ['goods_name', '商品名称'],
        ['qty', '数量'],
        ['price', '单价'],
        ['amount', '金额'],
      ]),
      ...fields('agg', [
        ['lines_count', '明细行数'],
        ['total_qty', '数量合计'],
        ['total_amount', '金额合计'],
      ]),
    ],
  },
  {
    docType: 'purchase_order',
    title: '采购订单',
    formats: ['text', 'money', 'table_rows'],
    fields: [
      ...fields('main', [
        ['code', '单据编号'],
        ['doc_date', '单据日期'],
        ['supplier_name', '供应商'],
      ]),
      ...fields('lines', [
        ['goods_name', '商品名称'],
        ['qty', '数量'],
      ]),
      ...fields('agg', [['total_amount', '金额合计']]),
    ],
  },
  {
    docType: 'purchase_in',
    title: '采购入库单',
    formats: ['text', 'money', 'table_rows'],
    fields: [
      ...fields('main', [
        ['code', '单据编号'],
        ['doc_date', '单据日期'],
        ['partner_name', '往来单位'],
      ]),
      ...fields('lines', [['goods_name', '商品名称']]),
      ...fields('agg', [['total_amount', '金额合计']]),
    ],
  },
  {
    docType: 'bill',
    title: '往来账单',
    formats: ['text', 'money'],
    fields: [
      ...fields('main', [
        ['code', '单据编号'],
        ['amount', '账单金额'],
      ]),
      ...fields('agg', [['total_amount', '金额合计']]),
    ],
  },
  {
    // 故意留一个没有列表接口可挑单的类型：前端退化为手填单据 ID
    docType: 'sales_return',
    title: '销售退货单',
    formats: ['text', 'money'],
    fields: [...fields('main', [['code', '单据编号']])],
  },
]

const element = (key: string, source: string, y: number, format = 'text') => ({
  key,
  x: 10,
  y,
  w: 60,
  h: 6,
  font_size: 10.5,
  bold: false,
  align: 'left',
  format,
  source,
})

let templates: PrintTemplate[] = [
  {
    id: '1880000000000001001',
    code: 'SO-A4',
    name: '销售订单标准版',
    docType: 'sales_order',
    docTitle: '销售订单',
    pageSize: 'A4',
    orientation: 'portrait',
    marginTopMm: 10,
    marginBottomMm: 10,
    marginLeftMm: 10,
    marginRightMm: 10,
    headerText: '销售订单',
    footerText: '第 {page} 页',
    showLogo: false,
    elements: [element('code', 'main.code', 20), element('items', 'lines.goods_name', 60, 'table_rows')],
    enabled: true,
    remark: '示例模板',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000001002',
    code: 'PI-A4',
    name: '采购入库单标准版',
    docType: 'purchase_in',
    docTitle: '采购入库单',
    pageSize: 'A4',
    orientation: 'landscape',
    marginTopMm: 12,
    marginBottomMm: 12,
    marginLeftMm: 12,
    marginRightMm: 12,
    headerText: '采购入库单',
    footerText: '',
    showLogo: true,
    elements: [element('code', 'main.code', 20), element('total', 'agg.total_amount', 40, 'money')],
    enabled: true,
    remark: '',
    createdAt: T,
    updatedAt: T,
  },
]

let logs = [
  {
    id: '1880000000000002001',
    docType: 'sales_order',
    docId: '1880000000000003001',
    docCode: 'SO20250301001',
    templateCode: 'SO-A4',
    operatorId: '1000000000000000001',
    copies: 1,
    fileId: '1880000000000004001',
    printedAt: T,
    remark: '同步打印，产物文件 1880000000000004001',
  },
  {
    id: '1880000000000002002',
    docType: 'purchase_in',
    docId: '1880000000000003002',
    docCode: 'PI20250301002',
    templateCode: 'PI-A4',
    operatorId: '1000000000000000001',
    copies: 3,
    fileId: '0',
    printedAt: T,
    remark: '批量打印，模板 PI-A4，产物 print_batch.zip',
  },
]

const findTemplate = (id: string): PrintTemplate => templates.find((x) => x.id === id) ?? (mockError(404, '打印模板不存在') as never)

const pageOf = <T,>(rows: T[], query: Record<string, string>) => {
  const page = Number(query.page ?? 1)
  const pageSize = Number(query.pageSize ?? 10)
  return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
}

defineMock([
  { method: 'GET', url: '/docprint/doc-types', handler: () => docTypes },
  {
    method: 'GET',
    url: '/docprint/templates',
    handler: ({ query }) => {
      let rows = templates.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.code.toLowerCase().includes(kw) || x.name.toLowerCase().includes(kw))
      if (query.docType) rows = rows.filter((x) => x.docType === query.docType)
      if (query.enabled === '1' || query.enabled === 'true') rows = rows.filter((x) => x.enabled)
      return pageOf(rows.sort((a, b) => b.id.localeCompare(a.id)), query)
    },
  },
  { method: 'GET', url: '/docprint/templates/:id', handler: ({ params }) => findTemplate(params.id) },
  {
    method: 'POST',
    url: '/docprint/templates',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const doc = docTypes.find((d) => d.docType === body.docType)
      const row: PrintTemplate = {
        ...blankFromBody(body, doc?.title ?? '', now),
      }
      templates = [row, ...templates]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/docprint/templates/:id',
    handler: ({ params, body }) => {
      const cur = findTemplate(params.id)
      const doc = docTypes.find((d) => d.docType === (body.docType ?? cur.docType))
      const next: PrintTemplate = { ...cur, ...body, id: cur.id, docTitle: doc?.title ?? cur.docTitle, updatedAt: new Date().toISOString() }
      templates = templates.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/docprint/templates/:id',
    handler: ({ params }) => {
      templates = templates.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'POST',
    url: '/docprint/validate',
    handler: ({ body }) => {
      if (!body?.docType) mockError(400, '模板绑定的单据类型  不支持打印')
      if (!Array.isArray(body?.elements)) mockError(400, 'elements 必须是元素对象组成的数组')
      if (body.elements.length > 200) mockError(400, `元素数量 ${body.elements.length} 超过上限 200`)
      const meta = docTypes.find((d) => d.docType === body.docType)
      for (const [i, e] of (body.elements as { key: string; source: string; format?: string }[]).entries()) {
        const raw = String(e.source ?? '')
        if (e.format === 'table_rows' && raw && !raw.includes('.')) {
          const cols = raw.split(',').map((x) => x.trim()).filter(Boolean)
          if (!cols.length) mockError(400, `第 ${i + 1} 个元素：明细表要给列名`)
          for (const c of cols) {
            if (!meta?.fields.some((f) => f.namespace === 'lines' && f.key === c)) {
              mockError(400, `第 ${i + 1} 个元素：列 ${c} 不在 ${body.docType} 的明细字段里`)
            }
          }
          continue
        }
        const [ns, key] = raw.split('.')
        if (!ns || !key) mockError(400, `第 ${i + 1} 个元素：source "${e.source}" 要写成 main.<字段> / lines.<字段> / agg.<字段>`)
        if (!meta?.fields.some((f) => f.namespace === ns && f.key === key)) {
          mockError(400, `第 ${i + 1} 个元素：字段 ${ns}.${key} 不在 ${body.docType} 的可打印字段里`)
        }
      }
      return { valid: true }
    },
  },
  {
    method: 'POST',
    url: '/docprint/render',
    handler: ({ body }) => {
      const tpl = findTemplate(String(body?.templateId ?? ''))
      if (body?.docType && body.docType !== tpl.docType) {
        mockError(400, `模板 ${tpl.code} 绑定的是 ${tpl.docType}，不能拿去打印 ${body.docType}`)
      }
      if (!body?.docId) mockError(400, '要打印必须给出单据 ID')
      // 试印不写留痕，与后端 preview 语义一致
      if (body?.preview) return pdfBlob()
      const fileId = genId()
      logs = [
        {
          id: genId(),
          docType: tpl.docType,
          docId: String(body.docId),
          docCode: `MOCK-${String(body.docId).slice(-4)}`,
          templateCode: tpl.code,
          operatorId: '1000000000000000001',
          copies: Number(body.copies ?? 1),
          fileId,
          printedAt: new Date().toISOString(),
          remark: `同步打印，产物文件 ${fileId}`,
        },
        ...logs,
      ]
      return pdfBlob()
    },
  },
  {
    method: 'POST',
    url: '/docprint/batch',
    handler: ({ body }) => {
      const ids = (body?.docIds ?? []) as string[]
      if (!body?.templateId) mockError(400, '批量打印必须选模板')
      if (!ids.length) mockError(400, '批量打印至少要有一张单')
      return { jobId: genId() }
    },
  },
  {
    method: 'GET',
    url: '/docprint/logs',
    handler: ({ query }) => {
      let rows = logs.slice()
      if (query.docType) rows = rows.filter((x) => x.docType === query.docType)
      if (query.templateCode) rows = rows.filter((x) => x.templateCode === query.templateCode)
      return pageOf(rows.sort((a, b) => b.id.localeCompare(a.id)), query)
    },
  },
  {
    method: 'GET',
    url: '/docprint/logs/:id/file',
    handler: ({ params }) => {
      const hit = logs.find((x) => x.id === params.id)
      if (!hit) mockError(404, '打印记录不存在')
      if (hit.fileId === '0') mockError(404, '这条打印记录没有保存产物文件')
      return pdfBlob()
    },
  },
])

function blankFromBody(body: Record<string, unknown>, docTitle: string, now: string): PrintTemplate {
  return {
    id: genId(),
    code: String(body.code ?? ''),
    name: String(body.name ?? ''),
    docType: String(body.docType ?? ''),
    docTitle,
    pageSize: String(body.pageSize ?? 'A4'),
    orientation: String(body.orientation ?? 'portrait'),
    marginTopMm: Number(body.marginTopMm ?? 10),
    marginBottomMm: Number(body.marginBottomMm ?? 10),
    marginLeftMm: Number(body.marginLeftMm ?? 10),
    marginRightMm: Number(body.marginRightMm ?? 10),
    headerText: String(body.headerText ?? ''),
    footerText: String(body.footerText ?? ''),
    showLogo: !!body.showLogo,
    elements: (body.elements ?? []) as PrintTemplate['elements'],
    enabled: body.enabled !== false,
    remark: String(body.remark ?? ''),
    createdAt: now,
    updatedAt: now,
  }
}
