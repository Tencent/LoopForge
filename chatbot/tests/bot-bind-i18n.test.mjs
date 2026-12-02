import { readFileSync } from 'node:fs';
import { URL as NodeURL } from 'node:url';
import { JSDOM } from 'jsdom';
import { expect, test } from 'vitest';

const web = new NodeURL('../../web/', import.meta.url);
const source = name => readFileSync(new NodeURL(name, web), 'utf8');

async function open(lang) {
  const dom = new JSDOM(source('bot-bind.html'), { url: `https://example.test/bot-bind.html#request=${'a'.repeat(64)}`, runScripts: 'outside-only' });
  const w = dom.window;
  w.localStorage.setItem('loopforge.lang', lang);
  w.fetch = async path => ({ ok: true, json: async () => path.startsWith('/api/auth/current')
    ? { user: { chineseName: '<用户名>' } }
    : { status: 'pending', loginName: '<帐号>', channelName: '渠道名', botName: '机器人名' } });
  w.eval(source('bot-bind.js'));
  await new Promise(resolve => w.setTimeout(resolve, 0));
  return dom;
}

test('binding page follows the language preference without changing account data', async () => {
  const en = await open('en');
  const zh = await open('zh');
  try {
    expect(en.window.document.documentElement.lang).toBe('en');
    expect(en.window.document.querySelector('h1').textContent).toBe('Link your platform account');
    expect(en.window.document.querySelector('#claim').textContent).toBe('Confirm platform account');
    expect(en.window.document.querySelector('#account').textContent).toContain('<用户名> · <帐号>');
    expect(en.window.document.querySelector('#account').children).toHaveLength(0);
    expect(en.window.document.querySelector('#binding-meta').textContent).toContain('渠道名');
    expect(zh.window.document.querySelector('h1').textContent).toBe('关联你的平台账号');
    expect(zh.window.document.querySelector('#claim').textContent).toBe('确认平台账号');
  } finally { en.window.close(); zh.window.close(); }
});
