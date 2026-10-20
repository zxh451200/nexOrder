import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Paperclip, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { Uploader, type UploadedFile } from '@/framework/components/Uploader'
import { api } from '@/framework/request/http'
import { Button } from '@/framework/ui/button'

interface Attachment {
  id: string
  fileId: string
  name: string
  url: string
  size: number
  mimeType: string
  createdAt: string
}

function sizeText(n: number): string {
  if (!n) return ''
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

/** 单据附件：文件本体走框架文件模块，这里只维护单据关联；详情页共用。 */
export function Attachments({ docType, docId }: { docType: string; docId: string }) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const confirm = useConfirm()
  const [pending, setPending] = useState<UploadedFile[]>([])
  const key = ['attachments', docType, docId]
  const q = useQuery({
    queryKey: key,
    queryFn: () => api.get<Attachment[]>('/attachments', { docType, docId }),
    enabled: !!docId,
  })
  const upload = useMutation({
    mutationFn: async (files: UploadedFile[]) => {
      const known = new Set((q.data ?? []).map((a) => a.fileId))
      for (const f of files.filter((x) => !known.has(x.id))) {
        await api.post('/attachments', {
          docType,
          docId,
          fileId: f.id,
          name: f.name,
          url: f.url,
          size: f.size,
          mime: f.type,
        })
      }
    },
    onSuccess: () => {
      setPending([])
      qc.invalidateQueries({ queryKey: key })
    },
    onError: (e) => toast.error(e instanceof Error ? e.message : t('attachment.uploadFailed')),
  })
  const del = useMutation({
    mutationFn: (id: string) => api.del(`/attachments/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  })

  const onPick = (next: UploadedFile[]) => {
    setPending(next)
    if (next.length) upload.mutate(next)
  }

  const list = q.data ?? []
  return (
    <section className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2 border-b border-border pb-2">
        <h2 className="flex items-center gap-2 text-sm font-semibold text-foreground">
          <Paperclip className="size-4" aria-hidden="true" />
          {t('attachment.title')}
          {list.length ? <span className="text-xs font-normal text-muted-foreground">({list.length})</span> : null}
        </h2>
      </div>
      {list.length === 0 ? <p className="text-sm text-muted-foreground">{t('attachment.empty')}</p> : (
        <ul className="flex flex-col gap-2">
          {list.map((a) => (
            <li key={a.id} className="flex items-center gap-2 rounded-lg border border-border p-2">
              <a href={a.url} target="_blank" rel="noreferrer" className="min-w-0 flex-1 truncate text-sm text-primary underline-offset-2 hover:underline">
                {a.name}
              </a>
              <span className="num shrink-0 text-xs text-muted-foreground">{sizeText(a.size)}</span>
              <Can perm="attachment:delete">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-11 text-destructive md:size-8"
                  aria-label={t('attachment.delete')}
                  disabled={del.isPending}
                  onClick={async () => {
                    if (await confirm({ destructive: true, description: t('attachment.deleteConfirm', { name: a.name }) })) del.mutate(a.id)
                  }}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            </li>
          ))}
        </ul>
      )}
      <Can perm="attachment:edit">
        <Uploader kind="file" multiple maxCount={10} value={pending} onChange={onPick} disabled={upload.isPending} />
      </Can>
      <p className="text-xs text-muted-foreground">{t('attachment.hint')}</p>
    </section>
  )
}
