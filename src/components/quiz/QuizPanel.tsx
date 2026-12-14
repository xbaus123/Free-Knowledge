import { useEffect, useRef, useState } from "react";
import type { Diagram, GradeResult, QuizQuestion, QuizResponse, TestResult } from "../../lib/engine";
import { parseClickContent } from "../../lib/regions";
import { ClickableText, type PartTone } from "./ClickableText";
import { DeviceTable, NetworkDiagram, PacketHeaders, sceneAt, tablesAt } from "./NetworkDiagram";

interface Props {
  questions: QuizQuestion[];
  /** Makes the quiz a journey across this map, one question at a time. */
  diagram?: Diagram;
  /** The learner's last answers (submitted, or saved as they went), if any. */
  initialAnswers?: (QuizResponse | null)[];
  /** Immediate mode: wrong options already tried, per question (saved progress). */
  initialTried?: number[][];
  completed: boolean;
  /**
   * Quizzes that save progress: called whenever the learner changes an
   * answer (or rules out an option), so leaving part-way doesn't lose it.
   */
  onProgress?: (answers: (QuizResponse | null)[], tried: number[][]) => void;
  onSubmit: (answers: QuizResponse[]) => Promise<GradeResult>;
  /**
   * Checks one answer as soon as it's chosen (quizzes with immediate
   * feedback). Once every answer is right, the quiz is submitted.
   */
  onCheck?: (question: number, answer: QuizResponse) => Promise<TestResult>;
  onNext?: () => void;
}

const LETTERS = "ABCDEFGHIJ";

const isWritten = (q: QuizQuestion) => q.type === "written";
const isClick = (q: QuizQuestion) => q.type === "click";
/** Whether part i of a click question exists and can be clicked. */
const clickable = (q: QuizQuestion, diagram?: Diagram) => {
  if (q.on_diagram) return (i: unknown) => typeof i === "number" && !!diagram?.nodes[i];
  const { regions } = parseClickContent(q.content ?? "");
  return (i: unknown) => typeof i === "number" && !!regions[i]?.clickable;
};
/** Answers that are built up and then checked, rather than checked on the first choice. */
const needsCheck = (q: QuizQuestion) => isWritten(q) || (isClick(q) && !!q.multiple);
/** Whether a is a usable answer to q (written answers need some text, click ones a part). */
const answered = (q: QuizQuestion, a: QuizResponse | undefined) =>
  isWritten(q) ? typeof a === "string" && a.trim() !== "" : isClick(q) ? Array.isArray(a) && a.length > 0 : typeof a === "number";
/** A saved answer, if it still fits the question (which may have changed since). */
const restore = (q: QuizQuestion, a: QuizResponse | null | undefined, diagram?: Diagram): QuizResponse | undefined => {
  if (isClick(q)) return Array.isArray(a) && a.every(clickable(q, diagram)) && (q.multiple || a.length < 2) ? a : undefined;
  return typeof a === (isWritten(q) ? "string" : "number") ? (a as QuizResponse) : undefined;
};

export function QuizPanel({ questions, diagram, initialAnswers, initialTried, completed, onSubmit, onCheck, onProgress, onNext }: Props) {
  const immediate = !!onCheck;
  const [answers, setAnswers] = useState<(QuizResponse | undefined)[]>(() => questions.map((q, i) => restore(q, initialAnswers?.[i], diagram)));
  // Per-question verdicts: from the last submit, or from each check.
  const [verdicts, setVerdicts] = useState<(TestResult | undefined)[]>(() => questions.map(() => undefined));
  // Immediate mode: wrong options already tried, per question.
  const [tried, setTried] = useState<Set<number>[]>(() =>
    questions.map((q, i) => {
      if (isClick(q)) return new Set(q.multiple ? [] : (initialTried?.[i] ?? []).filter(clickable(q, diagram)));
      const valid = (initialTried?.[i] ?? []).filter((o) => Number.isInteger(o) && o >= 0 && o < (q.options?.length ?? 0));
      return new Set(isWritten(q) ? [] : valid);
    }),
  );
  const [checking, setChecking] = useState<Set<number>>(new Set());
  // Journeys: the question on show. Reopens at the last one reached, or at
  // the start once they've all been answered.
  const [step, setStep] = useState(() => {
    const last = questions.reduce((at, q, i) => (answered(q, answers[i]) ? i : at), 0);
    return questions.every((q, i) => answered(q, answers[i])) ? 0 : last;
  });
  const stepHeading = useRef<HTMLSpanElement>(null);
  const goTo = (next: number) => {
    setStep(next);
    // The button that was pressed may be gone; keep keyboard focus in place.
    requestAnimationFrame(() => stepHeading.current?.focus({ preventScroll: true }));
  };
  const [passed, setPassed] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string>();
  const submitted = useRef(false);
  // Bumped by each change the learner makes, so progress is saved after it
  // (and not on open).
  const [edits, setEdits] = useState(0);
  const edited = () => setEdits((n) => n + 1);

  const progressRef = useRef(onProgress);
  progressRef.current = onProgress;
  useEffect(() => {
    if (edits === 0) return;
    progressRef.current?.(
      answers.map((a) => a ?? null),
      tried.map((s) => [...s]),
    );
    // Only after the learner's own changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [edits]);

  const allAnswered = questions.every((q, i) => answered(q, answers[i]));
  const multiple = questions.length > 1;
  const correctCount = verdicts.filter((v) => v?.status === "pass").length;

  const submit = async (list = answers) => {
    if (!questions.every((q, i) => answered(q, list[i])) || submitting) return;
    setSubmitting(true);
    setError(undefined);
    try {
      const res = await onSubmit(list as QuizResponse[]);
      setVerdicts(questions.map((_, i) => res.tests[i]));
      setPassed(res.passed);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSubmitting(false);
    }
  };

  const check = async (q: number, option: QuizResponse, restoring = false) => {
    if (!onCheck) return;
    setChecking((c) => new Set(c).add(q));
    setError(undefined);
    try {
      const verdict = await onCheck(q, option);
      setVerdicts((v) => v.map((x, i) => (i === q ? verdict : x)));
      // A restored wrong answer counts as tried too, so it's crossed out once
      // the learner moves on from it.
      const single = typeof option === "number" ? option : Array.isArray(option) && !questions[q].multiple ? option[0] : undefined;
      if (verdict.status !== "pass" && single !== undefined) {
        setTried((t) => t.map((s, i) => (i === q ? new Set(s).add(single) : s)));
        if (!restoring) edited();
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setChecking((c) => {
        const next = new Set(c);
        next.delete(q);
        return next;
      });
    }
  };

  // Immediate mode: show verdicts for answers restored from last time.
  useEffect(() => {
    if (!immediate) return;
    answers.forEach((a, i) => answered(questions[i], a) && check(i, a as QuizResponse, true));
    // Only on open.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Immediate mode: once every answer is right, record the completed quiz.
  useEffect(() => {
    if (!immediate || correctCount !== questions.length || questions.length === 0) return;
    setPassed(true);
    if (!completed && !submitted.current) {
      submitted.current = true;
      onSubmit(answers as QuizResponse[]).catch((e) => setError(e instanceof Error ? e.message : String(e)));
    }
  }, [immediate, correctCount, questions.length, completed, answers, onSubmit]);

  /** Typing a written answer: clears its verdict; it's checked on Enter or the Check button. */
  const type = (q: number, text: string) => {
    if (immediate && (verdicts[q]?.status === "pass" || checking.has(q))) return;
    setAnswers((a) => a.map((v, i) => (i === q ? text : v)));
    setVerdicts((v) => v.map((x, i) => (i === q ? undefined : x)));
    if (!immediate) setPassed(false);
    edited();
  };

  /** Checks an answer that's built up first (see needsCheck). */
  const checkBuilt = (q: number) => {
    const a = answers[q];
    if (!immediate || !needsCheck(questions[q]) || !answered(questions[q], a) || checking.has(q) || verdicts[q]?.status === "pass") return;
    check(q, a as QuizResponse);
  };

  const choose = (q: number, option: number) => {
    if (immediate && (verdicts[q]?.status === "pass" || checking.has(q))) return; // locked once right
    setAnswers((a) => a.map((v, i) => (i === q ? option : v)));
    edited();
    if (immediate) {
      setVerdicts((v) => v.map((x, i) => (i === q ? undefined : x)));
      check(q, option);
      return;
    }
    // A new choice clears that question's verdict; others keep theirs.
    setVerdicts((v) => v.map((x, i) => (i === q ? undefined : x)));
    setPassed(false);
  };

  /** Clicking a part: picks it, or adds or removes it when there are several to find. */
  const clickPart = (q: number, part: number) => {
    if (immediate && (verdicts[q]?.status === "pass" || checking.has(q))) return; // locked once right
    const current = Array.isArray(answers[q]) ? (answers[q] as number[]) : [];
    const { multiple } = questions[q];
    const next = !multiple ? [part] : current.includes(part) ? current.filter((p) => p !== part) : [...current, part].sort((a, b) => a - b);
    setAnswers((a) => a.map((v, i) => (i === q ? next : v)));
    setVerdicts((v) => v.map((x, i) => (i === q ? undefined : x)));
    if (!immediate) setPassed(false);
    edited();
    if (immediate && !multiple) check(q, next);
  };

  /** How a click question's part looks. With several to find, a wrong answer doesn't say which part is wrong. */
  const partTone = (q: number, part: number): PartTone | undefined => {
    const a = answers[q];
    if (Array.isArray(a) && a.includes(part)) {
      const verdict = verdicts[q]?.status;
      return verdict === "pass" ? "right" : verdict === "fail" && !questions[q].multiple ? "wrong" : "selected";
    }
    return tried[q].has(part) ? "tried" : undefined;
  };

  const scene = diagram && sceneAt(questions, step);
  const sceneStart = diagram ? questions.findIndex((q) => q.scene === scene) : 0;
  const tables = diagram ? tablesAt(questions, step) : [];
  const tablesBefore = diagram ? tablesAt(questions, sceneStart - 1) : [];
  const onMap = diagram && questions[step]?.on_diagram;
  const mapLocked = verdicts[step]?.status === "pass";

  return (
    <div className="h-full overflow-auto bg-zinc-950">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (!immediate) submit();
        }}
        className={`mx-auto space-y-8 px-6 py-8 ${diagram || questions.some(isClick) ? "max-w-3xl" : "max-w-xl"}`}
      >
        {diagram && (
          <div className="space-y-3">
            <div className="flex items-center gap-3">
              <div
                role="progressbar"
                aria-label="Steps done"
                aria-valuemin={0}
                aria-valuemax={questions.length}
                aria-valuenow={correctCount}
                className="h-1.5 flex-1 overflow-hidden rounded bg-zinc-800"
              >
                <div className="h-full bg-emerald-600 transition-[width]" style={{ width: `${(correctCount / questions.length) * 100}%` }} />
              </div>
              <span className="text-xs text-zinc-400">
                {correctCount} of {questions.length} done
              </span>
            </div>
            <NetworkDiagram
              diagram={diagram}
              at={scene?.at}
              packetId={questions.slice(0, step + 1).filter((q) => q.scene?.new_packet).length}
              label={onMap ? questions[step].prompt || "Network map" : "Network map"}
              onPick={onMap && !mapLocked ? (node) => clickPart(step, node) : undefined}
              toneOf={onMap ? (node) => partTone(step, node) : undefined}
            />
            {scene?.note && <p className="text-sm text-zinc-300">{scene.note}</p>}
            <div className="flex flex-wrap items-start gap-3">
              {!!scene?.packet?.length && (
                <div className="min-w-0 flex-[1_1_12.5rem]">
                  <PacketHeaders fields={scene.packet} before={scene.new_packet ? undefined : sceneAt(questions, sceneStart - 1)?.packet} />
                </div>
              )}
              {tables.map((t) => (
                <div key={t.name} className="max-w-full min-w-0 flex-[1_1_auto]">
                  <DeviceTable table={t} before={tablesBefore.find((b) => b.name === t.name)} />
                </div>
              ))}
            </div>
          </div>
        )}
        {immediate && !diagram && (
          <p className="text-sm text-zinc-400">
            Each answer is checked as soon as you choose it
            {questions.some(isWritten) ? " (or press Enter after typing it)" : ""}
            {questions.some((q) => isClick(q) && q.multiple) ? ", except where you select several parts and then press Check" : ""}. Get every question right to complete the quiz.
          </p>
        )}
        {questions.map((q, qi) => {
          if (diagram && qi !== step) return null;
          const verdict = verdicts[qi]?.status;
          const locked = immediate && verdict === "pass";
          return (
            <fieldset key={qi} disabled={locked} className="min-w-0">
              <legend className="mb-3">
                {multiple && (
                  <span className="mb-1 block text-xs font-medium tracking-wide text-zinc-500 uppercase">
                    {diagram ? `Step ${qi + 1} of ${questions.length}` : `Question ${qi + 1}`}
                  </span>
                )}
                <span ref={diagram && stepHeading} tabIndex={diagram && -1} className={`outline-none ${q.prompt ? "font-medium text-zinc-100" : "text-sm font-medium tracking-wide text-zinc-400 uppercase"}`}>
                  {q.prompt || (isWritten(q) ? "Type your answer" : isClick(q) ? "Click the answer" : "Choose one answer")}
                </span>
              </legend>
              {isClick(q) ? (
                <div>
                  {q.on_diagram ? (
                    !q.multiple && !locked && <p className="text-sm text-zinc-400">Click a device on the map.</p>
                  ) : (
                  <ClickableText
                    content={q.content ?? ""}
                    language={q.language}
                    label={q.prompt || `Question ${qi + 1}`}
                    toneOf={(part) => partTone(qi, part)}
                    onToggle={(part) => clickPart(qi, part)}
                    locked={locked}
                  />
                  )}
                  {q.multiple && !locked && (
                    <div className="mt-3 flex items-center gap-3">
                      {immediate && (
                        <button
                          type="button"
                          onClick={() => checkBuilt(qi)}
                          disabled={!answered(q, answers[qi]) || checking.has(qi) || verdict === "fail"}
                          className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium hover:bg-indigo-500 disabled:opacity-40"
                        >
                          Check
                        </button>
                      )}
                      <span className="text-sm text-zinc-400">
                        Select every {q.on_diagram ? "device on the map" : "part"} that fits. {Array.isArray(answers[qi]) ? (answers[qi] as number[]).length : 0} selected.
                      </span>
                    </div>
                  )}
                </div>
              ) : isWritten(q) ? (
                <div className="flex gap-2">
                  <input
                    value={typeof answers[qi] === "string" ? (answers[qi] as string) : ""}
                    onChange={(e) => type(qi, e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" && immediate) {
                        e.preventDefault();
                        checkBuilt(qi);
                      }
                    }}
                    maxLength={2000}
                    placeholder="Type your answer"
                    aria-label={q.prompt || `Answer to question ${qi + 1}`}
                    autoComplete="off"
                    spellCheck={false}
                    className={`min-w-0 flex-1 rounded-lg border bg-zinc-900/50 px-4 py-3 text-zinc-100 outline-none placeholder:text-zinc-600 ${
                      verdict === "pass"
                        ? "border-emerald-600 bg-emerald-950/50"
                        : verdict === "fail"
                          ? "border-red-700 bg-red-950/40"
                          : "border-zinc-800 focus:border-indigo-500"
                    }`}
                  />
                  {immediate && !locked && (
                    <button
                      type="button"
                      onClick={() => checkBuilt(qi)}
                      disabled={!answered(q, answers[qi]) || checking.has(qi)}
                      className="rounded-lg bg-indigo-600 px-4 text-sm font-medium hover:bg-indigo-500 disabled:opacity-40"
                    >
                      Check
                    </button>
                  )}
                </div>
              ) : (
                <div className="space-y-2">
                  {(q.options ?? []).map((option, oi) => {
                    const isSelected = answers[qi] === oi;
                    const wrongBefore = tried[qi].has(oi) && !isSelected;
                    const tone =
                      isSelected && verdict === "pass"
                        ? "border-emerald-600 bg-emerald-950/50"
                        : isSelected && verdict === "fail"
                          ? "border-red-700 bg-red-950/40"
                          : isSelected
                            ? "border-indigo-500 bg-indigo-950/40"
                            : locked
                              ? "border-zinc-800 bg-zinc-900/30 opacity-50"
                              : wrongBefore
                                ? "border-zinc-800 bg-zinc-900/30 opacity-60 hover:border-zinc-600"
                                : "border-zinc-800 bg-zinc-900/50 hover:border-zinc-600";
                    return (
                      <label
                        key={oi}
                        className={`flex items-center gap-3 rounded-lg border px-4 py-3 transition-colors ${locked ? "cursor-default" : "cursor-pointer"} ${tone}`}
                      >
                        <input type="radio" name={`q${qi}`} checked={isSelected} onChange={() => choose(qi, oi)} className="sr-only" />
                        <span
                          className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-full border text-xs font-semibold ${
                            isSelected && verdict === "pass"
                              ? "border-transparent bg-emerald-600 text-white"
                              : isSelected && verdict === "fail"
                                ? "border-transparent bg-red-600 text-white"
                                : isSelected
                                  ? "border-transparent bg-indigo-600 text-white"
                                  : "border-zinc-600 text-zinc-400"
                          }`}
                        >
                          {isSelected && verdict === "pass"
                            ? "✓"
                            : (isSelected && verdict === "fail") || wrongBefore
                              ? "✗"
                              : ((q.type === "true_false" ? "TF"[oi] : LETTERS[oi]) ?? oi + 1)}
                        </span>
                        <span className={wrongBefore ? "text-zinc-400 line-through decoration-zinc-600" : "text-zinc-100"}>{option}</span>
                      </label>
                    );
                  })}
                </div>
              )}
              {checking.has(qi) && <p className="mt-3 text-sm text-zinc-500">Checking…</p>}
              {verdict === "pass" && (
                <div className="mt-3 rounded border border-emerald-900 bg-emerald-950/40 px-4 py-3 text-sm">
                  <span className="font-medium text-emerald-300">Correct!</span>
                  {verdicts[qi]?.message && <p className="mt-1 text-emerald-100/80">{verdicts[qi]?.message}</p>}
                </div>
              )}
              {verdict === "fail" && (
                <p className="mt-3 rounded border border-red-900 bg-red-950/40 px-4 py-3 text-sm text-red-200">
                  {isClick(q) && q.multiple
                    ? verdicts[qi]?.message
                    : `Not quite. ${isWritten(q) ? "Check your answer and try again." : isClick(q) ? `Try another ${q.on_diagram ? "device" : "part"}.` : "Try another answer."}`}
                </p>
              )}
            </fieldset>
          );
        })}

        {diagram && (
          <div className="flex items-center gap-3">
            {step > 0 && (
              <button type="button" onClick={() => goTo(step - 1)} className="rounded border border-zinc-700 px-3 py-1.5 text-sm text-zinc-300 hover:bg-zinc-800">
                Back
              </button>
            )}
            {step < questions.length - 1 && verdicts[step]?.status === "pass" && (
              <button type="button" onClick={() => goTo(step + 1)} className="rounded bg-indigo-600 px-4 py-1.5 text-sm font-medium hover:bg-indigo-500">
                Next step →
              </button>
            )}
          </div>
        )}

        {immediate ? (
          !diagram &&
          !passed && (
            <p className="text-sm text-zinc-400">
              {correctCount} of {questions.length} correct
            </p>
          )
        ) : (
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={!allAnswered || submitting}
              className="rounded bg-indigo-600 px-4 py-2 text-sm font-medium hover:bg-indigo-500 disabled:opacity-40"
            >
              {submitting ? "Checking…" : multiple ? "Submit Answers" : "Submit Answer"}
            </button>
            {multiple && !allAnswered && <span className="text-sm text-zinc-500">Answer every question to submit.</span>}
            {verdicts.some(Boolean) && multiple && !passed && (
              <span className="text-sm text-zinc-400">
                {correctCount} of {questions.length} correct
              </span>
            )}
            {completed && !verdicts.some(Boolean) && <span className="text-sm text-emerald-400">✓ You've completed this quiz before</span>}
          </div>
        )}

        {onProgress && !passed && <p className="text-xs text-zinc-500">Your answers are saved as you go, so you can leave and come back.</p>}
        {error && <p className="text-sm text-red-400">{error}</p>}
        {passed && (!diagram || step === questions.length - 1) && (
          <div className="flex items-center justify-between gap-3 rounded border border-emerald-800 bg-emerald-950/50 px-4 py-3">
            <span className="font-medium text-emerald-300">{multiple ? "All correct. Nice work!" : "Nice work!"}</span>
            {onNext && (
              <button type="button" onClick={onNext} className="rounded bg-emerald-600 px-3 py-1 text-sm font-medium hover:bg-emerald-500">
                Next lesson →
              </button>
            )}
          </div>
        )}
      </form>
    </div>
  );
}
