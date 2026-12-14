// Run the React entry inside the same jsdom realm as the classic scripts.
// vm.Script cannot import the server's /chatbot URL. Build directly from
// source, with no server, generated files or dependency on a previous build.
import { buildSync } from "esbuild";
import { fileURLToPath } from "node:url";
import vm from "node:vm";
const modules = new Map();
function install(context, name, binding) {
  if (!modules.has(name)) {
    const { outputFiles } = buildSync({
      entryPoints: [
        fileURLToPath(
          new URL(`../../chatbot/src/${name}/index.tsx`, import.meta.url),
        ),
      ],
      bundle: true,
      write: false,
      platform: "browser",
      globalName: name + "Entry",
      format: "iife",
      jsx: "automatic",
      define: { "process.env.NODE_ENV": '"production"' },
      nodePaths: [fileURLToPath(new URL("../node_modules", import.meta.url))],
    });
    modules.set(
      name,
      new vm.Script(
        outputFiles[0].text + ";" + binding + "=" + name + "Entry;",
        {
          filename: name + "-bundle.js",
        },
      ),
    );
  }
  return modules.get(name).runInContext(context);
}

export const settingsModule = (context) =>
  install(context, "settings", "personalSettingsModule");
export const resourcesModule = (context) =>
  install(context, "resources", "runnerResourcesModule");
