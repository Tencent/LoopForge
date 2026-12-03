// Structural/import guard for Universal Engineering draft roles.
// This checks contracts and exact imported payloads, not semantic quality,
// provider execution, binding availability, behavior or certification.
import fs from 'node:fs';
import {pathToFileURL} from 'node:url';
import {isDeepStrictEqual} from 'node:util';

const roleID = /^lf-role-[a-z0-9-]+$/;
const artifactName = /^[a-z0-9-]{1,48}$/;
const artifactPath = /^[a-z0-9-]+\.md$/;
const nonblank = value => typeof value === 'string' && value.trim().length > 0;
const normalizeText = text => text.normalize('NFKC').trim().replace(/\s+/g, ' ').toLowerCase();

export function validateRoleContracts(pack) {
  const errors = [];
  if (pack?.format !== 'loopforge-role-pack' || pack?.schemaVersion !== 1) {
    errors.push('invalid role pack format/schemaVersion');
  }
  if (!Array.isArray(pack?.roles)) return [...errors, 'roles must be an array'];
  if (pack.roles.length !== 32) errors.push('expected 32 roles');

  const seen = {id: new Set(), name: new Set(), prompt: new Set()};
  for (const [index, role] of pack.roles.entries()) {
    if (!role || typeof role !== 'object' || Array.isArray(role)) {
      errors.push(`invalid role at index ${index}`);
      continue;
    }
    const id = role.id || `role at index ${index}`;
    const check = (ok, field) => { if (!ok) errors.push(`${id}: ${field}`); };
    check(typeof role.id === 'string' && roleID.test(role.id) && role.id.length <= 64, 'invalid role id');
    check(nonblank(role.name), 'name required');
    check(nonblank(role.description), 'description required');
    check(nonblank(role.prompt), 'prompt required');
    for (const field of ['id', 'name', 'prompt']) {
      if (!nonblank(role[field])) continue;
      const key = normalizeText(role[field]);
      check(!seen[field].has(key), `duplicate role ${field}`);
      seen[field].add(key);
    }
    for (const placeholder of ['input', 'repository', 'artifacts']) {
      check(typeof role.prompt === 'string' && role.prompt.includes(`{{${placeholder}}}`), `missing ${placeholder} contract`);
    }
    for (const field of ['skills', 'rules']) {
      const refs = role[field];
      check(Array.isArray(refs) && refs.length > 0 && refs.every(nonblank), `${field} required`);
      if (Array.isArray(refs)) check(new Set(refs).size === refs.length, `duplicate ${field}`);
    }
    if (role.version !== undefined) check(Number.isInteger(role.version) && role.version > 0, 'invalid version');
    if (!Array.isArray(role.artifactOutputs) || role.artifactOutputs.length === 0) {
      check(false, 'artifactOutputs required');
      continue;
    }
    const names = new Set(), paths = new Set();
    for (const output of role.artifactOutputs) {
      if (!output || typeof output !== 'object') {
        check(false, 'invalid artifactOutputs entry');
        continue;
      }
      check(typeof output.name === 'string' && artifactName.test(output.name), 'invalid artifact name');
      check(typeof output.path === 'string' && artifactPath.test(output.path), 'invalid artifact path');
      check(output.mediaType === 'text/markdown', 'invalid artifact mediaType');
      check(output.required === true, 'artifact output must be required');
      check(!names.has(output.name) && !paths.has(output.path), 'duplicate artifact name or path');
      names.add(output.name);
      paths.add(output.path);
    }
  }
  return errors;
}

// The import handler fills in version=1 and projectId, and Go JSON may omit
// empty optionals or serialize an empty slice as null. All other execution and
// permission-relevant fields must match without ignoring order or content.
const arrayFields = ['rules', 'skills', 'mcpServers', 'hooks', 'interventions', 'artifactOutputs', 'verification'];
const stringFields = ['name', 'description', 'prompt', 'executorId', 'model', 'effort'];
const boolFields = ['platformMcp', 'knowledgeBase'];
function normalized(role, field) {
  const value = role[field];
  if (arrayFields.includes(field)) return value ?? [];
  if (boolFields.includes(field)) return value ?? false;
  if (stringFields.includes(field)) return value ?? '';
  return value;
}

export function validateImportedRoleContracts(pack, imported, projectId) {
  const errors = validateRoleContracts(pack);
  if (!nonblank(projectId)) errors.push('explicit staging projectId required');
  if (!Array.isArray(imported)) return [...errors, 'imported role snapshot must be an array'];
  if (!Array.isArray(pack?.roles)) return errors;

  for (const expected of pack.roles) {
    if (!expected || !nonblank(expected.id)) continue;
    const found = imported.filter(actual => actual?.id === expected.id);
    if (found.length !== 1) {
      errors.push(`${expected.id}: ${found.length === 0 ? 'missing' : 'duplicate'} imported role`);
      continue;
    }
    const actual = found[0];
    const check = (ok, field) => { if (!ok) errors.push(`${expected.id}: imported ${field} mismatch`); };
    check(actual.projectId === projectId, 'projectId');
    check((actual.shared ?? false) === false, 'shared');
    check(actual.version === (expected.version ?? 1), 'version');
    for (const field of [...stringFields, ...arrayFields, ...boolFields, 'loop']) {
      check(isDeepStrictEqual(normalized(actual, field), normalized(expected, field)), field);
    }
  }
  return errors;
}

function main(args) {
  if (args.length !== 0 && args.length !== 2) {
    console.error('Usage: node role-contract.mjs [imported-role-snapshot.json staging-project-id]');
    return 2;
  }
  const pack = JSON.parse(fs.readFileSync(new URL('../role-pack.json', import.meta.url), 'utf8'));
  const errors = args.length
    ? validateImportedRoleContracts(pack, JSON.parse(fs.readFileSync(args[0], 'utf8')), args[1])
    : validateRoleContracts(pack);
  if (errors.length) {
    console.error(errors.join('\n'));
    return 1;
  }
  console.log(`PASS: 32 ${args.length ? 'imported role' : 'candidate role'} contracts; behavior and certification NOT VERIFIED`);
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { process.exitCode = main(process.argv.slice(2)); }
  catch { console.error('Unable to read role contract or snapshot'); process.exitCode = 1; }
}
