import type { DockerSpec, LabStatus } from "../../lib/engine";

interface Props {
  spec?: DockerSpec;
  /** Docker is running (undefined while checking). */
  available?: boolean;
  state: LabState;
  /** The last Verify My Fix passed. */
  passed?: boolean;
  /** The lab's containers as they are now. */
  live?: LabStatus;
  error?: string;
  onReset: () => void;
  onClean: () => void;
}

export type LabState = "idle" | "resetting" | "ready" | "cleaning" | "cleaned";

interface LabSetup {
  networks?: { name: string }[];
  volumes?: { name: string }[];
  containers?: { name: string; image: string }[];
}

/**
 * Takes the editor's place in a daemon_verify lab: learners work in their own
 * terminal, so this sets the lab up, lists what it creates, and tears it down.
 */
export function LabPanel({ spec, available, state, passed, live, error, onReset, onClean }: Props) {
  const setup = ((spec?.daemon_verify as { setup?: LabSetup } | undefined)?.setup ?? {}) as LabSetup;
  const busy = state === "resetting" || state === "cleaning";
  const resources = [
    ...(setup.containers ?? []).map((c) => ({ kind: "container", name: c.name, detail: c.image })),
    ...(setup.networks ?? []).map((n) => ({ kind: "network", name: n.name, detail: "" })),
    ...(setup.volumes ?? []).map((v) => ({ kind: "volume", name: v.name, detail: "" })),
  ];

  return (
    <div className="h-full overflow-auto bg-[#0b0b0e] p-6 text-sm">
      <div className="max-w-xl space-y-5">
        <div>
          <h2 className="text-base font-semibold text-zinc-100">Hands-on lab</h2>
          <p className="mt-1 text-zinc-400">
            This lesson runs on your own Docker. Set up the lab, then open a terminal and fix it with the <code className="font-mono text-zinc-200">docker</code>{" "}
            CLI. When you think it's fixed, click <span className="text-zinc-200">Verify My Fix</span>.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={onReset}
            disabled={busy || available === false}
            className="rounded bg-indigo-600 px-3 py-1.5 font-medium hover:bg-indigo-500 disabled:opacity-40"
          >
            {state === "resetting" ? "Setting up…" : state === "ready" ? "↺ Reset Lab Environment" : "Reset Lab Environment"}
          </button>
          <button
            onClick={onClean}
            disabled={busy || available === false}
            title="Remove the lab's containers, networks, and volumes"
            className="rounded border border-zinc-700 px-3 py-1.5 text-zinc-300 hover:bg-zinc-800 disabled:opacity-40"
          >
            {state === "cleaning" ? "Removing…" : "Remove lab"}
          </button>
          <span className="text-xs text-zinc-500">
            {available === false
              ? "Start Docker to use this lab."
              : passed && state !== "cleaned"
                ? "Fixed! The lab is removed when you leave this lesson."
                : state === "ready"
                  ? "The lab is ready. Over to your terminal."
                  : state === "cleaned"
                    ? "Lab removed."
                    : "Resetting recreates everything in its broken starting state."}
          </span>
        </div>
        {error && <p className="rounded border border-red-900 bg-red-950/40 p-2 text-xs text-red-300">{error}</p>}

        {resources.length > 0 && (
          <div>
            <h3 className="mb-1.5 text-xs font-medium tracking-wide text-zinc-500 uppercase">What the lab creates</h3>
            <ul className="divide-y divide-zinc-900 rounded border border-zinc-800">
              {resources.map((r) => (
                <li key={`${r.kind}:${r.name}`} className="flex items-baseline gap-3 px-3 py-1.5">
                  <span className="w-16 shrink-0 text-xs text-zinc-500">{r.kind}</span>
                  <span className="font-mono text-zinc-200">{r.name}</span>
                  {r.detail && <span className="truncate font-mono text-xs text-zinc-500">{r.detail}</span>}
                  {r.kind === "container" && live && <ContainerState status={live.containers.find((c) => c.name === r.name)} />}
                </li>
              ))}
            </ul>
            <p className="mt-1.5 text-[11px] text-zinc-500">
              Only these names are touched when the lab is reset or removed, so your other containers are safe.
            </p>
          </div>
        )}

        {live && (
          <p className="-mt-2 text-[11px] text-zinc-500">Container states update every few seconds as you work in your terminal.</p>
        )}

        <div className="rounded border border-zinc-800 bg-zinc-950 p-3 font-mono text-xs text-zinc-400">
          <div className="mb-1 font-sans text-[10px] tracking-wide text-zinc-500 uppercase">Try first</div>
          <div>
            <span className="text-zinc-600">$</span> docker ps -a --filter name=fk-
          </div>
        </div>
      </div>
    </div>
  );
}

/** A lab container's state, like the STATUS column of docker ps. */
function ContainerState({ status }: { status?: LabStatus["containers"][number] }) {
  if (!status?.exists) return <span className="ml-auto shrink-0 text-xs text-zinc-600">not created</span>;
  const running = status.state === "running";
  const tone =
    status.health === "unhealthy" || !running ? "text-amber-400" : status.health === "starting" ? "text-sky-400" : "text-emerald-400";
  return (
    <span className={`ml-auto flex shrink-0 items-center gap-1.5 text-xs ${tone}`} title={status.networks?.length ? `networks: ${status.networks.join(", ")}` : undefined}>
      <span className={`h-1.5 w-1.5 rounded-full ${running ? "bg-current" : "border border-current"}`} />
      {status.state}
      {status.health ? ` (${status.health})` : ""}
    </span>
  );
}
