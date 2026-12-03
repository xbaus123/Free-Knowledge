// Lesson media: images and videos in a lesson's assets/ folder (or the
// course's shared one), served by the engine, plus the learner's choice
// about loading remote media from the internet.
import { useEffect, useState, useSyncExternalStore } from "react";
import { engineInfo, type EngineInfo } from "./engine";

/** Where a lesson's relative media paths point. */
export interface MediaContext {
  courseId: string;
  lessonId: string;
  /** Bump to reload media after its files change (the Studio, after an upload). */
  rev?: number;
}

const VIDEO_EXT = /\.(mp4|webm)$/i;
const MEDIA_EXT = /\.(png|jpe?g|gif|webp|avif|svg|mp4|webm)$/i;

export const isVideoPath = (p: string) => VIDEO_EXT.test(p.split(/[?#]/)[0]);

/** File types the engine serves and the Studio accepts. */
export const MEDIA_ACCEPT = "image/png,image/jpeg,image/gif,image/webp,image/avif,image/svg+xml,video/mp4,video/webm";
export const isMediaFileName = (name: string) => MEDIA_EXT.test(name);

export type ResolvedMedia =
  | { kind: "local"; url: string; video: boolean }
  | { kind: "remote"; url: string; video: boolean }
  | { kind: "unsupported"; src: string };

/** Resolves a Markdown image target to something the page can load. */
export function resolveMedia(src: string, ctx: MediaContext | undefined, info: EngineInfo | undefined): ResolvedMedia {
  const video = isVideoPath(src);
  if (/^https?:\/\//i.test(src)) return { kind: "remote", url: src, video };
  let path = src.replace(/^\.\//, "").split(/[?#]/)[0];
  try {
    path = decodeURIComponent(path);
  } catch {
    // Not percent-encoded after all: use it as written.
  }
  if (!ctx || !info) return { kind: "unsupported", src };
  const enc = (p: string) => p.split("/").map(encodeURIComponent).join("/");
  const token = `?token=${encodeURIComponent(info.token)}${ctx.rev ? `&v=${ctx.rev}` : ""}`;
  const course = `${info.baseUrl}/courses/${encodeURIComponent(ctx.courseId)}`;
  if (path.startsWith("assets/")) {
    return { kind: "local", video, url: `${course}/lessons/${encodeURIComponent(ctx.lessonId)}/assets/${enc(path.slice(7))}${token}` };
  }
  if (path.startsWith("../assets/")) {
    return { kind: "local", video, url: `${course}/assets/${enc(path.slice(10))}${token}` };
  }
  return { kind: "unsupported", src };
}

/** The engine's address and token, once known. */
export function useEngineInfo(): EngineInfo | undefined {
  const [info, setInfo] = useState<EngineInfo>();
  useEffect(() => {
    let live = true;
    engineInfo()
      .then((i) => live && setInfo(i))
      .catch(console.error);
    return () => {
      live = false;
    };
  }, []);
  return info;
}

// --- loading remote media (off by default: the app works offline and
// doesn't contact other sites unless the learner says so) ---

const REMOTE_KEY = "fk:load-remote-media";
const listeners = new Set<() => void>();

export function remoteMediaAllowed(): boolean {
  try {
    return localStorage.getItem(REMOTE_KEY) === "1";
  } catch {
    return false;
  }
}

export function setRemoteMediaAllowed(allowed: boolean) {
  try {
    if (allowed) localStorage.setItem(REMOTE_KEY, "1");
    else localStorage.removeItem(REMOTE_KEY);
  } catch {
    // Storage unavailable: the choice lasts for this session only.
  }
  listeners.forEach((l) => l());
}

function subscribe(l: () => void) {
  listeners.add(l);
  const onStorage = (e: StorageEvent) => e.key === REMOTE_KEY && l();
  window.addEventListener("storage", onStorage);
  return () => {
    listeners.delete(l);
    window.removeEventListener("storage", onStorage);
  };
}

/** Whether lessons load images and videos from the internet. */
export function useRemoteMediaAllowed(): boolean {
  return useSyncExternalStore(subscribe, remoteMediaAllowed);
}
