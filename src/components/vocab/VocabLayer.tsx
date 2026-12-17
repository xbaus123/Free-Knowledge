import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import { findEntry, MAX_TERM, type Vocab } from "../../lib/vocab";
import { VocabEntryView } from "./VocabEntryView";
import { VocabForm } from "./VocabForm";

interface Props {
  /** The lesson text: saved words in it open, and selections can be added. */
  target: RefObject<HTMLElement | null>;
  vocab: Vocab;
  /** Off while a dialog covers the lesson. */
  enabled: boolean;
}

type Popup =
  | { kind: "offer"; rect: DOMRect; term: string; id?: number } // the button shown by a selection
  | { kind: "add"; rect: DOMRect; term: string }
  | { kind: "entry"; rect: DOMRect; id: number };

const WIDTH = 320;

/** The popups over a lesson's text: definitions, and adding a selected word. */
export function VocabLayer({ target, vocab, enabled }: Props) {
  const [popup, setPopup] = useState<Popup>();
  const popupRef = useRef<HTMLDivElement>(null);
  const dirty = useRef(false);
  const returnFocus = useRef<HTMLElement>(undefined);
  const entriesRef = useRef(vocab.entries);
  entriesRef.current = vocab.entries;

  const open = useCallback((p: Popup) => {
    dirty.current = false;
    setPopup(p);
  }, []);
  const close = useCallback(() => {
    dirty.current = false;
    if (popupRef.current?.contains(document.activeElement)) returnFocus.current?.focus({ preventScroll: true });
    returnFocus.current = undefined;
    setPopup(undefined);
  }, []);

  // Listening on the document covers the lesson's element changing with its layout.
  useEffect(() => {
    if (!enabled) {
      setPopup(undefined);
      return;
    }
    const wordAt = (t: EventTarget | null) => {
      const el = t instanceof Element ? t.closest<HTMLElement>("[data-vocab]") : null;
      return el && target.current?.contains(el) ? el : undefined;
    };
    const openWord = (el: HTMLElement) => {
      returnFocus.current = el;
      // The line clicked, for a phrase that wraps.
      open({ kind: "entry", id: Number(el.dataset.vocab), rect: el.getClientRects()[0] ?? el.getBoundingClientRect() });
    };
    const onPointerDown = (e: PointerEvent) => {
      if (!popupRef.current?.contains(e.target as Node) && !dirty.current) close();
    };
    const onClick = (e: MouseEvent) => {
      const el = wordAt(e.target);
      // Dragging to select text that ends on a word isn't a click on it.
      if (el && !dirty.current && window.getSelection()?.isCollapsed !== false) openWord(el);
    };
    const offerSelection = () => {
      if (dirty.current) return;
      const picked = selectedTerm(target.current);
      if (!picked) return;
      open({ kind: "offer", ...picked, id: findEntry(entriesRef.current, picked.term)?.id });
    };
    const onPointerUp = (e: PointerEvent) => {
      // The selection settles after pointerup.
      if (!popupRef.current?.contains(e.target as Node)) window.setTimeout(offerSelection);
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") return close();
      const el = wordAt(e.target);
      if (el && (e.key === "Enter" || e.key === " ") && !e.metaKey && !e.ctrlKey) {
        e.preventDefault();
        openWord(el);
      }
    };
    const onKeyUp = (e: KeyboardEvent) => {
      if (e.shiftKey && e.key.startsWith("Arrow")) offerSelection();
    };
    // The popup is fixed to the screen, so it can't follow the text. One
    // being written in stays put.
    const onScroll = (e: Event) => {
      if (e.target === target.current && !dirty.current) close();
    };
    const onResize = () => !dirty.current && close();
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("click", onClick);
    document.addEventListener("pointerup", onPointerUp);
    document.addEventListener("keydown", onKeyDown);
    document.addEventListener("keyup", onKeyUp);
    document.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", onResize);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("click", onClick);
      document.removeEventListener("pointerup", onPointerUp);
      document.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("keyup", onKeyUp);
      document.removeEventListener("scroll", onScroll, true);
      window.removeEventListener("resize", onResize);
    };
  }, [enabled, target, open, close]);

  // Let keyboard users move on to Edit and Delete.
  const entryId = popup?.kind === "entry" ? popup.id : undefined;
  useEffect(() => {
    if (entryId !== undefined) popupRef.current?.focus({ preventScroll: true });
  }, [entryId]);

  if (!popup) return null;

  if (popup.kind === "offer") {
    const { rect, term, id } = popup;
    return (
      <div ref={popupRef} className="fixed z-30" style={place(rect, 150)}>
        <button
          // Keep the selection while clicking.
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => open(id === undefined ? { kind: "add", rect, term } : { kind: "entry", rect, id })}
          className="rounded-md border border-zinc-700 bg-zinc-900 px-2.5 py-1 text-xs font-medium text-indigo-200 shadow-lg hover:bg-zinc-800"
        >
          {id === undefined ? "+ Add to vocab" : "Show definition"}
        </button>
      </div>
    );
  }

  const entry = popup.kind === "entry" ? vocab.entries.find((e) => e.id === popup.id) : undefined;
  if (popup.kind === "entry" && !entry) return null; // just deleted
  return (
    <div
      ref={popupRef}
      role="dialog"
      aria-label={entry ? `Definition of ${entry.term}` : "Add to vocab"}
      tabIndex={-1}
      className="fixed z-30 max-h-[45vh] overflow-auto rounded-lg border border-zinc-700 bg-zinc-900 p-3 shadow-2xl outline-none"
      style={{ width: WIDTH, ...place(popup.rect, WIDTH) }}
    >
      {entry ? (
        <VocabEntryView
          key={entry.term}
          entry={entry}
          vocab={vocab}
          onDirty={() => (dirty.current = true)}
          onEdited={(id) => {
            dirty.current = false;
            setPopup({ kind: "entry", rect: popup.rect, id });
          }}
        />
      ) : (
        popup.kind === "add" && (
          <VocabForm
            initialTerm={popup.term}
            onDirty={() => (dirty.current = true)}
            onCancel={close}
            onSave={async (term, definition) => {
              await vocab.add(term, definition);
              window.getSelection()?.removeAllRanges();
              close();
            }}
          />
        )
      )}
    </div>
  );
}

/** Below the text, or above it in the lower half of the window. */
function place(rect: DOMRect, width: number): React.CSSProperties {
  const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8));
  return rect.bottom > window.innerHeight / 2 ? { left, bottom: window.innerHeight - rect.top + 6 } : { left, top: rect.bottom + 6 };
}

/** The word or phrase selected in root, if it could be a vocab word. */
function selectedTerm(root: HTMLElement | null): { term: string; rect: DOMRect } | undefined {
  const sel = window.getSelection();
  if (!root || !sel?.rangeCount || sel.isCollapsed) return;
  const range = sel.getRangeAt(0);
  const within = range.commonAncestorContainer;
  const el = within instanceof Element ? within : within.parentElement;
  if (!el || !root.contains(el) || el.closest("pre")) return; // words in code blocks aren't marked
  const text = sel.toString().trim();
  if (text.includes("\n")) return; // more than one paragraph
  const term = text
    .replace(/\s+/g, " ")
    .replace(/^[\s"'“”‘’([,;:]+|[\s"'“”‘’)\],.;:!?]+$/g, "");
  if (!/[\p{L}\p{N}]/u.test(term) || term.length > MAX_TERM) return;
  return { term, rect: range.getBoundingClientRect() };
}
