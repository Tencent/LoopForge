import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// The review-model settings render their protocol options from a JS template.
// The option labels embed full-width Chinese parentheses, so they never match
// an English dictionary entry and stay Chinese in an otherwise English form.
const CJK = /[㐀-鿿　-〿！（），：；？]/;

const prefs = {
  messageDuringGeneration: 'queue',
  proactiveRoles: true,
  proactiveSops: true,
  steerOnSend: false,
  workspaceDriver: '',
  approvalReviewMode: 'api',
  approvalReviewModel: '',
  approvalReviewApi: { protocol: 'chat', baseUrl: 'https://gateway.example.com/v1', model: 'gpt-x', apiKeyConfigured: true },
  instructions: '',
  memoryEnabled: true,
  memory: '',
  skills: [],
};

test('English mode translates the review API protocol labels', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    const host = document.createElement('div');
    host.id = 'assistant-protocol-i18n';
    host.innerHTML = assistantPrefsFormHTML(${JSON.stringify(prefs)});
    document.body.append(host);
    lfTranslateRoot(host);
  `);
  await settle(3);
  const host = app.document.getElementById('assistant-protocol-i18n');
  const box = host.querySelector('#assistantPrefsReviewApiBox');
  const labels = [...box.querySelectorAll('#assistantPrefsReviewApiProtocol option')].map(o => o.textContent);
  assert.deepEqual(labels, ['OpenAI-compatible (Chat Completions)', 'OpenAI (Responses)', 'Anthropic (Messages)', 'Google Gemini']);
  const leftovers = [...box.querySelectorAll('option,span,label,button,input')]
    .flatMap(el => [el.textContent, el.getAttribute('placeholder'), el.getAttribute('aria-label')])
    .filter(text => text && CJK.test(text));
  assert.deepEqual(leftovers, []);
});
