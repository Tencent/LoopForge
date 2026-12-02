import { PRIORITY_META, STATUS_META } from '../constants'
import type { CreateTicketDto, ListQuery, ListResult, Priority, Status, Ticket, TicketApi } from '../types'
import { request } from './client'
import { mockApi } from './mock'

type WireTicket = Omit<Ticket, 'status' | 'priority'> & { status: string; priority: string }
const statusKeys = new Map(Object.entries(STATUS_META).map(([key, meta]) => [meta.label, key as Status]))
const priorityKeys = new Map(Object.entries(PRIORITY_META).map(([key, meta]) => [meta.label, key as Priority]))

function fromWire(row: WireTicket): Ticket {
  const status = statusKeys.get(row.status)
  const priority = priorityKeys.get(row.priority)
  if (!status || !priority) throw new Error('工单包含无法识别的状态或优先级')
  return { ...row, status, priority }
}

export const liveApi: TicketApi = {
  async list(query: ListQuery): Promise<ListResult> {
    const params = new URLSearchParams({
      status: STATUS_META[query.status].label,
      page: String(query.page),
      pageSize: String(query.pageSize),
    })
    if (query.priority) params.set('priority', PRIORITY_META[query.priority].label)
    const result = await request<{ total: number; items: WireTicket[] }>(`/tickets?${params}`)
    return { total: result.total, items: result.items.map(fromWire) }
  },

  async get(id: string | number): Promise<Ticket> {
    const row = await request<WireTicket>(`/tickets/${encodeURIComponent(String(id))}`)
    return fromWire(row)
  },

  create(dto: CreateTicketDto) {
    const payload = { ...dto, priority: PRIORITY_META[dto.priority].label }
    return request<Pick<Ticket, 'id' | 'createdAt'>>('/tickets', { method: 'POST', body: JSON.stringify(payload) })
  },

  async transition(id: string | number, toStatus: Status): Promise<Ticket> {
    const row = await request<WireTicket>(`/tickets/${encodeURIComponent(String(id))}/transition`, {
      method: 'POST',
      body: JSON.stringify({ status: STATUS_META[toStatus].label }),
    })
    return fromWire(row)
  },
}

export const api: TicketApi = import.meta.env.VITE_USE_MOCK === 'true' ? mockApi : liveApi
