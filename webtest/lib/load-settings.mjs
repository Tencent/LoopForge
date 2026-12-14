// Run the React entry inside the same jsdom realm as the classic scripts.
// vm.Script cannot import the server's /chatbot URL. Build directly from
// source, with no server, generated files or dependency on a previous build.
import { buildSync } from 'esbuild';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';
let moduleScript;
export function settingsModule(context) {
  if (!moduleScript) {
    const { outputFiles } = buildSync({
      entryPoints: [fileURLToPath(new URL('../../chatbot/src/settings/index.tsx', import.meta.url))],
      bundle: true,
      write: false,
      platform: 'browser',
      globalName: 'settingsEntry',
      format: 'iife',
      jsx: 'automatic',
      define: { 'process.env.NODE_ENV': '"production"' },
      nodePaths: [fileURLToPath(new URL('../node_modules', import.meta.url))],
    });
    moduleScript = new vm.Script(outputFiles[0].text + ';personalSettingsModule=settingsEntry;', {
      filename: 'settings-bundle.js',
    });
  }
  return moduleScript.runInContext(context);
}
