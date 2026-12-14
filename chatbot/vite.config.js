import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
const api = process.env.LOOPFORGE_API || "http://127.0.0.1:8080";
export default defineConfig({
  base: "/chatbot/",
  plugins: [
    react(),
    {
      name: "workspace-entry-contract",
      apply: "build",
      generateBundle(_, bundle) {
        const resources = bundle["resources.js"];
        if (resources?.type !== "chunk" || !resources.exports.includes("mount")) {
          this.error("The runner console must export mount() to the application shell.");
        }
        const settings = bundle["settings.js"];
        if (settings?.type !== "chunk" || !settings.exports.includes("mount")) {
          this.error("Personal settings must export mount() to the application shell.");
        }
        const connections = bundle["integrations.js"];
        if (connections?.type !== "chunk" || !["mount","openTracker"].every(k=>connections.exports.includes(k))) {
          this.error("The integration entry must export mount() and openTracker().");
        }
        const entry = bundle["workspace.js"];
        if (entry?.type !== "chunk" || !entry.exports.includes("mount")) {
          this.error("The project space must export mount() to the application shell.");
        }
      },
    },
  ],
  build: {
    outDir: "../web/native-chat", emptyOutDir: true,
    rollupOptions: {
      preserveEntrySignatures: "exports-only",
      input: {
        main: new URL("./index.html", import.meta.url).pathname,
        resources: new URL("./src/resources/index.tsx", import.meta.url).pathname,
        settings: new URL("./src/settings/index.tsx", import.meta.url).pathname,
        "integrations": new URL("./src/integrations/index.tsx", import.meta.url).pathname,
        "workspace": new URL("./src/workspace/index.tsx", import.meta.url).pathname,
        "prompt-editor": new URL("./src/prompt-editor-entry.jsx", import.meta.url).pathname,
      },
      output: { entryFileNames: (chunk) => ["prompt-editor","workspace","integrations","settings","resources"].includes(chunk.name) ? chunk.name+".js" : "assets/[name]-[hash].js" },
    },
  },
  server: {
    port: 18769,
    proxy: {
      "/api": api,
      "/boot.js": api,
      "/app/flight.svg": api,
      "/i18n.js": api,
      "/i18n-en.js": api,
      "/mcp": api,
      // Workspace IDE tab embeds the platform's vscode-web workbench.
      "/vscode.html": api,
      "/vscode.js": api,
      "/vscode.css": api,
      "/vscode-web": api,
      "/extensions": api,
    },
  },
});
