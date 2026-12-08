// Checks the login page's unlink confirmation: nothing is deleted until the
// person confirms, and every non-confirming path closes the dialog and restores
// focus to the button that opened it.
const fs = require('node:fs');
const vm = require('node:vm');
const assert = require('node:assert/strict');
// workbench.js and login.js are checked out with CRLF; the extractor below
// anchors on "\n}\n" at column 0, so normalize first.
const source = fs.readFileSync(process.argv[2], 'utf8').replace(/\r\n/g, '\n');

function extract(name) {
  let start = source.indexOf('function ' + name + '(');
  assert(start >= 0, name + ' is missing');
  // Keep the `async` keyword; without it the body's awaits are a syntax error.
  if (source.slice(start - 6, start) === 'async ') start -= 6;
  // Every top-level function in login.js is followed by a blank line, so the
  // next double newline at column 0 closes the one we want.
  const end = source.indexOf('\n}\n', start);
  assert(end > start, name + ' is not terminated');
  return source.slice(start, end + 3);
}

function makeDom() {
  const listeners = [];
  const focusLog = [];
  const modal = {classList: {classes: new Set(), add(c) { this.classes.add(c); }, remove(c) { this.classes.delete(c); }}, onclick: null};
  const confirmButton = {onclick: null, focus() { focusLog.push('confirm'); }};
  const cancelButton = {onclick: null, focus() { focusLog.push('cancel'); }};
  const opener = {focused: false, focus() { this.focused = true; }};
  const document = {
    activeElement: opener,
    addEventListener(type, fn, capture) { listeners.push({type, fn, capture}); },
    removeEventListener(type, fn) {
      const at = listeners.findIndex(item => item.type === type && item.fn === fn);
      if (at >= 0) listeners.splice(at, 1);
    },
  };
  const dom = {
    modal, confirmButton, cancelButton, opener, focusLog,
    keydown(event) { for (const item of [...listeners]) if (item.type === 'keydown') item.fn(event); },
    listenerCount() { return listeners.length; },
    $: id => ({oidcUnlinkModal: modal, oidcUnlinkConfirm: confirmButton, oidcUnlinkCancel: cancelButton}[id] || null),
    document,
  };
  return dom;
}

function askContext(dom) {
  // login.js resolves `$` per call, so the context needs the same lookup the
  // page provides.
  const context = {document: dom.document, Promise};
  context.$ = dom.$;
  vm.createContext(context);
  vm.runInContext(extract('askOidcUnlink'), context);
  return context;
}

async function main() {
  // Confirming runs the deletion once and closes the dialog.
  {
    const dom = makeDom();
    const ctx = askContext(dom);
    const pending = ctx.askOidcUnlink();
    assert.equal(typeof pending.then, 'function');
    assert(dom.modal.classList.classes.has('open'), 'dialog opens');
    assert.deepEqual(dom.focusLog, ['cancel'], 'cancel holds the initial focus');
    assert.equal(dom.listenerCount(), 1);
    dom.confirmButton.onclick();
    assert.equal(await pending, true);
    assert(!dom.modal.classList.classes.has('open'), 'dialog closes');
    assert.equal(dom.listenerCount(), 0, 'keydown listener is removed');
    assert.equal(dom.modal.onclick, null, 'handlers are cleared');
    assert.equal(dom.confirmButton.onclick, null);
  }

  // Escape and the backdrop both cancel, and the opener gets focus back.
  for (const action of [
    dom => dom.keydown({key: 'Escape', preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}}),
    dom => dom.modal.onclick({target: dom.modal}),
  ]) {
    const dom = makeDom();
    const ctx = askContext(dom);
    const pending = ctx.askOidcUnlink();
    action(dom);
    assert.equal(await pending, false);
    assert(!dom.modal.classList.classes.has('open'));
    assert.equal(dom.opener.focused, true, 'focus returns to the opener');
  }

  // A click inside the card is not a backdrop click.
  {
    const dom = makeDom();
    const ctx = askContext(dom);
    const pending = ctx.askOidcUnlink();
    dom.modal.onclick({target: {}});
    dom.cancelButton.onclick();
    assert.equal(await pending, false);
  }

  // Tab cycles between the two buttons while the dialog holds focus.
  {
    const dom = makeDom();
    const ctx = askContext(dom);
    const pending = ctx.askOidcUnlink();
    dom.document.activeElement = dom.confirmButton;
    let defaultPrevented = false;
    dom.keydown({key: 'Tab', shiftKey: false, preventDefault() { defaultPrevented = true; }});
    assert(defaultPrevented, 'Tab from the last control wraps');
    assert.deepEqual(dom.focusLog.slice(-1), ['cancel']);
    dom.document.activeElement = dom.cancelButton;
    defaultPrevented = false;
    dom.keydown({key: 'Tab', shiftKey: true, preventDefault() { defaultPrevented = true; }});
    assert(defaultPrevented, 'Shift+Tab from the first control wraps back');
    assert.deepEqual(dom.focusLog.slice(-1), ['confirm']);
    dom.cancelButton.onclick();
    assert.equal(await pending, false);
  }

  // Without the markup the page still signs out of nothing: resolve false
  // rather than leaving the click unanswered.
  {
    const bare = makeDom();
    const context = {document: bare.document, Promise, $: () => null};
    vm.createContext(context);
    vm.runInContext(extract('askOidcUnlink'), context);
    assert.equal(await context.askOidcUnlink(), false);
  }

  // End to end through wireOidcLink: no DELETE until the dialog is confirmed.
  {
    const dom = makeDom();
    const calls = [];
    const ids = {
      oidcLinkForm: {hidden: true, elements: {password: {value: 'pw'}}, onsubmit: null},
      oidcLinkSubmit: {disabled: false},
      oidcLinkError: {textContent: ''},
      oidcUnlink: {hidden: true, disabled: false, onclick: null},
    };
    const $ = id => ids[id] || dom.$(id);
    const fetch = async (url, options = {}) => {
      calls.push([url, options.method || 'GET']);
      if (url === '/api/auth/current') return {ok: true, json: async () => ({authRequired: true, user: {id: 7, isGuest: false}})};
      if (url === '/api/auth/oidc/identities') return {ok: true, json: async () => ({identities: [{id: 'k1'}]})};
      return {ok: true, json: async () => ({})};
    };
    const context = {$, document: dom.document, fetch, Promise, authErrorMessage: () => 'failed', t: zh => zh};
    vm.createContext(context);
    for (const name of ['wireOidcLink', 'askOidcUnlink']) vm.runInContext(extract(name), context);
    context.wireOidcLink();
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(ids.oidcUnlink.hidden, false, 'the unlink button shows for a bound account');

    const cancelled = ids.oidcUnlink.onclick();
    dom.cancelButton.onclick();
    await cancelled;
    assert.deepEqual(calls.filter(([, method]) => method === 'DELETE'), [], 'cancel sends no DELETE');

    const confirmed = ids.oidcUnlink.onclick();
    dom.confirmButton.onclick();
    await confirmed;
    assert.deepEqual(calls.filter(([, method]) => method === 'DELETE'), [['/api/auth/oidc/identities', 'DELETE']]);
    assert.equal(ids.oidcUnlink.disabled, false, 'the button is usable again');
  }

  console.log('oidc unlink confirm: ok');
}

main().catch(err => { console.error(err); process.exit(1); });
