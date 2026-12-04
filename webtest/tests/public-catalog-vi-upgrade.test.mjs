import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const seed = readFileSync(new URL('../../migrations/seed/001_public_catalog.sql', import.meta.url), 'utf8');
const legacySeed = readFileSync(new URL('../../internal/repo/testdata/public_catalog_pre_72553.sql', import.meta.url), 'utf8');
const han = /[\u3400-\u9fff]/u;

function publicRows(sql = seed) {
  return sql.split('\n').filter(line => line.startsWith('INSERT IGNORE INTO ')).map(line => {
    const match = line.match(/^INSERT IGNORE INTO (\w+) .*?VALUES \('([^']*)','([^']*)'/);
    assert.ok(match, 'unrecognized public seed statement');
    const start = line.indexOf("'{");
    const end = line.lastIndexOf("}'");
    assert.ok(start >= 0 && end > start, 'public payload missing');
    const raw = line.slice(start + 1, end + 1).replace(/\\\\/g, '\\').replace(/''/g, "'");
    return { table: match[1], id: match[2], name: match[3], payload: JSON.parse(raw) };
  });
}

function humanTextPaths(value, path = 'payload') {
  if (typeof value === 'string') return [[path, value]];
  if (Array.isArray(value)) return value.flatMap((item, index) => humanTextPaths(item, path+'['+index+']'));
  if (value && typeof value === 'object') {
    return Object.entries(value).flatMap(([key, item]) => humanTextPaths(item, path+'.'+key));
  }
  return [];
}

test('fresh public catalog metadata and executable instructions are Vietnamese', () => {
  const rows = publicRows();
  assert.equal(rows.length, 8);
  for (const row of rows) {
    assert.doesNotMatch(row.name, han, row.table+' '+row.id+' name');
    for (const [path, text] of humanTextPaths(row.payload)) {
      assert.doesNotMatch(text, han, row.table+' '+row.id+' '+path);
    }
  }
  const templates = rows.filter(row => row.table === 'generic_templates');
  assert.equal(templates.length, 4);
  for (const row of templates) {
    assert.equal(row.payload.Workflow.name, row.name, row.id);
    assert.equal(row.payload.Workflow.status, 'published', row.id);
    assert.equal(row.payload.Workflow.generic, true, row.id);
  }
});

// This is a locale-only change: graph wiring, node execution modes, role
// executor/rule wiring, prompt placeholders and MR verification behavior stay put.
test('Vietnamese seed retains the original executable workflow contract', () => {
  const before = new Map(publicRows(legacySeed).map(row => [row.table + '/' + row.id, row.payload]));
  const after = publicRows();
  const promptTokens = value => (value.match(/\{\{[a-zA-Z]+\}\}/g) || []).sort();
  const commandLogic = value => value
    .replace(/printf "(?:\\.|[^"\\])*"/g, 'printf "<translated message>"')
    .replace(/\$\{branch:-[^}]+\}/g, '${branch:-<translated message>}');
  const executableContract = payload => {
    const { name, description, updatedAt, owner, tags, nodes, ...workflow } = payload.Workflow;
    return {
      workflow: {
        ...workflow,
        nodes: nodes.map(({ name, ...node }) => node),
      },
      roles: payload.Agents.map(({ name, prompt, updatedAt, verification, ...role }) => ({
        ...role,
        promptTokens: promptTokens(prompt),
        verification: (verification || []).map(({ name, commands, ...check }) => ({
          ...check,
          commands: (commands || []).map(commandLogic),
        })),
      })),
    };
  };
  for (const row of after.filter(row => row.table === 'generic_templates')) {
    const original = before.get(row.table + '/' + row.id);
    assert.ok(original, 'historical catalog has ' + row.id);
    assert.deepEqual(executableContract(row.payload), executableContract(original),
      row.id + ' executable topology differs from historical seed');
  }
});
