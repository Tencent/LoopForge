// API 客户端边界：唯一允许做「内部键 ↔ 线上中文值」转换的地方（契约 §1.2）。
// 组件禁止直接 fetch，也禁止出现中文字面状态值。
import {
  fromWirePriority,
  fromWireStatus,
  toWirePriority,
  toWireStatus,
  type PriorityKey,
  type StatusKey,
} from '../keys'
import type {
  ApiErrorShape,
  CreateInput,
  ListQuery,
  ListResponse,
  Ticket,
  TicketWire,
} from '../types'

const BASE = (import.meta.env.VITE_API_BASE || '/api').replace(/\/+$/, '')
/** 仅当构建期字面量为 "true" 时启用模拟数据；默认关闭。 */
export const IS_MOCK = import.meta.env.VITE_USE_MOCK === 'true'

export class ApiError extends Error {
  status: number
  code: string
  field?: string

  constructor(status: number, code: string, message: string, field?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.field = field
  }
}

export interface TicketApi {
  list(query: ListQuery): Promise<ListResponse>
  create(input: CreateInput): Promise<Ticket>
  get(id: number): Promise<Ticket>
  transition(id: number, target: StatusKey): Promise<Ticket>
}

function toTicket(wire: TicketWire): Ticket {
  try {
    return {
      id: wire.id,
      title: wire.title,
      description: wire.description,
      priority: fromWirePriority(wire.priority),
      status: fromWireStatus(wire.status),
      submitter: wire.submitter,
      createdAt: wire.createdAt,
    }
  } catch (err) {
    // 未知线上值不得静默降级
    throw new ApiError(
      0,
      'UNKNOWN_WIRE_VALUE',
      (err as Error).message || '接口返回了无法识别的枚举值',
    )
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 10000)
  let res: Response
  try {
    res = await fetch(`${BASE}${path}`, {
      ...init,
      signal: controller.signal,
      headers: {
        'Content-Type': 'application/json; charset=utf-8',
        ...(init.headers || {}),
      },
    })
  } catch {
    throw new ApiError(0, 'NETWORK', '服务暂不可用，请重试')
  } finally {
    clearTimeout(timer)
  }

  if (res.status === 204) return undefined as T

  const text = await res.text()
  let body: unknown = null
  if (text) {
    try {
      body = JSON.parse(text)
    } catch {
      body = null
    }
  }

  if (!res.ok) {
    const shape = (body || {}) as ApiErrorShape
    throw new ApiError(
      res.status,
      shape.code || 'INTERNAL',
      shape.message || '服务暂不可用，请重试',
      shape.field,
    )
  }
  return body as T
}

function buildQuery(query: ListQuery): string {
  const params = new URLSearchParams()
  // 契约 §6.3：空参数必须省略，不得拼成 status=
  if (query.status) params.set('status', toWireStatus(query.status))
  if (query.priority) params.set('priority', toWirePriority(query.priority))
  params.set('page', String(query.page))
  params.set('pageSize', String(query.pageSize))
  return params.toString()
}

export const realApi: TicketApi = {
  async list(query) {
    const data = await request<{ total: number; items: TicketWire[] }>(
      `/tickets?${buildQuery(query)}`,
    )
    return { total: data.total, items: (data.items || []).map(toTicket) }
  },

  async create(input) {
    const wire = await request<TicketWire>('/tickets', {
      method: 'POST',
      body: JSON.stringify({
        title: input.title,
        description: input.description,
        priority: toWirePriority(input.priority),
        submitter: input.submitter,
      }),
    })
    return toTicket(wire)
  },

  async get(id) {
    return toTicket(await request<TicketWire>(`/tickets/${id}`))
  },

  async transition(id, target) {
    // body 的中文值由内部键映射得出，不由界面文案推断（契约 U6）
    const wire = await request<TicketWire>(`/tickets/${id}/transition`, {
      method: 'POST',
      body: JSON.stringify({ status: toWireStatus(target) }),
    })
    return toTicket(wire)
  },
}

let cached: TicketApi | null = null

/** 唯一入口：默认真实 API；仅 VITE_USE_MOCK==='true' 时装载模拟实现。 */
export async function getApi(): Promise<TicketApi> {
  if (cached) return cached
  if (IS_MOCK) {
    const mod = await import('./mock')
    cached = mod.mockApi
  } else {
    cached = realApi
  }
  return cached
}

export type { PriorityKey, StatusKey }
