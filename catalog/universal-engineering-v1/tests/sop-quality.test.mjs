import { readFileSync, readdirSync } from 'node:fs';
import { test } from 'node:test';
import assert from 'node:assert/strict';

const root = new URL('../sops/', import.meta.url);
const sops = readdirSync(root).filter(name => name.endsWith('.json')).sort()
  .map(name => JSON.parse(readFileSync(new URL(name, root), 'utf8')));

test('all 10 SOPs document distinct operational purpose, triggers, prerequisites and completion', () => {
  assert.equal(sops.length, 10);
  const descriptions = new Set();
  for (const sop of sops) {
    assert.ok(!descriptions.has(sop.description), `${sop.id}: duplicate generic description`);
    descriptions.add(sop.description);
    const fields = ['Mục tiêu:', 'Kích hoạt:', 'Điều kiện đầu vào:', 'Hoàn thành:'];
    for (const field of fields) {
      const section = sop.description.split('\n').find(line => line.startsWith(field));
      assert.ok(section && section.slice(field.length).trim().length >= 20,
        `${sop.id}: missing actionable ${field}`);
    }
  }
});

test('SOP approval nodes ask for their declared upstream evidence and workflow-specific decision', () => {
  const prompts = new Set();
  for (const sop of sops) {
    const upstream = [];
    for (const node of sop.nodes) {
      if (node.type === 'agent') {
        assert.ok(node.artifactOutputs?.length > 0 && node.artifactOutputs.every(a => a.required),
          `${sop.id}/${node.id}: missing required output contract`);
        upstream.push(...node.artifactOutputs.map(a => a.name));
      }
      if (node.type !== 'approval') continue;
      const prompt = node.taskPrompt ?? '';
      assert.ok(!prompts.has(prompt), `${sop.id}/${node.id}: generic reused approval prompt`);
      prompts.add(prompt);
      for (const artifact of upstream) {
        assert.ok(prompt.includes(artifact), `${sop.id}/${node.id}: missing evidence reference ${artifact}`);
      }
      assert.ok(prompt.includes('SHA') && /từ chối/i.test(prompt) && /không tự động/i.test(prompt),
        `${sop.id}/${node.id}: missing freshness or fail-closed instructions`);
      assert.ok(sop.nodes.slice(0, sop.nodes.indexOf(node)).some(n => n.id === node.rejectTo),
        `${sop.id}/${node.id}: missing earlier recovery target`);
      assert.ok(node.maxReworks > 0 && node.maxReworks <= 2,
        `${sop.id}/${node.id}: unbounded rework`);
    }
    assert.equal(sop.status, 'draft', `${sop.id}: no certification or publication from quality metadata alone`);
    const lastNode = sop.nodes.at(-1);
    const hasFinalAcceptance = lastNode?.type === 'approval' ||
      (lastNode?.id === 'publish-pr' && lastNode?.type === 'agent' && sop.nodes.at(-2)?.type === 'approval');
    assert.ok(hasFinalAcceptance, `${sop.id}: missing final human acceptance`);
  }
});
