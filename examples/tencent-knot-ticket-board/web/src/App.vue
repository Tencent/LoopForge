<script setup lang="ts">
import { onMounted, ref } from 'vue'
import CreateTicketModal from './components/CreateTicketModal.vue'
import ErrorBar from './components/ErrorBar.vue'
import Pagination from './components/Pagination.vue'
import StatusSidebar from './components/StatusSidebar.vue'
import TicketDetailDrawer from './components/TicketDetailDrawer.vue'
import TicketList from './components/TicketList.vue'
import Toast from './components/Toast.vue'
import { useTicketBoard } from './composables/useTicketBoard'
import type { CreateTicketDto } from './types'

const {
  activeStatus, page, pageSize, items, total, counts, loading, error,
  setStatus, setPage, refreshBoard, retry,
  drawerId, detail, detailLoading, detailError, openDrawer, closeDrawer, fetchDetail,
  transitioning, advance, creating, createTicket, toast,
} = useTicketBoard()

const createOpen = ref(false)
const createError = ref<string | null>(null)

function openCreate(): void {
  createError.value = null
  createOpen.value = true
}

async function handleCreate(dto: CreateTicketDto): Promise<void> {
  createError.value = null
  try {
    await createTicket(dto)
    createOpen.value = false
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : '创建失败，请重试'
  }
}

onMounted(() => { void refreshBoard() })
</script>

<template>
  <div class="app-shell">
    <header class="topbar">
      <h1>客户工单看板</h1>
      <div class="topbar-actions">
        <button type="button" class="btn btn-primary" @click="openCreate">新建工单</button>
        <button type="button" class="btn" :disabled="loading" @click="refreshBoard()">刷新</button>
      </div>
    </header>

    <main class="board">
      <StatusSidebar :active="activeStatus" :counts="counts" @select="setStatus" />
      <section class="list-panel" aria-label="工单列表">
        <ErrorBar v-if="error" :message="error" @retry="retry" />
        <TicketList v-if="!error || items.length > 0" :items="items" :loading="loading" @open="openDrawer" @create="openCreate" />
        <Pagination :page="page" :page-size="pageSize" :total="total" @change="setPage" />
      </section>
    </main>

    <CreateTicketModal
      v-model:open="createOpen"
      :submitting="creating"
      :error="createError"
      @submit="handleCreate"
    />
    <TicketDetailDrawer
      :ticket-id="drawerId"
      :ticket="detail"
      :loading="detailLoading"
      :error="detailError"
      :transitioning="transitioning"
      @close="closeDrawer"
      @advance="advance"
      @retry="fetchDetail"
    />
    <Toast :message="toast" />
  </div>
</template>
