import { useEffect, useMemo, useState } from 'react'
import { createPortal } from 'react-dom'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import {
  Code2,
  Download,
  FileQuestion,
  FileText,
  Image as ImageIcon,
  Loader2,
  Maximize2,
  ShieldAlert,
  X,
} from 'lucide-react'
import type { Attachment } from '../types'
import { api } from '../api'
import { humanFileSize } from '../lib/date'

type PreviewKind = 'image' | 'text' | 'markdown' | 'html' | 'pdf' | 'unsupported'

function extOf(name: string) {
  const clean = name.toLowerCase().split('?')[0]
  const idx = clean.lastIndexOf('.')
  return idx >= 0 ? clean.slice(idx + 1) : ''
}

export function previewKindOf(attachment: Attachment): PreviewKind {
  const mime = attachment.mime_type.toLowerCase().split(';')[0].trim()
  const ext = extOf(attachment.file_name)
  if (mime === 'application/pdf' || ext === 'pdf') return 'pdf'
  if (mime.startsWith('image/') || ['jpg', 'jpeg', 'png', 'gif', 'webp', 'svg', 'bmp', 'avif'].includes(ext)) return 'image'
  if (['md', 'markdown'].includes(ext) || mime === 'text/markdown' || mime === 'text/x-markdown') return 'markdown'
  if (['html', 'htm'].includes(ext) || mime === 'text/html') return 'html'
  if (
    mime.startsWith('text/') ||
    ['txt', 'log', 'csv', 'tsv', 'json', 'xml', 'yaml', 'yml', 'ini', 'conf', 'env', 'go', 'js', 'ts', 'tsx', 'css', 'sql', 'sh', 'py', 'toml'].includes(ext)
  ) return 'text'
  return 'unsupported'
}


function sanitizeHTML(raw: string) {
  try {
    const doc = new DOMParser().parseFromString(raw, 'text/html')
    doc.querySelectorAll('script, iframe, object, embed, base').forEach(el => el.remove())
    doc.querySelectorAll('meta[http-equiv]').forEach(el => {
      const value = (el.getAttribute('http-equiv') || '').toLowerCase()
      if (value === 'refresh' || value === 'content-security-policy') el.remove()
    })
    doc.querySelectorAll('*').forEach(el => {
      for (const attr of Array.from(el.attributes)) {
        if (attr.name.toLowerCase().startsWith('on')) el.removeAttribute(attr.name)
        if (['href', 'src', 'xlink:href'].includes(attr.name.toLowerCase()) && /^\s*(javascript|data:text\/html)/i.test(attr.value)) {
          el.removeAttribute(attr.name)
        }
      }
    })
    const csp = doc.createElement('meta')
    csp.setAttribute('http-equiv', 'Content-Security-Policy')
    csp.setAttribute('content', "default-src 'none'; img-src data: blob:; style-src 'unsafe-inline'; font-src data:; media-src data: blob:")
    doc.head.prepend(csp)
    return '<!doctype html>' + doc.documentElement.outerHTML
  } catch {
    return raw
  }
}

const labels: Record<PreviewKind, string> = {
  image: 'Image',
  text: 'Text',
  markdown: 'Markdown',
  html: 'HTML',
  pdf: 'PDF',
  unsupported: 'File',
}

export function AttachmentPreview({
  attachment,
  taskTitle,
  onClose,
}: {
  attachment: Attachment | null
  taskTitle?: string
  onClose: () => void
}) {
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [objectUrl, setObjectUrl] = useState('')
  const [text, setText] = useState('')
  const [truncated, setTruncated] = useState(false)
  const [zoom, setZoom] = useState(false)
  const kind = attachment ? previewKindOf(attachment) : 'unsupported'
  const safeHTML = useMemo(() => kind === 'html' ? sanitizeHTML(text) : '', [kind, text])

  useEffect(() => {
    if (!attachment) return
    let cancelled = false
    let url = ''
    setLoading(true)
    setError('')
    setObjectUrl('')
    setText('')
    setTruncated(false)
    setZoom(false)
    if (kind === 'unsupported') {
      setLoading(false)
      return
    }
    async function load() {
      try {
        const blob = await api.getAttachmentBlob(attachment!.id)
        if (cancelled) return
        if (kind === 'image' || kind === 'pdf') {
          url = URL.createObjectURL(blob)
          setObjectUrl(url)
        } else {
          const capBytes = kind === 'markdown' ? 600_000 : 900_000
          const raw = await blob.slice(0, capBytes).text()
          setText(raw)
          setTruncated(blob.size > capBytes)
        }
      } catch (err) {
        if (!cancelled) setError(err instanceof Error ? err.message : 'Failed to load attachment')
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
      if (url) URL.revokeObjectURL(url)
    }
  }, [attachment?.id, kind])

  useEffect(() => {
    if (!attachment) return
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose() }
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    document.addEventListener('keydown', onKey)
    return () => {
      document.body.style.overflow = previousOverflow
      document.removeEventListener('keydown', onKey)
    }
  }, [attachment, onClose])

  if (!attachment) return null

  const download = () => {
    void api.downloadAttachment(attachment.id, attachment.file_name).catch(err => setError(err instanceof Error ? err.message : 'Download failed'))
  }

  return createPortal(
    <div className="preview-layer" onMouseDown={onClose}>
      <div className="preview-window" onMouseDown={e => e.stopPropagation()} role="dialog" aria-modal="true" aria-label={`Preview ${attachment.file_name}`}>
        <header className="preview-head">
          <div className={`preview-kind preview-kind--${kind}`}>
            {kind === 'image' ? <ImageIcon size={16} /> : kind === 'pdf' ? <FileText size={16} /> : kind === 'html' ? <Code2 size={16} /> : <FileText size={16} />}
          </div>
          <div className="preview-title">
            <strong>{attachment.file_name}</strong>
            <span>{labels[kind]} · {humanFileSize(attachment.file_size)}{taskTitle ? ` · ${taskTitle}` : ''}</span>
          </div>
          <div className="preview-actions">
            {kind === 'image' && objectUrl && (
              <button onClick={() => setZoom(v => !v)} title={zoom ? 'Fit to window' : 'Actual size'} aria-label={zoom ? 'Fit to window' : 'Actual size'}>
                <Maximize2 size={16} />
              </button>
            )}
            <button onClick={download} title="Download attachment" aria-label="Download attachment"><Download size={16} /></button>
            <button onClick={onClose} title="Close preview" aria-label="Close preview"><X size={18} /></button>
          </div>
        </header>

        <div className={`preview-body preview-body--${kind}`}>
          {loading ? (
            <div className="preview-status"><Loader2 size={20} className="spin" /> Loading attachment…</div>
          ) : error ? (
            <div className="preview-status preview-status--error"><ShieldAlert size={20} /> {error}</div>
          ) : kind === 'unsupported' ? (
            <div className="preview-unsupported">
              <FileQuestion size={42} />
              <h3>Preview not supported</h3>
              <p>This file format cannot be safely previewed in the browser. Download it to open with a local app.</p>
              <button className="button button--primary" onClick={download}><Download size={15} /> Download file</button>
            </div>
          ) : kind === 'image' && objectUrl ? (
            <div className={`preview-image ${zoom ? 'is-zoomed' : ''}`}>
              <img src={objectUrl} alt={attachment.file_name} onClick={() => setZoom(v => !v)} />
            </div>
          ) : kind === 'pdf' && objectUrl ? (
            <iframe className="preview-pdf" src={objectUrl} title={attachment.file_name} />
          ) : kind === 'html' ? (
            <div className="preview-html-wrap">
              <div className="preview-notice"><ShieldAlert size={13} /> HTML is rendered in an isolated sandbox with scripts disabled.</div>
              <iframe
                className="preview-html"
                title={attachment.file_name}
                sandbox=""
                referrerPolicy="no-referrer"
                srcDoc={safeHTML}
              />
            </div>
          ) : kind === 'markdown' ? (
            <div className="preview-scroll">
              <article className="preview-markdown">
                <ReactMarkdown
                  remarkPlugins={[remarkGfm]}
                  components={{
                    a: ({ node: _node, children, ...props }) => <a {...props} target="_blank" rel="noopener noreferrer">{children}</a>,
                  }}
                >
                  {text}
                </ReactMarkdown>
              </article>
              {truncated && <div className="preview-truncated">File is large; showing first 600 KB only.</div>}
            </div>
          ) : (
            <div className="preview-scroll">
              <pre className="preview-text">{text}</pre>
              {truncated && <div className="preview-truncated">File is large; showing first 900 KB only.</div>}
            </div>
          )}
        </div>
      </div>
    </div>,
    document.body,
  )
}
