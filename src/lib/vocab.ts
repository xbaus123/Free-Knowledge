// The learner's saved words for a course, and finding them in lesson text.
import { useCallback, useEffect, useMemo, useState } from "react";
import * as engine from "./engine";

export const MAX_TERM = 100;
export const MAX_DEFINITION = 5000;

/** Terms differing only in case or spacing are the same word (as in the engine). */
export const termKey = (term: string) => term.trim().split(/\s+/).join(" ").toLowerCase();

export interface Vocab {
  /** Alphabetical. Empty until loaded. */
  entries: engine.VocabEntry[];
  loading: boolean;
  loadError?: string;
  /** These reject with a message for the learner. */
  add: (term: string, definition: string) => Promise<void>;
  update: (id: number, term: string, definition: string) => Promise<void>;
  remove: (id: number) => Promise<void>;
}

export function useVocab(courseId: string): Vocab {
  const [state, setState] = useState<{ courseId: string; entries?: engine.VocabEntry[]; error?: string }>({ courseId });
  useEffect(() => {
    let stale = false;
    setState({ courseId });
    engine.vocab(courseId).then(
      (entries) => !stale && setState({ courseId, entries }),
      (e) => !stale && setState({ courseId, error: e instanceof Error ? e.message : String(e) }),
    );
    return () => {
      stale = true;
    };
  }, [courseId]);

  // Apply a change to the list, unless another course's has replaced it.
  const change = useCallback(
    (f: (entries: engine.VocabEntry[]) => engine.VocabEntry[]) =>
      setState((s) =>
        s.courseId === courseId ? { courseId, entries: f(s.entries ?? []).sort((a, b) => termKey(a.term).localeCompare(termKey(b.term))) } : s,
      ),
    [courseId],
  );

  return useMemo(
    () => ({
      entries: (state.courseId === courseId && state.entries) || [],
      loading: !state.entries && !state.error,
      loadError: state.error,
      add: async (term, definition) => {
        const e = await engine.addVocab(courseId, term, definition);
        change((all) => [...all, e]);
      },
      update: async (id, term, definition) => {
        const e = await engine.updateVocab(courseId, id, term, definition);
        change((all) => all.map((old) => (old.id === id ? e : old)));
      },
      remove: async (id) => {
        await engine.deleteVocab(courseId, id);
        change((all) => all.filter((e) => e.id !== id));
      },
    }),
    [state, courseId, change],
  );
}

// --- finding words in text ---

const WORD = /[\p{L}\p{N}_]/u;

export interface VocabMatch {
  start: number;
  end: number;
  id: number;
}

/** Finds whole-word, case-insensitive uses of the entries, longest term first. */
export function vocabMatcher(entries: engine.VocabEntry[]): ((text: string) => VocabMatch[]) | undefined {
  if (!entries.length) return undefined;
  const ids = new Map(entries.map((e) => [termKey(e.term), e.id]));
  const terms = [...ids.keys()]
    .sort((a, b) => b.length - a.length)
    .map((t) => t.replace(/[.*+?^${}()|[\]\\/]/g, "\\$&").replace(/ /g, "\\s+")); // a phrase may wrap over lines
  // (?:e?s)?: simple plurals. The lookahead, and the check before the match
  // (lookbehind needs a newer WebKit), keep "port" out of "transport".
  const pattern = new RegExp(`(${terms.join("|")})(?:e?s)?(?![\\p{L}\\p{N}_])`, "giu");
  return (text) => {
    const found: VocabMatch[] = [];
    pattern.lastIndex = 0;
    for (let m = pattern.exec(text); m; m = pattern.exec(text)) {
      const id = ids.get(termKey(m[1]));
      if (id === undefined || (m.index > 0 && WORD.test(text[m.index - 1]))) {
        pattern.lastIndex = m.index + 1; // inside a longer word: look again from the next character
        continue;
      }
      found.push({ start: m.index, end: m.index + m[0].length, id });
    }
    return found;
  };
}

// The parts of a hast tree this needs.
interface HastNode {
  type: string;
  tagName?: string;
  value?: string;
  properties?: Record<string, unknown>;
  children?: HastNode[];
}

/** Rehype plugin: wraps saved words so VocabLayer can open their definitions.
 *  Code blocks and links are left alone. */
export function rehypeVocab({ match }: { match: (text: string) => VocabMatch[] }) {
  const visit = (node: HastNode) => {
    if (!node.children || node.tagName === "pre" || node.tagName === "a") return;
    node.children = node.children.flatMap((child) => {
      if (child.type !== "text" || !child.value) {
        visit(child);
        return [child];
      }
      const text = child.value;
      const out: HastNode[] = [];
      let at = 0;
      for (const { start, end, id } of match(text)) {
        if (start > at) out.push({ type: "text", value: text.slice(at, start) });
        out.push({
          type: "element",
          tagName: "span",
          properties: { className: ["vocab-word"], dataVocab: String(id), role: "button", tabIndex: 0 },
          children: [{ type: "text", value: text.slice(start, end) }],
        });
        at = end;
      }
      if (!out.length) return [child];
      if (at < text.length) out.push({ type: "text", value: text.slice(at) });
      return out;
    });
  };
  return visit;
}
