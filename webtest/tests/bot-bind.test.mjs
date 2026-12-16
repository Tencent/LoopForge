import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { JSDOM } from 'jsdom';

const root = new URL('../../web/', import.meta.url);
const html = readFileSync(new URL('bot-bind.html', root), 'utf8').replace(/<script[^>]*><\/script>/, '');
const script = readFileSync(new URL('bot-bind.js', root), 'utf8');
const token = 'ab'.repeat(32);
const command = '/bind 123456';
// The page polls the binding status; close every page even when a test fails.
const opened = [];
test.afterEach(() => { while (opened.length) opened.pop().close(); });

// The binding page of a signed-in member, up to the confirmation command.
// url decides the secure context: http://127.0.0.1 is not one here, like a
// plain HTTP deployment (jsdom reports isSecureContext from the URL).
async function claimed({ url = 'http://10.0.0.1:8090', secure = false, clipboard, execCommand } = {}) {
  const dom = new JSDOM(html, { url: `${url}/bot-bind.html#request=${token}`, runScripts: 'outside-only' });
  const { window } = dom;
  opened.push(window);
  Object.defineProperty(window, 'isSecureContext', { value: secure, configurable: true });
  Object.defineProperty(window.navigator, 'clipboard', { value: clipboard, configurable: true });
  window.document.execCommand = execCommand;
  const routes = {
    '/api/auth/current': { user: { id: 43, chineseName: '成员' } },
    '/api/bot-bindings/status': { status: 'pending', loginName: 'member' },
    '/api/bot-bindings/claim': { status: 'claimed', command, loginName: 'member' },
  };
  window.fetch = async (path) => ({ ok: true, status: 200, json: async () => structuredClone(routes[String(path).split('?')[0]]) });
  const errors = [];
  window.addEventListener('error', (event) => errors.push(event.error));
  window.addEventListener('unhandledrejection', (event) => errors.push(event.reason));
  window.eval(script);
  await settle();
  window.document.getElementById('claim').click();
  await settle();
  return { window, errors, $: (s) => window.document.querySelector(s) };
}
const settle = async () => { for (let i = 0; i < 20; i++) await new Promise((r) => setTimeout(r, 0)); };

test('copying the bind command uses the Clipboard API in a secure context', async () => {
  const written = [];
  const p = await claimed({ url: 'https://lf.example', secure: true, clipboard: { writeText: async (text) => { written.push(text); } }, execCommand: () => { throw new Error('not expected'); } });
  assert.equal(p.$('#command').textContent, command);
  p.$('#copy').click();
  await settle();
  assert.deepEqual(written, [command]);
  assert.equal(p.$('#copy').textContent, '已复制');
  assert.deepEqual(p.errors, []);
});

test('on plain HTTP the bind command is copied through a text field', async () => {
  const copied = [];
  const p = await claimed({
    clipboard: undefined,
    execCommand(name) { copied.push([name, this.activeElement?.value]); return true; },
  });
  p.$('#copy').click();
  await settle();
  assert.deepEqual(copied, [['copy', command]]);
  assert.equal(p.$('#copy').textContent, '已复制');
  assert.equal(p.window.document.querySelector('textarea'), null, 'the helper field is removed');
  assert.deepEqual(p.errors, []);
});

test('a refused Clipboard API falls back, and a refused copy selects the command', async () => {
  const refused = { writeText: async () => { throw new Error('denied'); } };
  let p = await claimed({ url: 'https://lf.example', secure: true, clipboard: refused, execCommand: () => true });
  p.$('#copy').click();
  await settle();
  assert.equal(p.$('#copy').textContent, '已复制');

  p = await claimed({ clipboard: undefined, execCommand: () => false });
  p.$('#copy').click();
  await settle();
  assert.equal(p.$('#copy').textContent, '请手动复制上方已选中的指令');
  assert.equal(String(p.window.getSelection()), command);
  assert.deepEqual(p.errors, []);
});
