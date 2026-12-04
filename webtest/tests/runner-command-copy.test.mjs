import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

const source = fs.readFileSync(new URL('../../web/app/runners.js', import.meta.url), 'utf8');

function harness({execSucceeds = true} = {}) {
  const notifications = [];
  const body = {appendChild(field) { field.parentNode = this; }};
  let selected = '';
  const selection = {
    removeAllRanges() { selected = ''; },
    addRange(range) { selected = range.text; },
    toString() { return selected; }
  };
  const document = {
    body,
    activeElement: {focus() {}},
    execCommand(command) { assert.equal(command, 'copy'); return execSucceeds; },
    createElement(tag) {
      assert.equal(tag, 'textarea');
      return {
        style: {},
        setAttribute() {},
        focus() {},
        select() {},
        setSelectionRange() {},
        remove() { this.parentNode = null; }
      };
    },
    createRange() {
      return {selectNodeContents(element) { this.text = element.textContent; }};
    }
  };
  const window = {isSecureContext: false, getSelection: () => selection};
  const ctx = vm.createContext({
    document, window,
    navigator: {clipboard: {writeText() { throw new Error('HTTP path must not call secure Clipboard API'); }}},
    toast: (...args) => notifications.push(args),
    lfT: (_zh, en, vi) => vi || en,
    setTimeout: () => 1,
    clearTimeout() {}
  });
  vm.runInContext(source, ctx);
  const classNames = new Set();
  const button = {
    textContent: 'Sao chép',
    dataset: {},
    isConnected: true,
    parentNode: body,
    closest: () => null,
    focus() {},
    classList: {
      contains(name) { return classNames.has(name); },
      add(name) { classNames.add(name); },
      remove(name) { classNames.delete(name); }
    }
  };
  return {
    copy: vm.runInContext('runnerCopyCommand', ctx),
    button, notifications, classNames,
    getSelected: () => selected
  };
}

test('Runner command copies with execCommand on plain HTTP without secure Clipboard API', () => {
  const h = harness();
  const text = 'curl -fsSL https://example.invalid/runner.sh | sh';
  h.copy(h.button, text, 'Đã sao chép lệnh', {textContent: text});
  assert.equal(h.notifications.length, 1);
  assert.equal(h.notifications[0][1], 'ok');
  assert.equal(h.button.classList.contains('copied'), true);
  assert.equal(h.button.textContent, 'Đã sao chép');
});

test('Runner copy failure selects exact command and gives a manual-copy instruction', () => {
  const h = harness({execSucceeds: false});
  const text = 'docker run --rm example/loopforge-runner:latest';
  h.copy(h.button, text, 'Đã sao chép lệnh', {textContent: text});
  assert.equal(h.getSelected(), text);
  assert.match(h.notifications[0][0], /Ctrl\+C/);
  assert.notEqual(h.notifications[0][1], 'ok');
  assert.equal(h.button.classList.contains('copied'), false);
});
