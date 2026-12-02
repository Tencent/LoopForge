<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { STATUS_META, formatTime } from '../constants'
import type { Ticket } from '../types'
import ErrorBar from './ErrorBar.vue'
import PriorityTag from './PriorityTag.vue'

const props = defineProps<{
  ticketId: string | number | null
  ticket: Ticket | null
  loading: boolean
  error: string | null
  transitioning: boolean
}>()
const emit = defineEmits<{ close: []; advance: []; retry: [] }>()

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && props.ticketId !== null) {
    event.preventDefault()
    emit('close')
  }
}
watch(() => props.ticketId, (id) => {
  if (id !== null) window.addEventListener('keydown', onKeydown)
  else window.removeEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div v-if="ticketId !== null" class="overlay drawer-overlay" @click.self="emit('close')">
    <aside class="drawer" role="dialog" aria-modal="true" aria-labelledby="detail-title">
      <div class="dialog-header">
        <h2 id="detail-title">工单详情</h2>
        <button type="button" class="icon-btn" aria-label="关闭抽屉" @click="emit('close')">×</button>
      </div>

      <div v-if="loading && !ticket" class="detail-placeholder" role="status">正在加载详情…</div>
      <ErrorBar v-else-if="error" :message="error" @retry="emit('retry')" />
      <template v-else-if="ticket">
        <dl class="detail-grid">
          <div><dt>ID</dt><dd>{{ ticket.id }}</dd></div>
          <div><dt>标题</dt><dd>{{ ticket.title }}</dd></div>
          <div><dt>描述</dt><dd class="detail-description">{{ ticket.description }}</dd></div>
          <div><dt>优先级</dt><dd><PriorityTag :priority="ticket.priority" /></dd></div>
          <div><dt>状态</dt><dd>{{ STATUS_META[ticket.status]?.label ?? ticket.status }}</dd></div>
          <div><dt>提交人</dt><dd>{{ ticket.submitter }}</dd></div>
          <div>
            <dt>创建时间</dt>
            <dd><time :datetime="ticket.createdAt">{{ formatTime(ticket.createdAt) }}</time></dd>
          </div>
        </dl>
        <div v-if="ticket.status !== 'resolved'" class="drawer-actions">
          <button type="button" class="btn btn-primary" :disabled="transitioning" @click="emit('advance')">
            {{ transitioning ? '推进中…' : '推进到下一状态' }}
          </button>
        </div>
      </template>
    </aside>
  </div>
</template>
