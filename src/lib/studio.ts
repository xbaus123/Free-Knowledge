// Creator Studio API, plus native dialogs with browser fallbacks for
// `npm run dev:web`.
import { isTauri } from "@tauri-apps/api/core";
import { ask, message, open, save } from "@tauri-apps/plugin-dialog";
import { EngineError, engineInfo, request, type Capabilities, type Diagram, type DockerSpec, type GradeResult, type Scene, type SimResult, type SimulationConfig } from "./engine";

export interface CourseMeta {
  title: string;
  description: string;
  author: string;
  version: string;
  language?: string;
  /** Let learners bookmark where they are in the course. */
  bookmarks?: boolean;
  /** Docker images the course's lessons use, offered to learners as one download. */
  precache_images?: string[];
  /** A course-level assets/ folder whose media every lesson can show as ../assets/<file>. */
  shared_assets?: boolean;
}

/** An image or video in an assets/ folder. */
export interface Asset {
  /** Inside assets/. */
  path: string;
  size: number;
  video: boolean;
}

export interface AssetList {
  lesson: Asset[];
  /** The course's shared media (empty unless sharedAssets). */
  course: Asset[];
  sharedAssets: boolean;
}

const assetsBase = (courseId: string, lessonId: string | null) =>
  `/studio/courses/${encodeURIComponent(courseId)}` + (lessonId ? `/lessons/${encodeURIComponent(lessonId)}` : "") + "/assets";

export const listAssets = (courseId: string, lessonId: string) => request<AssetList>(assetsBase(courseId, lessonId));

/** Uploads an image or video to the lesson's assets/ (or the course's, with lessonId null). */
export async function uploadAsset(courseId: string, lessonId: string | null, file: Blob, name: string): Promise<Asset> {
  const { baseUrl, token } = await engineInfo();
  const res = await fetch(`${baseUrl}${assetsBase(courseId, lessonId)}?name=${encodeURIComponent(name)}`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/octet-stream" },
    body: file,
  });
  const body = await res.json();
  if (!res.ok) throw new EngineError(body.error ?? `engine returned ${res.status}`, res.status, body);
  return body as Asset;
}

export const deleteAsset = (courseId: string, lessonId: string | null, path: string) =>
  request<void>(`${assetsBase(courseId, lessonId)}/${path.split("/").map(encodeURIComponent).join("/")}`, { method: "DELETE" });

export type LessonType = "code" | "article" | "quiz" | "system-design" | "docker";

export interface LessonSource {
  id: string;
  /** Chosen when the lesson is created; can't change. */
  type: LessonType;
  title: string;
  /** Doesn't count toward finishing the course. */
  optional?: boolean;
  language?: string;
  timeoutMs?: number;
  /** System design: p99 latency target. */
  maxLatencyMs?: number;
  /** System design: monthly cost limit in dollars. */
  maxBudget?: number;
  /** System design: the scenario (traffic, faults, goals, palette). */
  simulation?: SimulationConfig;
  markdown: string;
  /** Code: starter code. System design: starter diagram JSON. */
  starter: string;
  tests: string;
  /** Code: reference solution. System design: solution diagram JSON. */
  reference: string;
  questions?: QuestionSource[];
  /** Quiz: a network map, which makes the quiz a step-by-step journey. */
  diagram?: Diagram;
  /** Code: every language the lesson uses, primary (`language`) first. */
  languages?: string[];
  /** Code: tests for each language after the first (the first's are `tests`). */
  languageTests?: Record<string, string>;
  /** Quiz: check each answer as soon as it's chosen. */
  immediateFeedback?: boolean;
  /** Quiz: save answers as they're chosen, so learners can leave and come back. */
  saveProgress?: boolean;
  capabilities: Capabilities;
  /** Multi-file code lessons: starting files, path → content. */
  starterFiles?: Record<string, string>;
  /** Multi-file code lessons: your solution versions of the editable files. */
  referenceFiles?: Record<string, string>;
  /** Docker lessons: how they're graded (config.json "docker"). */
  docker?: DockerSpec;
}

/** A quiz question including its answer, as authors see it. */
export interface QuestionSource {
  /** Multiple choice (default), true/false, a typed answer, or parts to click. */
  type?: QuestionType;
  prompt: string;
  /** Choice and true/false questions. */
  options: string[];
  correctIndex: number;
  /** Written questions: answers that count as right (case and spacing don't matter). */
  acceptedAnswers?: string[];
  /** Click questions: the text or code, with clickable parts in «…» (see lib/regions.ts). */
  content?: string;
  /** Click questions: highlights content as code. */
  language?: string;
  /** Click questions: learners select every right part, not just one. */
  multiple?: boolean;
  /** Click questions: the right parts, from 0. */
  correctParts?: number[];
  /** Click questions: the parts are the devices on the quiz's diagram. */
  onDiagram?: boolean;
  /** Quizzes with a diagram: where the packet is during this question. */
  scene?: Scene;
  explanation: string;
}

export type QuestionType = "choice" | "true_false" | "written" | "click";

export interface LessonCheck {
  lessonId: string;
  title: string;
  ok: boolean;
  problem?: string;
  warning?: string;
}

export interface LessonCheckDetail extends LessonCheck {
  reference?: GradeResult;
  starter?: GradeResult;
  /** System design lessons: simulator runs of solution.json and starter.json. */
  referenceSim?: SimResult;
  starterSim?: SimResult;
}

export interface ImportResult {
  id: string;
  title: string;
  lessons: number;
  replaced: boolean;
  problems?: string[];
}

const enc = encodeURIComponent;
const coursePath = (id: string) => `/studio/courses/${enc(id)}`;
const lessonPath = (courseId: string, lessonId: string) => `${coursePath(courseId)}/lessons/${enc(lessonId)}`;
const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });

export const createCourse = (meta: Partial<CourseMeta>) => request<{ id: string }>("/studio/courses", json("POST", meta));
export const updateCourse = (id: string, meta: CourseMeta, lessons?: string[]) =>
  request<void>(coursePath(id), json("PUT", { ...meta, lessons }));
export const deleteCourse = (id: string) => request<void>(coursePath(id), { method: "DELETE" });
export const copyCourse = (id: string) => request<{ id: string }>(coursePath(id) + "/copy", { method: "POST" });

export const createLesson = (courseId: string, title: string, type: LessonType, language?: string) =>
  request<{ id: string }>(coursePath(courseId) + "/lessons", json("POST", { title, type, language }));
export const lessonSource = (courseId: string, lessonId: string) => request<LessonSource>(lessonPath(courseId, lessonId));
export const saveLesson = (courseId: string, src: LessonSource) => request<void>(lessonPath(courseId, src.id), json("PUT", src));
export const deleteLesson = (courseId: string, lessonId: string) => request<void>(lessonPath(courseId, lessonId), { method: "DELETE" });
/** A language's starting files: what the Studio adds when a lesson takes on a new language. */
export interface LanguageTemplate {
  language: string;
  /** solution.<ext> */
  file: string;
  starter: string;
  tests: string;
  reference: string;
}
export const languageTemplate = (language: string) => request<LanguageTemplate>(`/studio/templates/${encodeURIComponent(language)}`);
export const checkLesson = (courseId: string, lessonId: string) =>
  request<LessonCheckDetail>(lessonPath(courseId, lessonId) + "/check", { method: "POST" });

export const exportCourse = (courseId: string, path: string) =>
  request<{ path: string; checks: LessonCheck[] }>(coursePath(courseId) + "/export", json("POST", { path }));
export const importDojo = (path: string, replace = false) => request<ImportResult>("/studio/import", json("POST", { path, replace }));

// --- dialogs ---

export async function confirmDialog(text: string, title = "FreeKnowledge"): Promise<boolean> {
  if (!isTauri()) return window.confirm(text);
  return ask(text, { title, kind: "warning" });
}

export async function infoDialog(text: string, title = "FreeKnowledge"): Promise<void> {
  if (!isTauri()) return window.alert(text);
  await message(text, { title });
}

export async function pickDojoToOpen(): Promise<string | null> {
  if (!isTauri()) return window.prompt("Path to a .dojo file");
  const picked = await open({ multiple: false, directory: false, filters: [{ name: "FreeKnowledge course", extensions: ["dojo"] }] });
  return typeof picked === "string" ? picked : null;
}

export async function pickDojoToSave(defaultName: string): Promise<string | null> {
  if (!isTauri()) return window.prompt("Save .dojo file to (absolute path)", `/tmp/${defaultName}`);
  let path = await save({ defaultPath: defaultName, filters: [{ name: "FreeKnowledge course", extensions: ["dojo"] }] });
  if (path && !path.toLowerCase().endsWith(".dojo")) path += ".dojo";
  return path;
}

/**
 * Lets the user pick a .dojo and imports it, asking before replacing an
 * existing course. Returns the result, or null if cancelled.
 */
export async function importWithPrompts(): Promise<ImportResult | null> {
  const path = await pickDojoToOpen();
  if (!path) return null;
  try {
    return await importDojo(path);
  } catch (e) {
    if (e instanceof EngineError && e.status === 409) {
      const replace = await confirmDialog(
        `You already have a course named "${e.body.title ?? e.body.id}". Replace it with the imported version? Your current copy will be deleted.`,
      );
      return replace ? importDojo(path, true) : null;
    }
    throw e;
  }
}
