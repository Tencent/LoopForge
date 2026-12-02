<script setup lang="ts">
import { nextTick, reactive, ref, watch } from 'vue'
import { PRIORITY_KEYS, PRIORITY_LABEL, type PriorityKey } from '../keys'
import { ApiError, getApi } from '../api/client'
import type { Ticket } from '../types'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'created', ticket: Ticket): void }>()

const form = reactive({
  title: '',
  description: '',
  priority: 'medium' as PriorityKey,
  submitter: '',
})
const errors = reactive<Record<string, string>>({})
const serverError = ref('')
const submitting = ref(false)
const titleInput = ref<HTMLInputElement | null>(null)
const dialogRef = ref<HTMLElement | null>(null)

const LIMITS: Record<string, number> = { title: 80, description: 2000, submitter: 40 }
const ORDER = ['title', 'description', 'submitter'] as const

/** 码点计数（与契约 §1.3 同源）。 */
const cpLength = (value: string) => Array.from(value).length

function clearErrors() {
  for (const key of Object.keys(errors)) delete errors[key]
  serverError.value = ''
}

function validateField(field: (typeof ORDER)[number]): string | null {
  const value = form[field]
  if (/^\s*$/.test(value)) return `${field} 不能为空`
  const len = cpLength(value)
  if (len < 1 || len > LIMITS[field]) return `${field} 长度需为 1-${LIMITS[field]}`
  return null
}

function validateAll(): boolean {
  clearErrors()
  let ok = true
  for (const field of ORDER) {
    const msg = validateField(field)
    if (msg) {
      errors[field] = msg
      ok = false
    }
  }
  return ok
}

async function submit() {
  if (submitting.value) return
  // 前端校验不通过：不发任何请求（契约 U3 / F4）
  if (!validateAll()) return

  submitting.value = true
  try {
    const api = await getApi()
    const ticket = await api.create({
      title: form.title,
      description: form.description,
      priority: form.priority,
      submitter: form.submitter,
    })
    emit('created', ticket)
  } catch (err) {
    if (err instanceof ApiError && err.status === 400 && err.field) {
      errors[err.field] = err.message
    } else if (err instanceof ApiError) {
      serverError.value = err.message
    } else {
      serverError.value = '服务暂不可用，请重试'
    }
  } finally {
    submitting.value = false
  }
}

function close() {
  if (submitting.value) return
  emit('close')
}

/** 用户修正输入后立即清除该字段的旧错误，避免过期提示误导提交。 */
function clearFieldError(field: 'title' | 'description' | 'priority' | 'submitter') {
  if (errors[field]) delete errors[field]
  if (serverError.value) serverError.value = ''
}

watch(
  () => props.open,
  async (open) => {
    if (open) {
      form.title = ''
      form.description = ''
      form.priority = 'medium'
      form.submitter = ''
      clearErrors()
      await nextTick()
      titleInput.value?.focus()
    }
  },
)
</script>

<template>
  <div v-if="open" class="overlay" @click.self="close">
    <div
      ref="dialogRef"
      class="dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="create-dialog-title"
      data-testid="create-dialog"
      @keydown.esc.stop="close"
    >
      <header class="dialog-head">
        <h2 id="create-dialog-title">新建工单</h2>
        <button type="button" class="btn btn-ghost" data-testid="close-create" @click="close">
          关闭
        </button>
      </header>

      <form class="dialog-body" @submit.prevent="submit">
        <label class="field">
          <span>标题（1–80 字）</span>
          <input
            ref="titleInput"
            v-model="form.title"
            type="text"
            data-testid="field-title"
            :class="{ invalid: errors.title }"
            @input="clearFieldError('title')"
          />
          <em v-if="errors.title" class="field-error" data-testid="error-title">{{ errors.title }}</em>
        </label>

        <label class="field">
          <span>描述（1–2000 字）</span>
          <textarea
            v-model="form.description"
            rows="4"
            data-testid="field-description"
            :class="{ invalid: errors.description }"
            @input="clearFieldError('description')"
          />
          <em v-if="errors.description" class="field-error" data-testid="error-description">
            {{ errors.description }}
          </em>
        </label>

        <label class="field">
          <span>优先级</span>
          <select
            v-model="form.priority"
            data-testid="field-priority"
            @change="clearFieldError('priority')"
          >
            <option v-for="key in PRIORITY_KEYS" :key="key" :value="key">
              {{ PRIORITY_LABEL[key] }}
            </option>
          </select>
          <em v-if="errors.priority" class="field-error" data-testid="error-priority">
            {{ errors.priority }}
          </em>
        </label>

        <label class="field">
          <span>提交人（1–40 字）</span>
          <input
            v-model="form.submitter"
            type="text"
            data-testid="field-submitter"
            :class="{ invalid: errors.submitter }"
            @input="clearFieldError('submitter')"
          />
          <em v-if="errors.submitter" class="field-error" data-testid="error-submitter">
            {{ errors.submitter }}
          </em>
        </label>

        <p v-if="serverError" class="form-error" data-testid="create-server-error">{{ serverError }}</p>

        <footer class="dialog-foot">
          <button type="button" class="btn" data-testid="cancel-create" @click="close">取消</button>
          <button type="submit" class="btn btn-primary" data-testid="submit-create" :disabled="submitting">
            {{ submitting ? '提交中…' : '提交' }}
          </button>
        </footer>
      </form>
    </div>
  </div>
</template>
