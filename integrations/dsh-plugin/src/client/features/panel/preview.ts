// How a LoopForge file is previewed, decided without React (shared with the Host tests).

export type Kind = 'image' | 'pdf' | 'audio' | 'video' | 'markdown' | 'json' | 'csv' | 'html' | 'diff' | 'text' | 'binary'

const EXTENSIONS: Record<string, Kind> = {
  png: 'image', jpg: 'image', jpeg: 'image', gif: 'image', webp: 'image', svg: 'image', bmp: 'image', ico: 'image', avif: 'image',
  pdf: 'pdf', mp3: 'audio', wav: 'audio', ogg: 'audio', m4a: 'audio', flac: 'audio', mp4: 'video', webm: 'video', mov: 'video',
  md: 'markdown', markdown: 'markdown', json: 'json', jsonl: 'text', csv: 'csv', tsv: 'csv', html: 'html', htm: 'html', diff: 'diff', patch: 'diff',
  txt: 'text', log: 'text', yaml: 'text', yml: 'text', toml: 'text', ini: 'text', xml: 'text', js: 'text', mjs: 'text', ts: 'text', tsx: 'text', jsx: 'text',
  py: 'text', go: 'text', rs: 'text', java: 'text', kt: 'text', c: 'text', h: 'text', cpp: 'text', cs: 'text', rb: 'text', php: 'text', sh: 'text', sql: 'text',
  css: 'text', scss: 'text', vue: 'text', swift: 'text', env: 'text', conf: 'text', dockerfile: 'text', makefile: 'text',
  zip: 'binary', gz: 'binary', tar: 'binary', tgz: 'binary', '7z': 'binary', rar: 'binary', exe: 'binary', dmg: 'binary', bin: 'binary',
  doc: 'binary', docx: 'binary', xls: 'binary', xlsx: 'binary', ppt: 'binary', pptx: 'binary', key: 'binary', numbers: 'binary', pages: 'binary',
}

/** How to show a file: by its extension, then its media type; `undefined` means decide from its bytes. */
export function previewKind(name: string, mediaType = ''): Kind | undefined {
  const base = name.split('/').pop()!.toLowerCase()
  const extension = base.includes('.') ? base.split('.').pop()! : base
  const byName = EXTENSIONS[extension]
  if (byName) return byName
  const type = mediaType.toLowerCase()
  if (type.startsWith('image/')) return 'image'
  if (type.startsWith('audio/')) return 'audio'
  if (type.startsWith('video/')) return 'video'
  if (type.includes('pdf')) return 'pdf'
  if (type.includes('markdown')) return 'markdown'
  if (type.includes('json')) return 'json'
  if (type.startsWith('text/')) return 'text'
  return undefined
}

/** Whether bytes read as text: no NUL and few control characters in the first 8 KB. */
export function looksLikeText(bytes: Uint8Array): boolean {
  const sample = bytes.subarray(0, 8192)
  let control = 0
  for (const byte of sample) {
    if (byte === 0) return false
    if (byte < 9 || (byte > 13 && byte < 32)) control += 1
  }
  return control <= sample.length * 0.02
}

/** CSV rows split on the delimiter, honouring double-quoted fields. */
export function parseDelimited(text: string, delimiter: string): string[][] {
  const rows: string[][] = []
  let row: string[] = []
  let field = ''
  let quoted = false
  for (let i = 0; i < text.length; i++) {
    const char = text[i]!
    if (quoted) {
      if (char === '"' && text[i + 1] === '"') { field += '"'; i++ } else if (char === '"') quoted = false
      else field += char
    } else if (char === '"' && field === '') quoted = true
    else if (char === delimiter) { row.push(field); field = '' }
    else if (char === '\n' || char === '\r') {
      if (char === '\r' && text[i + 1] === '\n') i++
      row.push(field); rows.push(row); row = []; field = ''
    } else field += char
  }
  if (field !== '' || row.length) { row.push(field); rows.push(row) }
  return rows
}
