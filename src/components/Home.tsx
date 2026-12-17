import { useCallback, useEffect, useState } from "react";
import * as engine from "../lib/engine";
import { setRemoteMediaAllowed, useRemoteMediaAllowed } from "../lib/media";
import { courseProgress, lessonLabel, lessonNumbers, optionalNote } from "../lib/lessons";
import { importWithPrompts } from "../lib/studio";
import { BookmarkIcon } from "./BookmarkIcon";
import { CourseVocabModal } from "./vocab/VocabModal";

// Collapsed course cards list this many lessons so every card is the same size.
const PREVIEW_LESSONS = 5;

interface Props {
  lastLesson?: { courseId: string; lessonId: string };
  /** `scroll` (0–1) restores how far down the lesson a bookmark was. */
  onOpen: (courseId: string, lessonId: string, scroll?: number) => void;
  onStudio: () => void;
}

export function Home({ lastLesson, onOpen, onStudio }: Props) {
  const [courses, setCourses] = useState<engine.Course[]>();
  const [progress, setProgress] = useState<engine.Progress>();
  const [runtimes, setRuntimes] = useState<engine.RuntimeInfo[]>([]);
  const [error, setError] = useState<string>();
  const remoteMedia = useRemoteMediaAllowed();
  const [notice, setNotice] = useState<string>();
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [vocabFor, setVocabFor] = useState<engine.Course>();
  const closeVocab = useCallback(() => setVocabFor(undefined), []);

  const load = () =>
    Promise.all([engine.courses(), engine.progress(), engine.runtimes()])
      .then(([c, p, r]) => {
        setCourses(c);
        setProgress(p);
        setRuntimes(r);
      })
      .catch((e) => setError(String(e)));
  useEffect(() => void load(), []);

  const doImport = async () => {
    setError(undefined);
    setNotice(undefined);
    try {
      const res = await importWithPrompts();
      if (!res) return;
      setNotice(`${res.replaced ? "Replaced" : "Added"} "${res.title}" with ${res.lessons} lesson${res.lessons === 1 ? "" : "s"}.`);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const toggleExpanded = (courseId: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (!next.delete(courseId)) next.add(courseId);
      return next;
    });

  const done = (courseId: string, lessonId: string) => !!progress?.courses[courseId]?.[lessonId]?.completed;

  // A course's bookmark, if it uses bookmarks and the lesson still exists.
  const bookmarkFor = (c: engine.Course) => {
    const b = c.bookmarks ? progress?.bookmarks?.[c.id] : undefined;
    const index = b ? c.lessons.findIndex((l) => l.id === b.lessonId) : -1;
    return b && index >= 0 ? { ...b, label: lessonLabel(c.lessons[index], lessonNumbers(c.lessons)[index]) } : undefined;
  };

  const openCourse = (c: engine.Course) => {
    const b = bookmarkFor(c);
    if (b) return onOpen(c.id, b.lessonId, b.scroll);
    const target = c.lessons.find((l) => !l.optional && !done(c.id, l.id)) ?? c.lessons[0];
    if (target) onOpen(c.id, target.id);
  };

  const resume = lastLesson && courses?.find((c) => c.id === lastLesson.courseId);
  const resumeLesson = resume?.lessons.find((l) => l.id === lastLesson?.lessonId);
  const missing = runtimes.filter((r) => !r.available);

  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto max-w-5xl px-6 py-10">
        <header className="mb-8 flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight">FreeKnowledge</h1>
            <p className="text-sm text-zinc-400">Learn to code on your own machine, fully offline.</p>
          </div>
          {progress && (
            <div className="flex items-center gap-3 text-sm">
              <Stat label="day streak" value={progress.stats.currentStreak} accent={progress.stats.currentStreak > 0 ? "text-amber-300" : undefined} />
              <Stat label="lessons done" value={progress.stats.completedLessons} />
            </div>
          )}
        </header>

        <div className="mb-6 flex gap-2 text-sm">
          <button onClick={onStudio} className="rounded border border-zinc-700 px-3 py-1.5 hover:bg-zinc-800">
            ✎ Creator Studio
          </button>
          <button
            onClick={doImport}
            title="Courses run their tests on your computer. Only import courses from people you trust."
            className="rounded border border-zinc-700 px-3 py-1.5 hover:bg-zinc-800"
          >
            Import course (.dojo)
          </button>
          <label
            className="ml-auto flex items-center gap-2 text-xs text-zinc-400"
            title="Off: lessons never contact the internet. Images and videos stored with a course always show."
          >
            <input type="checkbox" checked={remoteMedia} onChange={(e) => setRemoteMediaAllowed(e.target.checked)} className="accent-indigo-500" />
            Load images and videos from the internet in lessons
          </label>
        </div>

        {error && <p className="mb-6 rounded border border-red-900 bg-red-950/40 p-3 text-sm text-red-300">{error}</p>}
        {notice && <p className="mb-6 rounded border border-emerald-900 bg-emerald-950/40 p-3 text-sm text-emerald-300">{notice}</p>}

        {resume && resumeLesson && (
          <button
            onClick={() => onOpen(resume.id, resumeLesson.id)}
            className="mb-8 flex w-full items-center justify-between rounded-lg border border-indigo-800 bg-indigo-950/40 px-4 py-3 text-left hover:border-indigo-600"
          >
            <span>
              <span className="block text-xs text-indigo-300">Continue where you left off</span>
              <span className="font-medium">
                {resume.title} · {resumeLesson.title}
              </span>
            </span>
            <span className="text-indigo-300">→</span>
          </button>
        )}

        <h2 className="mb-3 text-sm font-medium tracking-wide text-zinc-400 uppercase">Courses</h2>
        {courses === undefined && !error && <p className="text-sm text-zinc-500">Loading…</p>}
        {courses?.length === 0 && (
          <p className="text-sm text-zinc-500">No courses found. Add course folders to the courses directory to get started.</p>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          {courses?.map((c) => {
            const count = courseProgress(c.lessons, (id) => done(c.id, id));
            const pct = count.total ? Math.round((count.done / count.total) * 100) : 0;
            const numbers = lessonNumbers(c.lessons);
            const isExpanded = expanded.has(c.id);
            const shown = isExpanded ? c.lessons : c.lessons.slice(0, PREVIEW_LESSONS);
            const bookmark = bookmarkFor(c);
            return (
              <div
                key={c.id}
                className={`flex flex-col rounded-lg border border-zinc-800 bg-zinc-900/50 p-4 ${isExpanded ? "sm:col-span-2" : ""}`}
              >
                <div className="mb-1 flex items-start justify-between gap-2">
                  <h3 className="truncate font-medium" title={c.title}>
                    {c.title}
                  </h3>
                  <span className="flex shrink-0 items-center gap-1.5">
                    {c.problems && c.problems.length > 0 && (
                      <span
                        className="text-xs text-amber-400"
                        title={`${c.problems.length} problem${c.problems.length > 1 ? "s" : ""} loading this course:\n${c.problems.join("\n")}`}
                      >
                        ⚠ {c.problems.length}
                      </span>
                    )}
                    {c.source === "user" && <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-400 uppercase">Yours</span>}
                  </span>
                </div>
                <p className={`mb-4 text-sm text-zinc-400 ${isExpanded ? "" : "line-clamp-2 min-h-10"}`} title={isExpanded ? undefined : c.description}>
                  {c.description}
                </p>
                <ol className={`text-sm ${isExpanded ? "gap-x-6 sm:columns-2" : "min-h-35"}`}>
                  {shown.map((l, i) => (
                    <li key={l.id} className="mb-1 break-inside-avoid">
                      <button
                        onClick={() => onOpen(c.id, l.id)}
                        className="flex w-full items-center gap-2 rounded px-1.5 py-0.5 text-left text-zinc-300 hover:bg-zinc-800"
                      >
                        <span className={`w-5 shrink-0 text-center ${done(c.id, l.id) ? "text-emerald-400" : "text-zinc-600"}`}>
                          {done(c.id, l.id) ? "✓" : (numbers[i] ?? "+")}
                        </span>
                        <span className="truncate">{l.title}</span>
                        {l.optional && <span className="shrink-0 rounded bg-zinc-800 px-1.5 text-[10px] text-zinc-400">Optional</span>}
                        {bookmark?.lessonId === l.id && (
                          <span className="ml-auto shrink-0 text-amber-300" title="Bookmarked">
                            <BookmarkIcon filled />
                          </span>
                        )}
                      </button>
                    </li>
                  ))}
                </ol>
                <div className="mb-3 flex h-6 items-center justify-between gap-2">
                  {c.lessons.length > PREVIEW_LESSONS && (
                    <button onClick={() => toggleExpanded(c.id)} className="px-1.5 text-xs text-indigo-300 hover:text-indigo-200">
                      {isExpanded ? "Show fewer lessons ▴" : `Show all ${c.lessons.length} lessons ▾`}
                    </button>
                  )}
                  {bookmark && (
                    <button
                      onClick={() => onOpen(c.id, bookmark.lessonId, bookmark.scroll)}
                      title={`Open your bookmark: ${bookmark.label}`}
                      className="ml-auto flex min-w-0 items-center gap-1.5 rounded px-1.5 text-xs text-amber-300 hover:text-amber-200"
                    >
                      <BookmarkIcon filled className="h-3 w-3 shrink-0" />
                      <span className="truncate">
                        Bookmark: {bookmark.label}
                      </span>
                    </button>
                  )}
                </div>
                <div className="mt-auto flex items-center gap-3">
                  <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-zinc-800">
                    <div className="h-full rounded-full bg-emerald-500 transition-all" style={{ width: `${pct}%` }} />
                  </div>
                  <span className="w-20 text-right text-xs text-zinc-500" title={optionalNote(count)}>
                    {count.done}/{count.total} done
                  </span>
                  <button
                    onClick={() => setVocabFor(c)}
                    title="This course's words, and the ones you've added"
                    className="rounded border border-zinc-700 px-2 py-1 text-xs text-zinc-300 hover:bg-zinc-800"
                  >
                    Vocab
                  </button>
                  <button
                    onClick={() => openCourse(c)}
                    disabled={c.lessons.length === 0}
                    className="rounded bg-indigo-600 px-3 py-1 text-sm font-medium hover:bg-indigo-500 disabled:opacity-40"
                  >
                    {bookmark || (count.done > 0 && count.done < count.total) ? "Continue" : count.done === 0 ? "Start" : "Review"}
                  </button>
                </div>
              </div>
            );
          })}
        </div>

        {missing.length > 0 && (
          <p className="mt-8 text-xs text-zinc-500">
            Not installed: {missing.map((r) => `${r.name} (${r.missing ?? r.requires})`).join(", ")}. Lessons in these languages can't run until
            they're installed.
          </p>
        )}
      </div>
      {vocabFor && <CourseVocabModal courseId={vocabFor.id} courseTitle={vocabFor.title} onClose={closeVocab} />}
    </div>
  );
}

function Stat({ label, value, accent }: { label: string; value: number; accent?: string }) {
  return (
    <div className="rounded-lg border border-zinc-800 bg-zinc-900/50 px-4 py-2 text-center">
      <div className={`text-xl font-semibold ${accent ?? "text-zinc-100"}`}>{value}</div>
      <div className="text-xs text-zinc-500">{label}</div>
    </div>
  );
}
