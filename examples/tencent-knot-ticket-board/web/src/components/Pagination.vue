<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ page: number; pageSize: number; total: number }>()
const emit = defineEmits<{ change: [page: number] }>()

const maxPage = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))
const prevDisabled = computed(() => props.page <= 1)
const nextDisabled = computed(() => props.page >= maxPage.value)
</script>

<template>
  <div class="pagination">
    <span class="pagination-total">共 {{ total }} 条</span>
    <div class="pagination-controls">
      <button type="button" class="btn" :disabled="prevDisabled" @click="emit('change', page - 1)">上一页</button>
      <span class="pagination-page">第 {{ page }} / {{ maxPage }} 页</span>
      <button type="button" class="btn" :disabled="nextDisabled" @click="emit('change', page + 1)">下一页</button>
    </div>
  </div>
</template>
