const BASE = (import.meta.env.VITE_API_BASE || '/api').replace(/\/$/, '')

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

/** FR-09/E4：按 message → error → detail → statusText 顺序取后端原文，绝不伪造提示。 */
function extractMessage(payload: unknown, status: number, statusText: string): string {
  if (payload && typeof payload === 'object') {
    const record = payload as Record<string, unknown>
    for (const key of ['message', 'error', 'detail']) {
      const value = record[key]
      if (typeof value === 'string' && value.trim()) return value
    }
  }
  if (typeof payload === 'string' && payload.trim()) return payload
  const fallback = `请求失败（HTTP ${status}）`
  return statusText ? `${fallback} ${statusText}` : fallback
}

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const { headers, ...rest } = init ?? {}
  let response: Response
  try {
    response = await fetch(`${BASE}${path}`, {
      ...rest,
      headers: { 'Content-Type': 'application/json', ...(headers as Record<string, string> | undefined) },
    })
  } catch {
    throw new ApiError('网络请求失败，请检查网络或后端服务', 0)
  }

  const text = await response.text().catch(() => '')
  let payload: unknown = null
  if (text) {
    try {
      payload = JSON.parse(text)
    } catch {
      payload = text
    }
  }

  if (!response.ok) {
    throw new ApiError(extractMessage(payload, response.status, response.statusText), response.status)
  }
  return payload as T
}
