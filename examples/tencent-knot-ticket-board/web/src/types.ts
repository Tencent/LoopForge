export type Priority = 'high' | 'medium' | 'low'
export type Status = 'pending' | 'processing' | 'resolved'

export interface Ticket {
  id: string | number
  title: string
  description: string
  priority: Priority
  status: Status
  submitter: string
  createdAt: string
}

export interface ListQuery {
  status: Status
  priority?: '' | Priority
  page: number
  pageSize: number
}

export interface ListResult {
  total: number
  items: Ticket[]
}

export interface CreateTicketDto {
  title: string
  description: string
  priority: Priority
  submitter: string
}

export interface TicketApi {
  list(query: ListQuery): Promise<ListResult>
  get(id: string | number): Promise<Ticket>
  create(dto: CreateTicketDto): Promise<Pick<Ticket, 'id' | 'createdAt'>>
  transition(id: string | number, toStatus: Status): Promise<Ticket>
}
