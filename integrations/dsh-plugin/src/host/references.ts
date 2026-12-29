import type { Reference, ReferenceType } from './loopforge/types.js'

// LoopForge objects a message can point at with `@`. In the DSH draft a pick
// is written `@[name](loopforge:type/projectId/id)`: readable, and carrying
// everything LoopForge needs. On send it becomes `@name` plus a reference.

export const REFERENCE_TYPES: readonly ReferenceType[] = ['agent', 'skill', 'issue', 'sop', 'run', 'repository']
export const REFERENCE_LIMIT = 12

const TOKEN = /@\[([^\]\n]*)\]\(loopforge:([a-z]+)\/([^/)\s]*)\/([^)\s]+)\)/gu

export function extractReferences(text: string): { content: string; references: Reference[] } {
  const references: Reference[] = []
  const seen = new Set<string>()
  const content = String(text ?? '').replace(TOKEN, (_match, name: string, type: string, project: string, id: string) => {
    const decodedId = decodeURIComponent(id)
    const label = name || decodedId
    if (!(REFERENCE_TYPES as readonly string[]).includes(type)) return `@${label}`
    const key = `${type}/${decodedId}`
    if (!seen.has(key) && references.length < REFERENCE_LIMIT) {
      seen.add(key)
      references.push({
        type: type as ReferenceType,
        id: decodedId,
        ...(name ? { name } : {}),
        ...(project ? { projectId: decodeURIComponent(project) } : {}),
      })
    }
    return `@${label}`
  })
  return { content, references }
}
