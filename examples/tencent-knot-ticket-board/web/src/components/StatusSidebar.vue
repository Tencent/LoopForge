<script setup lang="ts">
import { STATUS_META, STATUS_ORDER } from '../constants'
import type { Status } from '../types'

defineProps<{ active: Status; counts: Record<Status, number | null> }>()
const emit = defineEmits<{ select: [status: Status] }>()
</script>

<template>
  <nav class="status-sidebar" aria-label="状态分栏">
    <h2 class="sidebar-title">工单状态</h2>
    <button
      v-for="status in STATUS_ORDER"
      :key="status"
      type="button"
      class="status-item"
      :class="{ active: status === active }"
      :aria-current="status === active ? 'true' : undefined"
      @click="emit('select', status)"
    >
      <span class="status-label">{{ STATUS_META[status].label }}</span>
      <span class="status-count">{{ counts[status] ?? '—' }}</span>
    </button>
  </nav>
</template>
