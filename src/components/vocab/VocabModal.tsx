import { useEffect, useState } from "react";
import { termKey, useVocab, type Vocab } from "../../lib/vocab";
import { VocabEntryView } from "./VocabEntryView";
import { VocabForm } from "./VocabForm";

interface Props {
  courseTitle?: string;
  vocab: Vocab;
  onClose: () => void;
}

/** A course's whole vocab list: search, add, edit, and delete. */
export function VocabModal({ courseTitle, vocab, onClose }: Props) {
  const [query, setQuery] = useState("");
  const [adding, setAdding] = useState(false);
  const { entries, loading, loadError } = vocab;

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const needle = termKey(query);
  // Words that match come before definitions that mention the search.
  const inTerm = entries.filter((e) => [e.term, ...(e.aliases ?? []), ...(e.exact ?? [])].some((name) => termKey(name).includes(needle)));
  const shown = [...inTerm, ...entries.filter((e) => !inTerm.includes(e) && termKey(e.definition).includes(needle))];

  return (
    <>
      <div className="fixed inset-0 z-40 bg-black/40" onClick={onClose} />
      <aside
        role="dialog"
        aria-label="Vocab"
        className="fixed top-0 right-0 z-50 flex h-full w-full max-w-md flex-col border-l border-zinc-800 bg-zinc-950 shadow-2xl"
      >
        <header className="flex h-11 shrink-0 items-center gap-2 border-b border-zinc-800 px-3 text-sm">
          <span className="font-medium">Vocab</span>
          <span className="truncate text-xs text-zinc-500">{courseTitle}</span>
          <div className="ml-auto flex shrink-0 items-center gap-2">
            <button
              onClick={() => setAdding(true)}
              disabled={adding || loading || !!loadError}
              className="rounded bg-indigo-600 px-3 py-1 text-xs font-medium hover:bg-indigo-500 disabled:opacity-40"
            >
              + Add word
            </button>
            <button onClick={onClose} aria-label="Close vocab" title="Close (Esc)" className="rounded px-2 py-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100">
              ✕
            </button>
          </div>
        </header>
        {adding && (
          <div className="shrink-0 border-b border-zinc-800 p-3">
            <VocabForm
              onCancel={() => setAdding(false)}
              onSave={async (term, definition) => {
                await vocab.add(term, definition);
                setAdding(false);
              }}
            />
          </div>
        )}
        {entries.length > 0 && (
          <div className="shrink-0 border-b border-zinc-800 p-3">
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={`Search ${entries.length} word${entries.length === 1 ? "" : "s"}`}
              aria-label="Search vocab"
              spellCheck={false}
              className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-sm placeholder:text-zinc-500 focus:border-indigo-500 focus:outline-none"
            />
          </div>
        )}
        <div className="min-h-0 flex-1 overflow-auto">
          {loadError ? (
            <p className="p-4 text-sm text-red-400">Couldn't load your vocab: {loadError}</p>
          ) : loading ? (
            <p className="p-4 text-sm text-zinc-500">Loading…</p>
          ) : entries.length === 0 ? (
            !adding && (
              <p className="p-4 text-sm text-zinc-400">
                No words yet. Select a word in a lesson and choose “Add to vocab”, or add one here. Then click it in any of this course's lessons to see its
                definition.
              </p>
            )
          ) : shown.length === 0 ? (
            <p className="p-4 text-sm text-zinc-500">No matches.</p>
          ) : (
            <ul className="divide-y divide-zinc-800">
              {shown.map((e) => (
                <li key={e.term} className="p-3">
                  <VocabEntryView entry={e} vocab={vocab} />
                </li>
              ))}
            </ul>
          )}
        </div>
      </aside>
    </>
  );
}

/** VocabModal for a course whose words aren't loaded yet. */
export function CourseVocabModal({ courseId, ...props }: { courseId: string; courseTitle?: string; onClose: () => void }) {
  return <VocabModal vocab={useVocab(courseId)} {...props} />;
}
