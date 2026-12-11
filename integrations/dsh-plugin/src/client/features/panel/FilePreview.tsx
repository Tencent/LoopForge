import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { routeUrl } from '../../core/api'
import { toLfError, type LfError } from '../../core/errors'
import { ErrorNotice } from '../../ui/ErrorNotice'
import { ChevronRight, External } from '../../ui/icons'
import { useLf } from '../../ui/root'
import type { FileItem } from '../conversation/model'
import { looksLikeText, parseDelimited, previewKind, type Kind } from './preview'

const TEXT_LIMIT = 512 * 1024
const TABLE_ROWS = 200
const formatSize = (bytes?: number) => (bytes === undefined ? '' : bytes < 1024 ? `${bytes} B` : bytes < 1024 * 1024 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`)

function rawUrl(sessionId: string, file: FileItem) {
  const query = { session: sessionId, id: file.source === 'artifact' ? file.runId ?? '' : file.id, ...(file.source === 'artifact' ? { artifact: file.id } : {}) }
  return routeUrl(file.source === 'artifact' ? '/run/artifact/raw' : '/attachment', query).href
}

interface Loaded { kind: Kind; text?: string; truncated?: boolean; size?: number }

/** One LoopForge file, shown the way its type is read: media inline, documents rendered, code as text, the rest offered for download. */
export function FilePreview({ sessionId, file, onBack }: { sessionId: string; file: FileItem; onBack: () => void }) {
  const { t } = useLf()
  const url = useMemo(() => rawUrl(sessionId, file), [sessionId, file])
  const declared = previewKind(file.path || file.name, file.mediaType || file.mimeType)
  const [state, setState] = useState<{ loaded?: Loaded; error?: LfError }>({})
  const [source, setSource] = useState(false)

  useEffect(() => {
    if (declared && ['image', 'pdf', 'audio', 'video', 'binary'].includes(declared)) {
      setState({ loaded: { kind: declared, size: file.size } })
      return
    }
    const controller = new AbortController()
    fetch(url, { signal: controller.signal })
      .then(async response => {
        if (!response.ok) throw new Error(`${response.status} ${await response.text().catch(() => '')}`.trim())
        const bytes = new Uint8Array(await response.arrayBuffer())
        const kind = declared ?? (looksLikeText(bytes) ? 'text' : 'binary')
        if (kind === 'binary') return setState({ loaded: { kind, size: bytes.length } })
        const text = new TextDecoder().decode(bytes.subarray(0, TEXT_LIMIT))
        setState({ loaded: { kind, text, truncated: bytes.length > TEXT_LIMIT, size: bytes.length } })
      })
      .catch(failure => { if (!controller.signal.aborted) setState({ error: toLfError(failure, 'run.artifact') }) })
    return () => controller.abort()
  }, [url, declared, file.size])

  const loaded = state.loaded
  const renderable = loaded?.kind === 'markdown' || loaded?.kind === 'html'
  return (
    <div className="lfx-preview">
      <div className="lfv-bar">
        <button type="button" className="lfc-back" onClick={onBack}><ChevronRight size={12} style={{ transform: 'rotate(180deg)' }} />{t('preview.back')}</button>
        <span className="lfv-actions">
          {renderable ? (
            <span className="lfv-seg" role="group" aria-label={t('preview.mode')}>
              <button type="button" aria-pressed={!source} onClick={() => setSource(false)}>{t('preview.rendered')}</button>
              <button type="button" aria-pressed={source} onClick={() => setSource(true)}>{t('preview.source')}</button>
            </span>
          ) : null}
          {loaded && ['image', 'pdf', 'video', 'audio'].includes(loaded.kind) ? <a className="lf-btn is-ghost lfv-act" href={url} target="_blank" rel="noopener noreferrer"><External size={13} />{t('preview.openTab')}</a> : null}
          <a className="lf-btn is-ghost lfv-act" href={url} download={file.name}>{t('preview.download')}</a>
        </span>
      </div>
      <h3 className="lfx-preview-title">{file.name}</h3>
      <p className="lfx-file-meta">{[file.path, formatSize(loaded?.size ?? file.size)].filter(Boolean).join(' · ')}</p>
      {state.error ? <ErrorNotice error={state.error} op="run.artifact" session={sessionId} /> : !loaded ? <div className="lfv-loading" /> : <Body loaded={loaded} url={url} name={file.name} source={source} />}
    </div>
  )
}

function Body({ loaded, url, name, source }: { loaded: Loaded; url: string; name: string; source: boolean }) {
  const { t } = useLf()
  const tail = loaded.truncated ? <p className="lfv-note">{t('preview.truncated')}</p> : null
  switch (loaded.kind) {
    case 'image': return <div className="lfv-media lfv-checker"><img src={url} alt={name} /></div>
    case 'pdf': return <iframe className="lfv-frame" src={url} title={name} />
    case 'audio': return <audio className="lfv-audio" src={url} controls preload="metadata" />
    case 'video': return <div className="lfv-media"><video src={url} controls preload="metadata" /></div>
    case 'binary': return <div className="lfv-empty"><b>{t('preview.unsupported')}</b><span>{t('preview.unsupportedHint')}</span><a className="lf-btn" href={url} download={name}>{t('preview.download')}</a></div>
    case 'markdown': return source ? <><Code text={loaded.text ?? ''} />{tail}</> : <><div className="lfv-md">{markdown(loaded.text ?? '')}</div>{tail}</>
    case 'html': return source ? <><Code text={loaded.text ?? ''} />{tail}</> : <iframe className="lfv-frame" sandbox="" srcDoc={loaded.text} title={name} />
    case 'json': return <><Code text={prettyJson(loaded.text ?? '')} />{tail}</>
    case 'csv': return <><Table text={loaded.text ?? ''} tab={/\.tsv$/iu.test(name)} />{tail}</>
    case 'diff': return <><pre className="lfx-pre lfx-diff">{(loaded.text ?? '').split('\n').map((line, index) => <span key={index} className={line.startsWith('+') && !line.startsWith('+++') ? 'is-add' : line.startsWith('-') && !line.startsWith('---') ? 'is-del' : line.startsWith('@@') ? 'is-hunk' : ''}>{line}{'\n'}</span>)}</pre>{tail}</>
    default: return <><Code text={loaded.text ?? ''} />{tail}</>
  }
}

function prettyJson(text: string) {
  try { return JSON.stringify(JSON.parse(text), null, 2) } catch { return text }
}

function Code({ text }: { text: string }) {
  const lines = text.replace(/\n$/u, '').split('\n')
  return (
    <pre className="lfx-pre lfv-code">
      {lines.map((line, index) => <span key={index} className="lfv-line"><span className="lfv-no" aria-hidden>{index + 1}</span>{line || ' '}{'\n'}</span>)}
    </pre>
  )
}

function Table({ text, tab }: { text: string; tab: boolean }) {
  const { t } = useLf()
  const rows = parseDelimited(text, tab ? '\t' : ',')
  const [head, ...body] = rows
  if (!head) return <p className="lfv-note">{t('preview.empty')}</p>
  return (
    <div className="lfv-table-wrap">
      <table className="lfv-table">
        <thead><tr>{head.map((cell, index) => <th key={index}>{cell}</th>)}</tr></thead>
        <tbody>{body.slice(0, TABLE_ROWS).map((cells, index) => <tr key={index}>{cells.map((cell, column) => <td key={column}>{cell}</td>)}</tr>)}</tbody>
      </table>
      {body.length > TABLE_ROWS ? <p className="lfv-note">{t('preview.rows', { shown: TABLE_ROWS, total: body.length })}</p> : null}
    </div>
  )
}

// A small Markdown reader for previews: headings, lists, quotes, fenced code,
// tables, rules and inline code, emphasis and links. It builds elements, never
// HTML, so a file cannot inject markup.
function inline(text: string, key: string): ReactNode[] {
  const out: ReactNode[] = []
  const pattern = /(`[^`]+`)|(\*\*[^*]+\*\*)|(\*[^*\s][^*]*\*)|(\[[^\]]+\]\([^)\s]+\))/gu
  let last = 0
  let index = 0
  for (const found of text.matchAll(pattern)) {
    if (found.index! > last) out.push(text.slice(last, found.index))
    const token = found[0]
    const id = `${key}-${index++}`
    if (found[1]) out.push(<code key={id}>{token.slice(1, -1)}</code>)
    else if (found[2]) out.push(<strong key={id}>{inline(token.slice(2, -2), id)}</strong>)
    else if (found[3]) out.push(<em key={id}>{inline(token.slice(1, -1), id)}</em>)
    else {
      const [, label, href] = /^\[([^\]]+)\]\(([^)\s]+)\)$/u.exec(token)!
      out.push(/^(https?:|mailto:)/iu.test(href!) ? <a key={id} href={href} target="_blank" rel="noopener noreferrer">{label}</a> : <span key={id}>{label}</span>)
    }
    last = found.index! + token.length
  }
  if (last < text.length) out.push(text.slice(last))
  return out
}

export function markdown(text: string): ReactNode[] {
  const lines = text.replace(/\r\n?/gu, '\n').split('\n')
  const blocks: ReactNode[] = []
  let i = 0
  const key = () => `b${blocks.length}`
  while (i < lines.length) {
    const line = lines[i]!
    if (/^```/u.test(line)) {
      const body: string[] = []
      for (i++; i < lines.length && !/^```/u.test(lines[i]!); i++) body.push(lines[i]!)
      i++
      blocks.push(<pre key={key()} className="lfx-pre">{body.join('\n')}</pre>)
      continue
    }
    const heading = /^(#{1,6})\s+(.*)$/u.exec(line)
    if (heading) {
      const Tag = `h${Math.min(heading[1]!.length + 1, 6)}` as 'h2'
      blocks.push(<Tag key={key()}>{inline(heading[2]!, key())}</Tag>)
      i++
      continue
    }
    if (/^\s*([-*_])\s*\1\s*\1[\s\-*_]*$/u.test(line)) { blocks.push(<hr key={key()} />); i++; continue }
    if (/^\|.*\|\s*$/u.test(line) && /^\|?\s*:?-+/u.test(lines[i + 1] ?? '')) {
      const cells = (row: string) => row.trim().replace(/^\||\|$/gu, '').split('|').map(cell => cell.trim())
      const head = cells(line)
      const body: string[][] = []
      for (i += 2; i < lines.length && /^\|.*\|\s*$/u.test(lines[i]!); i++) body.push(cells(lines[i]!))
      blocks.push(<div key={key()} className="lfv-table-wrap"><table className="lfv-table"><thead><tr>{head.map((cell, c) => <th key={c}>{inline(cell, `${key()}h${c}`)}</th>)}</tr></thead><tbody>{body.map((row, r) => <tr key={r}>{row.map((cell, c) => <td key={c}>{inline(cell, `${key()}${r}-${c}`)}</td>)}</tr>)}</tbody></table></div>)
      continue
    }
    if (/^\s*>/u.test(line)) {
      const body: string[] = []
      for (; i < lines.length && /^\s*>/u.test(lines[i]!); i++) body.push(lines[i]!.replace(/^\s*>\s?/u, ''))
      blocks.push(<blockquote key={key()}>{markdown(body.join('\n'))}</blockquote>)
      continue
    }
    const listItem = /^\s*([-*+]|\d+[.)])\s+/u
    if (listItem.test(line)) {
      const ordered = /^\s*\d/u.test(line)
      const items: string[] = []
      for (; i < lines.length && listItem.test(lines[i]!); i++) items.push(lines[i]!.replace(listItem, ''))
      const List = ordered ? 'ol' : 'ul'
      blocks.push(<List key={key()}>{items.map((item, n) => <li key={n}>{inline(item.replace(/^\[( |x)\]\s*/iu, (_m, done: string) => (done.trim() ? '☑ ' : '☐ ')), `${key()}-${n}`)}</li>)}</List>)
      continue
    }
    if (!line.trim()) { i++; continue }
    const paragraph: string[] = []
    for (; i < lines.length && lines[i]!.trim() && !/^(```|#{1,6}\s|\s*>|\s*([-*+]|\d+[.)])\s)/u.test(lines[i]!); i++) paragraph.push(lines[i]!)
    if (!paragraph.length) paragraph.push(lines[i++]!)
    blocks.push(<p key={key()}>{inline(paragraph.join(' '), key())}</p>)
  }
  return blocks
}
