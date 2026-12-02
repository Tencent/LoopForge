'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const state = require('../src/domain/state');

// 状态机判定表（requirement.md §4.1 / design.md §1.4）
test('state: 待处理→处理中 合法', () => {
  assert.deepEqual(state.transition('待处理', '处理中'), { kind: 'OK', next: '处理中' });
});

test('state: 处理中→已解决 合法', () => {
  assert.deepEqual(state.transition('处理中', '已解决'), { kind: 'OK', next: '已解决' });
});

test('state: 跨级 待处理→已解决 → 409', () => {
  assert.equal(state.transition('待处理', '已解决').kind, 'CONFLICT');
});

test('state: 回退 处理中→待处理 → 409', () => {
  assert.equal(state.transition('处理中', '待处理').kind, 'CONFLICT');
});

test('state: 同级 → 409', () => {
  assert.equal(state.transition('待处理', '待处理').kind, 'CONFLICT');
});

test('state: 终态 已解决→任意 → 409', () => {
  assert.equal(state.transition('已解决', '待处理').kind, 'CONFLICT');
  assert.equal(state.transition('已解决', '处理中').kind, 'CONFLICT');
  assert.equal(state.transition('已解决', '已解决').kind, 'CONFLICT');
});

test('state: 非法目标值 → 400', () => {
  assert.equal(state.transition('待处理', '已关闭').kind, 'BAD_REQUEST');
});

// 字段校验
test('validate: 合法创建 + priority 默认中 + 初始状态待处理', () => {
  const r = state.validateCreate({
    title: '  登录页无法提交  ',
    description: ' 点击提交无响应 ',
    submitter: ' 客服小李 ',
  });
  assert.equal(r.ok, true);
  assert.equal(r.value.title, '登录页无法提交');
  assert.equal(r.value.description, '点击提交无响应');
  assert.equal(r.value.submitter, '客服小李');
  assert.equal(r.value.priority, '中');
  assert.equal(r.value.status, '待处理');
});

test('validate: 空标题 → field=title', () => {
  const r = state.validateCreate({ title: '  ', description: 'x', submitter: '客服' });
  assert.equal(r.ok, false);
  assert.equal(r.error.field, 'title');
});

test('validate: 码点计数（emoji 计 1）', () => {
  assert.equal(state.cpLength('😀'), 1);
  assert.equal(state.cpLength('中'), 1);
  const r = state.validateCreate({ title: '😀'.repeat(80), description: 'x', submitter: '客服' });
  assert.equal(r.ok, true);
  const r2 = state.validateCreate({ title: '😀'.repeat(81), description: 'x', submitter: '客服' });
  assert.equal(r2.ok, false);
  assert.equal(r2.error.field, 'title');
});

test('validate: 非法 priority → field=priority', () => {
  const r = state.validateCreate({ title: 't', description: 'd', submitter: 's', priority: '紧急' });
  assert.equal(r.ok, false);
  assert.equal(r.error.field, 'priority');
});

test('validate: 列表参数 page/pageSize/status/priority 校验', () => {
  assert.equal(state.validateListQuery({}).value.page, 1);
  assert.equal(state.validateListQuery({}).value.pageSize, 20);
  assert.equal(state.validateListQuery({ page: '0' }).ok, false);
  assert.equal(state.validateListQuery({ page: 'abc' }).error.field, 'page');
  assert.equal(state.validateListQuery({ pageSize: '101' }).error.field, 'pageSize');
  assert.equal(state.validateListQuery({ status: '已关闭' }).error.field, 'status');
  assert.equal(state.validateListQuery({ priority: '紧急' }).error.field, 'priority');
  assert.equal(state.validateListQuery({ status: '待处理', priority: '高', page: '2', pageSize: '10' }).value.page, 2);
});

test('parseId: 非法/≤0 → null，合法 → number', () => {
  assert.equal(state.parseId('abc'), null);
  assert.equal(state.parseId('0'), null);
  assert.equal(state.parseId('-1'), null);
  assert.equal(state.parseId('12'), 12);
});

test('formatDate: RFC3339 UTC 秒精度', () => {
  assert.equal(state.formatDate('2026-03-01 10:00:00.000'), '2026-03-01T10:00:00Z');
  assert.equal(state.formatDate('2026-03-01 10:00:00'), '2026-03-01T10:00:00Z');
  assert.equal(state.formatDate(new Date('2026-03-01T10:00:00.123Z')), '2026-03-01T10:00:00Z');
});
