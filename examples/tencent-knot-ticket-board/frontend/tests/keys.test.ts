// keys.ts 往返转换单测：fromWire(toWire(k)) === k 对全部 5 个键成立（契约 §1.2）。
// 运行：npm run test:keys（Node 22 原生 TS 剥离，无需额外测试框架）
import test from 'node:test'
import assert from 'node:assert/strict'
import {
  NEXT_STATUS,
  PRIORITY_FROM_WIRE,
  PRIORITY_KEYS,
  PRIORITY_TO_WIRE,
  STATUS_FROM_WIRE,
  STATUS_KEYS,
  STATUS_TO_WIRE,
  fromWirePriority,
  fromWireStatus,
  nextStatusKey,
  toWirePriority,
  toWireStatus,
} from '../src/keys.ts'

test('状态键往返一致', () => {
  for (const key of STATUS_KEYS) {
    assert.equal(fromWireStatus(toWireStatus(key)), key)
  }
})

test('优先级键往返一致', () => {
  for (const key of PRIORITY_KEYS) {
    assert.equal(fromWirePriority(toWirePriority(key)), key)
  }
})

test('反向映射穷尽且双向唯一', () => {
  assert.equal(Object.keys(STATUS_FROM_WIRE).length, 3)
  assert.equal(Object.keys(PRIORITY_FROM_WIRE).length, 3)
  assert.equal(new Set(Object.values(STATUS_TO_WIRE)).size, 3)
  assert.equal(new Set(Object.values(PRIORITY_TO_WIRE)).size, 3)
})

test('未知线上值抛错，不静默降级', () => {
  assert.throws(() => fromWireStatus('pending'))
  assert.throws(() => fromWireStatus('已解决 '))
  assert.throws(() => fromWirePriority('urgent'))
})

test('状态机：只前进一级，已解决为终态', () => {
  assert.equal(nextStatusKey('pending'), 'in_progress')
  assert.equal(nextStatusKey('in_progress'), 'resolved')
  assert.equal(nextStatusKey('resolved'), null)
  assert.equal(NEXT_STATUS.resolved, null)
})
