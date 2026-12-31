import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Regression: the Knowledge nav placeholders (and any markup that declares an
// icon this bundle has no artwork for) used to make play() read `.duration`
// off `definitions[unknown]`, throwing a TypeError and aborting the animation
// of every remaining icon in the host. Unknown icons must be skipped.
test('icon motion skips icons without artwork and still animates known ones', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const { document, window } = app;
  const button = document.createElement('button');
  button.innerHTML = [
    '<svg class="agent-icon harness-icon" data-icon="no-such-icon" data-icon-motion="idle"></svg>',
    '<svg class="agent-icon harness-icon" data-icon="refresh" data-icon-motion="idle"></svg>',
  ].join('');
  document.body.append(button);

  button.dispatchEvent(new window.MouseEvent('pointerdown', { bubbles: true, button: 0 }));
  await settle(6);

  const [unknown, known] = button.querySelectorAll('svg.agent-icon');
  assert.equal(unknown.dataset.iconMotion, 'idle', 'unknown icon must stay idle instead of throwing');
  assert.equal(known.dataset.iconMotion, 'once', 'known icon still animates');
  await settle(6);
});
