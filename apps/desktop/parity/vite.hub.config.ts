/** Builds the new Hub's parity host page into `.artifacts/next`. */
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const here = fileURLToPath(new URL(".", import.meta.url));

export default defineConfig({
  root: `${here}hub`,
  base: "./",
  plugins: [react()],
  build: {
    outDir: `${here}.artifacts/next`,
    emptyOutDir: true,
    // The CSP is self-only in the real app, so no data: URIs here either.
    assetsInlineLimit: 0,
  },
});
