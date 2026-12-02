<script setup lang="ts">
import { STATUS_KEYS, STATUS_LABEL, type StatusKey } from '../keys'

const props = defineProps<{
  selected: StatusKey
  counts: Record<StatusKey, number | null>
}>()

const emit = defineEmits<{ (e: 'select', key: StatusKey): void }>()

function countText(key: StatusKey): string {
  const value = props.counts[key]
  return value === null || value === undefined ? '—' : String(value)
}
</script>

<template>
  <nav class="columns" aria-label="状态分栏">
    <button
      v-for="key in STATUS_KEYS"
      :key="key"
      type="button"
      class="column"
      :class="{ active: selected === key }"
      :data-testid="`status-column-${key}`"
      :aria-pressed="selected === key"
      @click="emit('select', key)"
    >
      <span class="column-label">{{ STATUS_LABEL[key] }}</span>
      <span class="column-count" :data-testid="`status-count-${key}`">{{ countText(key) }}</span>
    </button>
  </nav>
</template>
