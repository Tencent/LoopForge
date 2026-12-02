<script setup lang="ts">
import { PRIORITY_LABEL, STATUS_LABEL } from '../keys'
import type { Ticket } from '../types'

defineProps<{ items: Ticket[]; loading: boolean }>()
const emit = defineEmits<{ (e: 'open', ticket: Ticket): void }>()

const pad = (n: number) => String(n).padStart(2, '0')

/** 本地时区渲染 YYYY-MM-DD HH:mm（契约 U2）。 */
function formatTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
</script>

<template>
  <div class="list-wrap" :aria-busy="loading">
    <table class="ticket-table">
      <thead>
        <tr>
          <th scope="col">标题</th>
          <th scope="col">优先级</th>
          <th scope="col">状态</th>
          <th scope="col">提交人</th>
          <th scope="col">创建时间</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="ticket in items"
          :key="ticket.id"
          class="ticket-row"
          data-testid="ticket-row"
          :data-ticket-id="ticket.id"
          tabindex="0"
          @click="emit('open', ticket)"
          @keydown.enter="emit('open', ticket)"
        >
          <td class="title-cell" data-testid="ticket-title">{{ ticket.title }}</td>
          <td>
            <span class="tag" :class="`tag-${ticket.priority}`" :data-testid="`priority-${ticket.priority}`">
              {{ PRIORITY_LABEL[ticket.priority] }}
            </span>
          </td>
          <td>{{ STATUS_LABEL[ticket.status] }}</td>
          <td>{{ ticket.submitter }}</td>
          <td class="time-cell">{{ formatTime(ticket.createdAt) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
