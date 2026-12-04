import test from 'node:test';
import assert from 'node:assert/strict';
import {
  auditCatalogs, runtimeSupportsTrustedExact, DEFERRED_EXACT_EN,
} from '../scripts/check-i18n-vi.mjs';

// A wrong normal-key branch, a missing runtime consumer or a broadened
// exact-only dictionary would make these observed coverage numbers fail.
const trustedRuntime = `
  const fragmentsDict = {};
  const exactDict = lang === 'vi' ? (window.LF_I18N_EXACT_VI || {}) : (window.LF_I18N_EXACT_EN || {});
  const dict = {...fragmentsDict, ...exactDict};
  const fragmentKeys = Object.keys(fragmentsDict);
  if (parent.closest(DATA_SEL)) return;
  if (dataAttr(el, name)) continue;
`;

test('normal-only dictionary keeps the existing strict coverage contract', () => {
  const result = auditCatalogs({
    normalEnglish: { '保存': 'Save', '总数：%s': 'Total: %s' },
    normalVietnamese: { '保存': 'Lưu', '总数：%s': 'Tổng: %s' },
  });
  assert.equal(result.total, 2);
  assert.equal(result.translated, 2);
  assert.equal(result.missing, 0);
  assert.equal(result.unknown, 0);
  assert.equal(result.tokenMismatches, 0);
  assert.equal(result.exactTotal, 0);
  assert.equal(result.strictFailure, false);
});

test('missing normal entry needs the real trusted exact runtime to count as bridged', () => {
  const fixture = {
    normalEnglish: { 'SOP 运行': 'SOP run', '平台对象': 'Platform objects' },
    normalVietnamese: { 'SOP 运行': 'Chạy SOP' },
    exactEnglish: {},
    exactVietnamese: { '平台对象': 'Đối tượng nền tảng' },
  };
  const blocked = auditCatalogs({ ...fixture, runtimeSource: 'const exactDict = {};' });
  assert.equal(blocked.missing, 1);
  assert.deepEqual(blocked.missingKeys, ['平台对象']);
  assert.equal(blocked.strictFailure, true);
  assert.equal(blocked.exactBridgedNormal, 0);

  const admitted = auditCatalogs({ ...fixture, runtimeSource: trustedRuntime });
  assert.equal(admitted.total, 2);
  assert.equal(admitted.translated, 2);
  assert.equal(admitted.missing, 0);
  assert.deepEqual(admitted.rawNormalMissingKeys, ['平台对象']);
  assert.equal(admitted.exactBridgedNormal, 1);
  assert.equal(admitted.strictFailure, false);
});

test('exact-only platform copy is separate from fragments; reviewed command/fragment exceptions are visible', () => {
  assert.equal(DEFERRED_EXACT_EN['/跑'], '/run');
  const result = auditCatalogs({
    normalEnglish: { '保存': 'Save' },
    normalVietnamese: { '保存': 'Lưu' },
    exactEnglish: { '诊断信息': 'Diagnostics', '/跑': '/run', '没有映射': 'Missing mapping' },
    exactVietnamese: { '诊断信息': 'Thông tin chẩn đoán' },
    runtimeSource: trustedRuntime,
  });
  assert.equal(result.exactTotal, 3);
  assert.equal(result.exactVietnameseEntries, 1, 'report the actual exact-VI catalog size');
  assert.equal(result.exactTranslated, 1);
  assert.equal(result.exactDeferred, 1);
  assert.deepEqual(result.exactDeferredKeys, ['/跑']);
  assert.deepEqual(result.exactMissingKeys, ['没有映射']);
  assert.equal(result.strictFailure, true);

  const changedCommand = auditCatalogs({
    exactEnglish: { '/跑': '/different-command' },
    runtimeSource: trustedRuntime,
  });
  assert.deepEqual(changedCommand.exactDeferredKeys, []);
  assert.deepEqual(changedCommand.exactMissingKeys, ['/跑']);
  assert.equal(changedCommand.strictFailure, true);
});

test('token mismatches and unknown exact source keys are not hidden by union coverage', () => {
  const result = auditCatalogs({
    normalEnglish: { '输入：{{input}}': 'Input: {{input}}' },
    normalVietnamese: { '输入：{{input}}': 'Đầu vào' },
    exactEnglish: { '日志': 'Log' },
    exactVietnamese: { '日志': 'Nhật ký', '用户自己写的': 'Không được đưa dữ liệu người dùng vào nguồn' },
    runtimeSource: trustedRuntime,
  });
  assert.equal(result.tokenMismatches, 1);
  assert.deepEqual(result.tokenMismatchKeys, ['输入：{{input}}']);
  assert.equal(result.exactUnknown, 1);
  assert.equal(result.strictFailure, true);
});

test('overlapping exact English source overrides normal English token contract', () => {
  const result = auditCatalogs({
    normalEnglish: { '复用': 'Use {{old}}' },
    normalVietnamese: { '复用': 'Dùng {{old}}' },
    exactEnglish: { '复用': 'Use {{new}}' },
    runtimeSource: trustedRuntime,
  });
  assert.equal(result.missing, 0);
  assert.equal(result.tokenMismatches, 1);
  assert.deepEqual(result.tokenMismatchKeys, ['复用']);
  assert.equal(result.strictFailure, true);
});

test('trusted runtime guard rejects unsafe exact fragments and user-content dictionary collisions', () => {
  assert.equal(runtimeSupportsTrustedExact(trustedRuntime), true);
  const platformMarked = trustedRuntime.replace(
    'if (parent.closest(DATA_SEL)) return;',
    "if (parent.closest(DATA_SEL) && !parent.matches('[data-i18n-platform]')) return;",
  );
  assert.equal(runtimeSupportsTrustedExact(platformMarked), true,
    'a source-owned platform override may translate while raw data stays blocked');
  assert.equal(runtimeSupportsTrustedExact(platformMarked.replace('!parent.matches', 'parent.matches')), false,
    'removing the negated ownership guard must invalidate the bridge');
  assert.equal(runtimeSupportsTrustedExact(trustedRuntime.replace('Object.keys(fragmentsDict)', 'Object.keys(dict)')), false);
  assert.equal(runtimeSupportsTrustedExact(trustedRuntime.replace('if (parent.closest(DATA_SEL)) return;', 'const next = translate(text);')), false);
  assert.equal(runtimeSupportsTrustedExact(trustedRuntime.replace('if (dataAttr(el, name)) continue;', 'el.setAttribute(name, translate(value));')), false);
});
