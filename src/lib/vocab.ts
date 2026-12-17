// A course's words (its own and the learner's), and finding them in lesson text.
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
  /** Editing one of the course's words saves the learner's own version, so
   *  the entry's id can change: resolves to the new one. */
  update: (entry: engine.VocabEntry, term: string, definition: string) => Promise<number>;
  /** Deleting the learner's version of a course word brings the course's back. */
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

  // Fetch the list again after a change, since the engine merges the
  // learner's words with the course's.
  const refresh = useCallback(async () => {
    const entries = await engine.vocab(courseId);
    setState((s) => (s.courseId === courseId ? { courseId, entries } : s)); // unless the course changed meanwhile
  }, [courseId]);

  return useMemo(
    () => ({
      entries: (state.courseId === courseId && state.entries) || [],
      loading: !state.entries && !state.error,
      loadError: state.error,
      add: async (term, definition) => {
        await engine.addVocab(courseId, term, definition);
        await refresh();
      },
      update: async ({ id }, term, definition) => {
        const e = id < 0 ? await engine.addVocab(courseId, term, definition, true) : await engine.updateVocab(courseId, id, term, definition);
        await refresh();
        return e.id;
      },
      remove: async (id) => {
        await engine.deleteVocab(courseId, id);
        await refresh();
      },
    }),
    [state, courseId, refresh],
  );
}

/** The entry that a word or phrase names, if there is one. */
export const findEntry = (entries: engine.VocabEntry[], text: string) => {
  const key = termKey(text);
  return entries.find((e) => [e.term, ...(e.aliases ?? []), ...(e.exact ?? [])].some((name) => termKey(name) === key));
};

// --- finding words in text ---

const WORD = /[\p{L}\p{N}_]/u;

export interface VocabMatch {
  start: number;
  end: number;
  id: number;
}

/** Finds whole-word uses of the entries, longest name first. Case is ignored
 *  except for an entry's `exact` names. */
export function vocabMatcher(entries: engine.VocabEntry[]): ((text: string) => VocabMatch[]) | undefined {
  if (!entries.length) return undefined;
  const ids = new Map<string, number>();
  const exact = new Map<string, string>(); // key → the only spelling that counts
  for (const e of entries) {
    for (const name of [e.term, ...(e.aliases ?? [])]) ids.set(termKey(name), e.id);
    for (const name of e.exact ?? []) {
      ids.set(termKey(name), e.id);
      exact.set(termKey(name), name);
    }
  }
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
      const key = termKey(m[1]);
      const id = ids.get(key);
      const wrongCase = exact.has(key) && exact.get(key) !== m[1];
      if (id === undefined || wrongCase || (m.index > 0 && WORD.test(text[m.index - 1]))) {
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
