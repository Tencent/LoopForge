<script setup lang="ts">
defineProps<{ message: string }>()
const emit = defineEmits<{ (e: 'retry'): void }>()
</script>

<template>
  <div class="error-bar" role="alert" data-testid="error-bar">
    <span class="error-text">{{ message }}</span>
    <button type="button" class="btn btn-small" data-testid="retry-button" @click="emit('retry')">
      重试
    </button>
  </div>
</template>
