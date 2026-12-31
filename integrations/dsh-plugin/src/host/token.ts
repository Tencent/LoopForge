// The LoopForge token, held by DSH's credentials service under the reference
// the plugin config names. The configuration page writes it to
// `$DSH_HOME/.credentials.yaml`; without a stored value the service falls back
// to the process environment and `.env` files.
//
// Requests read the cached value synchronously. Lookups run strictly one after
// another, so a slow early answer (for instance, one made before the
// credentials service mounted) never overwrites a later one.

const REF = /^[A-Za-z_][A-Za-z0-9_]*$/u

export interface CredentialsService {
  resolve(ref: string): Promise<{ value?: string } | undefined>
}

export class TokenSource {
  private ref: string | undefined
  private value: string | undefined
  private queue: Promise<unknown> = Promise.resolve()

  constructor(
    private readonly refOf: () => string,
    private readonly credentials: () => CredentialsService | undefined,
    private readonly env: NodeJS.ProcessEnv,
    private readonly onChange: () => void,
  ) {}

  /** The token for the current reference, or undefined while unknown or unset. */
  current(): string | undefined {
    if (this.refOf() !== this.ref) {
      void this.refresh()
      return undefined
    }
    return this.value
  }

  get reference() {
    return this.ref
  }

  refresh(): Promise<string | undefined> {
    const next = this.queue.catch(() => {}).then(() => this.lookup())
    this.queue = next
    return next
  }

  private async lookup(): Promise<string | undefined> {
    const ref = this.refOf()
    const service = this.credentials()
    let value: unknown
    if (service && REF.test(ref)) value = (await service.resolve(ref))?.value
    else if (REF.test(ref)) value = this.env[ref]
    const token = typeof value === 'string' && value.trim() ? value.trim() : undefined
    const changed = ref !== this.ref || token !== this.value
    this.ref = ref
    this.value = token
    if (changed) this.onChange()
    return token
  }
}
