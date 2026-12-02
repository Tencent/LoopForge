// 单端预览用的模拟实现（仅 VITE_USE_MOCK === 'true' 时装载）。
// 数据全部虚构；mock 结果不得作为任何验收证据。
import type { CreateInput, ListQuery, ListResponse, Ticket } from '../types'
import { NEXT_STATUS, type StatusKey } from '../keys'
import { ApiError, type TicketApi } from './client'

const SEED_TITLES = [
  '打印机无法连接（模拟）',
  'VPN 登录失败（模拟）',
  '会议室投影无信号（模拟）',
]

const store: Ticket[] = SEED_TITLES.map((title, index) => ({
  id: index + 1,
  title,
  description: '这是模拟数据，未连接后端。',
  priority: (['high', 'medium', 'low'] as const)[index % 3],
  status: (['pending', 'in_progress', 'resolved'] as const)[index % 3],
  submitter: '客服一组',
  createdAt: new Date(Date.now() - index * 60000).toISOString(),
}))

let nextId = store.length + 1

function filtered(query: ListQuery): Ticket[] {
  return store
    .filter((t) => (query.status ? t.status === query.status : true))
    .filter((t) => (query.priority ? t.priority === query.priority : true))
    .sort((a, b) => (a.createdAt < b.createdAt ? 1 : -1))
}

export const mockApi: TicketApi = {
  async list(query) {
    const rows = filtered(query)
    const start = (query.page - 1) * query.pageSize
    return {
      total: rows.length,
      items: rows.slice(start, start + query.pageSize).map((t) => ({ ...t })),
    } as ListResponse
  },

  async create(input: CreateInput) {
    const ticket: Ticket = {
      id: nextId++,
      title: input.title,
      description: input.description,
      priority: input.priority,
      status: 'pending',
      submitter: input.submitter,
      createdAt: new Date().toISOString(),
    }
    store.push(ticket)
    return { ...ticket }
  },

  async get(id) {
    const found = store.find((t) => t.id === id)
    if (!found) throw new ApiError(404, 'NOT_FOUND', '工单不存在')
    return { ...found }
  },

  async transition(id, target: StatusKey) {
    const found = store.find((t) => t.id === id)
    if (!found) throw new ApiError(404, 'NOT_FOUND', '工单不存在')
    if (found.status === target) {
      throw new ApiError(409, 'SAME_STATUS', `工单当前已是「${found.status}」，无需重复变更`)
    }
    if (NEXT_STATUS[found.status] !== target) {
      throw new ApiError(409, 'INVALID_TRANSITION', '只允许前进一级')
    }
    found.status = target
    return { ...found }
  },
}
