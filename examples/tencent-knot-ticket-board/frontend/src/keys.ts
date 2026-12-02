// 唯一转换表：线上中文值 ↔ UI 内部键（契约 §1.2）。
// 组件、路由状态、data-testid、CSS 类名只用内部键；转换只允许发生在 API 客户端边界。
export type StatusKey = 'pending' | 'in_progress' | 'resolved'
export type PriorityKey = 'low' | 'medium' | 'high'

export const STATUS_KEYS: readonly StatusKey[] = ['pending', 'in_progress', 'resolved']
export const PRIORITY_KEYS: readonly PriorityKey[] = ['low', 'medium', 'high']

export const STATUS_TO_WIRE: Record<StatusKey, string> = {
  pending: '待处理',
  in_progress: '处理中',
  resolved: '已解决',
}

export const STATUS_FROM_WIRE: Record<string, StatusKey> = {
  待处理: 'pending',
  处理中: 'in_progress',
  已解决: 'resolved',
}

export const PRIORITY_TO_WIRE: Record<PriorityKey, string> = {
  low: '低',
  medium: '中',
  high: '高',
}

export const PRIORITY_FROM_WIRE: Record<string, PriorityKey> = {
  低: 'low',
  中: 'medium',
  高: 'high',
}

/** 状态机：只前进一级，已解决为终态。 */
export const NEXT_STATUS: Record<StatusKey, StatusKey | null> = {
  pending: 'in_progress',
  in_progress: 'resolved',
  resolved: null,
}

/** 展示用文案（与线上值同形，集中在此，组件不得自带中文字面值）。 */
export const STATUS_LABEL = STATUS_TO_WIRE
export const PRIORITY_LABEL = PRIORITY_TO_WIRE

export function toWireStatus(key: StatusKey): string {
  return STATUS_TO_WIRE[key]
}

export function fromWireStatus(value: string): StatusKey {
  const key = STATUS_FROM_WIRE[value]
  if (!key) throw new Error(`未知的状态值：${value}`)
  return key
}

export function toWirePriority(key: PriorityKey): string {
  return PRIORITY_TO_WIRE[key]
}

export function fromWirePriority(value: string): PriorityKey {
  const key = PRIORITY_FROM_WIRE[value]
  if (!key) throw new Error(`未知的优先级值：${value}`)
  return key
}

/** 下一状态（内部键）；已解决返回 null。 */
export function nextStatusKey(key: StatusKey): StatusKey | null {
  return NEXT_STATUS[key]
}
