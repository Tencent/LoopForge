import assert from 'node:assert/strict';
import fs from 'node:fs';
import {test} from 'node:test';
import {validateRoleContracts, validateImportedRoleContracts} from '../reviews/role-contract.mjs';

const fixture = JSON.parse(fs.readFileSync(new URL('../role-pack.json', import.meta.url), 'utf8'));
const copy = () => structuredClone(fixture);
const project = 'catalog-role-staging';
const imported = () => fixture.roles.map(role => ({...structuredClone(role), version: 1, projectId: project}));

function detects(errors, field) {
  assert.ok(errors.some(error => error.includes(field)), `expected ${field}, got ${JSON.stringify(errors)}`);
}

test('all 32 actual candidate roles have complete, distinct contracts', () => {
  assert.deepEqual(validateRoleContracts(fixture), []);
});

test('rejects blank role metadata and incomplete input contract', () => {
  const pack = copy();
  pack.roles[0].name = '  ';
  pack.roles[1].description = '';
  pack.roles[2].prompt = pack.roles[2].prompt.replace('{{input}}', 'unknown');
  const errors = validateRoleContracts(pack);
  detects(errors, 'name');
  detects(errors, 'description');
  detects(errors, 'input');
});

test('rejects same visible role identity or prompt under different IDs', () => {
  const pack = copy();
  pack.roles[1].name = pack.roles[0].name.toUpperCase();
  pack.roles[2].prompt = pack.roles[0].prompt;
  const errors = validateRoleContracts(pack);
  detects(errors, 'duplicate role name');
  detects(errors, 'duplicate role prompt');
});

test('rejects empty capability and deliverable contracts, duplicate or invalid artifact outputs', () => {
  const pack = copy();
  pack.roles[0].skills = [];
  pack.roles[1].rules = [];
  pack.roles[2].artifactOutputs = [];
  pack.roles[3].artifactOutputs[0].mediaType = 'image/png';
  pack.roles[4].artifactOutputs.push(structuredClone(pack.roles[4].artifactOutputs[0]));
  const errors = validateRoleContracts(pack);
  detects(errors, 'skills');
  detects(errors, 'rules');
  detects(errors, 'artifactOutputs');
  detects(errors, 'mediaType');
  detects(errors, 'duplicate artifact');
});

test('matches an imported snapshot including server-owned default version and unrelated roles', () => {
  const roles = imported();
  roles[0].shared = false;
  roles[0].updatedAt = '2026-12-03T00:00:00Z';
  roles.push({ id: 'user-authored-extra', name: 'Extra', projectId: project });
  assert.deepEqual(validateImportedRoleContracts(fixture, roles, project), []);
});

test('rejects live snapshot with missing, duplicate, foreign, changed or privileged candidate roles', () => {
  const roles = imported();
  roles.pop();
  roles.push(structuredClone(roles[0]));
  roles[1].projectId = 'foreign';
  roles[2].shared = true;
  roles[3].prompt += '\nUNREVIEWED CHANGE';
  roles[4].skills = [];
  roles[5].executorId = 'codex';
  roles[6].artifactOutputs[0].path = 'other.md';
  roles[7].version = 2;
  const errors = validateImportedRoleContracts(fixture, roles, project);
  detects(errors, 'missing imported role');
  detects(errors, 'duplicate imported role');
  detects(errors, 'projectId');
  detects(errors, 'shared');
  detects(errors, 'prompt');
  detects(errors, 'skills');
  detects(errors, 'executorId');
  detects(errors, 'artifactOutputs');
  detects(errors, 'version');
});

test('requires an explicit isolated staging project to validate a snapshot', () => {
  detects(validateImportedRoleContracts(fixture, imported(), ''), 'projectId');
});
