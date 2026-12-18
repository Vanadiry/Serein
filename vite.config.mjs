import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { resolve } from "node:path";

const ENTRIES = {
    index: "web/src/index/main.js",
    rules: "web/src/rules/main.js",
    search: "web/src/search/main.js",
    settings: "web/src/settings/main.js"
};

export default defineConfig({
    plugins: [svelte()],
    build: {
        outDir: "web-dist/assets",
        emptyOutDir: false,
        lib: {
            entry: Object.fromEntries(
                Object.entries(ENTRIES).map(function ([name, path]) {
                    return [name, resolve(path)];
                })
            ),
            formats: ["es"],
            fileName: (format, entryName) => `${entryName}.js`
        },
        rollupOptions: {
            output: {
                chunkFileNames: "shared-[name].js",
                assetFileNames: "[name][extname]"
            }
        }
    }
});
