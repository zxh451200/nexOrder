import { useEffect, useState } from 'react'

/**
 * 渲染产物只做两件事：给出 object URL（新窗口打开 / a[download] 落盘）。
 * PDF 与字体都在后端，前端不生成 PDF，也不为此引入任何依赖。
 */
export interface PdfHandle {
  url: string
  name: string
  size: number
}

export function usePdfBlob() {
  const [pdf, setPdf] = useState<PdfHandle | null>(null)

  // 换一份产物就回收上一个 object URL，否则浏览器里的 PDF 副本会一直挂着
  useEffect(() => {
    if (!pdf) return
    const url = pdf.url
    return () => URL.revokeObjectURL(url)
  }, [pdf])

  return {
    pdf,
    show: (blob: Blob, fileName: string) => setPdf({ url: URL.createObjectURL(blob), name: fileName, size: blob.size }),
    clear: () => setPdf(null),
  }
}

/** 文件名里的非法字符换成连字符，空值兜底成 print.pdf。 */
export function safeName(value: string): string {
  const cleaned = String(value ?? '').replace(/[\\/:*?"<>|\s]+/g, '-').replace(/^-+|-+$/g, '')
  return cleaned ? `${cleaned}.pdf` : 'print.pdf'
}

/** 与框架导出中心/备份页同一口径的落盘方式（隐藏 a 触发 click）。 */
export function saveBlob(blob: Blob, fileName: string): void {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = fileName
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}
