import { defineConfig } from "vite";
import { resolve } from "node:path";

export default defineConfig({
  build: {
    outDir: "web-dist/assets",
    emptyOutDir: false,
    lib: {
      entry: resolve("web/src/lib/web-base-global.js"),
      formats: ["iife"],
      name: "SereinWebBase",
      fileName: () => "web-base.js"
    }
  }
});
