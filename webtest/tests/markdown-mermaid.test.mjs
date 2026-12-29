import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('markdown preview enhances mermaid code blocks into diagrams with source toggle and error fallback', async (t) => {
  const app = await loadApp();
  t.after(app.close);

  const meta = app.evaluate(`({
    plain: parseMarkdownMermaidBlockMeta('mermaid'),
    named: parseMarkdownMermaidBlockMeta('MERMAID filename=flow.mmd'),
    other: parseMarkdownMermaidBlockMeta('javascript'),
  })`);
  assert.equal(JSON.stringify(meta.plain), JSON.stringify({ lang: 'mermaid', filename: '' }));
  assert.equal(JSON.stringify(meta.named), JSON.stringify({ lang: 'mermaid', filename: 'flow.mmd' }));
  assert.equal(meta.other, null);

  const ok = await app.evaluate(`
    (async () => {
      const host = document.createElement('div');
      host.className = 'markdown-body';
      host.innerHTML = renderMarkdown('## 主链路\\n\\n\`\`\`mermaid filename=flow.mmd\\nflowchart LR\\n  A["入站"] --> B["处理"]\\n\`\`\`\\n');
      document.body.append(host);
      let calls = 0;
      enhanceMarkdownMermaidBlocks(host, {
        loadRenderer: async () => ({
          renderDiagram: async (id, src) => {
            calls += 1;
            return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 200"><text>ok</text></svg>';
          },
        }),
      });
      // Re-enhancing the same block must be idempotent.
      enhanceMarkdownMermaidBlocks(host, {
        loadRenderer: async () => ({ renderDiagram: async () => { calls += 1; return '<svg/>'; } }),
      });
      await new Promise(r => setTimeout(r, 20));
      const block = host.querySelector('.md-code-block.is-mermaid');
      const img = block?.querySelector('.artifact-mermaid img');
      const pre = block?.querySelector('pre');
      const toggle = block?.querySelector('.md-html-btn');
      const beforeToggle = {
        calls,
        label: block?.querySelector('.md-code-lang')?.textContent,
        hasImg: Boolean(img),
        alt: img?.alt || '',
        preHidden: Boolean(pre?.hidden),
        toggleText: toggle?.textContent || '',
      };
      toggle.click();
      const afterSource = {
        preHidden: Boolean(pre?.hidden),
        figureHidden: Boolean(block?.querySelector('.artifact-mermaid')?.hidden),
        toggleText: toggle?.textContent || '',
      };
      toggle.click();
      const afterDiagram = {
        preHidden: Boolean(pre?.hidden),
        figureHidden: Boolean(block?.querySelector('.artifact-mermaid')?.hidden),
      };
      host.remove();
      return { beforeToggle, afterSource, afterDiagram };
    })()
  `);
  assert.equal(ok.beforeToggle.calls, 1);
  assert.equal(ok.beforeToggle.label, 'Mermaid · flow.mmd');
  assert.equal(ok.beforeToggle.hasImg, true);
  assert.equal(ok.beforeToggle.alt, 'flow.mmd');
  assert.equal(ok.beforeToggle.preHidden, true);
  assert.equal(ok.beforeToggle.toggleText, '查看源码');
  assert.equal(ok.afterSource.preHidden, false);
  assert.equal(ok.afterSource.figureHidden, true);
  assert.equal(ok.afterSource.toggleText, '查看图表');
  assert.equal(ok.afterDiagram.preHidden, true);
  assert.equal(ok.afterDiagram.figureHidden, false);

  const fallback = await app.evaluate(`
    (async () => {
      const host = document.createElement('div');
      host.className = 'markdown-body';
      host.innerHTML = renderMarkdown('\`\`\`mermaid\\nbroken -->\\n\`\`\`');
      document.body.append(host);
      enhanceMarkdownMermaidBlocks(host, {
        loadRenderer: async () => ({
          renderDiagram: async () => { throw new Error('syntax error'); },
        }),
      });
      await new Promise(r => setTimeout(r, 20));
      const block = host.querySelector('.md-code-block.is-mermaid');
      const out = {
        errorText: block?.querySelector('.artifact-mermaid-error')?.textContent || '',
        preHidden: Boolean(block?.querySelector('pre')?.hidden),
        toggleHidden: Boolean(block?.querySelector('.md-html-btn')?.hidden),
      };
      host.remove();
      return out;
    })()
  `);
  assert.match(fallback.errorText, /图表未能渲染/);
  assert.equal(fallback.preHidden, false);
  assert.equal(fallback.toggleHidden, true);
});
