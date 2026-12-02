<script setup lang="ts">
import { STATUS_META, formatTime } from '../constants'
import type { Ticket } from '../types'
import PriorityTag from './PriorityTag.vue'

defineProps<{ items: Ticket[]; loading: boolean }>()
const emit = defineEmits<{ open: [id: string | number]; create: [] }>()
</script>

<template>
  <div class="ticket-list-wrap">
    <div v-if="loading && items.length === 0" class="list-placeholder" role="status">正在加载工单…</div>
    <div v-else-if="items.length === 0" class="empty-state">
      <p class="empty-title">当前状态下暂无工单</p>
      <p class="empty-hint">可以新建一条工单，或从左侧切换其他状态查看。</p>
      <button type="button" class="btn btn-primary" @click="emit('create')">新建工单</button>
    </div>
    <ul v-else class="ticket-list">
      <li v-for="ticket in items" :key="ticket.id">
        <button type="button" class="ticket-row" @click="emit('open', ticket.id)">
          <span class="ticket-title">{{ ticket.title }}</span>
          <span class="ticket-meta">
            <PriorityTag :priority="ticket.priority" />
            <span class="ticket-status">{{ STATUS_META[ticket.status]?.label ?? ticket.status }}</span>
            <span class="ticket-submitter">提交人：{{ ticket.submitter }}</span>
            <time class="ticket-time" :datetime="ticket.createdAt">{{ formatTime(ticket.createdAt) }}</time>
          </span>
        </button>
      </li>
    </ul>
  </div>
</template>
