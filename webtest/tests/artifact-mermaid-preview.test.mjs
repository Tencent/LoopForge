import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('renderMarkdown emits Mermaid figures only when options.diagrams is enabled', async (t) => {
  const app = await loadApp();
  t.after(app.close);

  const md = [
    '## Architecture',
    '',
    '```mermaid',
    'flowchart LR',
    '  A[Client] --> B[API]',
    '```',
    '',
    '```js',
    'console.log(1);',
    '```',
  ].join('\n');

  const plainHost = app.document.createElement('div');
  plainHost.innerHTML = app.evaluate(`renderMarkdown(${JSON.stringify(md)})`);
  assert.equal(plainHost.querySelectorAll('.artifact-mermaid').length, 0);
  assert.equal(plainHost.querySelectorAll('.md-code-block').length, 2);

  const diagramHost = app.document.createElement('div');
  diagramHost.innerHTML = app.evaluate(`renderMarkdown(${JSON.stringify(md)}, { diagrams: true })`);
  assert.equal(diagramHost.querySelectorAll('.artifact-mermaid').length, 1);
  assert.equal(diagramHost.querySelectorAll('.md-code-block').length, 1);
  const fig = diagramHost.querySelector('.artifact-mermaid');
  assert.equal(fig.querySelector('span[role="status"]').textContent, '正在绘制图表…');
  assert.equal(fig.querySelector('pre').hidden, true);
  assert.equal(fig.querySelector('code').textContent, 'flowchart LR\n  A[Client] --> B[API]');

  // Knowledge citation helper forwards options.diagrams and keeps code fences intact.
  const citeHost = app.document.createElement('div');
  citeHost.innerHTML = app.evaluate(`renderMarkdownWithKnowledgeCitations(${JSON.stringify(md)}, null, false, { diagrams: true })`);
  assert.equal(citeHost.querySelectorAll('.artifact-mermaid').length, 1);
});

test('drawArtifactDiagram renders sanitized SVG img with viewBox dimensions and falls back to raw source on error', async (t) => {
  const app = await loadApp();
  t.after(app.close);

  const container = app.document.createElement('div');
  container.innerHTML = app.evaluate(`renderMarkdown('## Data Flow\\n\\n\`\`\`mermaid\\nflowchart LR\\n  A --> B\\n\`\`\`', { diagrams: true })`);
  app.document.body.appendChild(container);
  const fig = container.querySelector('.artifact-mermaid');

  const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320.4 140.2"><rect width="320" height="140"/></svg>';
  app.window.__testDiagramLoader = async () => ({
    renderDiagram: async (id, src) => {
      assert.match(id, /^artifact-diagram-\d+$/);
      assert.equal(src, 'flowchart LR\n  A --> B');
      return svg;
    },
  });
  // jsdom Image.decode is undefined or non-decoding; provide a resolved stub.
  app.window.Image.prototype.decode = async () => {};

  await app.evaluate(`drawArtifactDiagram(document.querySelector('.artifact-mermaid'), window.__testDiagramLoader)`);
  const img = fig.querySelector('img');
  assert.ok(img);
  assert.equal(img.alt, 'Data Flow');
  assert.equal(img.width, 321);
  assert.equal(img.height, 141);
  assert.equal(img.style.minWidth, '273px');
  assert.ok(img.src.startsWith('data:image/svg+xml;charset=utf-8,'));
  assert.equal(decodeURIComponent(img.src.split(',')[1]), svg);

  // Detached figure is ignored without throwing.
  const detached = app.document.createElement('div');
  detached.innerHTML = app.evaluate(`renderMarkdown('\`\`\`mermaid\\ngraph TD\\nA-->B\\n\`\`\`', { diagrams: true })`);
  app.window.__detachedFig = detached.querySelector('.artifact-mermaid');
  await app.evaluate(`drawArtifactDiagram(window.__detachedFig, window.__testDiagramLoader)`);
  assert.equal(app.window.__detachedFig.querySelector('img'), null);

  // Render error shows localized message and reveals the raw Mermaid source.
  const errContainer = app.document.createElement('div');
  errContainer.innerHTML = app.evaluate(`renderMarkdown('\`\`\`mermaid\\ninvalid %%%\\n\`\`\`', { diagrams: true })`);
  app.document.body.appendChild(errContainer);
  app.window.__errFig = errContainer.querySelector('.artifact-mermaid');
  app.window.__failingDiagramLoader = async () => ({
    renderDiagram: async () => {
      throw new Error('syntax error');
    },
  });
  await app.evaluate(`drawArtifactDiagram(window.__errFig, window.__failingDiagramLoader)`);
  assert.equal(app.window.__errFig.querySelector('span[role="status"]').textContent, '图表未能渲染，请检查图表定义。');
  assert.equal(app.window.__errFig.querySelector('pre').hidden, false);
});
