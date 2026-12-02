import { readFileSync } from 'node:fs';
import { URL as NodeURL } from 'node:url';
import { JSDOM } from 'jsdom';
import { expect, test } from 'vitest';

const web = new NodeURL('../../web/', import.meta.url);
const source = name => readFileSync(new NodeURL(name, web), 'utf8');

test.each([
  ['knowledge', 'Knowledge authorization returned', '知识库授权流程已返回', 'agentflow-knowledge-oauth', 'knowledge-oauth-completed'],
  ['gongfeng', 'Gongfeng authorization complete', '工蜂授权已完成', 'agentflow-gongfeng-oauth', 'gongfeng-oauth-completed'],
])('%s completion page preserves callback behavior in both languages', (kind, enTitle, zhTitle, channelName, signal) => {
  for (const lang of ['en', 'zh']) {
    const dom = new JSDOM(source(`${kind}-oauth-done.html`), { url: 'https://example.test', runScripts: 'outside-only' });
    const w = dom.window;
    try {
      w.localStorage.setItem('loopforge.lang', lang);
      let sent;
      w.BroadcastChannel = class { constructor(name) { this.name = name; } postMessage(data) { sent = [this.name, data.type]; } close() {} };
      w.close = () => {};
      w.eval(source('oauth-done-i18n.js'));
      w.eval(source(`${kind}-oauth-done.js`));
      expect(w.document.querySelector('h1').textContent).toBe(lang === 'en' ? enTitle : zhTitle);
      expect(w.document.documentElement.lang).toBe(lang === 'en' ? 'en' : 'zh-CN');
      expect(w.document.querySelector('#closePage').textContent).toBe(lang === 'en' ? 'Close page' : '关闭页面');
      expect(sent).toEqual([channelName, signal]);
      expect(w.document.querySelector('#manual').hidden).toBe(true);
    } finally { dom.window.close(); }
  }
});
