import type { PriorityKey, StatusKey } from './keys'

/** 线上原始形状（HTTP 响应） */
export interface TicketWire {
  id: number
  title: string
  description: string
  priority: string
  status: string
  submitter: string
  createdAt: string
}

/** 视图模型（内部键），组件只用这个 */
export interface Ticket {
  id: number
  title: string
  description: string
  priority: PriorityKey
  status: StatusKey
  submitter: string
  createdAt: string
}

export interface ListResponseWire {
  total: number
  items: TicketWire[]
}

export interface ListResponse {
  total: number
  items: Ticket[]
}

export interface ListQuery {
  status?: StatusKey
  priority?: PriorityKey
  page: number
  pageSize: number
}

export interface CreateInput {
  title: string
  description: string
  priority: PriorityKey
  submitter: string
}

export interface ApiErrorShape {
  code: string
  message: string
  field?: string
}
