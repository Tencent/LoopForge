<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { FIELD_LIMITS, PRIORITY_META, PRIORITY_ORDER, charCount } from '../constants'
import type { CreateTicketDto, Priority } from '../types'

const props = defineProps<{ open: boolean; submitting?: boolean; error?: string | null }>()
const emit = defineEmits<{ 'update:open': [value: boolean]; submit: [dto: CreateTicketDto] }>()

const form = reactive({ title: '', description: '', priority: 'medium' as Priority, submitter: '' })
const touched = reactive({ title: false, description: false, submitter: false })
const submitted = ref(false)
const titleInput = ref<HTMLInputElement | null>(null)
let opener: HTMLElement | null = null

type FieldKey = 'title' | 'description' | 'submitter'
const errors = computed<Record<FieldKey, string>>(() => {
  const result = { title: '', description: '', submitter: '' }
  const labels: Record<FieldKey, string> = { title: '标题', description: '描述', submitter: '提交人' }
  for (const key of ['title', 'description', 'submitter'] as FieldKey[]) {
    const length = charCount(form[key])
    const { min, max } = FIELD_LIMITS[key]
    if (length < min) result[key] = `${labels[key]}不能为空`
    else if (length > max) result[key] = `${labels[key]}不能超过 ${max} 字（当前 ${length} 字）`
  }
  return result
})
const hasErrors = computed(() => Object.values(errors.value).some(Boolean))
function visibleError(key: FieldKey): string {
  return submitted.value || touched[key] ? errors.value[key] : ''
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && props.open && !props.submitting) {
    event.preventDefault()
    emit('update:open', false)
  }
}

watch(() => props.open, async (open) => {
  if (open) {
    opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    form.title = ''
    form.description = ''
    form.priority = 'medium'
    form.submitter = ''
    touched.title = false
    touched.description = false
    touched.submitter = false
    submitted.value = false
    window.addEventListener('keydown', onKeydown)
    await nextTick()
    titleInput.value?.focus()
  } else {
    window.removeEventListener('keydown', onKeydown)
    const target = opener
    opener = null
    target?.focus()
  }
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))

function close(): void {
  if (props.submitting) return
  emit('update:open', false)
}

function submit(): void {
  submitted.value = true
  if (hasErrors.value || props.submitting) return
  emit('submit', {
    title: form.title.trim(),
    description: form.description.trim(),
    priority: form.priority,
    submitter: form.submitter.trim(),
  })
}
</script>

<template>
  <div v-if="open" class="overlay" @click.self="close">
    <div class="modal" role="dialog" aria-modal="true" aria-labelledby="create-title">
      <div class="dialog-header">
        <h2 id="create-title">新建工单</h2>
        <button type="button" class="icon-btn" aria-label="关闭弹窗" :disabled="submitting" @click="close">×</button>
      </div>
      <form class="form" novalidate @submit.prevent="submit">
        <div class="form-field">
          <label for="ticket-title">标题 <span class="required">*</span></label>
          <input
            id="ticket-title"
            ref="titleInput"
            v-model="form.title"
            type="text"
            :aria-invalid="Boolean(visibleError('title'))"
            aria-describedby="ticket-title-error"
            @blur="touched.title = true"
          />
          <span id="ticket-title-error" class="field-error" role="alert">{{ visibleError('title') }}</span>
          <span class="field-hint">{{ charCount(form.title) }}/80 字</span>
        </div>

        <div class="form-field">
          <label for="ticket-description">描述 <span class="required">*</span></label>
          <textarea
            id="ticket-description"
            v-model="form.description"
            rows="4"
            :aria-invalid="Boolean(visibleError('description'))"
            aria-describedby="ticket-description-error"
            @blur="touched.description = true"
          />
          <span id="ticket-description-error" class="field-error" role="alert">{{ visibleError('description') }}</span>
          <span class="field-hint">{{ charCount(form.description) }}/2000 字</span>
        </div>

        <div class="form-field">
          <label for="ticket-priority">优先级</label>
          <select id="ticket-priority" v-model="form.priority">
            <option v-for="priority in PRIORITY_ORDER" :key="priority" :value="priority">
              {{ PRIORITY_META[priority].label }}
            </option>
          </select>
        </div>

        <div class="form-field">
          <label for="ticket-submitter">提交人 <span class="required">*</span></label>
          <input
            id="ticket-submitter"
            v-model="form.submitter"
            type="text"
            :aria-invalid="Boolean(visibleError('submitter'))"
            aria-describedby="ticket-submitter-error"
            @blur="touched.submitter = true"
          />
          <span id="ticket-submitter-error" class="field-error" role="alert">{{ visibleError('submitter') }}</span>
          <span class="field-hint">{{ charCount(form.submitter) }}/40 字</span>
        </div>

        <p v-if="error" class="form-error" role="alert">{{ error }}</p>

        <div class="dialog-actions">
          <button type="button" class="btn" :disabled="submitting" @click="close">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="submitting">
            {{ submitting ? '提交中…' : '提交' }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
