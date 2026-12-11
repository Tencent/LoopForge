import type { LoopForgeClient } from '../loopforge/client.js'
import type { Engine, Model, ModelCatalogReply, Session } from '../loopforge/types.js'
import { msg } from '../i18n.js'

export const DEFAULT_MODEL = 'default'
export const DEFAULT_ENGINE = 'codebuddy'
const TTL_MS = 60_000

export interface CatalogModel extends Model { engine: string; efforts: string[]; concrete: boolean }
export interface Catalog {
  engines: Engine[]
  models: CatalogModel[]
  defaultEfforts: string[]
  preferred: { model: string; effort?: string }
  preferredApproval: string
}

// Placeholders that let LoopForge pick for the person rather than naming a model.
const isConcrete = (id: string, engine: string) =>
  !!id && id !== DEFAULT_MODEL && id !== `${engine}:default` &&
  (engine !== DEFAULT_ENGINE || (id !== 'default-model' && id !== `${DEFAULT_ENGINE}:default-model`))

export const defaultEffort = (efforts: string[]) => (efforts.includes('high') ? 'high' : efforts.at(-1))

/** The LoopForge model catalog with every model tagged by the CLI it runs on. */
export function catalogOf(reply: ModelCatalogReply | undefined): Catalog {
  const engines = (reply?.engines ?? []).map(({ id, name, configured }) => ({ id, name: name || id, configured: !!configured }))
  const models: CatalogModel[] = [
    { id: DEFAULT_MODEL, name: msg('model.default'), engine: DEFAULT_ENGINE, efforts: reply?.defaultEfforts ?? [], concrete: false },
    ...(reply?.models ?? []).map(model => {
      const engine = model.engine || enginePrefix(model.id) || DEFAULT_ENGINE
      return { ...model, engine, efforts: Array.isArray(model.efforts) ? model.efforts : [], concrete: isConcrete(model.id, engine) }
    }),
  ]
  const usable = models.filter(model => model.concrete && engines.some(engine => engine.id === model.engine && engine.configured))
  const preferences = reply?.preferences ?? {}
  const model = usable.find(entry => entry.id === preferences.model)
    ?? usable.find(entry => entry.engine === (preferences.executor || DEFAULT_ENGINE))
    ?? usable[0]
  const preferred = model
    ? { model: model.id, effort: preferences.effort && model.efforts.includes(preferences.effort) ? preferences.effort : defaultEffort(model.efforts) }
    : { model: DEFAULT_MODEL }
  return { engines, models, defaultEfforts: reply?.defaultEfforts ?? [], preferred, preferredApproval: preferences.approval ?? '' }
}

export const enginePrefix = (id: string | undefined) => /^([a-z][a-z0-9-]*):./u.exec(id ?? '')?.[1]

export function modelEngine(id: string, catalog: Pick<Catalog, 'models' | 'engines'>): string {
  const listed = catalog.models.find(model => model.id === id)
  if (listed) return listed.engine
  const prefix = enginePrefix(id)
  return prefix && catalog.engines.some(engine => engine.id === prefix) ? prefix : DEFAULT_ENGINE
}

/**
 * A LoopForge conversation stays on the CLI that wrote its latest reply: that
 * CLI's native session holds tool calls no other CLI can resume.
 */
export function lockedEngine(transcript: Session | undefined, catalog: Pick<Catalog, 'models' | 'engines'>): string {
  const messages = transcript?.messages ?? []
  for (let i = messages.length - 1; i >= 0; i--) {
    const message = messages[i]
    if (message?.role !== 'assistant' || message.speakerAgentId || !message.model) continue
    if (enginePrefix(message.model)) return modelEngine(message.model, catalog)
    const stored = String(transcript?.executor ?? '').trim().toLowerCase()
    return catalog.engines.some(engine => engine.id === stored) ? stored : modelEngine(message.model, catalog)
  }
  return ''
}

export class CatalogService {
  private cache: { at: number; value: Promise<Catalog> } | undefined

  constructor(private readonly clientOf: () => LoopForgeClient) {}

  get(signal?: AbortSignal): Promise<Catalog> {
    if (this.cache && Date.now() - this.cache.at < TTL_MS) return this.cache.value
    const value = this.clientOf().get<ModelCatalogReply>('/api/assistant/models', undefined, signal).then(catalogOf)
    const entry = { at: Date.now(), value }
    this.cache = entry
    value.catch(() => { if (this.cache === entry) this.cache = undefined })
    return value
  }

  reset() {
    this.cache = undefined
  }
}
