import { useState } from "react";
import type { Diagram, DiagramNode, PacketField, Scene, SceneTable } from "../../lib/engine";
import type { QuestionSource } from "../../lib/studio";
import { DEVICE_KINDS, NetworkDiagram, sceneAt, tablesAt } from "../quiz/NetworkDiagram";
import { inputClass } from "./StudioHome";

const MAX_NODES = 16;
const MAX_FIELDS = 12;
const MAX_TABLES = 3;

const NEW_DIAGRAM: Diagram = {
  nodes: [
    { id: "laptop", label: "Laptop", kind: "laptop", x: 5, y: 50 },
    { id: "router", label: "Router", kind: "router", x: 50, y: 50 },
    { id: "server", label: "Server", kind: "server", x: 95, y: 50 },
  ],
  links: [
    ["laptop", "router"],
    ["router", "server"],
  ],
};

const smallButton = "rounded px-2 py-1 text-xs text-indigo-300 hover:bg-zinc-800 disabled:opacity-40";
const compactInput = inputClass.replace("w-full ", "min-w-0 ");

/** A quiz's network map: devices, their places, and the links between them. */
export function DiagramEditor({
  diagram,
  questions,
  onChange,
}: {
  diagram?: Diagram;
  questions: QuestionSource[];
  onChange: (patch: { diagram: Diagram | undefined; questions?: QuestionSource[] }) => void;
}) {
  const [link, setLink] = useState<[string, string]>(["", ""]);

  if (!diagram) {
    return (
      <section className="flex items-center gap-4 rounded-lg border border-dashed border-zinc-700 p-4">
        <p className="text-xs text-zinc-400">
          Add a network map to turn this quiz into a journey: learners see one question at a time, while a packet moves across the map.
        </p>
        <button type="button" onClick={() => onChange({ diagram: NEW_DIAGRAM })} className={`${smallButton} ml-auto shrink-0 text-sm`}>
          + Add network map
        </button>
      </section>
    );
  }

  const links = diagram.links ?? [];
  const setNode = (i: number, patch: Partial<DiagramNode>) =>
    onChange({ diagram: { ...diagram, nodes: diagram.nodes.map((n, j) => (j === i ? { ...n, ...patch } : n)) } });
  const name = (id: string) => diagram.nodes.find((n) => n.id === id)?.label ?? id;

  const addNode = () => {
    let n = diagram.nodes.length + 1;
    while (diagram.nodes.some((x) => x.id === `device-${n}`)) n++;
    onChange({ diagram: { ...diagram, nodes: [...diagram.nodes, { id: `device-${n}`, label: `Device ${n}`, kind: "laptop", x: 50, y: 10 }] } });
  };

  // Questions refer to devices by place in the list (answers) or ID (scenes).
  const removeNode = (i: number) => {
    const { id } = diagram.nodes[i];
    onChange({
      diagram: { nodes: diagram.nodes.filter((_, j) => j !== i), links: links.filter(([a, b]) => a !== id && b !== id) },
      questions: questions.map((q) => ({
        ...q,
        correctParts: q.onDiagram ? q.correctParts?.filter((p) => p !== i).map((p) => (p > i ? p - 1 : p)) : q.correctParts,
        scene: q.scene?.at === id ? { ...q.scene, at: undefined } : q.scene,
      })),
    });
  };

  const linked = (a: string, b: string) => links.some(([x, y]) => (x === a && y === b) || (x === b && y === a));
  const canLink = !!link[0] && !!link[1] && link[0] !== link[1] && !linked(link[0], link[1]);

  return (
    <section className="space-y-3 rounded-lg border border-zinc-800 bg-zinc-900/40 p-4">
      <div className="flex items-center">
        <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">Network map</span>
        <button
          type="button"
          onClick={() =>
            onChange({
              diagram: undefined,
              questions: questions.map((q) => ({ ...q, scene: undefined, onDiagram: undefined, correctParts: q.onDiagram ? [] : q.correctParts })),
            })
          }
          className="ml-auto rounded px-1.5 py-1 text-xs text-zinc-500 hover:bg-zinc-800 hover:text-red-400"
        >
          Remove map
        </button>
      </div>
      <NetworkDiagram diagram={diagram} label="Network map" onMove={(i, x, y) => setNode(i, { x, y })} />
      <p className="text-xs text-zinc-500">Drag devices to place them, or select one and use the arrow keys.</p>

      <div className="space-y-1.5">
        {diagram.nodes.map((n, i) => (
          <div key={n.id} className="flex items-center gap-2">
            <select
              value={n.kind ?? ""}
              onChange={(e) => setNode(i, { kind: e.target.value || undefined })}
              aria-label={`Device ${i + 1} type`}
              className={`${compactInput} w-28 shrink-0`}
            >
              <option value="">box</option>
              {DEVICE_KINDS.map((k) => (
                <option key={k}>{k}</option>
              ))}
            </select>
            <input value={n.label} onChange={(e) => setNode(i, { label: e.target.value })} aria-label={`Device ${i + 1} name`} placeholder="Name" className={`${compactInput} flex-1`} />
            <input
              value={n.detail ?? ""}
              onChange={(e) => setNode(i, { detail: e.target.value || undefined })}
              aria-label={`Device ${i + 1} detail`}
              placeholder="Detail, such as an IP address"
              className={`${compactInput} flex-1 font-mono`}
            />
            <button
              type="button"
              aria-label={`Remove ${n.label}`}
              disabled={diagram.nodes.length <= 2}
              onClick={() => removeNode(i)}
              className="rounded px-1.5 py-1 text-xs text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200 disabled:invisible"
            >
              ✕
            </button>
          </div>
        ))}
        <button type="button" onClick={addNode} disabled={diagram.nodes.length >= MAX_NODES} className={smallButton}>
          + Add device
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs text-zinc-400">Links</span>
        {links.map(([a, b], i) => (
          <span key={i} className="flex items-center gap-1 rounded border border-zinc-800 px-2 py-0.5 text-xs text-zinc-300">
            {name(a)} – {name(b)}
            <button
              type="button"
              aria-label={`Remove the link from ${name(a)} to ${name(b)}`}
              onClick={() => onChange({ diagram: { ...diagram, links: links.filter((_, j) => j !== i) } })}
              className="text-zinc-500 hover:text-zinc-200"
            >
              ✕
            </button>
          </span>
        ))}
        <span className="flex items-center gap-1">
          {([0, 1] as const).map((end) => (
            <select
              key={end}
              value={link[end]}
              onChange={(e) => setLink(end === 0 ? [e.target.value, link[1]] : [link[0], e.target.value])}
              aria-label={end === 0 ? "Link from" : "Link to"}
              className={`${compactInput} py-0.5 text-xs`}
            >
              <option value="">{end === 0 ? "From…" : "To…"}</option>
              {diagram.nodes.map((n) => (
                <option key={n.id} value={n.id}>
                  {n.label}
                </option>
              ))}
            </select>
          ))}
          <button
            type="button"
            disabled={!canLink}
            onClick={() => {
              onChange({ diagram: { ...diagram, links: [...links, link] } });
              setLink(["", ""]);
            }}
            className={smallButton}
          >
            + Link
          </button>
        </span>
      </div>
    </section>
  );
}

/** Where the packet is during one question, and what its headers say. */
export function SceneEditor({
  diagram,
  questions,
  index,
  onChange,
}: {
  diagram: Diagram;
  questions: QuestionSource[];
  index: number;
  onChange: (scene: Scene | undefined) => void;
}) {
  const own = questions[index].scene;
  const before = sceneAt(questions, index - 1);

  if (!own) {
    return (
      <div className="mb-3 flex items-center gap-3 text-xs text-zinc-500">
        {before ? "The packet stays where it was in the step before." : "No packet on the map yet."}
        <button type="button" onClick={() => onChange(before ? { ...before, note: undefined, new_packet: undefined, tables: undefined } : { at: diagram.nodes[0].id })} className={smallButton}>
          {before ? "Move the packet" : "Place the packet"}
        </button>
      </div>
    );
  }

  const tables = own.tables ?? [];
  const setTables = (next: SceneTable[]) => onChange({ ...own, tables: next.length ? next : undefined });
  // Tables already on show that this step doesn't change yet.
  const shown = tablesAt(questions, index - 1).filter((t) => !tables.some((x) => x.name === t.name));

  const packet = own.packet ?? [];
  const setPacket = (next: PacketField[]) => onChange({ ...own, packet: next.length ? next : undefined });

  return (
    <div className="mb-3 space-y-2 rounded border border-zinc-800 p-3">
      <div className="flex items-center gap-2">
        <span className="text-xs text-zinc-400">Packet is at</span>
        <select value={own.at ?? ""} onChange={(e) => onChange({ ...own, at: e.target.value || undefined })} aria-label={`Step ${index + 1} packet location`} className={compactInput}>
          <option value="">nowhere</option>
          {diagram.nodes.map((n) => (
            <option key={n.id} value={n.id}>
              {n.label}
            </option>
          ))}
        </select>
        {before && (
          <label className="flex cursor-pointer items-center gap-2 text-xs text-zinc-300" title="It appears here instead of moving, and its headers aren't compared with the last packet's">
            <input
              type="checkbox"
              checked={!!own.new_packet}
              onChange={(e) => onChange({ ...own, new_packet: e.target.checked || undefined })}
              className="accent-indigo-500"
            />
            New packet
          </label>
        )}
        <button type="button" onClick={() => onChange(undefined)} className="ml-auto rounded px-1.5 py-1 text-xs text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200">
          {before ? "Keep the step before's" : "Clear"}
        </button>
      </div>
      <input
        value={own.note ?? ""}
        onChange={(e) => onChange({ ...own, note: e.target.value || undefined })}
        aria-label={`Step ${index + 1} note`}
        placeholder="What's happening, such as “The frame arrives at the router.”"
        className={inputClass}
      />
      {packet.map((f, i) => (
        <div key={i} className="flex items-center gap-2">
          <input
            value={f.name}
            onChange={(e) => setPacket(packet.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)))}
            aria-label={`Header field ${i + 1} name`}
            placeholder="Field"
            className={`${compactInput} flex-1`}
          />
          <input
            value={f.value}
            onChange={(e) => setPacket(packet.map((x, j) => (j === i ? { ...x, value: e.target.value } : x)))}
            aria-label={`Header field ${i + 1} value`}
            placeholder="Value"
            className={`${compactInput} flex-1 font-mono`}
          />
          <button
            type="button"
            aria-label={`Remove header field ${i + 1}`}
            onClick={() => setPacket(packet.filter((_, j) => j !== i))}
            className="rounded px-1.5 py-1 text-xs text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200"
          >
            ✕
          </button>
        </div>
      ))}
      <button type="button" disabled={packet.length >= MAX_FIELDS} onClick={() => setPacket([...packet, { name: "", value: "" }])} className={smallButton}>
        + Header field
      </button>
      {tables.map((t, i) => (
        <TableEditor
          key={i}
          table={t}
          label={`Table ${i + 1}`}
          onChange={(next) => setTables(tables.map((x, j) => (j === i ? next : x)))}
          onRemove={() => setTables(tables.filter((_, j) => j !== i))}
        />
      ))}
      <div className="flex flex-wrap items-center gap-1">
        {shown.map((t) => (
          <button key={t.name} type="button" disabled={tables.length >= MAX_TABLES} onClick={() => setTables([...tables, t])} className={smallButton}>
            Change “{t.name}”
          </button>
        ))}
        <button
          type="button"
          disabled={tables.length >= MAX_TABLES}
          onClick={() => setTables([...tables, { name: "", columns: ["Address", "Port"], rows: [] }])}
          className={smallButton}
        >
          + Device table
        </button>
      </div>
      {shown.length > 0 && <p className="text-xs text-zinc-500">Tables from earlier steps stay on show until you change them. Learners see which rows are new.</p>}
      {before?.packet && !own.new_packet && <p className="text-xs text-zinc-500">Learners see which values changed since the last move.</p>}
    </div>
  );
}

const toText = (t: SceneTable) => [t.columns, ...t.rows].map((r) => r.join(" | ")).join("\n");
const toTable = (name: string, text: string): SceneTable => {
  const [columns = [], ...rows] = text
    .split("\n")
    .filter((line) => line.trim())
    .map((line) => line.split("|").map((cell) => cell.trim()));
  return { name, columns, rows };
};

/** A device's table as text: headings on the first line, then one row per line. */
function TableEditor({ table, label, onChange, onRemove }: { table: SceneTable; label: string; onChange: (table: SceneTable) => void; onRemove: () => void }) {
  // What's typed is kept as is while it still means the same table, so spaces
  // and unfinished lines aren't tidied away mid-word.
  const [typed, setTyped] = useState(() => toText(table));
  const text = toText(toTable(table.name, typed)) === toText(table) ? typed : toText(table);
  const uneven = table.rows.findIndex((r) => r.length !== table.columns.length);

  return (
    <div className="space-y-1.5 rounded border border-zinc-800 p-2">
      <div className="flex items-center gap-2">
        <input
          value={table.name}
          onChange={(e) => onChange({ ...table, name: e.target.value })}
          aria-label={`${label} name`}
          placeholder="Table name, such as “MAC address table”"
          className={`${compactInput} flex-1`}
        />
        <button type="button" aria-label={`Remove ${label.toLowerCase()}`} onClick={onRemove} className="rounded px-1.5 py-1 text-xs text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200">
          ✕
        </button>
      </div>
      <textarea
        value={text}
        onChange={(e) => {
          setTyped(e.target.value);
          onChange(toTable(table.name, e.target.value));
        }}
        rows={Math.max(3, text.split("\n").length)}
        spellCheck={false}
        aria-label={`${label} rows`}
        className={`${inputClass} font-mono text-[13px]`}
      />
      {uneven >= 0 ? (
        <p className="text-xs text-amber-300">
          Row {uneven + 1} doesn't have the same number of columns as the headings.
        </p>
      ) : (
        <p className="text-xs text-zinc-500">Headings on the first line, then one row per line. Put | between columns.</p>
      )}
    </div>
  );
}
