<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { PRIORITY_LABEL, STATUS_LABEL, nextStatusKey } from '../keys'
import { ApiError, getApi } from '../api/client'
import type { Ticket } from '../types'

const props = defineProps<{ ticket: Ticket | null }>()
const emit = defineEmits<{
  (e: 'close'): void
  (e: 'advanced', ticket: Ticket): void
  (e: 'server-error', message: string): void
}>()

const advancing = ref(false)
const conflictMessage = ref('')
const closeButton = ref<HTMLButtonElement | null>(null)

const nextKey = computed(() => (props.ticket ? nextStatusKey(props.ticket.status) : null))
const canAdvance = computed(() => Boolean(props.ticket) && nextKey.value !== null)

const pad = (n: number) => String(n).padStart(2, '0')
function formatTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

watch(
  () => props.ticket?.id,
  async (id) => {
    conflictMessage.value = ''
    if (id) {
      await nextTick()
      closeButton.value?.focus()
    }
  },
)

async function advance() {
  const ticket = props.ticket
  const target = nextKey.value
  if (!ticket || !target || advancing.value) return

  advancing.value = true
  conflictMessage.value = ''
  try {
    const api = await getApi()
    const updated = await api.transition(ticket.id, target)
    emit('advanced', updated)
  } catch (err) {
    if (err instanceof ApiError && err.status === 409) {
      // 409：抽屉内联展示后端原文，并静默重取详情同步（契约 U7）
      conflictMessage.value = err.message
      try {
        const api = await getApi()
        const fresh = await api.get(ticket.id)
        emit('advanced', fresh)
      } catch {
        /* 同步失败不覆盖 409 文案 */
      }
    } else if (err instanceof ApiError) {
      emit('server-error', err.message || '服务暂不可用，请重试')
    } else {
      emit('server-error', '服务暂不可用，请重试')
    }
  } finally {
    advancing.value = false
  }
}
</script>

<template>
  <aside
    v-if="ticket"
    class="drawer"
    role="dialog"
    aria-modal="false"
    aria-labelledby="drawer-title"
    data-testid="detail-drawer"
    @keydown.esc.stop="emit('close')"
  >
    <header class="drawer-head">
      <h2 id="drawer-title">工单详情</h2>
      <button
        ref="closeButton"
        type="button"
        class="btn btn-ghost"
        data-testid="close-drawer"
        @click="emit('close')"
      >
        关闭
      </button>
    </header>

    <dl class="drawer-body">
      <dt>ID</dt>
      <dd data-testid="drawer-id">{{ ticket.id }}</dd>

      <dt>标题</dt>
      <dd data-testid="drawer-title-text">{{ ticket.title }}</dd>

      <dt>描述</dt>
      <dd data-testid="drawer-description">{{ ticket.description }}</dd>

      <dt>优先级</dt>
      <dd data-testid="drawer-priority">{{ PRIORITY_LABEL[ticket.priority] }}</dd>

      <dt>状态</dt>
      <dd data-testid="drawer-status">{{ STATUS_LABEL[ticket.status] }}</dd>

      <dt>提交人</dt>
      <dd data-testid="drawer-submitter">{{ ticket.submitter }}</dd>

      <dt>创建时间</dt>
      <dd data-testid="drawer-created-at">{{ formatTime(ticket.createdAt) }}</dd>
    </dl>

    <p v-if="conflictMessage" class="conflict" role="alert" data-testid="drawer-transition-error">
      {{ conflictMessage }}
    </p>

    <footer class="drawer-foot">
      <button
        v-if="canAdvance"
        type="button"
        class="btn btn-primary"
        data-testid="advance-button"
        :disabled="advancing"
        @click="advance"
      >
        {{ advancing ? '推进中…' : '推进到下一状态' }}
      </button>
      <p v-else class="drawer-hint" data-testid="drawer-terminal-hint">
        工单已解决，不可再变更状态。
      </p>
    </footer>
  </aside>
</template>
