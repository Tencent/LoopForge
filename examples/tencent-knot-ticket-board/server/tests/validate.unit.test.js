// 纯函数单测（不需要数据库）：码点长度、枚举、分页、状态机分类。
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  classifyTransition,
  codepointLength,
  isBlank,
  parseId,
  parseListQuery,
  parsePositiveInt,
  validateCreate,
  validateTransitionBody,
} from '../src/validate.js';

test('codepointLength 按 Unicode 码点计数（emoji 计 1）', () => {
  assert.equal(codepointLength('abc'), 3);
  assert.equal(codepointLength('工单'), 2);
  assert.equal(codepointLength('🙂'), 1);
  assert.equal(codepointLength('🙂🙂'), 2);
});

test('isBlank 识别全空白', () => {
  assert.equal(isBlank('   '), true);
  assert.equal(isBlank('\t\n'), true);
  assert.equal(isBlank(' a '), false);
});

test('validateCreate 校验顺序 title → description → priority → submitter', () => {
  assert.throws(() => validateCreate({}), (e) => e.field === 'title' && e.status === 400);
  assert.throws(
    () => validateCreate({ title: 'ok' }),
    (e) => e.field === 'description' && e.status === 400,
  );
  assert.throws(
    () => validateCreate({ title: 'ok', description: 'x', priority: 'urgent', submitter: 'a' }),
    (e) => e.field === 'priority' && e.status === 400,
  );
  assert.throws(
    () => validateCreate({ title: 'ok', description: 'x', priority: '高' }),
    (e) => e.field === 'submitter' && e.status === 400,
  );
});

test('validateCreate 长度边界：80 码点通过、81 码点拒绝；emoji 按 1 计', () => {
  const ok = validateCreate({
    title: '🙂'.repeat(80),
    description: 'd',
    submitter: 's',
  });
  assert.equal(codepointLength(ok.title), 80);
  assert.throws(
    () => validateCreate({ title: '🙂'.repeat(81), description: 'd', submitter: 's' }),
    (e) => e.field === 'title' && /1-80/.test(e.message),
  );
  assert.throws(
    () => validateCreate({ title: 'a', description: 'd'.repeat(2001), submitter: 's' }),
    (e) => e.field === 'description',
  );
  assert.throws(
    () => validateCreate({ title: 'a', description: 'd', submitter: 's'.repeat(41) }),
    (e) => e.field === 'submitter',
  );
});

test('validateCreate priority 缺省/null/空串 → 中', () => {
  assert.equal(validateCreate({ title: 'a', description: 'b' + 'c', submitter: 's' }).priority, '中');
  assert.equal(
    validateCreate({ title: 'a', description: 'bb', priority: null, submitter: 's' }).priority,
    '中',
  );
  assert.equal(
    validateCreate({ title: 'a', description: 'bb', priority: '', submitter: 's' }).priority,
    '中',
  );
});

test('validateTransitionBody 只接受三个中文线上值', () => {
  assert.equal(validateTransitionBody({ status: '处理中' }), '处理中');
  for (const bad of ['pending', 'in_progress', '处理中 ', '', undefined, 1, null]) {
    assert.throws(
      () => validateTransitionBody({ status: bad }),
      (e) => e.status === 400 && e.field === 'status',
      `status=${String(bad)} 应 400`,
    );
  }
});

test('parseId 拒绝非正整数', () => {
  assert.equal(parseId('42'), 42);
  for (const bad of ['abc', '0', '-1', '1.5', '', '9007199254740992']) {
    assert.throws(() => parseId(bad), (e) => e.status === 400 && e.field === 'id');
  }
});

test('parsePositiveInt 越界一律 400，不收敛', () => {
  assert.equal(parsePositiveInt('1', 'page'), 1);
  assert.equal(parsePositiveInt('100', 'pageSize', { max: 100 }), 100);
  for (const bad of ['0', '-1', '1.5', 'abc', '1e3', '+1']) {
    assert.throws(() => parsePositiveInt(bad, 'page'), (e) => e.status === 400 && e.field === 'page');
  }
  assert.throws(
    () => parsePositiveInt('101', 'pageSize', { max: 100 }),
    (e) => e.status === 400 && e.field === 'pageSize',
  );
});

test('parseListQuery 空串视为未传、重复参数 400、未知参数忽略', () => {
  assert.deepEqual(parseListQuery({ status: '', page: '1', pageSize: '20' }), {
    status: undefined,
    priority: undefined,
    page: 1,
    pageSize: 20,
  });
  assert.throws(
    () => parseListQuery({ status: ['待处理', '处理中'] }),
    (e) => e.status === 400 && e.field === 'status',
  );
  assert.equal(parseListQuery({ unknown: 'x' }).page, 1);
  assert.throws(
    () => parseListQuery({ status: 'done' }),
    (e) => e.status === 400 && e.field === 'status',
  );
});

test('classifyTransition 覆盖 3x3 矩阵', () => {
  assert.equal(classifyTransition('待处理', '处理中'), null);
  assert.equal(classifyTransition('处理中', '已解决'), null);
  assert.equal(classifyTransition('待处理', '待处理'), 'SAME_STATUS');
  assert.equal(classifyTransition('处理中', '处理中'), 'SAME_STATUS');
  assert.equal(classifyTransition('已解决', '已解决'), 'SAME_STATUS');
  assert.equal(classifyTransition('待处理', '已解决'), 'JUMP');
  assert.equal(classifyTransition('处理中', '待处理'), 'BACKWARD');
  assert.equal(classifyTransition('已解决', '待处理'), 'TERMINAL');
  assert.equal(classifyTransition('已解决', '处理中'), 'TERMINAL');
});
