import { cpSync, createReadStream, statSync } from "node:fs";
import { join, normalize } from "node:path";

import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vitest/config";

// The canvas editor loads its fonts from /excalidraw/fonts, so a canvas
// draws without the network: the dev server serves them from the
// package, and the build copies them beside the page.
function excalidrawFonts(): Plugin {
  const fonts = join(
    "node_modules",
    "@excalidraw",
    "excalidraw",
    "dist",
    "prod",
    "fonts",
  );
  const prefix = "/excalidraw/fonts/";
  return {
    name: "excalidraw-fonts",
    configureServer: (server) => {
      server.middlewares.use((req, res, next) => {
        const url = (req.url ?? "").split("?")[0];
        const file = join(fonts, normalize(url.slice(prefix.length)));
        if (
          !url.startsWith(prefix) ||
          url.includes("..") ||
          !statSync(file, { throwIfNoEntry: false })?.isFile()
        ) {
          next();
          return;
        }
        createReadStream(file).pipe(res);
      });
    },
    closeBundle: () =>
      cpSync(fonts, join("dist", "excalidraw", "fonts"), { recursive: true }),
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), excalidrawFonts()],
  build: { outDir: "dist", emptyOutDir: true },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["src/vitest.setup.ts"],
    // Node 25+ defines its own global localStorage, a getter that is
    // undefined without a storage file, and vitest's jsdom environment
    // keeps a global that already exists, so the tests would read
    // undefined instead of jsdom's Storage. The flag keeps Node's out.
    execArgv: ["--no-experimental-webstorage"],
  },
});
