import type { LfCore } from '../../core/core'
import { LfError, toLfError } from '../../core/errors'
import { tr } from '../../core/locale'
import { createStore, type Store } from '../../core/store'

export const SETTINGS_NS = 'loopforge-dsh'
export const FIELDS = ['baseUrl', 'studioUrl', 'runnerId', 'projectId', 'approvalMode'] as const
export type Field = (typeof FIELDS)[number]
export const TOKEN = 'token'

interface FormSnapshot {
  status: 'loading' | 'ready' | 'unavailable'
  value?: Partial<Record<Field | 'tokenEnv', string>>
  user?: Record<string, unknown>
  revision?: number
  writable: boolean
}

interface ConfigForm {
  getSnapshot(): FormSnapshot
  subscribe(listener: () => void): () => void
  mutate(ops: ({ op: 'set'; path: string[]; value: string } | { op: 'unset'; path: string[] })[], expectedRevision?: number): Promise<boolean>
}

export interface SettingsState {
  form: FormSnapshot
  drafts: Partial<Record<Field | typeof TOKEN, string>>
  credential: { ref: string; configured: boolean; writable: boolean }
  saving: boolean
  savedAt: number
  conflict: boolean
  error?: LfError
}

const URL_FIELD = /^https?:\/\/\S+$/u

/**
 * The configuration page's editing model: what is typed is staged, and one
 * Save writes every changed field atomically (fenced by the revision read
 * before editing) plus the access key through the credentials domain.
 */
export class SettingsController {
  readonly store: Store<SettingsState>
  private baseRevision: number | undefined
  private readonly offs: (() => void)[] = []

  constructor(private readonly core: LfCore, private readonly form: ConfigForm, private readonly remote: any) {
    this.store = createStore<SettingsState>({
      form: form.getSnapshot(),
      drafts: {},
      credential: { ref: form.getSnapshot().value?.tokenEnv || 'LOOPFORGE_TOKEN', configured: false, writable: true },
      saving: false,
      savedAt: 0,
      conflict: false,
    })
    this.offs.push(form.subscribe(() => {
      const snapshot = form.getSnapshot()
      this.store.set(state => ({ ...state, form: snapshot }))
      if ((snapshot.value?.tokenEnv || 'LOOPFORGE_TOKEN') !== this.store.get().credential.ref) void this.readCredential()
    }))
    const off = remote?.$on?.('credentials/reference-updated', (ref: string) => {
      if (ref === this.store.get().credential.ref) void this.readCredential()
    })
    if (typeof off === 'function') this.offs.push(off)
    void this.readCredential()
  }

  dispose() {
    for (const off of this.offs) off()
  }

  value(field: Field): string {
    return String(this.store.get().form.value?.[field] ?? '')
  }

  display(state: SettingsState, field: Field): string {
    return state.drafts[field] ?? String(state.form.value?.[field] ?? '')
  }

  isDirty(state: SettingsState): boolean {
    return FIELDS.some(field => field in state.drafts && (state.drafts[field] ?? '') !== String(state.form.value?.[field] ?? '')) || !!state.drafts.token?.trim()
  }

  invalid(state: SettingsState): Field[] {
    return (['baseUrl', 'studioUrl'] as const).filter(field => {
      const text = this.display(state, field).trim()
      return text !== '' && !URL_FIELD.test(text)
    })
  }

  edit(field: Field | typeof TOKEN, text: string) {
    if (this.baseRevision === undefined) this.baseRevision = this.store.get().form.revision
    this.store.set(state => ({ ...state, drafts: { ...state.drafts, [field]: text }, conflict: false, error: undefined }))
  }

  discard() {
    this.baseRevision = undefined
    this.store.set(state => ({ ...state, drafts: {}, conflict: false, error: undefined }))
  }

  async save(): Promise<boolean> {
    const state = this.store.get()
    if (state.saving || !this.isDirty(state) || this.invalid(state).length) return false
    this.store.set(current => ({ ...current, saving: true, error: undefined, conflict: false }))
    try {
      const ops = FIELDS.flatMap(field => {
        if (!(field in state.drafts)) return []
        const typed = (state.drafts[field] ?? '').trim()
        const next = field === 'baseUrl' || field === 'studioUrl' ? typed.replace(/\/+$/u, '') : typed
        if (next === String(state.form.value?.[field] ?? '')) return []
        return [next ? { op: 'set' as const, path: [field], value: next } : { op: 'unset' as const, path: [field] }]
      })
      if (ops.length) {
        const accepted = await this.form.mutate(ops, this.baseRevision)
        if (!accepted) {
          this.baseRevision = undefined
          this.store.set(current => ({ ...current, saving: false, conflict: true }))
          return false
        }
      }
      const token = state.drafts.token?.trim()
      if (token) {
        const result = await this.remote.credentials.set(state.credential.ref, token)
        if (result && result.ok === false) throw result.error ?? new Error(tr('error.tokenNotSaved'))
        await this.readCredential()
      }
      this.baseRevision = undefined
      this.store.set(current => ({ ...current, drafts: {}, saving: false, savedAt: Date.now() }))
      // The Host re-resolves the connection on its own; give it a moment, then re-read everything.
      window.setTimeout(() => this.core.refreshAll(), 150)
      return true
    } catch (error) {
      this.store.set(current => ({ ...current, saving: false, error: toLfError(error, 'settings.save') }))
      return false
    }
  }

  private async readCredential() {
    const ref = this.store.get().form.value?.tokenEnv || 'LOOPFORGE_TOKEN'
    try {
      const response = await this.remote?.credentials?.describe([ref])
      if (!response?.ok) return
      const view = response.value?.[ref]
      this.store.set(state => ({ ...state, credential: { ref, configured: !!view?.configured, writable: view?.writable ?? true } }))
    } catch { /* credential service unavailable; the page shows the Host status instead */ }
  }
}
