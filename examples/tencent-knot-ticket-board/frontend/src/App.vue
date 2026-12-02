<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import StatusColumns from './components/StatusColumns.vue'
import TicketList from './components/TicketList.vue'
import Pager from './components/Pager.vue'
import CreateDialog from './components/CreateDialog.vue'
import DetailDrawer from './components/DetailDrawer.vue'
import ErrorBar from './components/ErrorBar.vue'
import { STATUS_KEYS, STATUS_LABEL, type StatusKey } from './keys'
import { ApiError, IS_MOCK, getApi } from './api/client'
import type { Ticket } from './types'

const selectedStatus = ref<StatusKey>('pending')
const page = ref(1)
const pageSize = 20

const items = ref<Ticket[]>([])
const total = ref(0)
const counts = reactive<Record<StatusKey, number | null>>({
  pending: null,
  in_progress: null,
  resolved: null,
})

const loading = ref(false)
const errorMessage = ref('')
const dialogOpen = ref(false)
const drawerTicket = ref<Ticket | null>(null)

function messageOf(err: unknown): string {
  if (err instanceof ApiError) return err.message || '服务暂不可用，请重试'
  return '服务暂不可用，请重试'
}

/** 请求序号：切换状态栏时旧请求的响应必须丢弃，不得覆盖新状态（契约 U1）。 */
let requestSeq = 0

/** 契约 §6.1：1 次当前状态列表 + 2 次计数（pageSize=1），共 3 次请求。 */
async function refresh() {
  const seq = ++requestSeq
  const current = selectedStatus.value
  loading.value = true
  errorMessage.value = ''
  try {
    const api = await getApi()
    const res = await api.list({ status: current, page: page.value, pageSize })
    if (seq !== requestSeq || current !== selectedStatus.value) return // 过期响应直接丢弃
    items.value = res.items
    total.value = res.total
    counts[current] = res.total

    const others = STATUS_KEYS.filter((key) => key !== current)
    await Promise.all(
      others.map(async (key) => {
        try {
          const counted = await api.list({ status: key, page: 1, pageSize: 1 })
          if (seq !== requestSeq) return
          counts[key] = counted.total
        } catch {
          if (seq !== requestSeq) return
          counts[key] = null
          errorMessage.value = '部分状态统计加载失败，请点击重试'
        }
      }),
    )
  } catch (err) {
    if (seq !== requestSeq || current !== selectedStatus.value) return
    errorMessage.value = messageOf(err)
    items.value = []
    total.value = 0
    // 本轮取数整体失败：三栏徽标全部置 —，不得用旧值冒充（契约 §6.1）
    for (const key of STATUS_KEYS) counts[key] = null
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

/** 切页：只重发当前状态列表请求，另两栏徽标不重发（契约 §6.2）。 */
async function refreshListOnly() {
  const seq = ++requestSeq
  const current = selectedStatus.value
  loading.value = true
  errorMessage.value = ''
  try {
    const api = await getApi()
    const res = await api.list({ status: current, page: page.value, pageSize })
    if (seq !== requestSeq || current !== selectedStatus.value) return
    items.value = res.items
    total.value = res.total
    counts[current] = res.total
  } catch (err) {
    if (seq !== requestSeq || current !== selectedStatus.value) return
    errorMessage.value = messageOf(err)
    items.value = []
    total.value = 0
    // 本轮取数整体失败：三栏徽标全部置 —，不得用旧值冒充（契约 §6.1）
    for (const key of STATUS_KEYS) counts[key] = null
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

function selectStatus(key: StatusKey) {
  if (key === selectedStatus.value) return
  selectedStatus.value = key
  page.value = 1 // 切换状态栏时页码重置（契约 §6.2）
  drawerTicket.value = null
  void refresh()
}

function changePage(target: number) {
  page.value = target
  void refreshListOnly()
}

async function onCreated() {
  dialogOpen.value = false
  // 新建成功后回到「待处理」第 1 页，保证新工单可见（契约 §6.1 / F5）
  selectedStatus.value = 'pending'
  page.value = 1
  await refresh()
}

async function onAdvanced(ticket: Ticket) {
  drawerTicket.value = ticket // 抽屉保持打开，展示最新完整对象（契约 U12）
  await refresh()
}

/** 弹窗与抽屉的 5xx / 网络失败统一进页面错误条（契约 §5 / D7）。 */
function onServerError(message: string) {
  errorMessage.value = message || '服务暂不可用，请重试'
}

onMounted(() => {
  void refresh()
})
</script>

<template>
  <div class="app">
    <div v-if="IS_MOCK" class="mock-banner" data-testid="mock-banner" role="status">
      <strong>模拟数据演示</strong>：未连接后端，仅用于页面预览，<u>不可作为验收证据</u>。
    </div>

    <header class="topbar">
      <h1 data-testid="page-title">客户工单看板</h1>
      <div class="actions">
        <button type="button" class="btn btn-primary" data-testid="create-button" @click="dialogOpen = true">
          新建工单
        </button>
        <button type="button" class="btn" data-testid="refresh-button" :disabled="loading" @click="refresh">
          {{ loading ? '刷新中…' : '刷新' }}
        </button>
      </div>
    </header>

    <ErrorBar v-if="errorMessage" :message="errorMessage" @retry="refresh" />

    <StatusColumns :selected="selectedStatus" :counts="counts" @select="selectStatus" />

    <section class="panel">
      <h2 class="panel-title">{{ STATUS_LABEL[selectedStatus] }}工单</h2>

      <TicketList v-if="items.length" :items="items" :loading="loading" @open="drawerTicket = $event" />

      <div v-else-if="!loading && !errorMessage" class="empty" data-testid="empty-state">
        <p>当前没有{{ STATUS_LABEL[selectedStatus] }}工单，先创建一条试试。</p>
        <button type="button" class="btn btn-primary" data-testid="empty-create" @click="dialogOpen = true">
          新建工单
        </button>
      </div>

      <div v-else-if="loading" class="loading-hint" data-testid="loading-hint">加载中…</div>

      <Pager :page="page" :page-size="pageSize" :total="total" @change="changePage" />
    </section>

    <CreateDialog
      :open="dialogOpen"
      @close="dialogOpen = false"
      @created="onCreated"
      @server-error="onServerError"
    />

    <DetailDrawer
      :ticket="drawerTicket"
      @close="drawerTicket = null"
      @advanced="onAdvanced"
      @server-error="onServerError"
    />
  </div>
</template>
