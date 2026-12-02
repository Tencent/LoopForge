<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ page: number; pageSize: number; total: number }>()
const emit = defineEmits<{ (e: 'change', page: number): void }>()

const totalPages = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))
const canPrev = computed(() => props.page > 1)
const canNext = computed(() => props.page < totalPages.value)

function go(target: number) {
  if (target < 1 || target > totalPages.value) return
  emit('change', target)
}
</script>

<template>
  <div class="pager">
    <button
      type="button"
      class="btn"
      data-testid="prev-page"
      :disabled="!canPrev"
      @click="go(page - 1)"
    >
      上一页
    </button>
    <span class="pager-info" data-testid="pager-info">
      第 {{ page }} / {{ totalPages }} 页，共 {{ total }} 条
    </span>
    <button
      type="button"
      class="btn"
      data-testid="next-page"
      :disabled="!canNext"
      @click="go(page + 1)"
    >
      下一页
    </button>
  </div>
</template>
