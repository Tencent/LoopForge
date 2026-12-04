import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('SkillHub preserves code examples while rewriting ordinary package links', async t => {
  const app = await loadApp(); t.after(app.close);
  const examples = ['`[sample](./docs/a.md)`', '    [sample](./docs/a.md)', '~~~md\n[sample](./docs/a.md)\n~~~', '````md\n```\n[sample](./docs/a.md)\n````'];
  for (const md of examples) assert.equal(app.evaluate(`skillhubPackageMarkdown(${JSON.stringify(md)},'SKILL.md')`), md);
  assert.match(app.evaluate(`skillhubPackageMarkdown('[sample](./docs/a.md)','SKILL.md')`), /#skillhub-file=docs%2Fa.md/);
});
