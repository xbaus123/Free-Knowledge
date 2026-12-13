// Bundles Monaco locally (no CDN) so the editor works offline. Only the editor
// core and syntax highlighting for the languages we teach are included.
import { loader } from "@monaco-editor/react";
import * as monaco from "monaco-esm/editor/editor.api";
import EditorWorker from "monaco-editor/editor/editor.worker?worker";
import "./monaco-features";
import { X86_REGISTERS } from "./asm";
import { cHint, goHint, javascriptHint, rustHint } from "./brace-hints";
import type { Hint } from "./hints";
import { pythonHint } from "./python-hints";
import "monaco-esm/languages/definitions/python/register";
import "monaco-esm/languages/definitions/javascript/register";
import "monaco-esm/languages/definitions/go/register";
import "monaco-esm/languages/definitions/cpp/register"; // registers "c" too
import "monaco-esm/languages/definitions/rust/register";
import "monaco-esm/languages/definitions/markdown/register"; // Creator Studio
// Other files a full-stack lesson might include beside its code.
import "monaco-esm/languages/definitions/html/register";
import "monaco-esm/languages/definitions/css/register";
import "monaco-esm/languages/definitions/typescript/register";
import "monaco-esm/languages/definitions/sql/register";
import "monaco-esm/languages/definitions/yaml/register";
import "monaco-esm/languages/definitions/shell/register";
// Docker lessons: Dockerfiles, and .env files beside a Compose file.
import "monaco-esm/languages/definitions/dockerfile/register";
import "monaco-esm/languages/definitions/ini/register";

self.MonacoEnvironment = { getWorker: () => new EditorWorker() };

loader.config({ monaco });

// Shows a function's parameters while you type a call to it.
const HINTS: Record<string, (code: string, offset: number) => Hint | undefined> = {
  python: pythonHint,
  javascript: javascriptHint,
  typescript: javascriptHint,
  go: goHint,
  c: cHint,
  rust: rustHint,
};
for (const [language, findHint] of Object.entries(HINTS)) {
  monaco.languages.registerSignatureHelpProvider(language, {
    signatureHelpTriggerCharacters: ["(", ","],
    signatureHelpRetriggerCharacters: [")", "="],
    provideSignatureHelp(model, position, _token, context) {
      const hint = findHint(model.getValue(), model.getOffsetAt(position));
      if (!hint) return null;
      const active = hint.signatures.map(hint.activeParameter);
      const signatures = hint.signatures.map((s, i) => {
        let label = `${s.name}(`;
        const parameters = s.params.map((p, j) => {
          if (j) label += ", ";
          const start = label.length;
          label += p;
          return { label: [start, label.length] as [number, number] };
        });
        label += `)${s.returns}`;
        return { label, parameters, documentation: s.doc, activeParameter: active[i] };
      });
      // Keep the overload the reader picked with the arrows while it still fits.
      const previous = context.activeSignatureHelp?.activeSignature ?? 0;
      const fits = active[previous] >= 0 ? previous : active.findIndex((a) => a >= 0);
      const activeSignature = Math.max(0, fits);
      return {
        value: { signatures, activeSignature, activeParameter: active[activeSignature] },
        dispose() {},
      };
    },
  });
}

// Monaco ships no assembly language, so a small one for GNU as x86-64 in
// Intel syntax (the Assembly course), matching lesson code blocks (asm.ts).
monaco.languages.register({ id: "asm", extensions: [".s", ".S", ".asm"] });
monaco.languages.setLanguageConfiguration("asm", {
  comments: { lineComment: "#", blockComment: ["/*", "*/"] },
  brackets: [["[", "]"]],
});
monaco.languages.setMonarchTokensProvider("asm", {
  ignoreCase: true,
  registers: X86_REGISTERS,
  tokenizer: {
    root: [
      [/#.*$/, "comment"],
      [/\/\/.*$/, "comment"],
      [/\/\*/, "comment", "@comment"],
      [/^\s*[A-Za-z_.$][\w.$]*:/, "type.identifier"],
      [/\.[A-Za-z_]\w*/, "keyword"],
      [/@registers/, "variable.predefined"],
      [/\b(?:byte|word|dword|qword)\s+ptr\b/, "keyword"],
      [/\b(?:0x[0-9a-f]+|0b[01]+|\d+)\b/, "number"],
      [/"(?:[^"\\]|\\.)*"/, "string"],
      [/'(?:[^'\\]|\\.)'/, "string"],
      [/[A-Za-z_][\w.$]*/, "identifier"],
    ],
    comment: [
      [/\*\//, "comment", "@pop"],
      [/./, "comment"],
    ],
  },
});

// .dockerignore and .gitignore: one pattern per line, # comments.
monaco.languages.register({ id: "ignore" });
monaco.languages.setLanguageConfiguration("ignore", { comments: { lineComment: "#" } });
monaco.languages.setMonarchTokensProvider("ignore", {
  tokenizer: {
    root: [
      [/^\s*#.*$/, "comment"],
      [/^!/, "keyword"],
      [/\*\*?|\?/, "operator"],
    ],
  },
});

monaco.editor.defineTheme("freeknowledge", {
  base: "vs-dark",
  inherit: true,
  rules: [],
  colors: { "editor.background": "#0b0b0e", "editor.lineHighlightBackground": "#18181b" },
});

const EXTENSION_LANGUAGES: Record<string, string> = {
  py: "python",
  js: "javascript",
  mjs: "javascript",
  go: "go",
  c: "c",
  h: "c",
  rs: "rust",
  md: "markdown",
  html: "html",
  htm: "html",
  css: "css",
  ts: "typescript",
  tsx: "typescript",
  json: "javascript",
  sql: "sql",
  yaml: "yaml",
  yml: "yaml",
  sh: "shell",
  s: "asm",
  asm: "asm",
  dockerfile: "dockerfile",
  env: "ini",
  ini: "ini",
  toml: "ini",
};

/** Picks an editor language from a file name ("plaintext" if unknown). */
export function languageForPath(path: string): string {
  const base = (path.split("/").pop() ?? "").toLowerCase();
  // Dockerfile, Dockerfile.dev, app.Dockerfile
  if (base === "dockerfile" || base.startsWith("dockerfile.") || base.endsWith(".dockerfile") || base === "containerfile") return "dockerfile";
  if (base === ".dockerignore" || base === ".gitignore") return "ignore";
  if (base === ".env" || base.startsWith(".env.")) return "ini";
  return EXTENSION_LANGUAGES[base.split(".").pop() ?? ""] ?? "plaintext";
}

/** Maps engine language ids to Monaco language ids. */
export const monacoLanguage = (id: string) => ({ javascript: "javascript", c: "c", assembly: "asm" })[id] ?? id;
