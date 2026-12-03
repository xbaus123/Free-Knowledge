import { useCallback, useEffect, useRef, useState } from "react";
import * as engine from "../../lib/engine";

interface Props {
  courseId: string;
  /** Whether this lesson needs `docker compose`. */
  needsCompose?: boolean;
  /** Reports each status check, so the workspace can disable what needs Docker. */
  onStatus?: (status: engine.DockerStatus | undefined) => void;
}

/**
 * Shown above Docker lessons: says when Docker isn't running, and offers to
 * download the course's images so the first build doesn't stall on them.
 */
export function DockerStatusBanner({ courseId, needsCompose, onStatus }: Props) {
  const [status, setStatus] = useState<engine.DockerStatus>();
  const [checking, setChecking] = useState(false);
  const [pulling, setPulling] = useState(false);
  const [progress, setProgress] = useState<Record<string, engine.PullProgress>>({});
  const [pullError, setPullError] = useState<string>();
  const cancelPull = useRef<() => void>(undefined);
  const onStatusRef = useRef(onStatus);
  onStatusRef.current = onStatus;

  const check = useCallback(async () => {
    setChecking(true);
    try {
      const s = await engine.dockerStatus(courseId);
      setStatus(s);
      onStatusRef.current?.(s);
    } catch (e) {
      const s: engine.DockerStatus = { available: false, cli: false, compose: false, missingImages: [], error: e instanceof Error ? e.message : String(e) };
      setStatus(s);
      onStatusRef.current?.(s);
    } finally {
      setChecking(false);
    }
  }, [courseId]);

  useEffect(() => {
    void check();
    return () => cancelPull.current?.();
  }, [check]);

  // While Docker is down, notice when it comes up: every 10 s, and when the
  // learner comes back to the window (e.g. after starting Docker Desktop).
  const down = status ? !status.available || !status.cli || status.os === "windows" : false;
  useEffect(() => {
    if (!down) return;
    const recheck = () => !document.hidden && void check();
    const id = window.setInterval(recheck, 10_000);
    window.addEventListener("focus", recheck);
    return () => {
      window.clearInterval(id);
      window.removeEventListener("focus", recheck);
    };
  }, [down, check]);

  const pull = async () => {
    setPulling(true);
    setPullError(undefined);
    setProgress({});
    const { result, cancel } = engine.pullCourseImages(courseId, (p) => setProgress((all) => ({ ...all, [p.image]: p })));
    cancelPull.current = cancel;
    try {
      const r = await result;
      if (r.error) setPullError(r.error);
      setStatus((s) => s && { ...s, missingImages: r.missingImages });
      if (status) onStatusRef.current?.({ ...status, missingImages: r.missingImages });
    } catch (e) {
      if (!String(e).includes("cancelled")) setPullError(e instanceof Error ? e.message : String(e));
    } finally {
      cancelPull.current = undefined;
      setPulling(false);
    }
  };

  if (!status) return null;

  if (!status.available) {
    return (
      <Banner tone="warn">
        <div className="min-w-0 flex-1">
          <p className="font-medium">Docker isn't running.</p>
          <p className="text-xs text-amber-200/70">
            Start Docker Desktop (or the Docker daemon); this notices when it's up. Until then, only Dockerfile lint lessons can be checked.
            {status.error && <span className="block truncate font-mono" title={status.error}>{status.error}</span>}
          </p>
        </div>
        <BannerButton onClick={check} disabled={checking}>
          {checking ? "Checking…" : "Check again"}
        </BannerButton>
      </Banner>
    );
  }

  const images = Object.values(progress);
  return (
    <>
      {status.os === "windows" && (
        <Banner tone="warn">
          <p className="flex-1">
            Docker is set to run Windows containers, but lessons use Linux images. Right-click Docker Desktop in the system tray and choose{" "}
            <span className="font-medium">Switch to Linux containers</span>.
          </p>
          <BannerButton onClick={check} disabled={checking}>
            Check again
          </BannerButton>
        </Banner>
      )}
      {!status.cli && (
        <Banner tone="warn">
          <p className="flex-1">
            Docker is running, but the <code className="font-mono">docker</code> command isn't installed where the app can find it, so images can't be
            built. Install the Docker CLI (Docker Desktop includes it), then restart the app.
          </p>
          <BannerButton onClick={check} disabled={checking}>
            Check again
          </BannerButton>
        </Banner>
      )}
      {status.cli && needsCompose && !status.compose && (
        <Banner tone="warn">
          <p className="flex-1">
            This lesson uses <code className="font-mono">docker compose</code>, which isn't installed. Docker Desktop includes it; on Linux, install the{" "}
            <code className="font-mono">docker-compose-plugin</code> package.
          </p>
          <BannerButton onClick={check} disabled={checking}>
            Check again
          </BannerButton>
        </Banner>
      )}
      {(status.missingImages.length > 0 || pulling || pullError || images.length > 0) && (
        <Banner tone="info">
          <div className="min-w-0 flex-1">
            {pulling ? (
              <p className="font-medium">Downloading course images…</p>
            ) : status.missingImages.length > 0 ? (
              <p>
                <span className="font-medium">
                  {status.missingImages.length} image{status.missingImages.length > 1 ? "s" : ""} this course uses {status.missingImages.length > 1 ? "aren't" : "isn't"}{" "}
                  downloaded yet.
                </span>{" "}
                <span className="text-xs text-sky-200/70">Pull them now so builds don't wait on the download: {status.missingImages.join(", ")}</span>
              </p>
            ) : (
              <p className="font-medium">Course images are downloaded.</p>
            )}
            {pullError && <p className="text-xs text-red-300">{pullError}</p>}
            {images.length > 0 && (
              <ul className="mt-1.5 grid gap-1 text-xs sm:grid-cols-2">
                {images.map((p) => (
                  <li key={p.image} className="flex items-center gap-2">
                    <span className="w-40 shrink-0 truncate font-mono" title={p.image}>
                      {p.image}
                    </span>
                    <span className="h-1.5 flex-1 overflow-hidden rounded bg-sky-950">
                      <span
                        className={`block h-full transition-[width] ${p.error ? "bg-red-500" : p.done ? "bg-emerald-500" : "bg-sky-400"}`}
                        style={{ width: `${p.done ? 100 : Math.max(2, p.percent)}%` }}
                      />
                    </span>
                    <span className="w-24 shrink-0 truncate text-sky-200/70" title={p.error ?? p.status}>
                      {p.error ? "Failed" : p.done ? "Done" : `${Math.round(p.percent)}%`}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
          {pulling ? (
            <BannerButton onClick={() => cancelPull.current?.()}>Stop</BannerButton>
          ) : status.missingImages.length > 0 ? (
            <BannerButton onClick={pull} primary>
              Pull Course Images
            </BannerButton>
          ) : (
            <BannerButton onClick={() => (setProgress({}), setPullError(undefined))}>Dismiss</BannerButton>
          )}
        </Banner>
      )}
    </>
  );
}

function Banner({ tone, children }: { tone: "warn" | "info"; children: React.ReactNode }) {
  return (
    <div
      role="status"
      className={`flex shrink-0 items-start gap-3 border-b px-4 py-2 text-sm ${
        tone === "warn" ? "border-amber-900 bg-amber-950/40 text-amber-200" : "border-sky-900 bg-sky-950/40 text-sky-200"
      }`}
    >
      {children}
    </div>
  );
}

function BannerButton({ onClick, disabled, primary, children }: { onClick: () => void; disabled?: boolean; primary?: boolean; children: React.ReactNode }) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={`shrink-0 rounded px-3 py-1 text-xs font-medium disabled:opacity-40 ${
        primary ? "bg-sky-600 text-white hover:bg-sky-500" : "border border-current/30 hover:bg-white/5"
      }`}
    >
      {children}
    </button>
  );
}
