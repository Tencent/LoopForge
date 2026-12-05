import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// The server returns a workflow's actual display name in the label field;
// without provenance metadata it cannot be treated as a translation key.
const rawTitle = 'SOP 运行';
const markupTitle = 'SOP 运行<script>literal</script>';
const usage = {
  totalCalls: 4, totalDocumentCalls: 4, totalCitedCount: 0,
  connectors: [],
  documents: [{
    connectorId: 'kb', connectorName: 'Knowledge', sourceName: 'Test',
    documentId: 'doc-1', title: 'Demo', callCount: 4, readCount: 4,
    topCallers: [
      { kind: 'sop', label: rawTitle, callCount: 1, runId: 'run-user' },
      { kind: 'sop', label: markupTitle, callCount: 1, runId: 'run-html' },
      { kind: 'sop', label: rawTitle, labelFallback: true, callCount: 1, runId: 'run-generated' },
      { kind: 'scheduled', label: '定时任务', callCount: 1 },
    ],
  }],
};

for (const lang of ['en', 'vi', 'zh']) {
  test(`${lang}: Knowledge keeps user-owned SOP names opaque while displaying platform kind badges`, async (t) => {
    const app = await loadApp({
      lang,
      routes: [{ method: 'GET', path: '/api/knowledge/usage', body: usage }],
    });
    t.after(app.close);
    app.evaluate("switchView('knowledge')");
    await settle(12);

    const pills = [...app.document.querySelectorAll('.kb-usage-caller-pill')];
    const names = pills.map(el => el.querySelector('.kb-usage-caller-name')?.textContent);
    assert.ok(pills.length >= 4, 'real Knowledge usage top callers must render');
    assert.equal(names[0], rawTitle, 'dictionary collision must not rename a workflow');
    assert.equal(names[1], markupTitle, 'HTML-looking user title must stay byte-exact');
    assert.equal(pills[0].querySelector('.kb-usage-caller-tag')?.textContent, 'SOP',
      'trusted platform-authored kind stays visible');
    assert.ok(pills[0].hasAttribute('data-i18n-data'), 'user title needs an opaque-data marker');
    assert.equal(pills[1].querySelector('script'), null, 'user title must be escaped, not executed');

    const fallback = ({ zh: 'SOP 运行', vi: 'Lượt chạy SOP', en: 'SOP run' })[lang];
    assert.equal(names[2], fallback, 'only the server-marked fallback is localized');
    assert.equal(pills[2].title, 'SOP · ' + fallback);

    // The fixed server fallback for a scheduled task is platform-owned; its
    // kind badge remains localized separately from opaque SOP titles.
    const scheduled = pills.find(el => el.querySelector('.kb-usage-caller-tag')?.textContent
      === ({ zh: '定时任务', vi: 'Tác vụ theo lịch', en: 'Scheduled task' })[lang]);
    assert.ok(scheduled, 'fixed scheduled-task badge should remain localized');
  });
}
