import { useState } from "react";
import { MAX_DEFINITION, MAX_TERM } from "../../lib/vocab";

interface Props {
  initialTerm?: string;
  /** Only the definition can be changed. */
  termLocked?: boolean;
  initialDefinition?: string;
  onSave: (term: string, definition: string) => Promise<void>;
  onCancel: () => void;
  /** Called as the learner types, so a half-written definition isn't thrown away. */
  onDirty?: () => void;
}

export function VocabForm({ initialTerm = "", termLocked, initialDefinition = "", onSave, onCancel, onDirty }: Props) {
  const [term, setTerm] = useState(initialTerm);
  const [definition, setDefinition] = useState(initialDefinition);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string>();
  const ready = !!term.trim() && !!definition.trim() && !saving;

  const save = async () => {
    if (!ready) return;
    setSaving(true);
    setError(undefined);
    try {
      await onSave(term, definition); // the parent closes the form
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setSaving(false);
    }
  };

  const field = "w-full rounded border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-indigo-500 focus:outline-none";
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
      onKeyDown={(e) => {
        // Also stops ⌘Enter from running the lesson's tests.
        if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
          e.preventDefault();
          void save();
        }
      }}
      className="space-y-2"
    >
      {termLocked ? (
        <p className="font-medium text-zinc-100 wrap-anywhere">{term}</p>
      ) : (
        <input
          autoFocus={!initialTerm}
          value={term}
          maxLength={MAX_TERM}
          onChange={(e) => {
            setTerm(e.target.value);
            onDirty?.();
          }}
          placeholder="Word or phrase"
          aria-label="Word or phrase"
          className={field}
        />
      )}
      <textarea
        autoFocus={!!initialTerm}
        value={definition}
        maxLength={MAX_DEFINITION}
        rows={4}
        onChange={(e) => {
          setDefinition(e.target.value);
          onDirty?.();
        }}
        placeholder="What it means in this course"
        aria-label="Definition"
        className={`${field} resize-y`}
      />
      {error && (
        <p role="alert" className="text-xs text-red-400">
          {error}
        </p>
      )}
      <div className="flex justify-end gap-2 text-xs">
        <button type="button" onClick={onCancel} className="rounded px-2 py-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100">
          Cancel
        </button>
        <button type="submit" disabled={!ready} title="⌘ Enter" className="rounded bg-indigo-600 px-3 py-1 font-medium text-zinc-100 hover:bg-indigo-500 disabled:opacity-40">
          {saving ? "Saving…" : "Save"}
        </button>
      </div>
    </form>
  );
}
