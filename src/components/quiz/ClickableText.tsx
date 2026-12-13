import { useMemo, type KeyboardEvent } from "react";
import { parseClickContent, sliceTokens, tokenize } from "../../lib/regions";

/** How a part looks: selected, judged right or wrong, or ruled out earlier. */
export type PartTone = "selected" | "right" | "wrong" | "tried";

interface Props {
  content: string;
  language?: string;
  /** What the group of parts is, for screen readers. */
  label: string;
  toneOf: (part: number) => PartTone | undefined;
  onToggle: (part: number) => void;
  locked?: boolean;
}

const TONES: Record<PartTone | "idle", string> = {
  idle: "bg-zinc-800/70 ring-zinc-700 hover:bg-zinc-700/80 hover:ring-zinc-500",
  selected: "bg-indigo-950 ring-indigo-400",
  right: "bg-emerald-950 ring-emerald-500",
  wrong: "bg-red-950 ring-red-500",
  tried: "bg-zinc-900 ring-zinc-800 opacity-60 line-through hover:ring-zinc-600",
};

const LINE_TONES: Record<PartTone | "idle", string> = {
  idle: "border-transparent hover:border-zinc-500 hover:bg-zinc-800/70",
  selected: "border-indigo-400 bg-indigo-950/70",
  right: "border-emerald-500 bg-emerald-950/70",
  wrong: "border-red-500 bg-red-950/60",
  tried: "border-transparent opacity-50 line-through hover:border-zinc-600",
};

/** Text or code whose parts (marked pieces, or whole lines) can be clicked. */
export function ClickableText({ content, language, label, toneOf, onToggle, locked }: Props) {
  const { text, regions, byLine } = useMemo(() => parseClickContent(content), [content]);
  const tokens = useMemo(() => tokenize(text, language), [text, language]);

  const render = (start: number, end: number) =>
    sliceTokens(tokens, start, end).map((t, i) => (
      <span key={i} className={t.className}>
        {t.text}
      </span>
    ));

  const partProps = (i: number) => {
    const tone = toneOf(i);
    return {
      role: "button",
      tabIndex: locked ? -1 : 0,
      "aria-pressed": tone !== undefined && tone !== "tried",
      "aria-disabled": locked || undefined,
      onClick: () => !locked && onToggle(i),
      onKeyDown: (e: KeyboardEvent) => {
        if (e.key !== "Enter" && e.key !== " ") return;
        e.preventDefault(); // Enter would submit the quiz; Space would scroll
        if (!locked && !e.repeat) onToggle(i);
      },
    };
  };

  const focus = "outline-none focus-visible:outline-2 focus-visible:outline-indigo-300";
  const cursor = locked ? "cursor-default" : "cursor-pointer";

  if (byLine) {
    const gutter = `${String(regions.length).length}ch`;
    return (
      <div role="group" aria-label={label} className="overflow-x-auto rounded-lg border border-zinc-800 bg-zinc-900/60 py-2 font-mono text-[13px] leading-6">
        <div className="w-max min-w-full">
          {regions.map((r, i) => {
            const body = (
              <>
                <span aria-hidden className="mr-4 inline-block text-right text-zinc-600 select-none" style={{ width: gutter }}>
                  {i + 1}
                </span>
                {render(r.start, r.end)}
              </>
            );
            return r.clickable ? (
              <div key={i} {...partProps(i)} className={`border-l-2 px-3 whitespace-pre ${cursor} ${focus} -outline-offset-2 ${LINE_TONES[toneOf(i) ?? "idle"]}`}>
                {body}
              </div>
            ) : (
              <div key={i} className="border-l-2 border-transparent px-3 whitespace-pre">
                {body}
              </div>
            );
          })}
        </div>
      </div>
    );
  }

  let at = 0;
  return (
    <div role="group" aria-label={label} className="overflow-x-auto rounded-lg border border-zinc-800 bg-zinc-900/60 px-4 py-3 font-mono text-[13px] leading-8 whitespace-pre">
      {regions.map((r, i) => {
        const before = render(at, r.start);
        at = r.end;
        return (
          <span key={i}>
            {before}
            <span {...partProps(i)} className={`rounded box-decoration-clone px-1 py-0.5 ring-1 transition-colors ${cursor} ${focus} ${TONES[toneOf(i) ?? "idle"]}`}>
              {render(r.start, r.end)}
            </span>
          </span>
        );
      })}
      {render(at, text.length)}
    </div>
  );
}
