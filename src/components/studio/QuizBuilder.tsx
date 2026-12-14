import { useRef } from "react";
import { CLICK_LANGUAGES, CLOSE, OPEN, parseClickContent, remapParts } from "../../lib/regions";
import type { Diagram } from "../../lib/engine";
import type { QuestionSource, QuestionType } from "../../lib/studio";
import { ClickableText } from "../quiz/ClickableText";
import { NetworkDiagram } from "../quiz/NetworkDiagram";
import { DiagramEditor, SceneEditor } from "./DiagramEditor";
import { inputClass } from "./StudioHome";

interface Props {
  questions: QuestionSource[];
  diagram?: Diagram;
  onChange: (questions: QuestionSource[]) => void;
  /** Changes the map, along with any questions that refer to it. */
  onDiagramChange: (patch: { diagram: Diagram | undefined; questions?: QuestionSource[] }) => void;
}

const LETTERS = "ABCDEFGHIJ";
const MAX_OPTIONS = 10;
const MAX_ACCEPTED = 10;
const TRUE_FALSE = ["True", "False"];

const TYPES: { id: QuestionType; label: string }[] = [
  { id: "choice", label: "Multiple choice" },
  { id: "true_false", label: "True / false" },
  { id: "written", label: "Written answer" },
  { id: "click", label: "Click the part" },
];

const typeOf = (q: QuestionSource): QuestionType => q.type ?? "choice";

/** What changes when a question switches type. Choice options are kept where they still make sense. */
function retype(q: QuestionSource, type: QuestionType): Partial<QuestionSource> {
  switch (type) {
    case "true_false":
      return {
        type,
        options: TRUE_FALSE,
        correctIndex: q.correctIndex === 1 ? 1 : 0,
      };
    case "written":
      return {
        type,
        acceptedAnswers: q.acceptedAnswers?.length ? q.acceptedAnswers : [""],
      };
    case "click":
      return { type, content: q.content ?? "", correctParts: q.correctParts ?? [] };
    default: {
      const options = q.options.length < 2 ? ["", ""] : q.options;
      return {
        type,
        options,
        correctIndex: Math.min(q.correctIndex, options.length - 1),
      };
    }
  }
}

/** Edits quiz questions: prompt, options, which one is correct, and the explanation. */
export function QuizBuilder({ questions, diagram, onChange, onDiagramChange }: Props) {
  const set = (i: number, patch: Partial<QuestionSource>) => onChange(questions.map((q, j) => (j === i ? { ...q, ...patch } : q)));
  const remove = (i: number) => onChange(questions.filter((_, j) => j !== i));
  const move = (i: number, delta: number) => {
    const next = [...questions];
    [next[i], next[i + delta]] = [next[i + delta], next[i]];
    onChange(next);
  };
  const add = (type: QuestionType = "choice") =>
    onChange([
      ...questions,
      type === "true_false"
        ? {
            type,
            prompt: "",
            options: TRUE_FALSE,
            correctIndex: 0,
            explanation: "",
          }
        : type === "written"
          ? {
              type,
              prompt: "",
              options: [],
              correctIndex: 0,
              acceptedAnswers: [""],
              explanation: "",
            }
          : type === "click"
            ? { type, prompt: "", options: [], correctIndex: 0, content: "", correctParts: [], explanation: "" }
            : {
              type,
              prompt: "",
              options: ["", ""],
              correctIndex: 0,
              explanation: "",
            },
    ]);

  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto max-w-3xl space-y-4 p-6">
        <p className="text-xs text-zinc-500">
          Pick a type for each question. For multiple choice and true/false, select the correct answer; for written answers, list every answer that
          should count (case and extra spaces are ignored); to have learners click parts of some text or code, paste it in and mark the parts. Learners see whether each answer is right, and the explanation appears only after they get
          it right.
        </p>
        <DiagramEditor diagram={diagram} questions={questions} onChange={onDiagramChange} />
        {questions.map((q, i) => (
          <section key={i} className="rounded-lg border border-zinc-800 bg-zinc-900/40 p-4">
            <div className="mb-3 flex items-center gap-2">
              <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">
                {diagram ? "Step" : "Question"} {i + 1}
              </span>
              <span className="ml-auto flex gap-1">
                <SmallButton label="Move up" disabled={i === 0} onClick={() => move(i, -1)}>
                  ↑
                </SmallButton>
                <SmallButton label="Move down" disabled={i === questions.length - 1} onClick={() => move(i, 1)}>
                  ↓
                </SmallButton>
                <SmallButton label="Delete question" disabled={questions.length === 1} onClick={() => remove(i)} danger>
                  Delete
                </SmallButton>
              </span>
            </div>

            {diagram && <SceneEditor diagram={diagram} questions={questions} index={i} onChange={(scene) => set(i, { scene })} />}

            <div role="radiogroup" aria-label={`Question ${i + 1} type`} className="mb-3 inline-flex rounded-md border border-zinc-800 p-0.5">
              {TYPES.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  role="radio"
                  aria-checked={typeOf(q) === t.id}
                  onClick={() => typeOf(q) !== t.id && set(i, retype(q, t.id))}
                  className={`rounded px-2.5 py-1 text-xs ${typeOf(q) === t.id ? "bg-zinc-800 text-zinc-100" : "text-zinc-400 hover:text-zinc-200"}`}
                >
                  {t.label}
                </button>
              ))}
            </div>

            <label className="mb-3 block">
              <span className="mb-1 block text-xs text-zinc-400">{typeOf(q) === "true_false" ? "Statement" : "Question"}</span>
              <textarea
                value={q.prompt}
                onChange={(e) => set(i, { prompt: e.target.value })}
                rows={2}
                placeholder={
                  questions.length === 1
                    ? "Leave empty if the question is in the intro text"
                    : typeOf(q) === "true_false"
                      ? "A statement that is either true or false"
                      : "What do you want to ask?"
                }
                className={`${inputClass} resize-y`}
              />
            </label>

            {typeOf(q) === "true_false" ? (
              <>
                <span className="mb-1 block text-xs text-zinc-400">Correct answer</span>
                <div className="flex gap-2">
                  {TRUE_FALSE.map((label, oi) => (
                    <label
                      key={label}
                      className={`flex cursor-pointer items-center gap-2 rounded border px-3 py-1.5 text-sm ${
                        q.correctIndex === oi ? "border-emerald-700 text-zinc-100" : "border-zinc-800 text-zinc-400 hover:border-zinc-600"
                      }`}
                    >
                      <input
                        type="radio"
                        name={`correct-${i}`}
                        checked={q.correctIndex === oi}
                        onChange={() => set(i, { correctIndex: oi })}
                        className="h-4 w-4 accent-emerald-500"
                      />
                      {q.options[oi] || label}
                    </label>
                  ))}
                </div>
              </>
            ) : typeOf(q) === "written" ? (
              <AcceptedAnswers answers={q.acceptedAnswers ?? [""]} onChange={(acceptedAnswers) => set(i, { acceptedAnswers })} />
            ) : typeOf(q) === "click" ? (
              <ClickEditor question={q} diagram={diagram} onChange={(patch) => set(i, patch)} />
            ) : (
              <>
                <span className="mb-1 block text-xs text-zinc-400">Options</span>
                <div className="space-y-1.5">
                  {q.options.map((option, oi) => (
                    <div key={oi} className="flex items-center gap-2">
                      <input
                        type="radio"
                        name={`correct-${i}`}
                        checked={q.correctIndex === oi}
                        onChange={() => set(i, { correctIndex: oi })}
                        title="Mark as the correct answer"
                        aria-label={`Option ${LETTERS[oi]} is correct`}
                        className="h-4 w-4 shrink-0 accent-emerald-500"
                      />
                      <span className="w-4 text-xs text-zinc-500">{LETTERS[oi]}</span>
                      <input
                        value={option}
                        onChange={(e) =>
                          set(i, {
                            options: q.options.map((o, j) => (j === oi ? e.target.value : o)),
                          })
                        }
                        placeholder={`Option ${LETTERS[oi]}`}
                        className={`${inputClass} ${q.correctIndex === oi ? "border-emerald-700" : ""}`}
                      />
                      <SmallButton
                        label="Remove option"
                        disabled={q.options.length <= 2}
                        onClick={() => {
                          const options = q.options.filter((_, j) => j !== oi);
                          // Keep the same option marked correct when an earlier one is removed.
                          const correctIndex = q.correctIndex === oi ? 0 : q.correctIndex > oi ? q.correctIndex - 1 : q.correctIndex;
                          set(i, { options, correctIndex });
                        }}
                      >
                        ✕
                      </SmallButton>
                    </div>
                  ))}
                </div>
                {q.options.length < MAX_OPTIONS && (
                  <button
                    type="button"
                    onClick={() => set(i, { options: [...q.options, ""] })}
                    className="mt-2 rounded px-2 py-1 text-xs text-indigo-300 hover:bg-zinc-800"
                  >
                    + Add option
                  </button>
                )}
              </>
            )}

            <label className="mt-3 block">
              <span className="mb-1 block text-xs text-zinc-400">Explanation (optional, shown after a correct answer)</span>
              <textarea
                value={q.explanation}
                onChange={(e) => set(i, { explanation: e.target.value })}
                rows={2}
                placeholder="Why is this the right answer?"
                className={`${inputClass} resize-y`}
              />
            </label>
          </section>
        ))}
        <div className="flex overflow-hidden rounded-lg border border-dashed border-zinc-700 text-sm text-indigo-300">
          {TYPES.map((t) => (
            <button key={t.id} type="button" onClick={() => add(t.id)} className="flex-1 py-2.5 hover:bg-zinc-900">
              + {t.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

/** A click question's text, which parts of it are clickable, and which are right. */
function ClickEditor({ question: q, diagram, onChange }: { question: QuestionSource; diagram?: Diagram; onChange: (patch: Partial<QuestionSource>) => void }) {
  const input = useRef<HTMLTextAreaElement>(null);
  const content = q.content ?? "";
  const correct = q.correctParts ?? [];
  const parsed = parseClickContent(content);

  const setContent = (next: string) => onChange({ content: next, correctParts: remapParts(content, next, correct) });

  const markSelection = () => {
    const el = input.current;
    if (!el) return;
    let { selectionStart: start, selectionEnd: end } = el;
    while (start < end && /\s/.test(content[start])) start++;
    while (end > start && /\s/.test(content[end - 1])) end--;
    el.focus();
    if (start === end) return;
    const inner = content.slice(start, end).replace(/[«»]/g, "");
    setContent(content.slice(0, start) + OPEN + inner + CLOSE + content.slice(end));
  };

  const toggle = (part: number) => {
    const next = !q.multiple ? [part] : correct.includes(part) ? correct.filter((p) => p !== part) : [...correct, part].sort((a, b) => a - b);
    onChange({ correctParts: next });
  };

  const toneOf = (part: number) => (correct.includes(part) ? "right" : undefined);

  const multipleToggle = (
    <label className="flex w-fit cursor-pointer items-center gap-2 text-sm text-zinc-300">
      <input
        type="checkbox"
        checked={!!q.multiple}
        onChange={(e) => onChange({ multiple: e.target.checked || undefined, correctParts: e.target.checked ? correct : correct.slice(0, 1) })}
        className="h-4 w-4 accent-indigo-500"
      />
      Learners select every right part, not just one
    </label>
  );
  const mapToggle = diagram && (
    <label className="flex w-fit cursor-pointer items-center gap-2 text-sm text-zinc-300">
      <input
        type="checkbox"
        checked={!!q.onDiagram}
        onChange={(e) => onChange({ onDiagram: e.target.checked || undefined, correctParts: [] })}
        className="h-4 w-4 accent-indigo-500"
      />
      Learners click devices on the map, not text
    </label>
  );

  if (diagram && q.onDiagram) {
    return (
      <div className="space-y-3">
        {mapToggle}
        {multipleToggle}
        <span className="mb-1 block text-xs text-zinc-400">{q.multiple ? "Click every correct device" : "Click the correct device"}</span>
        <NetworkDiagram diagram={diagram} label="Correct devices" onPick={toggle} toneOf={toneOf} />
        {correct.length === 0 && <p className="text-xs text-amber-300">Pick {q.multiple ? "at least one" : "the"} correct device.</p>}
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {mapToggle}
      <div>
        <div className="mb-1 flex flex-wrap items-center gap-2">
          <span className="text-xs text-zinc-400">Text or code</span>
          <select
            value={q.language ?? ""}
            onChange={(e) => onChange({ language: e.target.value || undefined })}
            aria-label="Highlight as"
            className="rounded border border-zinc-800 bg-zinc-950 px-1.5 py-0.5 text-xs text-zinc-300"
          >
            {CLICK_LANGUAGES.map((l) => (
              <option key={l.id} value={l.id}>
                {l.label}
              </option>
            ))}
            {q.language && !CLICK_LANGUAGES.some((l) => l.id === q.language) && <option value={q.language}>{q.language}</option>}
          </select>
          <span className="ml-auto flex gap-1">
            <button type="button" onClick={markSelection} className="rounded px-2 py-1 text-xs text-indigo-300 hover:bg-zinc-800">
              Make selection clickable
            </button>
            {!parsed.byLine && (
              <button type="button" onClick={() => setContent(content.replace(/[«»]/g, ""))} className="rounded px-2 py-1 text-xs text-zinc-400 hover:bg-zinc-800">
                Clear marks
              </button>
            )}
          </span>
        </div>
        <textarea
          ref={input}
          value={content}
          onChange={(e) => setContent(e.target.value)}
          rows={Math.min(Math.max(content.split("\n").length + 1, 4), 16)}
          spellCheck={false}
          wrap="off"
          aria-label="Text or code to click on"
          placeholder="Paste the text or code learners will click on"
          className={`${inputClass} resize-y font-mono text-[13px]`}
        />
        <p className="mt-1 text-xs text-zinc-500">
          Every line is clickable unless you mark parts. To mark one, select it and press “Make selection clickable”, or type «marks» around it. Mark
          some wrong answers too.
        </p>
      </div>

      {multipleToggle}

      {content.trim() !== "" && (
        <div>
          <span className="mb-1 block text-xs text-zinc-400">{q.multiple ? "Click every correct part" : "Click the correct part"}</span>
          <ClickableText
            content={content}
            language={q.language}
            label="Correct parts"
            toneOf={toneOf}
            onToggle={toggle}
          />
          {(parsed.problem || correct.length === 0) && (
            <p className="mt-2 text-xs text-amber-300">{parsed.problem ?? (q.multiple ? "Pick at least one correct part." : "Pick the correct part.")}</p>
          )}
        </div>
      )}
    </div>
  );
}

/** The answers a written question accepts. */
function AcceptedAnswers({ answers, onChange }: { answers: string[]; onChange: (answers: string[]) => void }) {
  return (
    <>
      <span className="mb-1 block text-xs text-zinc-400">Accepted answers</span>
      <div className="space-y-1.5">
        {answers.map((answer, ai) => (
          <div key={ai} className="flex items-center gap-2">
            <input
              value={answer}
              onChange={(e) => onChange(answers.map((a, j) => (j === ai ? e.target.value : a)))}
              placeholder={ai === 0 ? "The right answer" : "Another way to write it"}
              aria-label={`Accepted answer ${ai + 1}`}
              className={`${inputClass} border-emerald-700`}
            />
            <SmallButton label="Remove accepted answer" disabled={answers.length <= 1} onClick={() => onChange(answers.filter((_, j) => j !== ai))}>
              ✕
            </SmallButton>
          </div>
        ))}
      </div>
      {answers.length < MAX_ACCEPTED && (
        <button type="button" onClick={() => onChange([...answers, ""])} className="mt-2 rounded px-2 py-1 text-xs text-indigo-300 hover:bg-zinc-900">
          + Add another accepted answer
        </button>
      )}
    </>
  );
}

function SmallButton({
  label,
  disabled,
  onClick,
  danger,
  children,
}: {
  label: string;
  disabled?: boolean;
  onClick: () => void;
  danger?: boolean;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className={`rounded px-1.5 py-1 text-xs text-zinc-500 hover:bg-zinc-800 disabled:invisible ${danger ? "hover:text-red-400" : "hover:text-zinc-200"}`}
    >
      {children}
    </button>
  );
}
