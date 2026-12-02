import { ref } from 'vue'
import { api } from '../api/tickets'
import { PAGE_SIZE, STATUS_META, STATUS_ORDER } from '../constants'
import type { CreateTicketDto, Status, Ticket } from '../types'

function messageOf(error: unknown): string {
  if (error instanceof Error && error.message.trim()) return error.message
  return '请求失败，请稍后重试'
}

// 单一 composable 作为看板唯一状态源；不引入状态库。
const activeStatus = ref<Status>('pending')
const page = ref(1)
const pageSize = PAGE_SIZE
const items = ref<Ticket[]>([])
const total = ref(0)
const counts = ref<Record<Status, number | null>>({ pending: null, processing: null, resolved: null })
const loading = ref(false)
const error = ref<string | null>(null)

let boardReqId = 0
let listReqId = 0
let countReqId = 0

async function fetchList(): Promise<void> {
  const requestId = ++listReqId
  try {
    const result = await api.list({ status: activeStatus.value, page: page.value, pageSize })
    if (requestId !== listReqId) return
    items.value = Array.isArray(result.items) ? result.items : []
    total.value = Number.isFinite(result.total) ? result.total : 0
    const lastPage = Math.max(1, Math.ceil(total.value / pageSize))
    if (page.value > lastPage) {
      page.value = lastPage
      return fetchList()
    }
    error.value = null
  } catch (cause) {
    if (requestId !== listReqId) return
    error.value = messageOf(cause) // FR-11/M1：失败保留上次成功列表，不清空 items
  }
}

async function fetchCounts(): Promise<void> {
  const requestId = ++countReqId
  const pairs = await Promise.all(
    STATUS_ORDER.map(async (status) => {
      try {
        const result = await api.list({ status, page: 1, pageSize: 1 })
        return [status, Number(result.total)] as const
      } catch {
        return [status, null] as const // 单栏失败显示 —，不阻塞主列表
      }
    }),
  )
  if (requestId !== countReqId) return
  for (const [status, value] of pairs) {
    counts.value[status] = value !== null && Number.isFinite(value) ? value : null
  }
}

/** FR-12/M1：[刷新] 与新建/推进共用；保持 status 与 page 不变。 */
async function refreshBoard(): Promise<void> {
  const requestId = ++boardReqId
  loading.value = true
  await Promise.all([fetchList(), fetchCounts()])
  if (requestId === boardReqId) loading.value = false
}

function setStatus(status: Status): void {
  if (activeStatus.value !== status) {
    activeStatus.value = status
    page.value = 1
  }
  void refreshBoard()
}

function setPage(next: number): void {
  const maxPage = Math.max(1, Math.ceil(total.value / pageSize))
  const target = Math.min(maxPage, Math.max(1, next))
  if (target === page.value) return
  page.value = target
  void refreshBoard()
}

function retry(): void {
  void refreshBoard()
}

// 详情抽屉（M3：固定调 GET /{id}）
const drawerId = ref<string | number | null>(null)
const detail = ref<Ticket | null>(null)
const detailLoading = ref(false)
const detailError = ref<string | null>(null)
let detailReqId = 0

function openDrawer(id: string | number): void {
  drawerId.value = id
  detail.value = null
  detailError.value = null
  void fetchDetail()
}

async function fetchDetail(): Promise<void> {
  const id = drawerId.value
  if (id === null) return
  const requestId = ++detailReqId
  detailLoading.value = true
  detailError.value = null
  try {
    const ticket = await api.get(id)
    if (requestId === detailReqId && drawerId.value === id) detail.value = ticket
  } catch (cause) {
    if (requestId === detailReqId) detailError.value = messageOf(cause)
  } finally {
    if (requestId === detailReqId) detailLoading.value = false
  }
}

function closeDrawer(): void {
  detailReqId += 1
  drawerId.value = null
  detail.value = null
  detailError.value = null
  detailLoading.value = false
}

// 推进（M2）：成功 → 关抽屉 + Toast 2s + 刷新列表与三栏数量；失败 → 抽屉内展示后端原文。
const transitioning = ref(false)
async function advance(): Promise<void> {
  const ticket = detail.value
  if (!ticket) return
  const next = STATUS_META[ticket.status]?.next
  if (!next) return
  transitioning.value = true
  try {
    await api.transition(ticket.id, next)
    closeDrawer()
    showToast('已推进到下一状态')
    await refreshBoard()
  } catch (cause) {
    detailError.value = messageOf(cause)
  } finally {
    transitioning.value = false
  }
}

// 新建
const creating = ref(false)
async function createTicket(dto: CreateTicketDto): Promise<void> {
  creating.value = true
  try {
    await api.create(dto)
    await refreshBoard()
  } finally {
    creating.value = false
  }
}

const toast = ref('')
let toastTimer: ReturnType<typeof setTimeout> | undefined
function showToast(message: string): void {
  toast.value = message
  if (toastTimer) clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toast.value = '' }, 2000)
}

export function useTicketBoard() {
  return {
    activeStatus, page, pageSize, items, total, counts, loading, error,
    setStatus, setPage, refreshBoard, retry,
    drawerId, detail, detailLoading, detailError, openDrawer, closeDrawer, fetchDetail,
    transitioning, advance, creating, createTicket, toast,
  }
}
