import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { loadApp } from '../lib/load-app.mjs';

const labels = {
  zh: { prefix: '通用 · ', nodes: '2 个节点', image: '移除图片 分支.png', emptyImage: '图片', condition: '条件' },
  en: { prefix: 'General · ', nodes: '2 steps', image: 'Remove image 分支.png', emptyImage: 'Image', condition: 'Condition' },
  vi: { prefix: 'Chung · ', nodes: '2 bước', image: 'Xóa ảnh 分支.png', emptyImage: 'Ảnh', condition: 'Điều kiện' },
};

test('Tencent758 dynamic default LOOP, rule picker, image aria and route labels preserve user names in ZH EN VI', async (t) => {
  for (const [lang, expected] of Object.entries(labels)) {
    const app = await loadApp({ lang });
    t.after(app.close);
    app.evaluate(`
      state.data.workflows=[{id:'generic-backend-delivery',name:'分支',generic:true,nodes:[{id:'a'},{id:'b'}]}];
      const picker=document.createElement('div');
      picker.id='ruleSOPPicker';picker.dataset.ids='["generic-backend-delivery"]';
      document.body.append(picker);
      renderRuleSOPPicker();
      reqImages.push({file:{name:'分支.png',type:'image/png'},url:'blob:fixture'});
      renderReqImages();
    `);
    const projectOption = app.evaluate(`projectDefaultSOPField({id:'p1',workflowId:'generic-backend-delivery'})`);
    assert.ok(projectOption.includes(expected.prefix + '分支'), `${lang}: platform prefix localized, original LOOP name unchanged`);
    const picker = app.document.getElementById('ruleSOPPicker');
    const selected = picker.querySelector('[data-remove-rule-sop]');
    assert.ok(selected?.hasAttribute('data-i18n-skip'), `${lang}: selected user-authored LOOP label is immutable`);
    assert.ok(selected.textContent.includes('分支 · ' + expected.nodes), `${lang}: selected LOOP node count`);
    app.evaluate(`document.getElementById('ruleSOPPicker').dataset.ids='[]';renderRuleSOPPicker()`);
    const available = picker.querySelector('select option[value="generic-backend-delivery"]');
    assert.ok(available?.hasAttribute('data-i18n-skip'), `${lang}: available LOOP name remains raw`);
    assert.ok(available.textContent.includes('分支 · ' + expected.nodes), `${lang}: available LOOP node count`);
    const button = app.document.querySelector('#reqImages [data-remove-req-image]');
    assert.equal(button.getAttribute('aria-label'), expected.image, `${lang}: dynamic image name`);
    assert.equal(app.evaluate(`edgeConditionLabel({condition:{type:'route',values:[]}})`), expected.condition, `${lang}: empty route caption`);
    assert.equal(app.evaluate(`edgeConditionLabel({condition:{type:'route',values:['分支']}})`), '分支', `${lang}: user-specified route tag unchanged`);
    app.evaluate(`reqImages[0].file.name='';renderReqImages()`);
    assert.equal(app.document.querySelector('#reqImages img').getAttribute('alt'), expected.emptyImage);
  }
});

test('Tencent758 dynamic runner and replay option captions include VI without rewriting raw identifiers', async () => {
  const runner = await readFile(new URL('../../web/app/runners.js', import.meta.url), 'utf8');
  const evolution = await readFile(new URL('../../web/evolution.js', import.meta.url), 'utf8');
  const bots = await readFile(new URL('../../web/app/bots.js', import.meta.url), 'utf8');
  const runs = await readFile(new URL('../../web/app/runs.js', import.meta.url), 'utf8');
  assert.match(runner, /lfT\('使用任务工作区','Use task workspace','Dùng không gian làm việc của tác vụ'\)/);
  assert.match(evolution, /n\.reused\?lfT\(' · 沿用',' · Reused',' · Dùng lại'\)/);
  assert.match(evolution, /n\.shaped\?lfT\(' · 受修改稿影响',' · Affected by the draft',' · Bị bản nháp tác động'\)/);
  assert.match(bots, /Gửi thử thành công\. Đã lưu người nhận \$\{saved\.target\.name\}/);
  assert.match(runs, /lfT\('站点','Site','Trang web'\)/);
  assert.match(runs, /lfT\('默认分支','Default route','Nhánh mặc định'\)/);
});
