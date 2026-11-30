import type { ImageReport } from "../../lib/engine";
import { formatBytes } from "./format";

// Colors for this Dockerfile's layers, in order; the base image is grey.
const COLORS = ["bg-indigo-500", "bg-sky-500", "bg-emerald-500", "bg-amber-500", "bg-fuchsia-500", "bg-rose-500", "bg-teal-500", "bg-lime-500"];

/**
 * The final image's size, layer by layer, against the lesson's size budget.
 * Only the last stage's layers are in the image, so earlier build stages
 * never appear here.
 */
export function LayerBreakdownBar({ image }: { image: ImageReport }) {
  const own = image.layers.filter((l) => !l.base && !l.empty && l.sizeBytes > 0);
  const scale = Math.max(image.sizeBytes, image.budgetBytes ?? 0) || 1;
  const over = !!image.budgetBytes && image.sizeBytes > image.budgetBytes;
  const pct = (n: number) => `${(n / scale) * 100}%`;
  const share = (n: number) => (image.sizeBytes ? Math.round((n / image.sizeBytes) * 100) : 0);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm">
        <span>
          <span className={`font-semibold ${over ? "text-red-400" : "text-zinc-100"}`}>{formatBytes(image.sizeBytes)}</span>
          {image.budgetBytes ? <span className="text-zinc-500"> of {formatBytes(image.budgetBytes)} budget</span> : null}
        </span>
        <span className="text-xs text-zinc-500">
          {image.layerCount} layer{image.layerCount === 1 ? "" : "s"}
          {image.maxLayers ? ` (max ${image.maxLayers})` : ""} · {image.stages} stage{image.stages === 1 ? "" : "s"}
          {image.user ? ` · runs as ${image.user}` : " · runs as root"}
          {image.healthcheck ? " · health check" : ""}
          {image.exposedPorts.length ? ` · exposes ${image.exposedPorts.join(", ")}` : ""}
        </span>
      </div>

      <div className="relative">
        <div className="flex h-6 overflow-hidden rounded bg-zinc-900" role="img" aria-label={`Image is ${formatBytes(image.sizeBytes)}`}>
          {image.baseBytes > 0 && (
            <div className="h-full bg-zinc-600" style={{ width: pct(image.baseBytes) }} title={`Base image ${image.baseImage}: ${formatBytes(image.baseBytes)}`} />
          )}
          {own.map((l, i) => (
            <div
              key={i}
              className={`h-full border-l border-zinc-950 ${COLORS[i % COLORS.length]}`}
              style={{ width: pct(l.sizeBytes) }}
              title={`${l.createdBy}: ${formatBytes(l.sizeBytes)}`}
            />
          ))}
        </div>
        {image.budgetBytes ? (
          <div
            className={`absolute -top-1 -bottom-1 w-0.5 ${over ? "bg-red-400" : "bg-zinc-200"}`}
            style={{ left: `calc(${pct(image.budgetBytes)} - 1px)` }}
            title={`Budget: ${formatBytes(image.budgetBytes)}`}
          />
        ) : null}
      </div>

      <table className="w-full text-xs">
        <tbody>
          {image.baseBytes > 0 && (
            <LayerRow color="bg-zinc-600" label={<>FROM {image.baseImage}</>} detail="base" size={image.baseBytes} share={share(image.baseBytes)} />
          )}
          {own.map((l, i) => (
            <LayerRow
              key={i}
              color={COLORS[i % COLORS.length]}
              label={l.createdBy}
              detail={l.line ? `line ${l.line}` : undefined}
              size={l.sizeBytes}
              share={share(l.sizeBytes)}
            />
          ))}
        </tbody>
      </table>
      {image.layers.some((l) => !l.base && l.empty) && (
        <p className="text-[11px] text-zinc-500">
          Instructions like ENV, EXPOSE, USER, and CMD only set metadata: they add no files, so they aren't drawn.
        </p>
      )}
    </div>
  );
}

function LayerRow({ color, label, detail, size, share }: { color: string; label: React.ReactNode; detail?: string; size: number; share: number }) {
  return (
    <tr className="border-t border-zinc-900">
      <td className="w-4 py-1">
        <span className={`block h-2.5 w-2.5 rounded-sm ${color}`} />
      </td>
      <td className="max-w-0 truncate py-1 pr-3 font-mono text-zinc-300" title={typeof label === "string" ? label : undefined}>
        {label}
      </td>
      <td className="w-16 py-1 pr-3 text-zinc-500">{detail}</td>
      <td className="w-20 py-1 pr-3 text-right text-zinc-300 tabular-nums">{formatBytes(size)}</td>
      <td className="w-10 py-1 text-right text-zinc-500 tabular-nums">{share}%</td>
    </tr>
  );
}
