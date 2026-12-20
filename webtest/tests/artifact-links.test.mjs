import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('Markdown previews link only to registered files from the same repository, node and attempt', async t => {
  const app = await loadApp();
  t.after(app.close);
  const report = {id:'report', path:'out/report.md', nodeId:'verify', attempt:2, repositoryDir:'repo', mediaType:'text/markdown'};
  const result = {...report, id:'result', path:'out/result.json', mediaType:'application/json'};
  const run = {id:'run-x', artifacts:[report, {...result, id:'old', attempt:1}, {...result, id:'other', nodeId:'other'},
    {...result, id:'foreign', repositoryDir:'other'}, result, {...result, id:'spaced', path:'log files/log.txt'}]};
  const md = '[结果](result.json) [日志](../log%20files/log.txt) [缺失](missing.json) [官网](https://example.org/) `[code](result.json)`';
  app.router.get('/api/runs/run-x/artifacts/report', md);
  const preview = async () => {
    await app.evaluate(`previewArtifact(${JSON.stringify(run)},'report')`);
    return app.document.querySelector('#artifactPreview .markdown-body');
  };
  const body = await preview();
  assert.deepEqual([...body.querySelectorAll('a')].map(a => a.pathname), ['/api/runs/run-x/artifacts/result','/api/runs/run-x/artifacts/spaced','/']);
  assert.equal(body.querySelector('a:last-of-type').href, 'https://example.org/');
  assert.match(body.textContent, /未归档|not archived/i);
  assert.equal(body.querySelector('code').textContent, '[code](result.json)');
  app.document.querySelector('#artifactPreview [data-mode="source"]').click();
  assert.equal(app.document.querySelector('#artifactPreview pre').textContent, md);
  run.artifacts = run.artifacts.filter(a => a.id !== 'result');
  assert.equal((await preview()).querySelectorAll('a').length, 2);
  run.artifacts.push(result, {...result,id:'ambiguous'});
  assert.equal((await preview()).querySelectorAll('a').length, 2);
});

test('artifact links reject out-of-root paths and invalid escapes without changing other Markdown', async t => {
  const app = await loadApp();
  t.after(app.close);
  const html = app.evaluate(`(() => {
    const source = {path:'out/report.md',nodeId:'check',attempt:1};
    const resolveLink = artifactLinkResolver({id:'r', artifacts:[{...source,id:'ok',path:'a&b.json'}]},source);
    return renderMarkdownWithKnowledgeCitations('[valid](../a&b.json) [escape](../../a&b.json) [invalid](bad%XX) [site](/docs)',null,false,{resolveLink});
  })()`);
  const host = app.document.createElement('div');
  host.innerHTML = html;
  assert.deepEqual([...host.querySelectorAll('a')].map(a => a.pathname), ['/api/runs/r/artifacts/ok','/docs']);
  assert.equal(host.querySelectorAll('span').length, 2);
  assert.match(app.evaluate("renderMarkdown('[normal](result.json)')"), /\/result\.json/);
});
