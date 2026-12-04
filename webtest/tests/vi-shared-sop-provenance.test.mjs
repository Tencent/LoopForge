import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

const copy = {
  vi: {
    provenance: 'Từ 分支 · Được SOP 运行 chia sẻ',
    maintainer: 'Người phụ trách 分支 · v1',
    noSharer: 'Từ 分支 · Chưa ghi nhận người chia sẻ',
    noOwner: 'Chưa phân công người phụ trách · v1',
  },
  en: {
    provenance: 'From 分支 · Shared by SOP 运行',
    maintainer: 'Maintainer 分支 · v1',
    noSharer: 'From 分支 · Sharer unrecorded',
    noOwner: 'Maintainer unassigned · v1',
  },
  zh: {
    provenance: '来自 分支 · 由 SOP 运行 分享',
    maintainer: '维护人 分支 · v1',
    noSharer: '来自 分支 · 分享者未记录',
    noOwner: '未分配维护人 · v1',
  },
};

for (const [locale, expected] of Object.entries(copy)) {
  test(`shared LOOP provenance in ${locale} localizes only platform prefixes while preserving raw names and IDs`, async t => {
    const app = await loadApp({locale});
    t.after(app.close);
    const workflow = {
      id:'custom-shared-sop', name:'SOP 运行', projectId:'foreign-project',
      sourceProjectName:'分支', owner:'分支', status:'published', shared:true,
      description:'Nội dung người dùng <script>alert(1)</script>',
      sharing:{by:'SOP 运行'}, nodes:[], edges:[], tags:[],
    };
    const render = value => {
      app.evaluate('state.data.workflows=state.data.workflows.filter(w=>w.id!=="custom-shared-sop");'
        +'state.data.workflows.push('+JSON.stringify(value)+');state.sopScope="shared";renderSOPCatalog()');
      const card = app.document.querySelector('#sopCatalog .sop-card[data-sop="custom-shared-sop"]');
      assert.ok(card, 'actual shared-scope card is visible in the catalogue');
      app.window.lfTranslateRoot?.(card);
      return card;
    };
    let card = render(workflow);
    assert.equal(card.querySelector('.sop-share-provenance')?.textContent, expected.provenance);
    assert.equal(card.querySelector('.sop-card-meta')?.textContent, expected.maintainer);
    assert.equal(card.querySelector('.sop-card-meta')?.getAttribute('title'), expected.maintainer, 'metadata tooltip preserves opaque owner name');
    assert.equal(card.querySelector('h3')?.textContent, 'SOP 运行', 'user workflow name is opaque');
    assert.equal(app.evaluate('state.data.workflows.find(w=>w.id==="custom-shared-sop").sourceProjectName'), workflow.sourceProjectName);
    assert.equal(app.evaluate('state.data.workflows.find(w=>w.id==="custom-shared-sop").owner'), workflow.owner);
    assert.equal(app.evaluate('state.data.workflows.find(w=>w.id==="custom-shared-sop").sharing.by'), workflow.sharing.by);
    assert.equal(card.getAttribute('data-sop'), 'custom-shared-sop');
    assert.equal(card.querySelector('p[data-i18n-skip]')?.textContent, workflow.description);
    assert.equal(card.querySelectorAll('script').length, 0, 'user HTML is escaped');
    assert.equal(card.querySelector('.sop-share-provenance')?.hasAttribute('data-i18n-data'), true);

    card = render({...workflow,owner:'',sharing:{}});
    assert.equal(card.querySelector('.sop-share-provenance')?.textContent, expected.noSharer);
    assert.equal(card.querySelector('.sop-card-meta')?.textContent, expected.noOwner);
  });
}
