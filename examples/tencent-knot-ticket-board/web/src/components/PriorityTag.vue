<script setup lang="ts">
import { PRIORITY_META } from '../constants'
import type { Priority } from '../types'

const props = defineProps<{ priority: Priority }>()
</script>

<template>
  <span class="priority-tag" :class="PRIORITY_META[props.priority]?.className ?? 'priority-low'">
    {{ PRIORITY_META[props.priority]?.label ?? props.priority }}
  </span>
</template>
