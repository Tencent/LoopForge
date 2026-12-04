import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const sql = readFileSync(new URL('../../migrations/seed/002_welcome_project.sql', import.meta.url), 'utf8');
const han = /[\u3400-\u9fff]/u;

test('new welcome project renders Vietnamese name and description without changing identity', () => {
  const row = sql.match(/VALUES \('welcome','LOOP','([^']*)',@welcome_owner,JSON_SET\('([^']*)'/);
  assert.ok(row, 'welcome project INSERT and JSON payload must be present');

  const [, databaseName, rawPayload] = row;
  const payload = JSON.parse(rawPayload);
  assert.equal(databaseName, 'Dự án trải nghiệm LoopForge');
  assert.equal(payload.name, databaseName);
  assert.equal(payload.id, 'welcome');
  assert.equal(payload.key, 'LOOP');
  assert.equal(payload.workflowId, 'welcome-workflow');
  assert.match(payload.description, /tạo yêu cầu.*chọn LOOP.*lượt chạy.*phê duyệt/u);
  assert.doesNotMatch(databaseName + payload.description, han);
});

test('seed replay cannot grant admin membership on a different owner welcome project', () => {
  const insert = sql.match(/INSERT IGNORE INTO project_members\b[^;]*;/s)?.[0];
  assert.ok(insert, 'project membership INSERT must be present');
  assert.match(insert, /FROM projects\b/i, 'membership must read the actual persisted project');
  assert.match(insert, /projects\.id\s*=\s*'welcome'/i);
  assert.match(insert, /projects\.owner_user_id\s*=\s*@welcome_owner/i);
  assert.match(insert, /projects\.project_key\s*=\s*'LOOP'/i);
  assert.match(insert, /@welcome_owner\s+IS\s+NOT\s+NULL/i);
  assert.doesNotMatch(sql, /^\s*(?:UPDATE|DELETE|REPLACE)\s+/mi);
});
