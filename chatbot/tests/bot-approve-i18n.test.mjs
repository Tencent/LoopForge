import { readFileSync } from 'node:fs';
import { URL as NodeURL } from 'node:url';
import { JSDOM } from 'jsdom';
import { expect, test } from 'vitest';

const web = new NodeURL('../../web/', import.meta.url);
const source = name => readFileSync(new NodeURL(name, web), 'utf8');
async function open(lang) {
  const dom = new JSDOM(source('bot-approve.html'), { url: `https://example.test/bot-approve.html#draft=${'a'.repeat(32)}`, runScripts: 'outside-only' });
  const w = dom.window;
  w.localStorage.setItem('loopforge.lang', lang);
  const requests = [];
  w.fetch = async (path, opts) => {
    requests.push([path, opts]);
    const data = path.startsWith('/api/auth/current') ? { user: { name: 'alex' } }
      : path.endsWith('/confirm') ? { status: 'executed', operations: [] }
      : { status: 'pending', expiresAt: '2027-01-01T12:00:00Z', botName: '<机器人>', operations: ['1. 用户操作'], repositories: [{ id: 'r1', name: '仓库名' }], workflows: [{ id: 'w1', name: '流程名' }], newIssues: [{ index: 2, title: '<需求>', defaultRepositoryName: '仓库名', defaultWorkflowName: '流程名' }] };
    return { ok: true, json: async () => data };
  };
  w.eval(source('bot-approve.js'));
  await new Promise(resolve => w.setTimeout(resolve, 0));
  return { dom, requests };
}

test('approval UI respects both languages and preserves data and submitted choices', async () => {
  const en = await open('en');
  const zh = await open('zh');
  try {
    const d = en.dom.window.document;
    expect(d.documentElement.lang).toBe('en');
    expect(d.querySelector('#confirm').textContent).toBe('Confirm actions');
    expect(d.querySelector('dl').textContent).toContain('<机器人>');
    expect(d.querySelector('ol li').textContent).toBe('用户操作');
    expect(d.querySelector('.sop strong').textContent).toBe('<需求>');
    expect(d.querySelector('.sop strong').children).toHaveLength(0);
    expect(d.querySelector('.repo option').textContent).toBe('Project default repository (仓库名)');
    expect(d.querySelector('.wf option').textContent).toBe('Project default LOOP (流程名)');
    expect(zh.dom.window.document.querySelector('#confirm').textContent).toBe('确认执行');
    expect(zh.dom.window.document.querySelector('.repo option').textContent).toBe('项目默认仓库（仓库名）');
    d.querySelector('.repo').value = 'r1';
    d.querySelector('.wf').value = 'w1';
    d.querySelector('.sop input').checked = true;
    d.querySelector('#confirm').click();
    await new Promise(resolve => en.dom.window.setTimeout(resolve, 0));
    const request = en.requests.find(([path]) => path.endsWith('/confirm'));
    expect(JSON.parse(request[1].body)).toEqual({ choices: [{ index: 2, workflowId: 'w1', repositoryId: 'r1', start: true }] });
    expect(d.querySelector('a').textContent).toBe('Back to platform');
  } finally { en.dom.window.close(); zh.dom.window.close(); }
});
