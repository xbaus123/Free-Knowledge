import { useRef, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import type { Diagram, DiagramNode, PacketField, Scene, SceneTable } from "../../lib/engine";
import type { PartTone } from "./ClickableText";

/** Device kinds with an icon, in the order the Studio offers them. */
export const DEVICE_KINDS = ["laptop", "phone", "server", "printer", "switch", "router", "firewall", "cloud"] as const;

const ICONS: Record<string, ReactNode> = {
  laptop: <path d="M5 5h14v10H5zM2.5 19h19" />,
  phone: <path d="M8 3h8v18H8zM11 18h2" />,
  server: <path d="M4 4h16v7H4zM4 13h16v7H4zM7.5 7.5h.01M7.5 16.5h.01" />,
  printer: <path d="M7 9V3h10v6M7 17H4V9h16v8h-3M7 14h10v7H7z" />,
  switch: <path d="M3 8h18v8H3zM6.5 12h.01M10 12h.01M13.5 12h.01M17 12h.01" />,
  router: <path d="M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M7.5 10h9l-2.5-2.5M16.5 14h-9l2.5 2.5" />,
  firewall: <path d="M3 5h18v14H3zM3 9.7h18M3 14.3h18M9 5v4.7M15 5v4.7M12 9.7v4.6M9 14.3V19M15 14.3V19" />,
  cloud: <path d="M7 18a4 4 0 0 1-.6-7.95A5.5 5.5 0 0 1 17 9.2 4.4 4.4 0 0 1 17 18z" />,
};

const TONES: Record<PartTone, string> = {
  selected: "border-indigo-400 bg-indigo-950",
  right: "border-emerald-500 bg-emerald-950",
  wrong: "border-red-500 bg-red-950",
  tried: "border-zinc-800 bg-zinc-900 opacity-50",
};

interface Props {
  diagram: Diagram;
  /** The node the packet is at, if it's on the map. */
  at?: string;
  /** Which packet it is. The packet glides while this stays the same. */
  packetId?: number;
  label: string;
  /** Set when devices can be clicked: the answer to a question, or an author's pick. */
  onPick?: (node: number) => void;
  toneOf?: (node: number) => PartTone | undefined;
  /** Set for authors: devices can be dragged, or nudged with the arrow keys. */
  onMove?: (node: number, x: number, y: number) => void;
}

const clamp = (n: number) => Math.round(Math.min(100, Math.max(0, n)));

/** A network map with a packet on it. The packet glides when `at` changes. */
export function NetworkDiagram({ diagram, at, packetId, label, onPick, toneOf, onMove }: Props) {
  const map = useRef<HTMLDivElement>(null);
  const dragging = useRef<number | undefined>(undefined);
  const byId = new Map(diagram.nodes.map((n) => [n.id, n]));
  const here = at ? byId.get(at) : undefined;

  const drag = (e: PointerEvent) => {
    const box = map.current?.getBoundingClientRect();
    if (dragging.current === undefined || !box || !onMove) return;
    onMove(dragging.current, clamp(((e.clientX - box.left) / box.width) * 100), clamp(((e.clientY - box.top) / box.height) * 100));
  };

  const key = (e: KeyboardEvent, i: number, n: DiagramNode) => {
    const nudge = { ArrowLeft: [-2, 0], ArrowRight: [2, 0], ArrowUp: [0, -4], ArrowDown: [0, 4] }[e.key];
    if (onMove && nudge) {
      e.preventDefault();
      onMove(i, clamp(n.x + nudge[0]), clamp(n.y + nudge[1]));
    } else if (onPick && (e.key === "Enter" || e.key === " ")) {
      e.preventDefault(); // Enter would submit the quiz
      if (!e.repeat) onPick(i);
    }
  };

  return (
    <div role="group" aria-label={label} className="rounded-lg border border-zinc-800 bg-zinc-900/60 px-14 pt-14 pb-16">
      <div ref={map} className="relative h-44" onPointerMove={drag} onPointerUp={() => (dragging.current = undefined)}>
        <svg aria-hidden viewBox="0 0 100 100" preserveAspectRatio="none" className="absolute inset-0 h-full w-full overflow-visible">
          {(diagram.links ?? []).map(([a, b]) => {
            const from = byId.get(a);
            const to = byId.get(b);
            return from && to && <line key={`${a}|${b}`} x1={from.x} y1={from.y} x2={to.x} y2={to.y} stroke="#52525b" strokeWidth={2} vectorEffect="non-scaling-stroke" />;
          })}
        </svg>
        {diagram.nodes.map((n, i) => {
          const tone = toneOf?.(i);
          const active = !!onPick || !!onMove;
          return (
            <div
              key={n.id}
              role={onPick ? "button" : undefined}
              aria-pressed={onPick ? tone !== undefined && tone !== "tried" : undefined}
              aria-label={[n.label, n.detail, n.id === at && "the packet is here"].filter(Boolean).join(", ")}
              tabIndex={active ? 0 : undefined}
              onClick={onPick && (() => onPick(i))}
              onKeyDown={active ? (e) => key(e, i, n) : undefined}
              onPointerDown={
                onMove &&
                ((e) => {
                  e.currentTarget.setPointerCapture(e.pointerId);
                  dragging.current = i;
                })
              }
              style={{ left: `${n.x}%`, top: `${n.y}%` }}
              className={`group absolute flex -translate-x-1/2 -translate-y-6 flex-col items-center text-center outline-none ${
                onMove ? "cursor-grab touch-none select-none" : onPick ? "cursor-pointer" : ""
              }`}
            >
              <span
                className={`flex h-12 w-12 items-center justify-center rounded-lg border-2 transition-colors group-focus-visible:outline-2 group-focus-visible:outline-indigo-300 ${
                  tone ? TONES[tone] : `bg-zinc-900 ${onPick ? "border-zinc-500 group-hover:border-indigo-300 group-hover:bg-zinc-800" : "border-zinc-700"}`
                }`}
              >
                <svg aria-hidden viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.5} strokeLinecap="round" strokeLinejoin="round" className="h-6 w-6 text-zinc-300">
                  {ICONS[n.kind ?? ""] ?? <path d="M4 4h16v16H4z" />}
                </svg>
              </span>
              <span className={`mt-1 rounded bg-zinc-900/90 px-1 text-xs whitespace-nowrap text-zinc-200 ${tone === "tried" ? "line-through" : ""}`}>{n.label}</span>
              {n.detail && <span className="rounded bg-zinc-900/90 px-1 font-mono text-[11px] leading-4 whitespace-pre text-zinc-400">{n.detail}</span>}
            </div>
          );
        })}
        {here && (
          <div
            key={packetId}
            aria-hidden
            style={{ left: `${here.x}%`, top: `${here.y}%` }}
            className="pointer-events-none absolute -translate-x-1/2 -translate-y-[3.25rem] transition-[left,top] duration-1000 ease-in-out motion-reduce:transition-none"
          >
            <svg viewBox="0 0 24 16" className="h-5 w-7 drop-shadow-[0_0_6px_rgba(251,191,36,0.6)]" fill="#fbbf24" stroke="#451a03" strokeWidth={1.5} strokeLinejoin="round">
              <path d="M1 1h22v14H1z" />
              <path d="M1 1l11 8 11-8" fill="none" />
            </svg>
          </div>
        )}
      </div>
    </div>
  );
}

/** The scene in effect during question i: its own, or the last one before it. */
export function sceneAt(questions: { scene?: Scene }[], i: number): Scene | undefined {
  for (let j = i; j >= 0; j--) if (questions[j]?.scene) return questions[j].scene;
  return undefined;
}

/** The packet's headers, marking the ones that changed since the previous scene. */
export function PacketHeaders({ fields, before }: { fields: PacketField[]; before?: PacketField[] }) {
  return (
    <dl className="grid grid-cols-[repeat(auto-fill,minmax(12.5rem,1fr))] gap-2">
      {fields.map((f, i) => {
        const old = before?.find((b) => b.name === f.name);
        const changed = !!old && old.value !== f.value;
        return (
          <div key={i} className={`rounded border px-3 py-1.5 ${changed ? "border-amber-600 bg-amber-950/40" : "border-zinc-800 bg-zinc-900/60"}`}>
            <dt className="text-xs text-zinc-400">
              {f.name}
              {changed && <span className="ml-1.5 font-medium text-amber-300">changed</span>}
            </dt>
            <dd className="font-mono text-[13px] text-zinc-100">{f.value}</dd>
          </div>
        );
      })}
    </dl>
  );
}

/** The tables on show during question i: the latest of each name, in order of first appearance. */
export function tablesAt(questions: { scene?: Scene }[], i: number): SceneTable[] {
  const byName = new Map<string, SceneTable>();
  for (const q of questions.slice(0, i + 1)) for (const t of q.scene?.tables ?? []) byName.set(t.name, t);
  return [...byName.values()];
}

/** A device's table, marking the rows that are new since `before`. */
export function DeviceTable({ table, before }: { table: SceneTable; before?: SceneTable }) {
  const old = new Set(before?.rows.map((r) => r.join("\0")));
  return (
    <div className="overflow-x-auto rounded border border-zinc-800 bg-zinc-900/60">
      <table className="w-full text-left">
        <caption className="px-3 pt-2 pb-1 text-left text-xs font-medium text-zinc-300">{table.name}</caption>
        <thead>
          <tr className="border-b border-zinc-800 text-xs text-zinc-400">
            {table.columns.map((c, i) => (
              <th key={i} className="px-3 py-1 font-normal whitespace-nowrap">
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="font-mono text-[13px] text-zinc-100">
          {table.rows.map((r, i) => {
            const isNew = !!before && !old.has(r.join("\0"));
            return (
              <tr key={i} className={isNew ? "bg-amber-950/40" : undefined}>
                {r.map((cell, j) => (
                  <td key={j} className="px-3 py-1 whitespace-nowrap">
                    {cell}
                    {isNew && j === r.length - 1 && <span className="ml-2 font-sans text-xs font-medium text-amber-300">new</span>}
                  </td>
                ))}
              </tr>
            );
          })}
          {table.rows.length === 0 && (
            <tr>
              <td colSpan={table.columns.length} className="px-3 py-1 font-sans text-zinc-500">
                Empty
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}
