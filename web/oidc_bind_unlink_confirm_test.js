// The profile popover's unlink button must ask through the shared confirm
// dialog before it deletes the identity: afConfirm "no" sends no DELETE, and
// the dialog is the only thing between a stray click and a lost link.
const fs = require('node:fs');
const vm = require('node:vm');
const assert = require('node:assert/strict');
// workbench.js is checked out with CRLF; the extractor below anchors on "\n}\n"
// at column 0, so normalize first.
const source = fs.readFileSync(process.argv[2], 'utf8').replace(/\r\n/g, '\n');

function extract(name) {
  let start = source.indexOf('function ' + name + '(');
  assert(start >= 0, name + ' is missing');
  if (source.slice(start - 6, start) === 'async ') start -= 6;
  const end = source.indexOf('\n}\n', start);
  assert(end > start, name + ' is not terminated');
  return source.slice(start, end + 3);
}

function harness({confirm}) {
  const calls = [];
  const nodes = {
    '[data-oidc-bind]': {},
    '[data-oidc-action]': {dataset: {oidcAction: 'unlink'}, textContent: '', disabled: false},
    '[data-oidc-password]': {hidden: false},
    '[data-oidc-password-input]': {value: '', focus() {}},
    '[data-oidc-go]': {hidden: false},
    '[data-oidc-error]': {textContent: ''},
    '[data-oidc-status]': {textContent: ''},
  };
  const popover = {querySelector: sel => sel === '[data-oidc-bind]' ? nodes['[data-oidc-bind]'] : null};
  nodes['[data-oidc-bind]'].querySelector = sel => nodes[sel] || null;
  const context = {
    state: {oidcLinkUrl: '/api/auth/oidc/link'},
    api: async (path, options = {}) => {
      calls.push([path, options.method || 'GET']);
      if (path === '/api/auth/oidc/identities' && !options.method) return {identities: [{id: 'k1'}]};
      return {};
    },
    afConfirm: async options => { calls.push(['afConfirm', options]); return confirm; },
    toast: () => {},
    lfT: (zh, en) => (en !== undefined ? en : zh),
    escapeHTML: value => String(value),
    setTimeout,
  };
  vm.createContext(context);
  vm.runInContext('var oidcIdentitiesCache;', context);
  for (const name of ['applyOidcBindState', 'wireOidcBindBlock']) vm.runInContext(extract(name), context);
  return {context, nodes, calls, popover};
}

const tick = () => new Promise(resolve => setImmediate(resolve));

async function main() {
  // Declining the dialog leaves the identity alone and re-enables the button.
  {
    const {context, nodes, calls, popover} = harness({confirm: false});
    context.wireOidcBindBlock(popover);
    await tick();
    assert.equal(nodes['[data-oidc-action]'].dataset.oidcAction, 'unlink');
    await nodes['[data-oidc-action]'].onclick();
    assert.equal(calls.filter(([p, m]) => m === 'DELETE').length, 0, 'no DELETE after cancel');
    assert.equal(calls.filter(([p]) => p === 'afConfirm').length, 1, 'the dialog was shown');
    assert.equal(nodes['[data-oidc-action]'].disabled, false);
  }

  // Confirming deletes once and clears the cached identity.
  {
    const {context, nodes, calls, popover} = harness({confirm: true});
    context.wireOidcBindBlock(popover);
    await tick();
    await nodes['[data-oidc-action]'].onclick();
    assert.deepEqual(calls.filter(([p, m]) => m === 'DELETE'), [['/api/auth/oidc/identities', 'DELETE']]);
    assert.equal(nodes['[data-oidc-action]'].dataset.oidcAction, 'bind', 'the button flips to bind');
  }

  console.log('oidc bind unlink confirm: ok');
}

main().catch(err => { console.error(err); process.exit(1); });
