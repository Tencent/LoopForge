const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const code = fs.readFileSync(path.join(__dirname, 'app/runners.js'), 'utf8');
const html = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
function extract(name) {
  const start = code.indexOf(`function ${name}(`);
  assert.ok(start >= 0, name);
  return code.slice(start, code.indexOf('\n}', start) + 2);
}

// The install command gains --preview-host only when the box is ticked.
const command = html.match(/<pre id="bindCliCommand"[^>]*>([\s\S]*?)<\/pre>/)[1];
assert.match(command, /--service<span id="bindWorkspaceArg" data-i18n-data><\/span><span id="bindPreviewHostFlag" hidden> --preview-host<\/span>$/);
assert.match(html, /<input id="bindPreviewHost" type="checkbox">作为预览主机/);
const els = {bindPreviewHost: {checked: false}, bindPreviewHostFlag: {hidden: true}};
const context = {
  state: {},
  $: sel => els[sel.replace('#', '')],
  escapeHTML: s => String(s ?? '').replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`),
};
vm.createContext(context);
vm.runInContext(['runnerApplyPreviewHostFlag', 'runnerVersionAtLeast', 'runnerPreviewHostBlocker', 'runnerPreviewDefaultBaseURL',
  'runnerPreviewEdgeLabel', 'runnerPreviewSecretUnsynced', 'runnerPreviewHostHTML', 'runnerPreviewHostStatusText'].map(extract).join('\n'), context);
els.bindPreviewHost.checked = true;
context.runnerApplyPreviewHostFlag();
assert.equal(els.bindPreviewHostFlag.hidden, false);
els.bindPreviewHost.checked = false;
context.runnerApplyPreviewHostFlag();
assert.equal(els.bindPreviewHostFlag.hidden, true);

// Mirrors domain.DefaultPreviewBaseURL.
assert.equal(context.runnerPreviewDefaultBaseURL({hostIp: '192.0.2.10', edgePort: 8088}), 'http://{id}.192-0-2-10.sslip.io:8088');
assert.equal(context.runnerPreviewDefaultBaseURL({hostIp: '192.0.2.10', edgePort: 80}), 'http://{id}.192-0-2-10.sslip.io');
assert.equal(context.runnerPreviewDefaultBaseURL({hostIp: '2001:db8::1', edgePort: 8088}), '');

const report = {hostIp: '192.0.2.10', edgePort: 8088, caddyRunning: true, verify: 'waiting'};
const runner = {id: 'r1', runnerVersion: '0.14.2', previewHost: report};
context.state.previewHost = {source: '', runnerId: '', canManage: true, minRunnerVersion: '0.14.2'};
let card = context.runnerPreviewHostHTML(runner);
assert.match(card, /data-preview-set="r1"/);
assert.doesNotMatch(card, /disabled/);
assert.match(card, /http:\/\/\{id\}\.192-0-2-10\.sslip\.io:8088/);
assert.match(card, /Caddy 运行中 · 校验等待设为预览主机/);
// Old runners cannot be chosen, with the API's reason.
card = context.runnerPreviewHostHTML({...runner, runnerVersion: '0.14.1'});
assert.match(card, /disabled title="执行机器版本 0\.14\.1 过低，需升级至 0\.14\.2 及以上才能设为预览主机"/);
// A runner that was not started with --preview-host gets no section.
assert.equal(context.runnerPreviewHostHTML({id: 'r2', runnerVersion: '0.14.2'}), '');
// The current host: editable URL, rotate and clear.
context.state.previewHost = {source: 'settings', runnerId: 'r1', baseUrl: 'http://{id}.preview.example:8088', canManage: true, minRunnerVersion: '0.14.2', runner: {name: 'edge-1'}};
card = context.runnerPreviewHostHTML({...runner, previewHost: {...report, verify: 'listening'}});
assert.match(card, /data-preview-base-url="r1"/);
assert.match(card, /data-preview-rotate="r1"/);
assert.match(card, /data-preview-clear="r1"/);
assert.match(card, /runner-preview-edge ok/);
assert.match(context.runnerPreviewHostStatusText(context.state.previewHost), /预览主机：edge-1 · http:\/\/\{id\}\.preview\.example:8088/);
// Members see the host but no controls; environment configuration locks the page.
context.state.previewHost = {...context.state.previewHost, canManage: false};
card = context.runnerPreviewHostHTML(runner);
assert.doesNotMatch(card, /data-preview-(set|rotate|clear|base-url)/);
context.state.previewHost = {source: 'env', runnerId: 'other', canManage: false, minRunnerVersion: '0.14.2'};
assert.match(context.runnerPreviewHostBlocker(runner), /AGENTFLOW_COMPOSE_PREVIEW_/);
assert.match(context.runnerPreviewHostStatusText(context.state.previewHost), /环境变量/);

// S2: explicit-secret runners cannot be chosen; an out-of-date host is flagged.
context.state.previewHost = {source: '', runnerId: '', canManage: true, minRunnerVersion: '0.14.2'};
card = context.runnerPreviewHostHTML({...runner, status: 'online', previewHost: {...report, secretSource: 'explicit'}});
assert.match(card, /disabled title="这台机器配置了 LOOPFORGE_PREVIEW_SECRET/);
const hostView = {source: 'settings', runnerId: 'r1', baseUrl: 'http://{id}.x.sslip.io', canManage: true, minRunnerVersion: '0.14.2', version: 3};
context.state.previewHost = hostView;
card = context.runnerPreviewHostHTML({...runner, status: 'online', previewHost: {...report, verify: 'listening', configVersion: 2}});
assert.match(card, /密钥未同步/);
assert.doesNotMatch(card, /runner-preview-edge ok/);
card = context.runnerPreviewHostHTML({...runner, status: 'online', previewHost: {...report, verify: 'listening', configVersion: 3}});
assert.doesNotMatch(card, /密钥未同步/);
// S8: offline machines say so.
assert.match(context.runnerPreviewHostHTML({...runner, status: 'offline', previewHost: {...report, configVersion: 3}}), /机器离线：部署预览环境会失败/);
// S1: admins merge in other people's preview hosts; members do not.
assert.match(code, /async function runnerListWithPreviewHosts\(mine,host\)\{\n  if\(!host\?\.canManage\)return mine;/);
assert.match(code, /filter\(r=>!ids\.has\(r\.id\)&&\(r\.previewHost\|\|r\.id===host\.runnerId\)\)/);
// The preview-host button only appears for runners the viewer may manage and
// that are not already the host; foreign/shared runners get no set-default button.
assert.match(code, /const actions=!manage\?''\:isHost/);
// Upstream v0.4.5 builds the default buttons into a list first.
assert.match(code, /!shared&&!isPersonalDefault\?`<button/);

// Connect command target: AGENTFLOW_PUBLIC_URL wins, a loopback page is flagged.
vm.runInContext(['runnerIsLoopbackHost', 'runnerCommandTarget'].map(extract).join('\n'), context);
context.URL = URL;
const loc = (href) => { const u = new URL(href); return {origin: u.origin, host: u.host, hostname: u.hostname}; };
let target = context.runnerCommandTarget('', loc('http://127.0.0.1:8091/#/runners'));
assert.equal(target.origin, 'http://127.0.0.1:8091');
assert.equal(target.loopback, true);
target = context.runnerCommandTarget('https://loopforge.example.com/', loc('http://127.0.0.1:8091/'));
assert.deepEqual({...target}, {origin: 'https://loopforge.example.com', loopback: false});
target = context.runnerCommandTarget('', loc('http://192.0.2.5:8090/'));
assert.equal(target.origin, 'http://192.0.2.5:8090');
assert.equal(target.loopback, false);
for (const h of ['localhost', 'app.localhost', '[::1]', '127.1.2.3', '0.0.0.0']) assert.equal(context.runnerIsLoopbackHost(h), true, h);
assert.equal(context.runnerIsLoopbackHost('10.0.0.1'), false);
// A malformed public URL falls back to the page address.
assert.equal(context.runnerCommandTarget('ftp://x', loc('http://192.0.2.5/')).origin, 'http://192.0.2.5');
assert.match(html, /<p id="bindLoopbackWarning" class="runner-command-warn" role="alert" hidden>此地址仅本机可用/);
assert.match(code, /if\(loopbackWarn\)loopbackWarn\.hidden=!target\.loopback;/);

// Rotation: the dialog offers the immediate mode and sends it in the body.
vm.runInContext(extract('runnerRotateBody'), context);
assert.deepEqual({...context.runnerRotateBody({checked: true})}, {immediate: true});
assert.deepEqual({...context.runnerRotateBody({checked: false})}, {});
assert.match(code, /afConfirmWithOption\(\{title:'轮换预览密钥'[^}]*checkboxLabel:'密钥疑似泄露，立即失效/);
const app = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
assert.match(app, /<label id="confirmCheckWrap" class="confirm-check-wrap" hidden><input type="checkbox" id="confirmCheck">/);
assert.match(app, /if\(checkWrap\)checkWrap\.hidden=true;/);
console.log('runner preview host ok');
