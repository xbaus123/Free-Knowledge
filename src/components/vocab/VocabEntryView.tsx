import { useState } from "react";
import type { VocabEntry } from "../../lib/engine";
import type { Vocab } from "../../lib/vocab";
import { VocabForm } from "./VocabForm";

interface Props {
  entry: VocabEntry;
  vocab: Vocab;
  onDirty?: () => void;
  /** Editing finished or was cancelled. The id differs if a course word was edited. */
  onEdited?: (id: number) => void;
}

/** A word and its definition, with Edit and (for the learner's own) Delete. */
export function VocabEntryView({ entry, vocab, onDirty, onEdited }: Props) {
  const [mode, setMode] = useState<"view" | "edit" | "delete">("view");
  const [error, setError] = useState<string>();

  const ownVersion = !!entry.fromCourse && entry.id > 0;

  const doneEditing = (id: number) => {
    setMode("view");
    onEdited?.(id);
  };

  if (mode === "edit") {
    return (
      <VocabForm
        initialTerm={entry.term}
        termLocked={entry.fromCourse}
        initialDefinition={entry.definition}
        onDirty={onDirty}
        onCancel={() => doneEditing(entry.id)}
        onSave={async (term, definition) => {
          doneEditing(await vocab.update(entry, term, definition));
        }}
      />
    );
  }

  const aliases = [...(entry.aliases ?? []), ...(entry.exact ?? [])].filter((a) => a !== entry.term);
  const button = "rounded px-1.5 py-0.5 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100";
  return (
    <>
      <p className="font-medium text-zinc-100 wrap-anywhere">
        {entry.term}
        {aliases.length > 0 && <span className="font-normal text-zinc-400"> ({aliases.join(", ")})</span>}
      </p>
      <p className="mt-1 text-sm leading-relaxed whitespace-pre-wrap text-zinc-300 wrap-anywhere">{entry.definition}</p>
      <div className="mt-2 -ml-1.5 flex items-center gap-1 text-xs">
        {mode === "delete" ? (
          <>
            <span className="pl-1.5 text-zinc-400">{ownVersion ? "Go back to the course's definition?" : "Delete this word?"}</span>
            <button
              onClick={() =>
                vocab.remove(entry.id).then(
                  () => setMode("view"), // a course word stays in the list
                  (e) => setError(e instanceof Error ? e.message : String(e)),
                )
              }
              className="rounded px-1.5 py-0.5 text-red-400 hover:bg-zinc-800"
            >
              {ownVersion ? "Discard mine" : "Delete"}
            </button>
            <button onClick={() => setMode("view")} className={button}>
              Keep
            </button>
          </>
        ) : (
          <>
            <button onClick={() => setMode("edit")} className={button}>
              Edit
            </button>
            {entry.id > 0 && (
              <button onClick={() => setMode("delete")} className={button}>
                {ownVersion ? "Use the course's" : "Delete"}
              </button>
            )}
          </>
        )}
      </div>
      {error && (
        <p role="alert" className="mt-1 text-xs text-red-400">
          {error}
        </p>
      )}
    </>
  );
}
