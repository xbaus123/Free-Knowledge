// Client for the Go engine sidecar. Connection details (including the
// per-launch auth token) come from the Rust side via `engine_info`.
import { invoke, isTauri } from "@tauri-apps/api/core";

export type Phase = "compile" | "run";

export interface RunRequest {
  language: string;
  code: string;
  stdin?: string;
  timeoutMs?: number;
  /** Extra files beside the program (path → content), importable by it. */
  files?: Record<string, string>;
}

export interface RunResult {
  phase: Phase;
  exitCode: number;
  stdout: string;
  stderr: string;
  timedOut: boolean;
  truncated: boolean;
  durationMs: number;
  error?: string;
}

export interface RuntimeInfo {
  id: string;
  name: string;
  file: string;
  requires: string;
  available: boolean;
  path?: string;
  /** What isn't installed: usually `requires`, or "Rosetta". */
  missing?: string;
}

export interface Health {
  status: string;
  version: string;
}

export interface LessonSummary {
  /** Code lessons: every language used, primary first. */
  languages?: string[];
  id: string;
  title: string;
  language: string;
  kind: string;
  /** Doesn't count toward finishing the course. */
  optional?: boolean;
  problems?: string[];
}

export interface Course {
  id: string;
  title: string;
  description: string;
  author?: string;
  version?: string;
  language?: string;
  /** Learners can bookmark where they are, without completing anything. */
  bookmarks?: boolean;
  /** Docker images the course's lessons need, offered for download up front. */
  precacheImages?: string[];
  /** Lessons can show media from the course's shared assets/ folder. */
  sharedAssets?: boolean;
  source: "user" | "bundled";
  lessons: LessonSummary[];
  problems?: string[];
}

export interface Lesson extends LessonSummary {
  courseId: string;
  markdown: string;
  /** Starter code, or diagram JSON for system design lessons. */
  starter: string;
  timeoutMs: number;
  /** System design: p99 latency target. */
  maxLatencyMs?: number;
  /** System design: monthly cost limit in dollars. */
  maxBudget?: number;
  /** System design: the scenario (traffic, faults, goals, palette). */
  simulation?: SimulationConfig;
  /** Quiz: check each answer as soon as it's chosen. */
  immediateFeedback?: boolean;
  /** Quiz: answers are autosaved as they're chosen, before submit. */
  saveProgress?: boolean;
  /** Quiz questions (answers stay on the engine). */
  questions?: QuizQuestion[];
  /** Quiz: a network map. The quiz is a journey, shown one question at a time. */
  diagram?: Diagram;
  capabilities: Capabilities;
  /** Multi-file code lessons: the starting workspace. */
  files?: LessonFile[];
  /** Docker lessons: how they're graded (config.json "docker"). */
  docker?: DockerSpec;
}

/** Optional per-lesson features, from config.json. */
export interface Capabilities {
  scratchpad: boolean;
  multi_file: boolean;
  telemetry: boolean;
  read_only_files?: string[];
}

export interface LessonFile {
  path: string;
  content: string;
  readOnly?: boolean;
}

export interface QuizQuestion {
  /** Omitted for multiple choice. */
  type?: "true_false" | "written" | "click";
  /** Empty when the question is in the lesson text. */
  prompt?: string;
  /** Choice and true/false questions. */
  options?: string[];
  /** Click questions: the text or code to click on (see lib/regions.ts). */
  content?: string;
  /** Click questions: highlights content as code. */
  language?: string;
  /** Click questions: the learner selects every right part, not just one. */
  multiple?: boolean;
  /** Click questions: the parts are the devices on the quiz's diagram, not parts of content. */
  on_diagram?: boolean;
  /** Where the packet is during this question. Without one, it's where it was before. */
  scene?: Scene;
}

/** A network map above a quiz (see sidecar-go/internal/course/diagram.go). */
export interface Diagram {
  nodes: DiagramNode[];
  /** Pairs of node IDs. */
  links?: [string, string][];
}

export interface DiagramNode {
  id: string;
  label: string;
  kind?: string;
  /** The node's center, as percentages of the map. */
  x: number;
  y: number;
  /** Small text under the label, such as an IP address. */
  detail?: string;
}

export interface Scene {
  /** The node the packet is at; omitted for no packet. */
  at?: string;
  /** A different packet from the scene before: nothing moved, and no headers changed. */
  new_packet?: boolean;
  note?: string;
  packet?: PacketField[];
  /** What the device knows. Each table stays on show, by name, until a later scene replaces it. */
  tables?: SceneTable[];
}

export interface SceneTable {
  name: string;
  columns: string[];
  rows: string[][];
}

export interface PacketField {
  name: string;
  value: string;
}

/** An answer to one quiz question: an option index, the typed text of a written answer, or the parts clicked. */
export type QuizResponse = number | string | number[];

/** The parts of a system design scenario the canvas uses (see simulator.Scenario). */
export interface SimulationConfig {
  /** "" or "traffic" (default), or "fencing" for the distributed lock scenario. */
  kind?: string;
  /** Node types the canvas offers. */
  palette?: string[];
  traffic?: { requests?: number; duration_ms?: number };
  /** Schema evolution: the fixed v1 schema, and fields v2 must add. */
  schema?: { v1: SchemaField[]; new_fields?: string[] };
  [key: string]: unknown;
}

/** One field of a message schema; readers match fields by tag. */
export interface SchemaField {
  tag: number;
  name: string;
  type: "int64" | "string" | "bool";
  required?: boolean;
}

export const isDesignLesson = (l?: LessonSummary) => l?.kind === "system-design";
export const isArticleLesson = (l?: LessonSummary) => l?.kind === "article";
export const isQuizLesson = (l?: LessonSummary) => l?.kind === "quiz";
export const isDockerLesson = (l?: LessonSummary) => l?.kind === "docker";
/** A Docker lab: learners fix real containers with the docker CLI; there are no files. */
export const isDockerLab = (l?: Lesson) => l?.kind === "docker" && l.docker?.mode === "daemon_verify";

export interface SimNodeStats {
  type: string;
  label: string;
  processed: number;
  /** Servers and databases: worker pool size. */
  pool?: number;
  /** 0..1 */
  utilization: number;
  maxQueue: number;
}

export interface SimResult {
  passed: boolean;
  message: string;
  issues: { nodeId?: string; code: string; message: string }[];
  metrics: {
    requests: number;
    completed: number;
    failed: number;
    p50Ms: number;
    p95Ms: number;
    p99Ms: number;
    maxMs: number;
    durationMs: number;
    throughputPerSec: number;
    maxLatencyMs?: number;
  };
  /** Scenario-specific measurements (stale reads, queue wait, …). */
  stats: SimStat[];
  nodes: Record<string, SimNodeStats>;
  cost: CostBreakdown;
  timeline: Timeline;
  /** A chaos run: shown, but not counted as a lesson attempt. */
  experiment?: boolean;
}

export interface SimStat {
  label: string;
  value: string;
  status?: "good" | "bad";
}

export interface CostBreakdown {
  total: number;
  budget?: number;
  items: { nodeId: string; label: string; cost: number; detail?: string }[];
}

export interface FrameNode {
  /** 0..1 of the worker pool, averaged over the frame. */
  utilization: number;
  /** Requests in service at the frame's end. */
  active: number;
  /** Requests (or queued messages) waiting at the frame's end. */
  queue: number;
  down?: boolean;
  /** A short state label: a server's app version, who holds a lock. */
  badge?: string;
}

export interface Frame {
  t: number;
  nodes: Record<string, FrameNode>;
  /** Requests sent over each edge during the frame. */
  edges: Record<string, number>;
  completed: number;
  failed: number;
}

export interface SimEvent {
  t: number;
  kind: "crash" | "partition" | "failover" | "bottleneck" | "queueing" | "errors" | "data_loss" | "stale" | "throttled" | "deploy" | "lock";
  nodeId?: string;
  edgeId?: string;
  message: string;
}

export interface Timeline {
  intervalMs: number;
  frames: Frame[];
  events: SimEvent[];
}

/** Nodes to crash and edges to cut partway through a run. */
export interface Chaos {
  nodes: string[];
  edges: string[];
}

/** A node type's price and capacity, from the engine. */
export interface NodeSpec {
  type: string;
  name: string;
  cost: number;
  workers: number;
  serviceMs: number;
  minPool?: number;
  maxPool?: number;
  poolSlotCost?: number;
  replicaCost?: number;
  maxPartitions?: number;
  defaultLimit?: number;
  defaultConsumers?: number;
  maxConsumers?: number;
  defaultTtlMs?: number;
  defaultLeaseMs?: number;
}

export type TestStatus = "pass" | "fail" | "error" | "skip";

export interface TestResult {
  name: string;
  status: TestStatus;
  message?: string;
  durationMs: number;
  /** Failed equality assertions, when the harness can recover them: the call
   *  under test with its arguments, and the compared values, as source text. */
  input?: string;
  expected?: string;
  actual?: string;
}

export interface GradeResult extends RunResult {
  passed: boolean;
  tests: TestResult[];
  /** Docker lessons: the built image, the Compose topology, and container logs. */
  docker?: DockerReport;
}

export interface LessonProgress {
  completed: boolean;
  completedAt?: string;
  attempts: number;
  hasCode: boolean;
}

export interface LessonProgressDetail extends LessonProgress {
  code: string | null;
  codeUpdatedAt?: string;
}

export interface Progress {
  stats: { currentStreak: number; completedLessons: number };
  /** courseId → lessonId → progress; lessons with no activity are absent. */
  courses: Record<string, Record<string, LessonProgress>>;
  /** courseId → that course's bookmark, if it has one. */
  bookmarks?: Record<string, Bookmark>;
}

export interface Bookmark {
  lessonId: string;
  /** How far down the lesson text, from 0 (top) to 1 (bottom). */
  scroll: number;
  updatedAt: string;
}

export interface EngineInfo {
  baseUrl: string;
  wsUrl: string;
  token: string;
}

let infoPromise: Promise<EngineInfo> | undefined;
export function engineInfo(): Promise<EngineInfo> {
  // `npm run dev:web` runs the UI in a plain browser against `npm run dev:engine`,
  // on separate ports so it can run alongside `npm run tauri dev`.
  const devToken = import.meta.env.DEV && !isTauri() ? import.meta.env.VITE_FK_ENGINE_TOKEN : undefined;
  if (devToken) {
    const addr = `127.0.0.1:${import.meta.env.VITE_FK_ENGINE_PORT ?? "14210"}`;
    return Promise.resolve({ baseUrl: `http://${addr}`, wsUrl: `ws://${addr}`, token: devToken });
  }

  infoPromise ??= invoke<EngineInfo>("engine_info").catch((err) => {
    infoPromise = undefined;
    throw err;
  });
  return infoPromise;
}

export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const { baseUrl, token } = await engineInfo();
  const res = await fetch(baseUrl + path, {
    ...init,
    headers: { ...init.headers, Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
  });
  if (res.status === 204) return undefined as T;
  const body = await res.json();
  if (!res.ok) throw new EngineError(body.error ?? `engine returned ${res.status}`, res.status, body);
  return body as T;
}

/** An error response from the engine; `body` has any extra fields it sent. */
export class EngineError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly body: Record<string, unknown>,
  ) {
    super(message);
  }
}

export const health = () => request<Health>("/health");
export const runtimes = () => request<RuntimeInfo[]>("/runtimes");
export const run = (req: RunRequest) => request<RunResult>("/run", { method: "POST", body: JSON.stringify(req) });

const lessonPath = (courseId: string, lessonId: string) =>
  `/courses/${encodeURIComponent(courseId)}/lessons/${encodeURIComponent(lessonId)}`;

export const courses = () => request<Course[]>("/courses");
export const course = (id: string) => request<Course>(`/courses/${encodeURIComponent(id)}`);
export const lesson = (courseId: string, lessonId: string) => request<Lesson>(lessonPath(courseId, lessonId));
export const submit = (courseId: string, lessonId: string, code: string) =>
  request<GradeResult>(lessonPath(courseId, lessonId) + "/submit", { method: "POST", body: JSON.stringify({ code }) });

export const progress = () => request<Progress>("/progress");
export const lessonProgress = (courseId: string, lessonId: string) =>
  request<LessonProgressDetail>(lessonPath(courseId, lessonId) + "/progress");
export const saveCode = (courseId: string, lessonId: string, code: string) =>
  request<void>(lessonPath(courseId, lessonId) + "/progress/code", { method: "PUT", body: JSON.stringify({ code }) });
export const resetCode = (courseId: string, lessonId: string) =>
  request<void>(lessonPath(courseId, lessonId) + "/progress/code", { method: "DELETE" });

const bookmarkPath = (courseId: string) => `/courses/${encodeURIComponent(courseId)}/bookmark`;
export const setBookmark = (courseId: string, lessonId: string, scroll: number) =>
  request<void>(bookmarkPath(courseId), { method: "PUT", body: JSON.stringify({ lessonId, scroll }) });
export const deleteBookmark = (courseId: string) => request<void>(bookmarkPath(courseId), { method: "DELETE" });

/** A word and the meaning it has in one course: the course's own, or one the learner saved. */
export interface VocabEntry {
  /** Negative for the course's own words, which can be overridden but not changed. */
  id: number;
  term: string;
  /** Other names for the same thing. */
  aliases?: string[];
  /** Names that only count in exactly this case ("AS", "GET"). */
  exact?: string[];
  definition: string;
  /** The course has this word. With a positive id, the definition is the learner's version. */
  fromCourse?: boolean;
}

const vocabPath = (courseId: string) => `/courses/${encodeURIComponent(courseId)}/vocab`;
export const vocab = (courseId: string) => request<VocabEntry[]>(vocabPath(courseId));
/** `override` allows replacing the definition of one of the course's words. */
export const addVocab = (courseId: string, term: string, definition: string, override = false) =>
  request<VocabEntry>(vocabPath(courseId), { method: "POST", body: JSON.stringify({ term, definition, override }) });
export const updateVocab = (courseId: string, id: number, term: string, definition: string) =>
  request<VocabEntry>(`${vocabPath(courseId)}/${id}`, { method: "PUT", body: JSON.stringify({ term, definition }) });
export const deleteVocab = (courseId: string, id: number) => request<void>(`${vocabPath(courseId)}/${id}`, { method: "DELETE" });

export type Outcome = "pass" | "syntax_error" | "compile_error" | "failed_assertion" | "runtime_error" | "timeout";

/** One lesson visit's learning metrics; re-sending replaces the previous totals. */
export interface TelemetrySession {
  sessionId: string;
  startedAt: string;
  readingMs: number;
  typingMs: number;
  keystrokes: number;
  submissions: number;
  runs: number;
  outcomes: Partial<Record<Outcome, number>>;
  solved: boolean;
}

export interface Insights {
  courseId: string;
  lessonId: string;
  sessions: number;
  readingMs: number;
  typingMs: number;
  keystrokes: number;
  submissions: number;
  runs: number;
  outcomes: Partial<Record<Outcome, number>>;
  firstSeen?: string;
  timeToSolveMs?: number;
}

/** keepalive lets a save finish while the page is closing. */
export const saveTelemetry = (courseId: string, lessonId: string, session: TelemetrySession) =>
  request<void>(lessonPath(courseId, lessonId) + "/telemetry", { method: "POST", body: JSON.stringify(session), keepalive: true });
export const lessonInsights = (courseId: string, lessonId: string) => request<Insights>(lessonPath(courseId, lessonId) + "/telemetry");
export const deleteInsights = (courseId: string, lessonId: string) =>
  request<void>(lessonPath(courseId, lessonId) + "/telemetry", { method: "DELETE" });

/** Grades quiz answers: a zero-based option index (or written text) per question. */
export const submitAnswers = (courseId: string, lessonId: string, answers: QuizResponse[]) =>
  request<GradeResult>(lessonPath(courseId, lessonId) + "/submit", { method: "POST", body: JSON.stringify({ answers }) });

/** Marks an article lesson as read. */
export const completeArticle = (courseId: string, lessonId: string) =>
  request<GradeResult>(lessonPath(courseId, lessonId) + "/submit", { method: "POST", body: "{}" });

/** Sends a burst of traffic through a system design diagram and grades it. */
export const simulate = (courseId: string, lessonId: string, graphJson: string, chaos?: Chaos) =>
  request<SimResult>("/simulate", {
    method: "POST",
    body: `{"course":${JSON.stringify(courseId)},"lesson":${JSON.stringify(lessonId)},"graph":${graphJson},"chaos":${JSON.stringify(chaos ?? {})}}`,
  });

let catalogPromise: Promise<NodeSpec[]> | undefined;
/** Node prices and capacities (fetched once). */
export function simCatalog(): Promise<NodeSpec[]> {
  catalogPromise ??= request<NodeSpec[]>("/simulate/catalog").catch((e) => {
    catalogPromise = undefined;
    throw e;
  });
  return catalogPromise;
}

/** Checks one answer of a quiz with immediate feedback (not recorded as an attempt). */
export const checkAnswer = (courseId: string, lessonId: string, question: number, answer: QuizResponse) =>
  request<TestResult>(lessonPath(courseId, lessonId) + "/check", { method: "POST", body: JSON.stringify({ question, answer }) });

/** Polls /health until the engine answers, since it starts alongside the window. */
export async function waitForEngine(timeoutMs = 10_000): Promise<Health> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      return await health();
    } catch (err) {
      if (Date.now() > deadline) throw err;
      await new Promise((r) => setTimeout(r, 250));
    }
  }
}

export interface StreamHandlers {
  onOutput: (stream: "stdout" | "stderr", data: string, phase: Phase) => void;
  /** Any other message the job sends before its result (e.g. pull progress). */
  onMessage?: (msg: { type: string; [key: string]: unknown }) => void;
}

export interface Streamed<T> {
  result: Promise<T>;
  cancel: () => void;
}

/** Runs code over WebSocket, streaming output as it arrives. */
export const runStreaming = (req: RunRequest, handlers: StreamHandlers) =>
  stream<RunResult>({ type: "run", ...req }, "result", handlers);

/** Grades code against a lesson's hidden tests, streaming program output. */
export const submitStreaming = (courseId: string, lessonId: string, code: string, handlers: StreamHandlers) =>
  stream<GradeResult>({ type: "submit", course: courseId, lesson: lessonId, code }, "grade", handlers);

/** Grades a multi-file lesson: the learner's editable files, path → content. */
export const submitFilesStreaming = (courseId: string, lessonId: string, files: Record<string, string>, handlers: StreamHandlers) =>
  stream<GradeResult>({ type: "submit", course: courseId, lesson: lessonId, files }, "grade", handlers);

function stream<T>(message: object, resultType: string, handlers: StreamHandlers): Streamed<T> {
  let ws: WebSocket | undefined;
  let cancelled = false;

  const result = engineInfo().then(
    ({ wsUrl, token }) =>
      new Promise<T>((resolve, reject) => {
        if (cancelled) return reject(new Error("cancelled"));
        ws = new WebSocket(`${wsUrl}/ws/run?token=${encodeURIComponent(token)}`);
        let settled = false;
        ws.onopen = () => ws!.send(JSON.stringify(message));
        ws.onmessage = (ev) => {
          const msg = JSON.parse(ev.data);
          if (msg.type === "output") handlers.onOutput(msg.stream, msg.data, msg.phase);
          else if (msg.type === resultType) {
            settled = true;
            const { type: _, ...res } = msg;
            resolve(res as T);
          } else if (msg.type === "error") {
            settled = true;
            reject(new Error(msg.error));
          } else handlers.onMessage?.(msg);
        };
        ws.onerror = () => {
          if (!settled) reject(new Error("engine connection failed"));
        };
        ws.onclose = () => {
          if (!settled) reject(new Error(cancelled ? "cancelled" : "engine closed the connection"));
        };
      }),
  );

  return {
    result,
    cancel: () => {
      cancelled = true;
      if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: "cancel" }));
      ws?.close();
    },
  };
}

// --- Docker lessons ---

export type DockerMode = "dockerfile_lint" | "docker_build" | "docker_runtime" | "daemon_verify";

/** A Docker lesson's grading setup. Only the fields the UI reads are typed; the rest pass through. */
export interface DockerSpec {
  mode: DockerMode;
  context_dir?: string;
  dockerfile?: string;
  compose_file?: string;
  service?: string;
  build_assertions?: { max_size_mb?: number; max_layers?: number; [key: string]: unknown };
  [key: string]: unknown;
}

export interface DockerReport {
  mode: DockerMode;
  session?: string;
  image?: ImageReport;
  topology?: Topology;
  /** Each container's output, by service name. */
  logs?: Record<string, string>;
}

export interface ImageLayer {
  /** "RUN", "COPY", … ("" for the base image's layers). */
  instruction: string;
  createdBy: string;
  sizeBytes: number;
  /** From the base image, not this Dockerfile. */
  base: boolean;
  /** Metadata only (ENV, EXPOSE, …): no files. */
  empty: boolean;
  /** The Dockerfile line, when it could be matched. */
  line?: number;
}

export interface ImageReport {
  ref: string;
  id: string;
  /** Uncompressed: the sum of the layers. */
  sizeBytes: number;
  contentBytes: number;
  budgetBytes?: number;
  baseImage: string;
  baseBytes: number;
  layerCount: number;
  maxLayers?: number;
  stages: number;
  layers: ImageLayer[];
  exposedPorts: string[];
  env: string[];
  user?: string;
  healthcheck: boolean;
}

export interface Topology {
  services: TopologyService[];
  networks: string[];
  volumes: string[];
}

export interface TopologyService {
  name: string;
  image?: string;
  build?: string;
  dockerfile?: string;
  ports?: string[];
  networks?: string[];
  volumes?: { source?: string; target: string; type: "volume" | "bind" | "tmpfs" }[];
  dependsOn?: string[];
  healthcheck: boolean;
  line: number;
}

export interface DockerStatus {
  available: boolean;
  version?: string;
  apiVersion?: string;
  os?: string;
  /** The `docker` command is installed (builds and Compose use it). */
  cli: boolean;
  /** `docker compose` (v2) is installed. */
  compose: boolean;
  composeVersion?: string;
  error?: string;
  /** With a course: its precache_images that aren't downloaded yet. */
  missingImages: string[];
}

export interface PullProgress {
  image: string;
  status: string;
  /** 0–100 */
  percent: number;
  done: boolean;
  error?: string;
}

export const dockerStatus = (courseId?: string) =>
  request<DockerStatus>("/docker/status" + (courseId ? `?course=${encodeURIComponent(courseId)}` : ""));

/** Parses a Compose file into services, networks, and volumes (it isn't started). */
export const composeTopology = (content: string) =>
  request<Topology>("/docker/compose/topology", { method: "POST", body: JSON.stringify({ content }) });

/** Downloads the course's precache_images that are missing; resolves with any still missing. */
export const pullCourseImages = (courseId: string, onProgress: (p: PullProgress) => void) =>
  stream<{ missingImages: string[]; error?: string }>({ type: "docker_pull", course: courseId }, "pull_done", {
    onOutput: () => {},
    onMessage: (msg) => msg.type === "pull_progress" && onProgress(msg as unknown as PullProgress),
  });

/** Recreates a lab's containers in their broken starting state, streaming Docker's output. */
export const resetLab = (courseId: string, lessonId: string, handlers: StreamHandlers) =>
  stream<object>({ type: "lab_reset", course: courseId, lesson: lessonId }, "lab_ready", handlers);

export interface LabStatus {
  /** The lab is set up (Reset Lab Environment ran and it wasn't removed). */
  exists: boolean;
  containers: {
    name: string;
    image: string;
    exists: boolean;
    /** "running", "exited", "created", … */
    state?: string;
    /** "healthy", "unhealthy", "starting" (none without a health check). */
    health?: string;
    networks?: string[];
  }[];
}

/** What's on the learner's Docker for a lab right now. */
export const labStatus = (courseId: string, lessonId: string) =>
  request<LabStatus>(`/docker/lab?course=${encodeURIComponent(courseId)}&lesson=${encodeURIComponent(lessonId)}`);

export interface BuildCache {
  totalBytes: number;
  /** Not in use by a running build: what clearing frees. */
  reclaimableBytes: number;
  /** After clearing: how much was freed. */
  freedBytes: number;
}

/** Docker's build cache (shared by everything built on this machine). */
export const buildCache = () => request<BuildCache>("/docker/build-cache");
/** Clears the unused build cache (docker builder prune --all). */
export const clearBuildCache = () => request<BuildCache>("/docker/build-cache", { method: "DELETE" });

/** Removes a lab's containers, networks, and volumes. */
export const cleanLab = (courseId: string, lessonId: string) =>
  stream<object>({ type: "lab_clean", course: courseId, lesson: lessonId }, "lab_cleaned", { onOutput: () => {} });
