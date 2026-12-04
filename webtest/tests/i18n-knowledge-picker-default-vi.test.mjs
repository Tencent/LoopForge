import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('knowledge connector dialog defaults to Vietnamese in an iframe without locale state', async t => {
  const app = await loadApp({ routes: [{ method:'GET', path:'/api/knowledge/reference-options', body:[] }] });
  t.after(app.close);
  app.evaluate(`
    window.lfT = undefined;
    document.documentElement.removeAttribute('data-lang');
    localStorage.removeItem('loopforge.lang');
    window.editKnowledgeRefs('', [], async()=>{});
  `);
  await settle(10);
  const text = app.document.querySelector('.knowledge-ref-dialog')?.textContent || '';
  assert.match(text, /Liên kết kho tri thức của tôi/);
  assert.doesNotMatch(text, /关联我的知识库/);
});

for (const [lang, heading] of [['en', 'Link my knowledge base'], ['zh', '关联我的知识库']]) {
  test(`knowledge connector dialog honors an explicitly saved ${lang} preference`, async t => {
    const app = await loadApp({ routes: [{ method:'GET', path:'/api/knowledge/reference-options', body:[] }] });
    t.after(app.close);
    app.evaluate(`
      window.lfT = undefined;
      document.documentElement.removeAttribute('data-lang');
      localStorage.setItem('loopforge.lang', ${JSON.stringify(lang)});
      window.editKnowledgeRefs('', [], async()=>{});
    `);
    await settle(8);
    assert.equal(app.document.querySelector('.knowledge-ref-dialog h3')?.textContent, heading);
  });
}
