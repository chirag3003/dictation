/** Builds the Wails runtime shim into `.artifacts/shim/wails-runtime.js`. */
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

const here = fileURLToPath(new URL(".", import.meta.url));

export default defineConfig({
  build: {
    outDir: `${here}.artifacts/shim`,
    emptyOutDir: true,
    lib: {
      entry: `${here}shim/wails-runtime.ts`,
      formats: ["es"],
      fileName: () => "wails-runtime.js",
    },
  },
});
