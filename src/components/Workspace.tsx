import { useCallback, useEffect, useRef, useState } from "react";
import { Group, Panel, Separator } from "react-resizable-panels";
import * as engine from "../lib/engine";
import { courseProgress, lessonLabel, lessonNumbers, optionalNote } from "../lib/lessons";
import { fileNameProblem, MAX_ADDED_FILES } from "../lib/files";
import { languageForPath } from "../lib/monaco";
import { classifyGrade, LessonTelemetry, telemetryAllowed } from "../lib/telemetry";
import { useVocab } from "../lib/vocab";
import { AskClaudeButton } from "./AskClaudeButton";
import { BookmarkIcon } from "./BookmarkIcon";
import { CodeEditor, type EditorMarker } from "./CodeEditor";
import { FileTree, LockIcon } from "./FileTree";
import { FindBar } from "./FindBar";
import { InsightsButton } from "./InsightsButton";
import { ScratchpadModal } from "./ScratchpadModal";
import { DockerStatusBanner } from "./docker/DockerStatusBanner";
import { fileProblems } from "./docker/format";
import { LabPanel, type LabState } from "./docker/LabPanel";
import { SimulationPanel } from "./design/SimulationPanel";
import { parseGraph, SystemCanvas } from "./design/SystemCanvas";
import { TimelineScrubber } from "./design/TimelineScrubber";
import { QuizPanel } from "./quiz/QuizPanel";
import { Markdown } from "./Markdown";
import { VocabLayer } from "./vocab/VocabLayer";
import { VocabModal } from "./vocab/VocabModal";
import { OutputPanel, type OutputLine, type Tab } from "./OutputPanel";

interface Props {
  courseId: string;
  lessonId: string;
  onOpenLesson: (lessonId: string) => void;
  onHome: () => void;
  /** Label for the back button; "Courses" unless previewing from the Studio. */
  backLabel?: string;
  /** Scroll the first lesson's text here (0–1) once it loads, e.g. when opened from a bookmark. */
  initialScroll?: number;
}

type SaveState = "saved" | "unsaved" | "saving" | "error";

const AUTOSAVE_MS = 800;

// Languages whose lesson code can run as a program. Go, C and Rust lessons
// are libraries with no main (the tests supply it), so they only run under test.
const RUNNABLE = new Set(["python", "javascript"]);
const PRINT_HINT: Record<string, string> = { python: "print(...)", javascript: "console.log(...)" };

export function Workspace({ courseId, lessonId, onOpenLesson, onHome, backLabel = "Courses", initialScroll }: Props) {
  const [course, setCourse] = useState<engine.Course>();
  const [progress, setProgress] = useState<Record<string, engine.LessonProgress>>({});
  const [bookmark, setBookmark] = useState<engine.Bookmark>();
  const [bookmarkError, setBookmarkError] = useState(false);
  // Where to scroll a lesson's text once it has loaded (opening a bookmark).
  const pendingScroll = useRef<{ lessonId: string; scroll: number } | undefined>(
    initialScroll !== undefined ? { lessonId, scroll: initialScroll } : undefined,
  );
  const [lesson, setLesson] = useState<engine.Lesson>();
  const [code, setCode] = useState("");
  // Mirrors `code` synchronously: ⌘Enter can fire right after a keystroke,
  // before React re-renders with the new state.
  const codeRef = useRef("");
  const [loadError, setLoadError] = useState<string>();
  const [saveState, setSaveState] = useState<SaveState>("saved");

  const [running, setRunning] = useState(false);
  const [output, setOutput] = useState<OutputLine[]>([]);
  const [grade, setGrade] = useState<engine.GradeResult>();
  const [runError, setRunError] = useState<string>();
  const [tab, setTab] = useState<Tab>("tests");
  const [confirmReset, setConfirmReset] = useState(false);
  const cancelRef = useRef<() => void>(undefined);

  // System design lessons
  const [simResult, setSimResult] = useState<engine.SimResult>();
  // The diagram changed since the last run, so node overlays would mislead.
  const [simStale, setSimStale] = useState(false);
  // Bumped to remount the canvas with a new diagram (reset to starter).
  const [canvasKey, setCanvasKey] = useState(0);
  // Replay of the last simulation.
  const [frame, setFrame] = useState(0);
  const [playing, setPlaying] = useState(false);
  // Chaos experiments: nodes to crash and edges to cut.
  const [chaos, setChaos] = useState<engine.Chaos>({ nodes: [], edges: [] });
  const chaosRef = useRef(chaos);
  chaosRef.current = chaos;
  const isDesign = engine.isDesignLesson(lesson);
  const isArticle = engine.isArticleLesson(lesson);
  const isQuiz = engine.isQuizLesson(lesson);
  const isDocker = engine.isDockerLesson(lesson);
  // Docker labs: learners fix real containers in their own terminal.
  const isLab = engine.isDockerLab(lesson);
  const [dockerStatus, setDockerStatus] = useState<engine.DockerStatus>();
  // Lint-only lessons read files; everything else needs a running Docker and its CLI.
  const needsDocker = isDocker && lesson?.docker?.mode !== "dockerfile_lint";
  const dockerDown =
    needsDocker && !!dockerStatus && (!dockerStatus.available || dockerStatus.os === "windows" || (!isLab && !dockerStatus.cli));
  const dockerDownRef = useRef(dockerDown);
  dockerDownRef.current = dockerDown;
  const [labState, setLabState] = useState<LabState>("idle");
  const [labError, setLabError] = useState<string>();
  // Docker lessons with a Compose file: its topology, parsed as it's edited.
  const [topology, setTopology] = useState<engine.Topology>();
  // The lab's containers as they are now, polled while the lesson is open
  // so the panel follows what the learner does in their terminal.
  const [labLive, setLabLive] = useState<engine.LabStatus>();
  const labBusy = labState === "resetting" || labState === "cleaning";
  useEffect(() => {
    setLabLive(undefined);
    // `lesson` is still the previous one for a render after switching lessons.
    if (!isLab || lesson?.id !== lessonId || dockerStatus?.available === false) return;
    let stale = false;
    const poll = () =>
      engine.labStatus(courseId, lessonId).then(
        (st) => {
          if (stale) return;
          setLabLive(st);
          setLabState((s) => (s === "idle" && st.exists ? "ready" : s === "ready" && !st.exists ? "idle" : s));
        },
        () => {},
      );
    if (!labBusy) void poll();
    const id = window.setInterval(() => !labBusy && !document.hidden && void poll(), 3000);
    return () => {
      stale = true;
      window.clearInterval(id);
    };
  }, [isLab, lesson?.id, courseId, lessonId, dockerStatus?.available, labBusy]);

  // A lab the learner has passed: removed when they leave the lesson.
  const passedLab = useRef<{ courseId: string; lessonId: string }>(undefined);
  useEffect(
    () => () => {
      const lab = passedLab.current;
      if (lab?.courseId === courseId && lab.lessonId === lessonId) {
        passedLab.current = undefined;
        engine.cleanLab(lab.courseId, lab.lessonId).result.catch(() => {}); // the startup sweep catches it otherwise
      }
    },
    [courseId, lessonId],
  );
  // Files edited since the last grade, whose lint markers are out of date.
  const [editedSinceGrade, setEditedSinceGrade] = useState<Set<string>>(new Set());
  // Quizzes save the last answers as {"answers": [...]}; quizzes that save
  // progress also keep unanswered questions (null) and, with immediate
  // feedback, the wrong options already tried ("tried").
  const [quizSaved, setQuizSaved] = useState<SavedQuiz>();
  const [marking, setMarking] = useState(false);

  // Capabilities
  const caps = lesson?.capabilities;
  const multiFile = !!caps?.multi_file && (lesson?.kind === "code" || (isDocker && !isLab));
  // Multi-file lessons: every file's current content (read-only ones included).
  const [files, setFiles] = useState<Record<string, string>>({});
  const filesRef = useRef(files);
  const [openTabs, setOpenTabs] = useState<string[]>([]);
  const [activeFile, setActiveFile] = useState("");
  const [scratchpadOpen, setScratchpadOpen] = useState(false);
  const vocab = useVocab(courseId);
  const [vocabOpen, setVocabOpen] = useState(false);
  const closeVocab = useCallback(() => setVocabOpen(false), []);
  // The lesson text that ⌘/Ctrl+F searches (side pane or full-width article).
  const lessonTextRef = useRef<HTMLDivElement>(null);
  const telemetry = useRef<LessonTelemetry | null>(null);
  const [telemetryOn, setTelemetryOn] = useState(telemetryAllowed);
  const [telemetryEpoch, setTelemetryEpoch] = useState(0); // bumped to start a fresh visit

  const refreshProgress = useCallback(() => {
    engine
      .progress()
      .then((p) => {
        setProgress(p.courses[courseId] ?? {});
        setBookmark(p.bookmarks?.[courseId]);
      })
      .catch(console.error);
  }, [courseId]);

  useEffect(() => {
    engine.course(courseId).then(setCourse, (e) => setLoadError(String(e)));
    refreshProgress();
  }, [courseId, refreshProgress]);

  // Load the lesson and the learner's saved code, falling back to the starter.
  useEffect(() => {
    let stale = false;
    setLesson(undefined);
    setLoadError(undefined);
    setGrade(undefined);
    setOutput([]);
    setRunError(undefined);
    setTab("tests");
    setConfirmReset(false);
    setSimResult(undefined);
    setChaos({ nodes: [], edges: [] });
    setPlaying(false);
    setLabState("idle");
    setLabError(undefined);
    setTopology(undefined);
    setEditedSinceGrade(new Set());
    Promise.all([engine.lesson(courseId, lessonId), engine.lessonProgress(courseId, lessonId)])
      .then(([l, p]) => {
        if (stale) return;
        setLesson(l);
        setQuizSaved(engine.isQuizLesson(l) ? parseQuizAnswers(p.code) : undefined);
        codeRef.current = p.code ?? l.starter;
        if (l.capabilities.multi_file && l.files?.length) {
          const all = restoreFiles(l, p.code);
          filesRef.current = all;
          setFiles(all);
          codeRef.current = editableFilesJSON(l, all);
          // Open the main language's solution file first (a Docker lesson's
          // Compose file or Dockerfile).
          const first =
            l.files.find((f) => !f.readOnly && engine.isDockerLesson(l) && f.path === l.docker?.compose_file) ??
            l.files.find((f) => !f.readOnly && engine.isDockerLesson(l) && f.path === dockerfilePath(l.docker)) ??
            l.files.find((f) => !f.readOnly && f.path === `solution.${extension(l.language)}`) ??
            l.files.find((f) => !f.readOnly && f.path.startsWith("solution.")) ??
            l.files.find((f) => !f.readOnly) ??
            l.files[0];
          setActiveFile(first.path);
          setOpenTabs([first.path]);
        }
        if (engine.isDockerLab(l)) codeRef.current = '{"files":{}}';
        setCode(codeRef.current);
        setSaveState("saved");
      })
      .catch((e) => !stale && setLoadError(String(e)));
    return () => {
      stale = true;
      cancelRef.current?.();
    };
  }, [courseId, lessonId]);

  // Opening a bookmark: scroll its lesson back to where the learner was.
  useEffect(() => {
    const target = pendingScroll.current;
    if (!lesson || target?.lessonId !== lesson.id) return;
    pendingScroll.current = undefined;
    const frame = requestAnimationFrame(() => {
      const el = lessonTextRef.current;
      if (el) el.scrollTop = target.scroll * (el.scrollHeight - el.clientHeight);
    });
    return () => cancelAnimationFrame(frame);
  }, [lesson]);

  // --- telemetry: one tracked visit per lesson, if the lesson and learner allow it ---
  useEffect(() => {
    if (!lesson?.capabilities.telemetry || !telemetryOn) return;
    const t = new LessonTelemetry(courseId, lesson.id);
    telemetry.current = t;
    return () => {
      t.dispose();
      if (telemetry.current === t) telemetry.current = null;
    };
  }, [lesson, courseId, telemetryOn, telemetryEpoch]);

  // --- autosave ---
  const pending = useRef<{ courseId: string; lessonId: string; code: string } | null>(null);
  const timer = useRef<number>(undefined);

  const flushSave = useCallback(async () => {
    window.clearTimeout(timer.current);
    const p = pending.current;
    if (!p) return;
    pending.current = null;
    setSaveState("saving");
    try {
      await engine.saveCode(p.courseId, p.lessonId, p.code);
      if (!pending.current) setSaveState("saved");
    } catch (e) {
      console.error("autosave failed", e);
      setSaveState("error");
    }
  }, []);

  // Save immediately when leaving a lesson or closing the workspace.
  useEffect(() => () => void flushSave(), [courseId, lessonId, flushSave]);

  const onCodeChange = (value: string) => {
    telemetry.current?.keystroke();
    setSimStale(true);
    codeRef.current = value;
    setCode(value);
    pending.current = { courseId, lessonId, code: value };
    setSaveState("unsaved");
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(flushSave, AUTOSAVE_MS);
  };

  // --- grading ---
  const submit = useCallback(async () => {
    // Articles and quizzes have their own buttons.
    if (!lesson || cancelRef.current || engine.isArticleLesson(lesson) || engine.isQuizLesson(lesson)) return;
    if (dockerDownRef.current) return; // the banner says why
    // Save now: a stopped run isn't recorded, so the code must not depend on it.
    void flushSave();

    if (engine.isDesignLesson(lesson)) {
      cancelRef.current = () => {}; // blocks a second run; simulations can't be stopped
      setRunning(true);
      setRunError(undefined);
      setPlaying(false);
      try {
        // Only chaos targets that still exist in the diagram.
        const graph = parseGraph(codeRef.current);
        const c = chaosRef.current;
        const live = {
          nodes: c.nodes.filter((id) => graph.nodes.some((n) => n.id === id)),
          edges: c.edges.filter((id) => graph.edges.some((e) => e.id === id)),
        };
        // Keep the traffic animation on screen briefly; the simulation itself takes milliseconds.
        const [r] = await Promise.all([engine.simulate(courseId, lessonId, codeRef.current, live), new Promise((ok) => setTimeout(ok, 500))]);
        setSimResult(r);
        setSimStale(false);
        setFrame(0);
        setPlaying(r.timeline.frames.length > 0);
        if (r.experiment) telemetry.current?.run();
        else telemetry.current?.submission(r.passed ? "pass" : "failed_assertion");
        setSaveState("saved");
        refreshProgress();
      } catch (e) {
        setRunError(e instanceof Error ? e.message : String(e));
      } finally {
        cancelRef.current = undefined;
        setRunning(false);
      }
      return;
    }

    setRunning(true);
    setOutput([]);
    setGrade(undefined);
    setRunError(undefined);
    // Docker builds take a while: show their output as it streams.
    const docker = engine.isDockerLesson(lesson);
    setTab(docker ? "output" : "tests");
    const handlers: engine.StreamHandlers = {
      onOutput: (stream, text) =>
        setOutput((o) => {
          const last = o[o.length - 1];
          return last?.stream === stream ? [...o.slice(0, -1), { stream, text: last.text + text }] : [...o, { stream, text }];
        }),
    };
    const { result, cancel } = engine.isDockerLab(lesson)
      ? engine.submitFilesStreaming(courseId, lessonId, {}, handlers)
      : lesson.capabilities.multi_file
      ? engine.submitFilesStreaming(courseId, lessonId, JSON.parse(codeRef.current).files, handlers)
      : engine.submitStreaming(courseId, lessonId, codeRef.current, handlers);
    cancelRef.current = cancel;
    try {
      const g = await result;
      setGrade(g);
      setEditedSinceGrade(new Set());
      if (engine.isDockerLab(lesson)) passedLab.current = g.passed ? { courseId, lessonId } : undefined;
      if (docker) setTab("tests");
      telemetry.current?.submission(classifyGrade(g));
      setSaveState("saved");
      refreshProgress();
    } catch (e) {
      if (!String(e).includes("cancelled")) setRunError(String(e));
    } finally {
      cancelRef.current = undefined;
      setRunning(false);
    }
  }, [lesson, courseId, lessonId, refreshProgress, flushSave]);

  // --- running without the tests ---
  const runnable = !!lesson && lesson.kind === "code" && RUNNABLE.has(lesson.language);
  const runCode = useCallback(async () => {
    if (!lesson || cancelRef.current || lesson.kind !== "code" || !RUNNABLE.has(lesson.language)) return;
    void flushSave();
    setRunning(true);
    setOutput([]);
    setRunError(undefined);
    setTab("output");
    telemetry.current?.run();
    // The learner's solution runs as the program; a multi-file lesson's other
    // files (helpers, data) sit beside it so its imports and reads work.
    const entry = `solution.${extension(lesson.language)}`;
    const files = lesson.capabilities.multi_file ? filesRef.current : undefined;
    let printed = false;
    const { result, cancel } = engine.runStreaming(
      { language: lesson.language, code: files ? (files[entry] ?? "") : codeRef.current, files, timeoutMs: lesson.timeoutMs },
      {
        onOutput: (stream, text) => {
          printed = true;
          setOutput((o) => {
            const last = o[o.length - 1];
            return last?.stream === stream ? [...o.slice(0, -1), { stream, text: last.text + text }] : [...o, { stream, text }];
          });
        },
      },
    );
    cancelRef.current = cancel;
    const info = (text: string) => setOutput((o) => [...o, { stream: "info", text }]);
    try {
      const r = await result;
      if (!printed && !r.error && !r.timedOut && r.exitCode === 0) {
        info(`Nothing was printed. Call your code and print the result with ${PRINT_HINT[lesson.language]} to see it here.`);
      }
      info(
        r.error
          ? r.error
          : r.timedOut
            ? `Stopped: time limit reached after ${r.durationMs} ms`
            : `Exited with code ${r.exitCode} in ${r.durationMs} ms${r.truncated ? " (output truncated at 1 MB)" : ""}`,
      );
    } catch (e) {
      info(String(e).includes("cancelled") ? "Stopped" : String(e));
    } finally {
      cancelRef.current = undefined;
      setRunning(false);
    }
  }, [lesson, flushSave]);

  // Replay: advance about 20 frames a second.
  const frameCount = simResult?.timeline.frames.length ?? 0;
  useEffect(() => {
    if (!playing) return;
    const id = window.setInterval(() => setFrame((f) => Math.min(f + 1, frameCount - 1)), 50);
    return () => window.clearInterval(id);
  }, [playing, frameCount]);
  useEffect(() => {
    if (playing && frame >= frameCount - 1) setPlaying(false);
  }, [playing, frame, frameCount]);

  // Changing the chaos setup re-runs the simulation right away (debounced,
  // so toggling several targets quickly runs once).
  const submitRef = useRef(submit);
  submitRef.current = submit;
  const chaosTimer = useRef<number>(undefined);
  const changeChaos = (c: engine.Chaos) => {
    chaosRef.current = c;
    setChaos(c);
    window.clearTimeout(chaosTimer.current);
    chaosTimer.current = window.setTimeout(() => void submitRef.current(), 250);
  };
  useEffect(() => () => window.clearTimeout(chaosTimer.current), [lessonId]);

  // ⌘/Ctrl+Enter runs the tests and ⇧⌘/Ctrl+Enter runs the code, anywhere
  // (Monaco handles them itself while focused).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === "Enter" && !e.defaultPrevented && !scratchpadOpen && !vocabOpen) {
        e.preventDefault();
        if (e.shiftKey) runCode();
        else submit();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [submit, runCode, scratchpadOpen, vocabOpen]);

  const markComplete = async () => {
    setMarking(true);
    setRunError(undefined);
    try {
      await engine.completeArticle(courseId, lessonId);
      telemetry.current?.submission("pass");
      refreshProgress();
    } catch (e) {
      setRunError(e instanceof Error ? e.message : String(e));
    } finally {
      setMarking(false);
    }
  };

  const submitAnswers = async (answers: engine.QuizResponse[]) => {
    const res = await engine.submitAnswers(courseId, lessonId, answers);
    telemetry.current?.submission(res.passed ? "pass" : "failed_assertion");
    refreshProgress();
    return res;
  };

  // Quizzes that save progress: answers are autosaved like code.
  const saveQuizProgress = (answers: (engine.QuizResponse | null)[], tried: number[][]) => {
    const code = JSON.stringify(tried.some((t) => t.length) ? { answers, tried } : { answers });
    pending.current = { courseId, lessonId, code };
    setSaveState("unsaved");
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(flushSave, AUTOSAVE_MS);
  };

  const checkAnswer = async (question: number, answer: engine.QuizResponse) => {
    const res = await engine.checkAnswer(courseId, lessonId, question, answer);
    telemetry.current?.run();
    return res;
  };

  // --- multi-file workspace ---
  const readOnlyFiles = new Set((lesson?.files ?? []).filter((f) => f.readOnly).map((f) => f.path));
  const openFile = (path: string) => {
    setActiveFile(path);
    setOpenTabs((tabs) => (tabs.includes(path) ? tabs : [...tabs, path]));
  };
  const closeTab = (path: string) => {
    setOpenTabs((tabs) => {
      const rest = tabs.filter((t) => t !== path);
      if (path === activeFile && rest.length) setActiveFile(rest[Math.max(0, tabs.indexOf(path) - 1)]);
      return rest.length ? rest : tabs; // keep at least one tab open
    });
  };
  // Docker lessons: learners can add their own files (a .dockerignore, an
  // entrypoint script), and delete the ones they added.
  const canAddFiles = isDocker && !isLab;
  const lessonPaths = new Set((lesson?.files ?? []).map((f) => f.path));
  const addedPaths = canAddFiles ? Object.keys(files).filter((p) => !lessonPaths.has(p)).sort() : [];
  const [newFileName, setNewFileName] = useState<string>(); // undefined: not adding
  const newFileProblem =
    newFileName === undefined
      ? undefined
      : addedPaths.length >= MAX_ADDED_FILES
        ? `You can add up to ${MAX_ADDED_FILES} files`
        : fileNameProblem(newFileName.trim(), files, true);
  const addFile = () => {
    const path = newFileName?.trim() ?? "";
    if (!lesson || newFileProblem || !path) return;
    filesRef.current = { ...filesRef.current, [path]: "" };
    setFiles(filesRef.current);
    onCodeChange(editableFilesJSON(lesson, filesRef.current));
    setNewFileName(undefined);
    openFile(path);
  };
  const deleteFile = (path: string) => {
    if (!lesson || lessonPaths.has(path)) return;
    const { [path]: _gone, ...rest } = filesRef.current;
    filesRef.current = rest;
    setFiles(rest);
    onCodeChange(editableFilesJSON(lesson, rest));
    setOpenTabs((tabs) => {
      const left = tabs.filter((t) => t !== path);
      const fallback = left[0] ?? lesson.files?.find((f) => !f.readOnly)?.path ?? lesson.files?.[0]?.path ?? "";
      if (path === activeFile) setActiveFile(fallback);
      return left.length ? left : [fallback];
    });
  };

  const onFileChange = (path: string, value: string) => {
    if (!lesson || readOnlyFiles.has(path)) return;
    if (isDocker) setEditedSinceGrade((s) => (s.has(path) ? s : new Set(s).add(path)));
    filesRef.current = { ...filesRef.current, [path]: value };
    setFiles(filesRef.current);
    onCodeChange(editableFilesJSON(lesson, filesRef.current));
  };

  // --- Docker ---
  const composePath = isDocker && !isLab ? lesson?.docker?.compose_file : undefined;
  const composeText = composePath ? files[composePath] : undefined;
  useEffect(() => {
    if (composeText === undefined) return;
    const id = window.setTimeout(() => {
      engine.composeTopology(composeText).then(setTopology, () => {}); // keep the last good one while it's mid-edit
    }, 400);
    return () => window.clearTimeout(id);
  }, [composeText]);

  // Lint problems ("Dockerfile:3: …") as editor underlines, until the file is edited.
  const markers: Record<string, EditorMarker[]> = {};
  if (isDocker && grade) {
    const failing = grade.tests.filter((t) => t.status !== "pass").map((t) => t.message);
    for (const p of fileProblems(failing)) {
      if (!editedSinceGrade.has(p.path)) (markers[p.path] ??= []).push({ line: p.line, message: p.message });
    }
  }

  const labJob = async (kind: "reset" | "clean") => {
    if (!lesson || cancelRef.current) return;
    setLabState(kind === "reset" ? "resetting" : "cleaning");
    setLabError(undefined);
    setRunError(undefined);
    if (kind === "reset") {
      setGrade(undefined);
      setOutput([]);
      setTab("output");
    }
    const { result, cancel } =
      kind === "reset"
        ? engine.resetLab(courseId, lessonId, {
            onOutput: (stream, text) =>
              setOutput((o) => {
                const last = o[o.length - 1];
                return last?.stream === stream ? [...o.slice(0, -1), { stream, text: last.text + text }] : [...o, { stream, text }];
              }),
          })
        : engine.cleanLab(courseId, lessonId);
    cancelRef.current = cancel;
    try {
      await result;
      setLabState(kind === "reset" ? "ready" : "cleaned");
      if (kind === "clean") passedLab.current = undefined;
      if (kind === "reset") setOutput((o) => [...o, { stream: "info", text: "Lab ready. Fix it from your terminal, then click Verify My Fix." }]);
    } catch (e) {
      setLabState("idle");
      if (!String(e).includes("cancelled")) setLabError(e instanceof Error ? e.message : String(e));
    } finally {
      cancelRef.current = undefined;
    }
  };

  const reset = async () => {
    if (!lesson) return;
    window.clearTimeout(timer.current);
    pending.current = null;
    setConfirmReset(false);
    codeRef.current = lesson.starter;
    if (lesson.capabilities.multi_file && lesson.files?.length) {
      filesRef.current = Object.fromEntries(lesson.files.map((f) => [f.path, f.content]));
      setFiles(filesRef.current);
      codeRef.current = editableFilesJSON(lesson, filesRef.current);
      // Close tabs for learner-added files that the reset removed.
      const kept = new Set(lesson.files.map((f) => f.path));
      const keptTabs = openTabs.filter((t) => kept.has(t));
      const tabs = keptTabs.length ? keptTabs : [lesson.files[0].path];
      setOpenTabs(tabs);
      setActiveFile((a) => (tabs.includes(a) ? a : tabs[tabs.length - 1]));
    }
    setCode(codeRef.current);
    setCanvasKey((k) => k + 1);
    setSimResult(undefined);
    try {
      await engine.resetCode(courseId, lessonId);
      setSaveState("saved");
    } catch {
      setSaveState("error");
    }
  };

  const lessons = course?.lessons ?? [];
  const index = lessons.findIndex((l) => l.id === lessonId);
  const prev = index > 0 ? lessons[index - 1] : undefined;
  const next = index >= 0 && index < lessons.length - 1 ? lessons[index + 1] : undefined;
  const count = courseProgress(lessons, (id) => !!progress[id]?.completed);
  const numbers = lessonNumbers(lessons);

  const completed = !!progress[lessonId]?.completed;

  // --- bookmarks (courses that turn them on) ---
  const bookmarkedHere = bookmark?.lessonId === lessonId;
  const bookmarkIndex = bookmark ? lessons.findIndex((l) => l.id === bookmark.lessonId) : -1;
  const toggleBookmark = async () => {
    setBookmarkError(false);
    try {
      if (bookmarkedHere) {
        await engine.deleteBookmark(courseId);
        setBookmark(undefined);
      } else {
        const el = lessonTextRef.current;
        const room = el ? el.scrollHeight - el.clientHeight : 0;
        const scroll = el && room > 0 ? el.scrollTop / room : 0;
        await engine.setBookmark(courseId, lessonId, scroll);
        setBookmark({ lessonId, scroll, updatedAt: new Date().toISOString() });
      }
    } catch (e) {
      console.error("bookmark failed", e);
      setBookmarkError(true);
    }
  };
  const goToBookmark = () => {
    if (!bookmark) return;
    pendingScroll.current = { lessonId: bookmark.lessonId, scroll: bookmark.scroll };
    onOpenLesson(bookmark.lessonId);
  };
  const goNext = next ? () => onOpenLesson(next.id) : undefined;

  // Marking vocab words splits the text, so find has to search again.
  const findKey = `${lesson?.markdown ?? ""}\n${vocab.entries.map((e) => e.term).join("\n")}`;

  const lessonPane = (
    <div className="flex h-full flex-col">
      <FindBar target={lessonTextRef} contentKey={findKey} enabled={!scratchpadOpen && !vocabOpen} />
      <div ref={lessonTextRef} className="min-h-0 flex-1 overflow-auto px-6 py-5">
        {lesson ? (
          <>
            {lesson.optional && <OptionalBadge />}
            {progress[lesson.id]?.completed && (
              <p className="mb-3 inline-block rounded bg-emerald-950 px-2 py-0.5 text-xs text-emerald-300">✓ Completed</p>
            )}
            {lesson.problems && lesson.problems.length > 0 && (
              <div className="mb-4 rounded border border-amber-800 bg-amber-950/40 p-3 text-xs text-amber-200">
                This lesson has problems and can't be graded:
                <ul className="mt-1 list-disc pl-5">
                  {lesson.problems.map((p) => (
                    <li key={p}>{p}</li>
                  ))}
                </ul>
              </div>
            )}
            <Markdown media={{ courseId, lessonId: lesson.id }} vocab={vocab.entries}>{lesson.markdown}</Markdown>
          </>
        ) : (
          <p className="text-sm text-zinc-500">Loading…</p>
        )}
      </div>
    </div>
  );

  return (
    <div className="flex h-full flex-col">
      <header className="flex h-11 shrink-0 items-center gap-3 border-b border-zinc-800 bg-zinc-950 px-3 text-sm">
        <button onClick={onHome} className="rounded px-2 py-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100">
          ← {backLabel}
        </button>
        <span className="truncate text-zinc-500">{course?.title}</span>
        <span className="text-zinc-700">/</span>
        <select
          value={lessonId}
          onChange={(e) => onOpenLesson(e.target.value)}
          className="max-w-xs truncate rounded bg-transparent px-1 py-1 font-medium text-zinc-100 hover:bg-zinc-800"
        >
          {lessons.map((l, i) => (
            <option key={l.id} value={l.id}>
              {progress[l.id]?.completed ? "✓ " : ""}
              {lessonLabel(l, numbers[i])}
              {course?.bookmarks && bookmark?.lessonId === l.id ? " (bookmarked)" : ""}
            </option>
          ))}
        </select>
        <span className="shrink-0 text-xs text-zinc-500" title={optionalNote(count)}>
          {count.done}/{count.total} done
        </span>
        <div className="ml-auto flex items-center gap-1">
          {course?.bookmarks && (
            <>
              {bookmark && !bookmarkedHere && bookmarkIndex >= 0 && (
                <button
                  onClick={goToBookmark}
                  title={`Go to your bookmark: ${lessons[bookmarkIndex].title}`}
                  className="rounded px-2 py-1 text-xs text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
                >
                  Go to bookmark{numbers[bookmarkIndex] ? ` (${numbers[bookmarkIndex]})` : ""}
                </button>
              )}
              <button
                onClick={toggleBookmark}
                disabled={!lesson}
                aria-pressed={bookmarkedHere}
                title={
                  bookmarkError
                    ? "Couldn't save the bookmark. Try again."
                    : bookmarkedHere
                      ? "Remove your bookmark from this lesson"
                      : bookmark
                        ? "Move your bookmark here, to this lesson and how far you've scrolled"
                        : "Bookmark this lesson and how far you've scrolled, to come back to it later"
                }
                className={`flex items-center gap-1.5 rounded px-2 py-1 text-xs hover:bg-zinc-800 ${
                  bookmarkError ? "text-red-400" : bookmarkedHere ? "text-amber-300" : "text-zinc-400 hover:text-zinc-100"
                }`}
              >
                <BookmarkIcon filled={bookmarkedHere} />
                {bookmarkedHere ? "Bookmarked" : "Bookmark"}
              </button>
              <span className="mx-1 h-4 w-px bg-zinc-800" />
            </>
          )}
          <button
            onClick={() => setVocabOpen(true)}
            title="Your words for this course. To add one, select it in the lesson."
            className="rounded px-2 py-1 text-xs text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
          >
            Vocab
          </button>
          {caps?.scratchpad && (
            <button
              onClick={() => setScratchpadOpen(true)}
              title="Open the scratchpad to try code freely"
              className="flex items-center gap-1.5 rounded px-2 py-1 text-xs text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
            >
              <span className="font-mono text-[11px] text-indigo-300">&gt;_</span> Scratchpad
            </button>
          )}
          {caps?.telemetry && lesson && (
            <InsightsButton
              courseId={courseId}
              lessonId={lesson.id}
              flush={async () => {
                await telemetry.current?.flush();
              }}
              onAllowedChange={setTelemetryOn}
              onCleared={() => {
                telemetry.current?.discard();
                setTelemetryEpoch((e) => e + 1);
              }}
            />
          )}
          <span className="mx-1 h-4 w-px bg-zinc-800" />
          <NavButton disabled={!prev} onClick={() => prev && onOpenLesson(prev.id)}>
            ‹ Prev
          </NavButton>
          <NavButton disabled={!next} onClick={() => next && onOpenLesson(next.id)}>
            Next ›
          </NavButton>
        </div>
      </header>

      {isDocker && lesson && (
        <DockerStatusBanner key={courseId} courseId={courseId} needsCompose={!!lesson.docker?.compose_file} onStatus={setDockerStatus} />
      )}
      {loadError ? (
        <div className="p-6 text-red-400">{loadError}</div>
      ) : isArticle && lesson ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <FindBar target={lessonTextRef} contentKey={findKey} enabled={!scratchpadOpen && !vocabOpen} />
          <div ref={lessonTextRef} className="min-h-0 flex-1 overflow-auto">
            <article className="mx-auto max-w-3xl px-8 py-10">
              {lesson.optional && <OptionalBadge />}
              <Markdown media={{ courseId, lessonId: lesson.id }} vocab={vocab.entries}>{lesson.markdown}</Markdown>
              <div className="mt-10 flex items-center justify-between gap-4 border-t border-zinc-800 pt-6">
                {completed ? (
                  <span className="text-sm text-emerald-400">✓ Completed</span>
                ) : (
                  <button
                    onClick={markComplete}
                    disabled={marking}
                    className="rounded bg-indigo-600 px-4 py-2 text-sm font-medium hover:bg-indigo-500 disabled:opacity-40"
                  >
                    {marking ? "Saving…" : "Mark Complete"}
                  </button>
                )}
                {runError && <span className="text-sm text-red-400">{runError}</span>}
                {completed && goNext && (
                  <button onClick={goNext} className="rounded bg-emerald-600 px-4 py-2 text-sm font-medium hover:bg-emerald-500">
                    Next lesson →
                  </button>
                )}
              </div>
            </article>
          </div>
        </div>
      ) : isQuiz && lesson ? (
        <Group orientation="horizontal" className="min-h-0 flex-1">
          <Panel id="lesson" defaultSize={lesson.diagram ? "35" : "50"} minSize="25">
            {lessonPane}
          </Panel>
          <Separator className="w-px bg-zinc-800 transition-colors hover:bg-indigo-500 data-[separator=active]:bg-indigo-500" />
          <Panel id="quiz" minSize="30">
            <QuizPanel
              key={`${courseId}/${lessonId}`}
              questions={lesson.questions ?? []}
              diagram={lesson.diagram}
              initialAnswers={quizSaved?.answers}
              initialTried={quizSaved?.tried}
              completed={completed}
              onSubmit={submitAnswers}
              onCheck={lesson.immediateFeedback ? checkAnswer : undefined}
              onProgress={lesson.saveProgress ? saveQuizProgress : undefined}
              onNext={goNext}
            />
          </Panel>
        </Group>
      ) : (
        <Group orientation="horizontal" className="min-h-0 flex-1">
          <Panel id="lesson" defaultSize="42" minSize="20">
            {lessonPane}
          </Panel>
          <Separator className="w-px bg-zinc-800 transition-colors hover:bg-indigo-500 data-[separator=active]:bg-indigo-500" />
          <Panel id="work" minSize="30">
            <Group orientation="vertical">
              <Panel id="editor" defaultSize="65" minSize="20">
                <div className="flex h-full flex-col">
                  <div className="flex h-10 shrink-0 items-center gap-2 border-b border-zinc-800 bg-zinc-950 px-3 text-sm">
                    <span className="rounded bg-zinc-800 px-2 py-0.5 font-mono text-xs text-zinc-300">
                      {isDesign ? "architecture" : isLab ? "docker lab" : multiFile ? `${Object.keys(files).length || (lesson?.files?.length ?? 0)} files` : `solution.${extension(lesson?.language)}`}
                    </span>
                    <SaveIndicator state={saveState} />
                    <div className="ml-auto flex items-center gap-2">
                      {lesson && !confirmReset && (
                        <AskClaudeButton
                          lesson={lesson}
                          courseTitle={course?.title}
                          files={
                            multiFile
                              ? Object.fromEntries(Object.entries(files).filter(([path]) => !readOnlyFiles.has(path)))
                              : { [isDesign ? "architecture.json" : `solution.${extension(lesson.language)}`]: code }
                          }
                          grade={isDesign ? undefined : grade}
                          output={isDesign ? [] : output}
                          runError={runError}
                        />
                      )}
                      {isLab ? null : confirmReset ? (
                        <>
                          <span className="text-xs text-zinc-400">Replace your {isDesign ? "diagram" : "code"} with the starter?</span>
                          <button onClick={reset} className="rounded bg-red-700 px-2 py-1 text-xs hover:bg-red-600">
                            Reset
                          </button>
                          <button onClick={() => setConfirmReset(false)} className="rounded px-2 py-1 text-xs text-zinc-400 hover:bg-zinc-800">
                            Cancel
                          </button>
                        </>
                      ) : (
                        <button
                          onClick={() => setConfirmReset(true)}
                          disabled={!lesson || running}
                          className="rounded px-2 py-1 text-xs text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100 disabled:opacity-40"
                        >
                          Reset
                        </button>
                      )}
                      {/* Stop sits beside Run (not in its place) so a double-click can't restart the run. */}
                      {running && !isDesign && (
                        <button onClick={() => cancelRef.current?.()} className="rounded bg-red-700 px-3 py-1 font-medium hover:bg-red-600">
                          Stop
                        </button>
                      )}
                      {runnable && (
                        <button
                          onClick={runCode}
                          disabled={running}
                          title="Run your code and show its output, without the tests (⇧⌘ Enter)"
                          className="rounded border border-zinc-700 px-3 py-1 font-medium text-zinc-200 hover:bg-zinc-800 disabled:opacity-40"
                        >
                          ▷ Run
                        </button>
                      )}
                      <button
                        onClick={submit}
                        disabled={
                          running ||
                          !lesson ||
                          !!lesson.problems?.length ||
                          dockerDown ||
                          (isLab && (labState === "resetting" || labState === "cleaning"))
                        }
                        title={dockerDown ? "Start Docker to build and check this lesson" : "⌘ Enter"}
                        className="rounded bg-indigo-600 px-3 py-1 font-medium hover:bg-indigo-500 disabled:opacity-40"
                      >
                        {isDesign
                          ? running
                            ? "Simulating…"
                            : chaos.nodes.length + chaos.edges.length > 0
                              ? "⚡ Run experiment"
                              : lesson?.simulation?.kind === "fencing"
                                ? "▶ Run Scenario"
                                : "▶ Simulate Traffic"
                          : isLab
                            ? running
                              ? "Verifying…"
                              : "✓ Verify My Fix"
                            : isDocker
                              ? running
                                ? lesson?.docker?.mode === "dockerfile_lint"
                                  ? "Checking…"
                                  : "Building…"
                                : lesson?.docker?.mode === "dockerfile_lint"
                                  ? "▶ Check Dockerfile"
                                  : "▶ Build & Test"
                              : running
                                ? "Running…"
                                : "▶ Run tests"}
                      </button>
                    </div>
                  </div>
                  <div className="min-h-0 flex-1">
                    {lesson && isDesign && (
                      <div className="flex h-full flex-col">
                        <div className="min-h-0 flex-1">
                          <SystemCanvas
                            key={`${courseId}/${lessonId}/${canvasKey}`}
                            initial={code}
                            onChange={onCodeChange}
                            result={simStale ? undefined : simResult}
                            frame={simResult && !simStale && !running ? simResult.timeline.frames[frame] : undefined}
                            running={running}
                            budget={lesson.maxBudget}
                            chaos={chaos}
                            onChaosChange={changeChaos}
                            scenario={lesson.simulation}
                          />
                        </div>
                        {simResult && !simStale && !running && (
                          <TimelineScrubber
                            timeline={simResult.timeline}
                            frame={Math.min(frame, frameCount - 1)}
                            onFrame={(f) => {
                              setPlaying(false);
                              setFrame(f);
                            }}
                            playing={playing}
                            onTogglePlay={() => {
                              if (!playing && frame >= frameCount - 1) setFrame(0);
                              setPlaying((p) => !p);
                            }}
                          />
                        )}
                      </div>
                    )}
                    {lesson && isLab && (
                      <LabPanel
                        spec={lesson.docker}
                        available={dockerStatus?.available}
                        state={labState}
                        passed={!!grade?.passed}
                        live={labLive}
                        error={labError}
                        onReset={() => void labJob("reset")}
                        onClean={() => void labJob("clean")}
                      />
                    )}
                    {lesson && multiFile && (
                      <div className="flex h-full">
                        <nav className="w-48 shrink-0 overflow-auto border-r border-zinc-800 bg-zinc-950" aria-label="Files">
                          <div className="px-3 pt-2 pb-1 text-[10px] font-medium tracking-wide text-zinc-500 uppercase">Files</div>
                          <FileTree
                            files={[...(lesson.files ?? []), ...addedPaths.map((path) => ({ path }))]}
                            active={activeFile}
                            onOpen={openFile}
                            renderActions={
                              canAddFiles
                                ? (f) =>
                                    lessonPaths.has(f.path) ? null : (
                                      <button
                                        onClick={() => deleteFile(f.path)}
                                        title="Delete this file (you added it)"
                                        aria-label={`Delete ${f.path}`}
                                        className="rounded px-1 text-xs text-zinc-600 opacity-0 group-hover:opacity-100 hover:bg-zinc-800 hover:text-red-400 focus:opacity-100"
                                      >
                                        ✕
                                      </button>
                                    )
                                : undefined
                            }
                          />
                          {canAddFiles &&
                            (newFileName === undefined ? (
                              <button
                                onClick={() => setNewFileName("")}
                                className="mx-1 mt-1 rounded px-2 py-1 text-left text-xs text-indigo-300 hover:bg-zinc-900"
                              >
                                + New file
                              </button>
                            ) : (
                              <form
                                onSubmit={(e) => {
                                  e.preventDefault();
                                  addFile();
                                }}
                                className="space-y-1 px-2 pt-1 text-xs"
                              >
                                <input
                                  autoFocus
                                  value={newFileName}
                                  onChange={(e) => setNewFileName(e.target.value)}
                                  onKeyDown={(e) => e.key === "Escape" && setNewFileName(undefined)}
                                  onBlur={() => !newFileName.trim() && setNewFileName(undefined)}
                                  placeholder=".dockerignore, entrypoint.sh…"
                                  aria-label="New file name"
                                  className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono text-zinc-100 outline-none focus:border-indigo-500"
                                />
                                {newFileName.trim() && newFileProblem && <p className="text-[11px] text-amber-400">{newFileProblem}</p>}
                              </form>
                            ))}
                        </nav>
                        <div className="flex min-w-0 flex-1 flex-col">
                          <div className="flex h-8 shrink-0 items-end overflow-x-auto border-b border-zinc-800 bg-zinc-950 text-xs" role="tablist">
                            {openTabs.map((path) => (
                              <div
                                key={path}
                                role="tab"
                                aria-selected={path === activeFile}
                                className={`group flex h-full shrink-0 items-center gap-1.5 border-r border-zinc-800 pr-1 pl-3 ${
                                  path === activeFile ? "bg-[#0b0b0e] text-zinc-100" : "text-zinc-500 hover:text-zinc-300"
                                }`}
                              >
                                <button onClick={() => setActiveFile(path)} title={path} className="flex items-center gap-1.5">
                                  {path.split("/").pop()}
                                  {readOnlyFiles.has(path) && <LockIcon />}
                                </button>
                                <button
                                  onClick={() => closeTab(path)}
                                  aria-label={`Close ${path}`}
                                  disabled={openTabs.length === 1}
                                  className="rounded px-1 text-zinc-600 opacity-0 group-hover:opacity-100 hover:bg-zinc-800 hover:text-zinc-200 disabled:hidden"
                                >
                                  ✕
                                </button>
                              </div>
                            ))}
                            {readOnlyFiles.has(activeFile) && (
                              <span className="mb-1.5 ml-auto shrink-0 pr-3 text-[11px] text-amber-400/80">Read-only helper file</span>
                            )}
                          </div>
                          <div className="min-h-0 flex-1">
                            <CodeEditor
                              path={`${courseId}/${lessonId}/${activeFile}`}
                              language={languageForPath(activeFile)}
                              value={files[activeFile] ?? ""}
                              onChange={(v) => onFileChange(activeFile, v)}
                              onSubmit={submit}
                              onRun={runnable ? runCode : undefined}
                              readOnly={readOnlyFiles.has(activeFile)}
                              markers={markers[activeFile]}
                            />
                          </div>
                        </div>
                      </div>
                    )}
                    {lesson && !isDesign && !multiFile && !isLab && (
                      <CodeEditor
                        path={`${courseId}/${lessonId}/solution.${extension(lesson.language)}`}
                        language={lesson.language}
                        value={code}
                        onChange={onCodeChange}
                        onSubmit={submit}
                        onRun={runnable ? runCode : undefined}
                      />
                    )}
                  </div>
                </div>
              </Panel>
              <Separator className="h-px bg-zinc-800 transition-colors hover:bg-indigo-500 data-[separator=active]:bg-indigo-500" />
              <Panel id="output" defaultSize="35" minSize="10">
                {isDesign ? (
                  <SimulationPanel
                    result={simResult}
                    running={running}
                    error={runError}
                    maxLatencyMs={lesson?.maxLatencyMs}
                    scenario={lesson?.simulation}
                    stale={simStale && !!simResult}
                    onNext={next ? () => onOpenLesson(next.id) : undefined}
                    onSeek={(ms) => {
                      if (!simResult) return;
                      setPlaying(false);
                      setFrame(Math.min(frameCount - 1, Math.floor(ms / simResult.timeline.intervalMs)));
                    }}
                  />
                ) : (
                  <OutputPanel
                    tab={tab}
                    onTab={setTab}
                    output={output}
                    grade={grade}
                    running={running}
                    error={runError}
                    onNext={next ? () => onOpenLesson(next.id) : undefined}
                    topology={isDocker ? (topology ?? grade?.docker?.topology) : undefined}
                    emptyHint={
                      isLab
                        ? "Reset the lab, fix it from your terminal, then click Verify My Fix to check it."
                        : isDocker
                          ? lesson?.docker?.mode === "dockerfile_lint"
                            ? "Check your Dockerfile with ⌘ Enter. Nothing is built."
                            : "Build & Test (⌘ Enter) builds your image, runs it, and checks it. Its output streams to Build output."
                          : undefined
                    }
                  />
                )}
              </Panel>
            </Group>
          </Panel>
        </Group>
      )}
      <VocabLayer key={`${courseId}/${lessonId}`} target={lessonTextRef} vocab={vocab} enabled={!scratchpadOpen && !vocabOpen} />
      {vocabOpen && <VocabModal courseTitle={course?.title} vocab={vocab} onClose={closeVocab} />}
      {caps?.scratchpad && (
        <ScratchpadModal
          open={scratchpadOpen}
          onClose={() => setScratchpadOpen(false)}
          onRun={() => telemetry.current?.run()}
          defaultLanguage={lesson?.language}
          lessonFiles={lesson?.kind !== "code" ? undefined : multiFile ? files : { [`solution.${extension(lesson.language)}`]: code }}
        />
      )}
    </div>
  );
}

/** A multi-file lesson's files with the learner's saved edits applied. */
function restoreFiles(l: engine.Lesson, saved: string | null): Record<string, string> {
  const files = Object.fromEntries((l.files ?? []).map((f) => [f.path, f.content]));
  let edits: Record<string, string> | undefined;
  try {
    const parsed = saved ? JSON.parse(saved) : undefined;
    if (parsed && typeof parsed.files === "object") edits = parsed.files;
  } catch {
    // Saved before the lesson became multi-file: plain code for solution.<ext>.
    const solution = l.files?.find((f) => f.path.startsWith("solution."));
    if (saved && solution) edits = { [solution.path]: saved };
  }
  for (const f of l.files ?? []) {
    if (!f.readOnly && edits && typeof edits[f.path] === "string") files[f.path] = edits[f.path];
  }
  // Files a learner added to a Docker lesson.
  if (engine.isDockerLesson(l) && edits) {
    for (const [path, content] of Object.entries(edits).slice(0, MAX_ADDED_FILES + (l.files?.length ?? 0))) {
      if (!(path in files) && typeof content === "string" && !fileNameProblem(path, files, true)) files[path] = content;
    }
  }
  return files;
}

/** What's saved and submitted for a multi-file lesson: the editable files. */
function editableFilesJSON(l: engine.Lesson, files: Record<string, string>): string {
  const editable = (l.files ?? []).filter((f) => !f.readOnly).map((f) => [f.path, files[f.path] ?? f.content]);
  if (engine.isDockerLesson(l)) {
    const own = new Set((l.files ?? []).map((f) => f.path));
    for (const [path, content] of Object.entries(files)) if (!own.has(path)) editable.push([path, content]); // added by the learner
  }
  return JSON.stringify({ files: Object.fromEntries(editable) });
}

interface SavedQuiz {
  answers: (engine.QuizResponse | null)[];
  tried?: number[][];
}

function parseQuizAnswers(saved: string | null): SavedQuiz | undefined {
  try {
    const parsed = saved ? JSON.parse(saved) : undefined;
    if (Array.isArray(parsed?.answers)) {
      const tried = Array.isArray(parsed.tried) ? parsed.tried.map((t: unknown) => (Array.isArray(t) ? t : [])) : undefined;
      return { answers: parsed.answers, tried };
    }
    if (typeof parsed?.answer === "number") return { answers: [parsed.answer] }; // older single-answer saves
  } catch {
    // not saved, or not JSON
  }
  return undefined;
}

/** Where a Docker lesson's Dockerfile is, relative to the lesson's files. */
function dockerfilePath(spec?: engine.DockerSpec) {
  const dir = spec?.context_dir && spec.context_dir !== "." ? spec.context_dir.replace(/\/$/, "") + "/" : "";
  return dir + (spec?.dockerfile || "Dockerfile");
}

function extension(language?: string) {
  return ({ python: "py", javascript: "js", go: "go", c: "c", rust: "rs", assembly: "s" } as Record<string, string>)[language ?? ""] ?? "txt";
}

function SaveIndicator({ state }: { state: SaveState }) {
  const label = { saved: "Saved", unsaved: "Editing…", saving: "Saving…", error: "Couldn't save" }[state];
  return <span className={`text-xs ${state === "error" ? "text-red-400" : "text-zinc-500"}`}>{label}</span>;
}

function OptionalBadge() {
  return (
    <p className="mr-2 mb-3 inline-block rounded bg-zinc-800 px-2 py-0.5 text-xs text-zinc-300" title="You can finish the course without this lesson">
      Optional
    </p>
  );
}

function NavButton({ disabled, onClick, children }: { disabled: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      disabled={disabled}
      onClick={onClick}
      className="rounded px-2 py-1 text-zinc-300 hover:bg-zinc-800 disabled:text-zinc-700 disabled:hover:bg-transparent"
    >
      {children}
    </button>
  );
}
