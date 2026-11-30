import { Background, BackgroundVariant, Controls, ReactFlow, type Edge, type Node } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useMemo } from "react";
import type { Topology } from "../../lib/engine";

const COL = 230;

/**
 * Draws a Compose file's services, with the networks they join below and
 * the named volumes they mount above. Services that share a network can
 * reach each other by name.
 */
export function ComposeTopology({ topology }: { topology: Topology }) {
  const { nodes, edges } = useMemo(() => layout(topology), [topology]);
  if (!topology.services.length) return <p className="p-3 text-sm text-zinc-500">The Compose file has no services.</p>;
  return (
    <div className="h-full min-h-56 w-full">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        colorMode="dark"
        fitView
        fitViewOptions={{ padding: 0.15, maxZoom: 1 }}
        nodesConnectable={false}
        nodesDraggable
        elementsSelectable={false}
        proOptions={{ hideAttribution: true }}
      >
        <Background variant={BackgroundVariant.Dots} gap={20} size={1} color="#3f3f46" />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}

function layout(t: Topology): { nodes: Node[]; edges: Edge[] } {
  const nodes: Node[] = [];
  const edges: Edge[] = [];
  // Services without "networks" join the project's default network.
  const networks = [...t.networks];
  if (t.services.some((s) => !s.networks?.length) && !networks.includes("default")) networks.push("default");
  const volumes = t.volumes;
  const center = (count: number, i: number) => (i - (count - 1) / 2) * COL;

  volumes.forEach((v, i) =>
    nodes.push({
      id: `vol:${v}`,
      type: "input",
      position: { x: center(volumes.length, i), y: 0 },
      data: { label: <Pill kind="volume" name={v} /> },
      className: "!w-auto !rounded-md !border-amber-700 !bg-amber-950/60 !px-3 !py-1.5 !text-amber-200",
    }),
  );

  t.services.forEach((s, i) => {
    nodes.push({
      id: `svc:${s.name}`,
      position: { x: center(t.services.length, i), y: volumes.length ? 110 : 0 },
      data: {
        label: (
          <div className="text-left">
            <div className="flex items-center gap-1.5 font-semibold text-zinc-100">
              {s.name}
              {s.healthcheck && (
                <span className="text-[9px] font-normal text-emerald-400" title="Has a health check">
                  ♥
                </span>
              )}
            </div>
            <div className="truncate font-mono text-[10px] text-zinc-400">{s.image ?? (s.build ? `build: ${s.build}` : "")}</div>
            {s.ports?.length ? <div className="truncate text-[10px] text-sky-300">ports {s.ports.join(", ")}</div> : null}
            {s.dependsOn?.length ? <div className="truncate text-[10px] text-zinc-500">after {s.dependsOn.join(", ")}</div> : null}
          </div>
        ),
      },
      className: "!w-48 !rounded-lg !border-indigo-700 !bg-zinc-900 !px-3 !py-2",
    });
    for (const n of s.networks?.length ? s.networks : ["default"]) {
      edges.push({ id: `${s.name}->${n}`, source: `svc:${s.name}`, target: `net:${n}`, style: { stroke: "#38bdf8", strokeWidth: 1.5 } });
    }
    for (const v of s.volumes ?? []) {
      if (v.type === "volume" && v.source && volumes.includes(v.source)) {
        edges.push({
          id: `${v.source}->${s.name}:${v.target}`,
          source: `vol:${v.source}`,
          target: `svc:${s.name}`,
          label: v.target,
          labelStyle: { fill: "#fcd34d", fontSize: 10 },
          labelBgStyle: { fill: "#09090b" },
          style: { stroke: "#d97706", strokeWidth: 1.5 },
        });
      }
    }
  });

  networks.forEach((n, i) =>
    nodes.push({
      id: `net:${n}`,
      type: "output",
      position: { x: center(networks.length, i), y: (volumes.length ? 110 : 0) + 140 },
      data: { label: <Pill kind="network" name={n} /> },
      className: "!w-auto !rounded-full !border-sky-700 !bg-sky-950/60 !px-3 !py-1.5 !text-sky-200",
    }),
  );
  return { nodes, edges };
}

function Pill({ kind, name }: { kind: "network" | "volume"; name: string }) {
  return (
    <span className="text-xs whitespace-nowrap">
      <span className="opacity-60">{kind} </span>
      <span className="font-mono font-medium">{name}</span>
    </span>
  );
}
