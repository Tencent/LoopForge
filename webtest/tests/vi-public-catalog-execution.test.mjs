import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const sql = readFileSync(new URL('../../migrations/seed/001_public_catalog.sql', import.meta.url), 'utf8');
const han = /[\u3400-\u9fff]/u;
const decode = raw => JSON.parse(raw.replace(/\\\\/g, '\\').replace(/''/g, "'"));
const templateRows = [...sql.matchAll(/^INSERT IGNORE INTO generic_templates .*VALUES \('([^']*)','[^']*','(.*)',UTC_TIMESTAMP\(\)\);$/gm)];
const templates = new Map(templateRows.map(row => [row[1], decode(row[2])]));

test('public seed retains the existing catalog identities and insert-only behavior', () => {
  assert.deepEqual([...templates.keys()], [
    'generic-backend-delivery', 'generic-frontend-delivery', 'issue-fix-production', 'generic-product-delivery',
  ]);
  assert.equal([...sql.matchAll(/^INSERT IGNORE INTO /gm)].length, 8);
  assert.doesNotMatch(sql, /^\s*(?:UPDATE|DELETE|REPLACE)\s+/mi);
  assert.doesNotMatch(sql, /uec-draft-20261204|ud109-|ud111-/);
  for (const [id, template] of templates) {
    assert.equal(template.Workflow.id, id);
    assert.equal(template.Workflow.status, 'published');
    assert.equal(template.Workflow.generic, true);
    assert.equal(template.Workflow.sandboxProfileId, 'generic-docker');
    assert.equal(template.Agents.length, id === 'generic-product-delivery' ? 4 : 7);
    for (const role of template.Agents) {
      assert.ok(role.id.startsWith(id + '-'));
      assert.equal(role.executorId, 'codebuddy');
      assert.match(role.prompt, /\{\{input\}\}/);
      assert.match(role.prompt, /\{\{repository\}\}/);
    }
  }
});

test('fresh public template roles and rules execute Vietnamese instructions', () => {
  for (const [id, template] of templates) {
    for (const role of template.Agents) {
      assert.doesNotMatch(role.prompt, han, role.id + ' execution prompt must be in Vietnamese');
      assert.match(role.prompt, /Yêu cầu nhiệm vụ/);
    }
    for (const rule of template.Rules) {
      assert.doesNotMatch(rule.content, han, id + ' bundled rule must be in Vietnamese');
    }
  }
  const row = sql.match(/^INSERT IGNORE INTO rules .*VALUES \('public-engineering','[^']*','(.*)'\);$/m);
  assert.ok(row, 'public engineering rule exists');
  const rule = decode(row[1]);
  assert.doesNotMatch(rule.content, han);
});

test('fresh welcome workflow produces Vietnamese verification artifacts while retaining approval gate', () => {
  const row = sql.match(/^INSERT IGNORE INTO workflows .*VALUES \('welcome-workflow','[^']*','(.*)',1,1,'published'\);$/m);
  assert.ok(row, 'welcome workflow exists');
  const wf = decode(row[1]);
  assert.equal(wf.projectId, 'welcome');
  assert.equal(wf.status, 'published');
  assert.deepEqual(wf.nodes.map(n => [n.id, n.type]), [['prepare', 'script'], ['approve', 'approval'], ['finish', 'script']]);
  assert.equal(wf.nodes[1].rejectTo, 'prepare');
  assert.equal(wf.nodes[0].artifactOutputs[0].path, 'reports/welcome.md');
  assert.equal(wf.nodes[2].artifactOutputs[0].path, 'completed.md');
  for (const node of wf.nodes.filter(n => n.type === 'script')) assert.doesNotMatch(node.script, han);
  assert.match(wf.nodes[0].script, /Kiểm tra LoopForge/);
  assert.match(wf.nodes[2].script, /Nghiệm thu hoàn tất/);
});
