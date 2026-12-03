import { useEffect, useState } from "react";
import * as engine from "../../lib/engine";
import { formatBytes } from "./format";

/**
 * Docker's build cache size, with a way to clear it. Lesson builds add to
 * the cache, but it's shared with every other project built on this
 * machine, so clearing asks first and says so.
 */
export function BuildCacheControl() {
  const [cache, setCache] = useState<engine.BuildCache>();
  const [confirming, setConfirming] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [message, setMessage] = useState<string>();

  useEffect(() => {
    engine.buildCache().then(setCache, () => {});
  }, []);

  if (!cache || cache.totalBytes === 0) return null;

  const clear = async () => {
    setConfirming(false);
    setClearing(true);
    setMessage(undefined);
    try {
      const after = await engine.clearBuildCache();
      setCache(after);
      setMessage(`Freed ${formatBytes(after.freedBytes)}.`);
    } catch (e) {
      setMessage(e instanceof Error ? e.message : String(e));
    } finally {
      setClearing(false);
    }
  };

  return (
    <div className="flex flex-wrap items-center gap-2 border-t border-zinc-900 pt-2 text-[11px] text-zinc-500">
      <span title="Docker keeps layers from earlier builds so rebuilding is fast">
        Docker's build cache: {formatBytes(cache.totalBytes)}
        {cache.reclaimableBytes < cache.totalBytes ? ` (${formatBytes(cache.reclaimableBytes)} unused)` : ""}
      </span>
      {confirming ? (
        <>
          <span className="text-zinc-400">This clears it for every project on this machine, so their next builds start from scratch.</span>
          <button onClick={clear} className="rounded bg-red-800 px-2 py-0.5 text-zinc-100 hover:bg-red-700">
            Clear {formatBytes(cache.reclaimableBytes)}
          </button>
          <button onClick={() => setConfirming(false)} className="rounded px-2 py-0.5 hover:bg-zinc-800">
            Cancel
          </button>
        </>
      ) : (
        <button
          onClick={() => setConfirming(true)}
          disabled={clearing || cache.reclaimableBytes === 0}
          className="rounded px-2 py-0.5 text-zinc-400 underline hover:text-zinc-200 disabled:no-underline disabled:opacity-50"
        >
          {clearing ? "Clearing…" : "Free up space"}
        </button>
      )}
      {message && <span className="text-zinc-400">{message}</span>}
    </div>
  );
}
