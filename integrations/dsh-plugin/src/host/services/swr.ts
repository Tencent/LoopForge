// Stale-while-revalidate cache keyed by session: readers get a recent value at
// once, a stale value while one rebuild runs behind them, and wait only when
// nothing usable is cached. Concurrent readers share a single build.

export interface SwrValue<T> { value: T; stale: boolean }

export class Swr<T> {
  private readonly cache = new Map<string, { at: number; value: T }>()
  private readonly inflight = new Map<string, Promise<T>>()

  constructor(
    private readonly build: (key: string) => Promise<T>,
    private readonly ttl: { freshMs: number; staleMs: number },
    private readonly now: () => number = Date.now,
  ) {}

  async read(key: string): Promise<SwrValue<T>> {
    const hit = this.cache.get(key)
    const age = hit ? this.now() - hit.at : Infinity
    if (hit && age < this.ttl.freshMs) return { value: hit.value, stale: false }
    if (hit && age < this.ttl.staleMs) {
      this.rebuild(key).catch(() => {})
      return { value: hit.value, stale: true }
    }
    return { value: await this.rebuild(key), stale: false }
  }

  /** The cached value regardless of age, if any. */
  peek(key: string): T | undefined {
    return this.cache.get(key)?.value
  }

  rebuild(key: string): Promise<T> {
    let pending = this.inflight.get(key)
    if (!pending) {
      const next = this.build(key).then(value => {
        if (this.inflight.get(key) === next) this.cache.set(key, { at: this.now(), value })
        return value
      }).finally(() => {
        if (this.inflight.get(key) === next) this.inflight.delete(key)
      })
      pending = next
      this.inflight.set(key, pending)
    }
    return pending
  }

  forget(key: string) {
    this.cache.delete(key)
    this.inflight.delete(key)
  }

  clear() {
    this.cache.clear()
    this.inflight.clear()
  }
}
