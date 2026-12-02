import type { Priority, Status } from './types'

export const STATUS_ORDER: Status[] = ['pending', 'processing', 'resolved']

export const STATUS_META: Record<Status, { label: string; next: Status | null }> = {
  pending: { label: '待处理', next: 'processing' },
  processing: { label: '处理中', next: 'resolved' },
  resolved: { label: '已解决', next: null },
}

export const PRIORITY_ORDER: Priority[] = ['high', 'medium', 'low']

export const PRIORITY_META: Record<Priority, { label: string; className: string }> = {
  high: { label: '高', className: 'priority-high' },
  medium: { label: '中', className: 'priority-medium' },
  low: { label: '低', className: 'priority-low' },
}

export const PAGE_SIZE = 20

export const FIELD_LIMITS = {
  title: { min: 1, max: 80 },
  description: { min: 1, max: 2000 },
  submitter: { min: 1, max: 40 },
} as const

/** C-06：按 Unicode 码点计数，校验前 trim，纯空白视为 0 字。 */
export function charCount(value: string): number {
  return [...value.trim()].length
}

export function formatTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}
