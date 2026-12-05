const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const vm = require('node:vm');

function renderSharedSchedules(lang) {
  const elements = new Map();
  const task = { id: 'task-7', name: '巡检', version: 3, parameters: [{ label: 'Days' }] };
  const job = { id: 'job-2', projectId: 'project-1', sharedTaskId: task.id, sharedTaskVersion: 2, skipDispatch: true };
  const ctx = vm.createContext({
    document: {
      documentElement: { dataset: { lang } },
      readyState: 'loading',
      addEventListener() {},
      activeElement: null,
    },
    MutationObserver: class {},
    confirm() {},
    alert() {},
    prompt() {},
    $(selector) {
      if (!elements.has(selector)) {
        elements.set(selector, {
          contains: () => false,
          setAttribute() {},
          querySelector: () => null,
          querySelectorAll: () => [],
        });
      }
      return elements.get(selector);
    },
    state: { projectFilter: job.projectId, data: { scheduleJobs: [job] } },
    currentProject: () => ({ name: '研发 & QA' }),
    escapeHTML: value => String(value).replaceAll('&', '&amp;'),
    scheduleJobTimingLabel: () => '09:00',
    task,
    job,
  });
  ctx.window = ctx;
  for (const file of ['i18n-en.js', 'i18n-vi.js', 'i18n.js', 'app/shared-schedules.js']) {
    vm.runInContext(readFileSync(path.join(__dirname, file), 'utf8'), ctx, { filename: file });
  }
  vm.runInContext('sharedScheduleCatalog = [task]; renderSharedScheduleMarket();', ctx);
  return {
    hint: elements.get('#sharedScheduleMarketHint').innerHTML,
    card: elements.get('#sharedScheduleLibrary').innerHTML,
    update: ctx.sharedScheduleRowAction(job),
    plural: ctx.sharedScheduleParameterCount(2),
  };
}

const projectName = '<span data-i18n-skip>研发 &amp; QA</span>';

test('Vietnamese shared-task market renders the project hint and counts', () => {
  const { hint, card, plural } = renderSharedSchedules('vi');
  assert.ok(hint.includes(`Đăng ký sẽ được thêm vào dự án “${projectName}”`), hint);
  assert.match(card, /<span>1 tham số<\/span>/);
  assert.match(card, />Dự án này có 1 lượt đăng ký<\/span>/);
  assert.equal(plural, '2 tham số');
  assert.match(card, /data-subscribe-shared="task-7"/);
  assert.match(card, /<h3 data-i18n-skip>巡检<\/h3>/);
});

test('Vietnamese shared-task row renders the available version', () => {
  const { update } = renderSharedSchedules('vi');
  assert.match(update, /data-shared-versions="job-2">Có phiên bản mới v3<\/button>/);
});

test('English and Chinese shared-task labels retain their existing copy', () => {
  const en = renderSharedSchedules('en');
  assert.ok(en.hint.includes(`Subscriptions are added to “${projectName}”`));
  assert.match(en.card, /<span>1 parameter<\/span>/);
  assert.match(en.card, />1 subscribed in this project<\/span>/);
  assert.match(en.update, />New version v3<\/button>/);
  assert.equal(en.plural, '2 parameters');

  const zh = renderSharedSchedules('zh');
  assert.ok(zh.hint.includes(`订阅将添加到「${projectName}」`));
  assert.match(zh.card, /<span>1 个参数<\/span>/);
  assert.match(zh.card, />本项目已订阅 1 个<\/span>/);
  assert.match(zh.update, />有新版 v3<\/button>/);
  assert.equal(zh.plural, '2 个参数');
});
