import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

for (const scenario of [
  { name: 'over plain HTTP', clipboard: 'unavailable', fallback: true },
  { name: 'when Clipboard API permission is denied', clipboard: 'denied', fallback: true },
  { name: 'when all copy methods are denied', clipboard: 'unavailable', fallback: false },
  { name: 'with the Clipboard API on HTTPS', clipboard: 'available' },
]) {
  test(`runner command buttons work ${scenario.name}`, async (t) => {
    const secure = scenario.clipboard !== 'unavailable';
    const origin = secure ? 'https://runner.test' : 'http://runner.test';
    const app = await loadApp({ origin });
    t.after(app.close);
    const { document, window } = app;
    const clipboardWrites = [];
    const fallbackWrites = [];
    Object.defineProperty(window, 'isSecureContext', { value: secure });
    Object.defineProperty(window.navigator, 'clipboard', {
      value: secure ? {
        writeText: async (text) => {
          clipboardWrites.push(text);
          if (scenario.clipboard === 'denied') throw new window.DOMException('Clipboard denied', 'NotAllowedError');
        },
      } : undefined,
    });
    document.execCommand = (name) => {
      const field = document.querySelector('body > textarea[readonly]');
      fallbackWrites.push([name, field?.value.slice(field.selectionStart, field.selectionEnd)]);
      return scenario.fallback;
    };
    app.evaluate(`state.runnerBindCode={code:'BIND123',expiresAt:'2099-01-01T00:00:00Z'};renderRunnersView()`);
    const workspace = document.querySelector('#bindWorkspaceRoot');
    workspace.value = "/srv/agent's workspaces";
    workspace.dispatchEvent(new window.Event('input'));
    document.querySelector('.runner-uninstall').open = true;

    const commands = [
      {
        button: '#copyBindCommand',
        command: '#bindCliCommand',
        text: `curl -fsSL '${origin}/runners/install.sh' | bash -s -- --server '${origin}' --token BIND123 --service --workspace '/srv/agent'"'"'s workspaces'`,
        feedback: /已复制，10 分钟内有效/,
      },
      {
        button: '#copyUninstallCommand',
        command: '#uninstallCliCommand',
        text: `curl -fsSL '${origin}/runners/install.sh' | bash -s -- --uninstall`,
        feedback: /已复制卸载命令/,
      },
    ];
    for (const item of commands) {
      const button = document.querySelector(item.button);
      const command = document.querySelector(item.command);
      assert.equal(command.textContent, item.text);
      button.focus();
      button.click();
      await settle(2);
      assert.equal(document.activeElement, button);
      assert.equal(document.querySelector('body > textarea[readonly]'), null);
      if (scenario.fallback === false) {
        assert.equal(window.getSelection().toString(), item.text);
        assert.equal(button.classList.contains('copied'), false);
        assert.match(document.querySelector('#toastContainer').textContent, /命令已选中/);
      } else {
        assert.equal(button.textContent, '已复制');
        assert.equal(button.classList.contains('copied'), true);
        assert.match(document.querySelector('#toastContainer').textContent, item.feedback);
      }
    }
    assert.deepEqual(clipboardWrites, secure ? commands.map(({ text }) => text) : []);
    assert.deepEqual(fallbackWrites, scenario.clipboard === 'available' ? [] : commands.map(({ text }) => ['copy', text]));
  });
}
