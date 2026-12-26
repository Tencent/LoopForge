// Builds the two artifacts DSH loads: the Host plugin (an ES module Node
// imports) and the Client module (a factory registered with the page's
// module loader, taking React from the page instead of bundling it).
import { build, context } from 'esbuild'
import { readFile } from 'node:fs/promises'

const pkg = JSON.parse(await readFile(new URL('../package.json', import.meta.url), 'utf8'))
const watch = process.argv.includes('--watch')
const define = { __PLUGIN_VERSION__: JSON.stringify(pkg.version), __PACKAGE_NAME__: JSON.stringify(pkg.name) }

const host = {
  entryPoints: ['src/host/index.ts'],
  outfile: 'dist/host.js',
  bundle: true,
  platform: 'node',
  format: 'esm',
  target: 'node22',
  external: ['@deepseek-ai/*'],
  sourcemap: 'inline',
  define,
  logLevel: 'info',
}

// The page's module loader hands `require` to the factory; React and its JSX
// runtime come from there, so the bundle refers to them as externals.
const requireShim = {
  name: 'page-require',
  setup(b) {
    b.onResolve({ filter: /^react(-dom)?(\/jsx-runtime)?$/ }, args => ({ path: args.path, namespace: 'page' }))
    b.onLoad({ filter: /.*/, namespace: 'page' }, args => ({
      contents: `module.exports = __pageRequire(${JSON.stringify(args.path)})`,
      loader: 'js',
    }))
  },
}

const client = {
  entryPoints: ['src/client/index.tsx'],
  outfile: 'dist/client.js',
  bundle: true,
  platform: 'browser',
  format: 'iife',
  target: 'es2022',
  jsx: 'automatic',
  plugins: [requireShim],
  define,
  banner: {
    js: `window.__ModuleLoader__.load({ id: ${JSON.stringify(pkg.name)}, factory(require) {\nconst __pageRequire = require;\nlet __lfModule;`,
  },
  footer: { js: 'return __lfModule; } });' },
  globalName: '__lfExports',
  logLevel: 'info',
}

// The IIFE assigns its exports to a local; the footer returns them.
client.banner.js += '\n'
client.footer.js = '__lfModule = __lfExports.default; ' + client.footer.js

// Host internals for the test suite only; not part of the package files.
const internal = { ...host, entryPoints: ['src/host/internal.ts'], outfile: 'dist/internal.js', logLevel: 'warning' }

if (watch) {
  const contexts = await Promise.all([context(host), context(client)])
  await Promise.all(contexts.map(c => c.watch()))
} else {
  await Promise.all([build(host), build(client), build(internal)])
}
