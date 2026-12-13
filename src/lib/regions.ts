// Click questions: text or code with clickable parts. Authors wrap each part
// in «…»; text without marks is clickable line by line. The engine grades
// against the same numbering (sidecar-go/internal/course/click.go), so keep
// the two in step.
import { common, createLowlight } from "lowlight";
import { asm } from "./asm";

export const OPEN = "«";
export const CLOSE = "»";

export interface Region {
  /** Position in the text shown (marks removed). */
  start: number;
  end: number;
  /** Position of the part in the author's text (marks included). */
  rawStart: number;
  /** Blank lines are numbered but can't be clicked. */
  clickable: boolean;
}

export interface ClickContent {
  /** The text to show, without marks. */
  text: string;
  regions: Region[];
  /** No marks: every line is a part. */
  byLine: boolean;
  /** What's wrong with the marks, if anything. */
  problem?: string;
}

export function parseClickContent(content: string): ClickContent {
  const regions: Region[] = [];
  if (!/[«»]/.test(content)) {
    const text = content.replace(/\n+$/, "");
    let start = 0;
    for (const line of text.split("\n")) {
      regions.push({ start, end: start + line.length, rawStart: start, clickable: line.trim() !== "" });
      start += line.length + 1;
    }
    const problem = regions.filter((r) => r.clickable).length < 2 ? "Add at least two lines, or mark parts of one." : undefined;
    return { text, regions, byLine: true, problem };
  }
  let text = "";
  let open: { start: number; rawStart: number } | undefined;
  let problem: string | undefined;
  for (let i = 0; i < content.length; i++) {
    const ch = content[i];
    if (ch === OPEN) {
      if (open) problem ??= "There's a « inside another marked part.";
      open = { start: text.length, rawStart: i };
    } else if (ch === CLOSE) {
      if (!open) problem ??= "There's a » without a « before it.";
      else {
        if (text.slice(open.start).trim() === "") problem ??= "There's an empty marked part.";
        regions.push({ ...open, end: text.length, clickable: true });
      }
      open = undefined;
    } else text += ch;
  }
  if (open) problem ??= "There's a « without a » after it.";
  if (regions.length < 2) problem ??= "Mark at least two parts, so there's a choice to make.";
  return { text, regions, byLine: false, problem };
}

/**
 * Where the correct parts are after the author edits the text: each part
 * keeps its mark if its start survived the edit, whatever its new number.
 */
export function remapParts(before: string, after: string, parts: number[]): number[] {
  const a = parseClickContent(before);
  const b = parseClickContent(after);
  if (a.byLine !== b.byLine) return []; // the numbering means something else now
  const max = Math.min(before.length, after.length);
  let prefix = 0;
  while (prefix < max && before[prefix] === after[prefix]) prefix++;
  let suffix = 0;
  while (suffix < max - prefix && before[before.length - 1 - suffix] === after[after.length - 1 - suffix]) suffix++;
  const find = (rawStart: number) => b.regions.findIndex((r) => r.clickable && r.rawStart === rawStart);
  const moved = parts.map((p) => {
    const start = a.regions[p]?.rawStart;
    if (start === undefined) return -1;
    const shifted = start >= before.length - suffix ? find(start + after.length - before.length) : -1;
    return shifted >= 0 ? shifted : start <= prefix ? find(start) : -1;
  });
  return [...new Set(moved)].filter((i) => i >= 0).sort((x, y) => x - y);
}

export interface Token {
  text: string;
  className?: string;
}

const lowlight = createLowlight({ ...common, asm });

/** Languages the Studio offers for highlighting. Others in config.json work too, if highlight.js knows them. */
export const CLICK_LANGUAGES: { id: string; label: string }[] = [
  { id: "", label: "Plain text" },
  { id: "asm", label: "Assembly" },
  { id: "bash", label: "Bash" },
  { id: "c", label: "C" },
  { id: "go", label: "Go" },
  { id: "javascript", label: "JavaScript" },
  { id: "json", label: "JSON" },
  { id: "python", label: "Python" },
  { id: "rust", label: "Rust" },
  { id: "sql", label: "SQL" },
  { id: "yaml", label: "YAML" },
];

/** Splits text into highlighted tokens (one plain token for an unknown language). */
export function tokenize(text: string, language?: string): Token[] {
  const lang = language === "assembly" ? "asm" : language;
  if (!lang || !lowlight.registered(lang)) return [{ text }];
  const out: Token[] = [];
  type Node = { type: string; value?: string; children?: unknown[]; properties?: { className?: unknown } };
  const walk = (node: Node, className?: string) => {
    if (node.type === "text") {
      out.push({ text: node.value ?? "", className });
      return;
    }
    const own = node.properties?.className;
    const next = Array.isArray(own) ? own.join(" ") : className;
    for (const child of node.children ?? []) walk(child as Node, next);
  };
  walk(lowlight.highlight(lang, text) as Node);
  return out;
}

/** The tokens covering text[start, end). */
export function sliceTokens(tokens: Token[], start: number, end: number): Token[] {
  const out: Token[] = [];
  let at = 0;
  for (const t of tokens) {
    const from = Math.max(start - at, 0);
    const to = Math.min(end - at, t.text.length);
    if (from < to) out.push({ ...t, text: t.text.slice(from, to) });
    at += t.text.length;
    if (at >= end) break;
  }
  return out;
}
