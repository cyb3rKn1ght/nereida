import prettier from "eslint-config-prettier";
import path from "node:path";
import js from "@eslint/js";
import svelte from "eslint-plugin-svelte";
import { defineConfig, includeIgnoreFile } from "eslint/config";
import globals from "globals";

const gitignorePath = path.resolve(import.meta.dirname, "../.gitignore");

export default defineConfig([
    {
        ignores: ["dist/**", "node_modules/**", "wailsjs/**"],
    },
    includeIgnoreFile(gitignorePath),
    js.configs.recommended,
    svelte.configs.recommended,
    prettier,
    svelte.configs.prettier,
    {
        languageOptions: { globals: { ...globals.browser, ...globals.node } },
    },

    {
        files: ["**/*.svelte", "**/*.svelte.js"],
        languageOptions: { parserOptions: {} },
    },

    {
        // Svelte 5 runes are compiler-provided globals. The plugin's .svelte /
        // .svelte.js globs don't match rune-using test modules
        // (*.svelte.test.js), so declare the runes here to satisfy no-undef.
        files: ["**/*.svelte.test.js"],
        languageOptions: {
            globals: {
                $state: "readonly",
                $derived: "readonly",
                $effect: "readonly",
                $props: "readonly",
                $bindable: "readonly",
                $inspect: "readonly",
                $host: "readonly",
            },
        },
    },

    {
        files: ["src/lib/LogViewer.svelte"],
        // The component escapes all log text before adding fixed <mark> tags.
        rules: { "svelte/no-at-html-tags": "off" },
    },

    {
        // Override or add rule settings here, such as:
        // 'svelte/button-has-type': 'error'
        rules: {},
    },
]);
