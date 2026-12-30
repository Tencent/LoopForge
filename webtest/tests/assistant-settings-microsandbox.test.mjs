import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, chooseOption, settle } from '../lib/load-app.mjs';

function makeStore(initialDriver = '') {
  const byUser = { u1: { workspaceDriver: initialDriver, approvalReviewMode: 'follow' }, u2: { workspaceDriver: 'native', approvalReviewMode: 'follow' } };
  return byUser;
}

async function openAssistantSettings(userId = 'u1', initialDriver = '') {
  const store = makeStore(initialDriver);
  const userRef = { id: userId };
  const requests = [];
  const app = await loadApp({
    routes: [
      {
        method: 'GET',
        path: '/api/assistant/preferences',
        body: () => ({ ...store[userRef.id] }),
      },
      {
        method: 'PUT',
        path: '/api/assistant/preferences',
        body: (call) => {
          requests.push(call);
          store[userRef.id] = { ...store[userRef.id], ...call.body };
          return { ...store[userRef.id] };
        },
      },
      { method: 'GET', path: '/api/assistant/preferences/skills', body: [] },
    ],
  });
  // jsdom 29 lacks HTMLFormElement named-field getters; bridge them for the page's form.X access.
  app.evaluate(`(() => {
    window.assistantPrefsForm = function () {
      const f = document.querySelector('#assistantPrefsForm');
      if (!f) return f;
      return new Proxy(f, {
        get(target, prop) {
          if (typeof prop === 'string' && !(prop in target)) {
            const named = target.elements.namedItem(prop);
            if (named) return named;
          }
          const val = Reflect.get(target, prop, target);
          return typeof val === 'function' ? val.bind(target) : val;
        },
      });
    };
  })()`);
  app.evaluate(`state.currentUser = { id: '${userId}', username: '${userId}', isGuest: false }`);
  await app.evaluate('loadAssistantSettings()');
  await settle(8);
  return {
    app, store, userRef, requests,
    select: () => app.document.querySelector('#assistantPrefsWorkspaceDriver'),
    reopen: async (uid = userRef.id) => {
      userRef.id = uid;
      app.evaluate(`state.currentUser = { id: '${uid}', username: '${uid}', isGuest: false }`);
      app.evaluate('assistantPrefsUI.saved = null');
      await app.evaluate('loadAssistantSettings()');
      await settle(8);
    },
    save: async (value) => {
      chooseOption(app.document.querySelector('#assistantPrefsWorkspaceDriver'), value);
      const form = app.document.querySelector('#assistantPrefsForm');
      form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
      await settle(10);
    },
    close: () => app.close(),
  };
}

test('workspace driver select lists four options in order with default 由 Agent 选择', async () => {
  const ctx = await openAssistantSettings();
  try {
    const sel = ctx.select();
    assert.ok(sel, 'assistantPrefsWorkspaceDriver select should render');
    const opts = [...sel.options].map((o) => [o.value, o.textContent]);
    assert.deepEqual(opts, [
      ['', '由 Agent 选择'],
      ['microsandbox', 'Microsandbox'],
      ['docker', 'Docker'],
      ['native', '系统轻量隔离'],
    ]);
    assert.equal(sel.value, '');
  } finally {
    await ctx.close();
  }
});

test('microsandbox preference saves without probe calls and echoes across reopen and users', async () => {
  const ctx = await openAssistantSettings();
  try {
    await ctx.save('microsandbox');
    assert.equal(ctx.requests.length, 1);
    assert.equal(ctx.requests[0].body.workspaceDriver, 'microsandbox');
    assert.ok(ctx.app.router.calls.every((c) => !/probe|readiness|microsandbox.*(status|probe)|runners.*microsandbox/i.test(c.path)),
      `unexpected probe request: ${ctx.app.router.calls.map((c) => c.path).join(', ')}`);

    await ctx.reopen();
    assert.equal(ctx.select().value, 'microsandbox');

    await ctx.save('docker');
    await ctx.reopen();
    assert.equal(ctx.select().value, 'docker');

    await ctx.save('');
    await ctx.reopen();
    assert.equal(ctx.select().value, '');

    // User B has independent preference; A's saved microsandbox is unaffected.
    await ctx.save('microsandbox');
    await ctx.reopen('u2');
    assert.equal(ctx.select().value, 'native');
    await ctx.save('');
    await ctx.reopen('u1');
    assert.equal(ctx.select().value, 'microsandbox');
  } finally {
    await ctx.close();
  }
});
