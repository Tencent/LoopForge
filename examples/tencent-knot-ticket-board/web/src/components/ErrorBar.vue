<script setup lang="ts">
defineProps<{ message: string }>()
const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <div class="error-bar" role="alert">
    <span class="error-icon" aria-hidden="true">!</span>
    <span class="error-text">{{ message }}</span>
    <button type="button" class="btn btn-small" @click="emit('retry')">重试</button>
  </div>
</template>
