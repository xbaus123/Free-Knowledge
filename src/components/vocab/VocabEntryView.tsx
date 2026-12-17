import { useState } from "react";
import type { VocabEntry } from "../../lib/engine";
import type { Vocab } from "../../lib/vocab";
import { VocabForm } from "./VocabForm";

interface Props {
  entry: VocabEntry;
  vocab: Vocab;
  onDirty?: () => void;
  /** Editing finished or was cancelled. */
  onEdited?: () => void;
}

/** A saved word and its definition, with Edit and Delete. */
export function VocabEntryView({ entry, vocab, onDirty, onEdited }: Props) {
  const [mode, setMode] = useState<"view" | "edit" | "delete">("view");
  const [error, setError] = useState<string>();

  const doneEditing = () => {
    setMode("view");
    onEdited?.();
  };

  if (mode === "edit") {
    return (
      <VocabForm
        initialTerm={entry.term}
        initialDefinition={entry.definition}
        onDirty={onDirty}
        onCancel={doneEditing}
        onSave={async (term, definition) => {
          await vocab.update(entry.id, term, definition);
          doneEditing();
        }}
      />
    );
  }

  const button = "rounded px-1.5 py-0.5 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100";
  return (
    <>
      <p className="font-medium text-zinc-100 wrap-anywhere">{entry.term}</p>
      <p className="mt-1 text-sm leading-relaxed whitespace-pre-wrap text-zinc-300 wrap-anywhere">{entry.definition}</p>
      <div className="mt-2 -ml-1.5 flex items-center gap-1 text-xs">
        {mode === "delete" ? (
          <>
            <span className="pl-1.5 text-zinc-400">Delete this word?</span>
            <button
              onClick={() => vocab.remove(entry.id).catch((e) => setError(e instanceof Error ? e.message : String(e)))}
              className="rounded px-1.5 py-0.5 text-red-400 hover:bg-zinc-800"
            >
              Delete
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
            <button onClick={() => setMode("delete")} className={button}>
              Delete
            </button>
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
