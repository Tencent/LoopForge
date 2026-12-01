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
assert.match(command, /--service<span id="bindPreviewHostFlag" hidden> --preview-host<\/span>$/);
assert.match(html, /<input id="bindPreviewHost" type="checkbox">作为预览主机/);
const els = {bindPreviewHost: {checked: false}, bindPreviewHostFlag: {hidden: true}};
const context = {
  state: {},
  $: sel => els[sel.replace('#', '')],
  escapeHTML: s => String(s ?? '').replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`),
};
vm.createContext(context);
vm.runInContext(['runnerApplyPreviewHostFlag', 'runnerVersionAtLeast', 'runnerPreviewHostBlocker', 'runnerPreviewDefaultBaseURL',
  'runnerPreviewEdgeLabel', 'runnerPreviewHostHTML', 'runnerPreviewHostStatusText'].map(extract).join('\n'), context);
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
const runner = {id: 'r1', runnerVersion: '0.12.0', previewHost: report};
context.state.previewHost = {source: '', runnerId: '', canManage: true, minRunnerVersion: '0.12.0'};
let card = context.runnerPreviewHostHTML(runner);
assert.match(card, /data-preview-set="r1"/);
assert.doesNotMatch(card, /disabled/);
assert.match(card, /http:\/\/\{id\}\.192-0-2-10\.sslip\.io:8088/);
assert.match(card, /Caddy 运行中 · 校验等待设为预览主机/);
// Old runners cannot be chosen, with the API's reason.
card = context.runnerPreviewHostHTML({...runner, runnerVersion: '0.11.3'});
assert.match(card, /disabled title="执行机器版本 0\.11\.3 过低，需升级至 0\.12\.0 及以上才能设为预览主机"/);
// A runner that was not started with --preview-host gets no section.
assert.equal(context.runnerPreviewHostHTML({id: 'r2', runnerVersion: '0.12.0'}), '');
// The current host: editable URL, rotate and clear.
context.state.previewHost = {source: 'settings', runnerId: 'r1', baseUrl: 'http://{id}.preview.example:8088', canManage: true, minRunnerVersion: '0.12.0', runner: {name: 'edge-1'}};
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
context.state.previewHost = {source: 'env', runnerId: 'other', canManage: false, minRunnerVersion: '0.12.0'};
assert.match(context.runnerPreviewHostBlocker(runner), /AGENTFLOW_COMPOSE_PREVIEW_/);
assert.match(context.runnerPreviewHostStatusText(context.state.previewHost), /环境变量/);
console.log('runner preview host ok');
