import { useMemo, useState } from "react";
import { openUrl } from "@tauri-apps/plugin-opener";
import ReactMarkdown from "react-markdown";
import { common } from "lowlight";
import rehypeHighlight, { type Options as HighlightOptions } from "rehype-highlight";
import remarkGfm from "remark-gfm";
import { asm } from "../lib/asm";
import { resolveMedia, setRemoteMediaAllowed, useEngineInfo, useRemoteMediaAllowed, type MediaContext } from "../lib/media";
import type { VocabEntry } from "../lib/engine";
import { rehypeVocab, vocabMatcher } from "../lib/vocab";

const highlight: HighlightOptions = { languages: { ...common, asm }, aliases: { asm: ["s", "assembly"] } };

const openExternal = (href: string) => {
  if (/^(https?|mailto):/i.test(href)) openUrl(href).catch(console.error);
};

interface Props {
  children: string;
  /** The lesson whose assets/ folder relative image and video paths refer to. */
  media?: MediaContext;
  /** The course's words, to mark in the text; VocabLayer opens them. */
  vocab?: VocabEntry[];
}

/** Renders lesson markdown. Links open in the system browser, never in the app window. */
export function Markdown({ children, media, vocab }: Props) {
  const info = useEngineInfo();
  const match = useMemo(() => vocabMatcher(vocab ?? []), [vocab]);
  return (
    <div className="prose prose-sm prose-invert max-w-none prose-pre:bg-zinc-900 prose-pre:border prose-pre:border-zinc-800 prose-code:before:content-none prose-code:after:content-none prose-code:text-indigo-200 prose-img:rounded prose-img:my-4">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={match ? [[rehypeHighlight, highlight], [rehypeVocab, { match }]] : [[rehypeHighlight, highlight]]}
        components={{
          a: ({ href, children }) => (
            <a
              href={href}
              title={href}
              onClick={(e) => {
                e.preventDefault();
                if (href) openExternal(href);
              }}
            >
              {children}
            </a>
          ),
          img: ({ src, alt, title }) => <Media key={`${src}|${media?.rev ?? 0}`} src={typeof src === "string" ? src : ""} alt={alt ?? ""} title={title} ctx={media} info={info} />,
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}

function Media({ src, alt, title, ctx, info }: { src: string; alt: string; title?: string; ctx?: MediaContext; info: ReturnType<typeof useEngineInfo> }) {
  const remoteAllowed = useRemoteMediaAllowed();
  const [loadOnce, setLoadOnce] = useState(false);
  const [failed, setFailed] = useState(false);
  const m = resolveMedia(src, ctx, info);

  if (m.kind === "unsupported") {
    // Still waiting for the engine address, or a path outside assets/.
    return info || !ctx ? <MediaNote>Can't show “{alt || src}”: media must be in the lesson's assets/ folder.</MediaNote> : null;
  }
  if (m.kind === "remote" && !remoteAllowed && !loadOnce) {
    const host = (() => {
      try {
        return new URL(m.url).host;
      } catch {
        return m.url;
      }
    })();
    return (
      <span className="not-prose my-4 flex flex-col gap-2 rounded border border-dashed border-zinc-700 bg-zinc-900/60 p-3 text-xs text-zinc-400">
        <span>
          {m.video ? "Video" : "Image"} from <span className="text-zinc-200">{host}</span>
          {alt && <> — “{alt}”</>}. Remote media is off, so nothing is loaded from the internet.
        </span>
        <span className="flex flex-wrap items-center gap-3">
          <button onClick={() => setLoadOnce(true)} className="rounded border border-zinc-700 px-2 py-0.5 text-zinc-200 hover:bg-zinc-800">
            Load this one
          </button>
          <button onClick={() => openExternal(m.url)} className="underline hover:text-zinc-200">
            Open in browser
          </button>
          <label className="flex items-center gap-1.5">
            <input type="checkbox" className="accent-indigo-500" onChange={(e) => setRemoteMediaAllowed(e.target.checked)} />
            Always load remote images and videos
          </label>
        </span>
      </span>
    );
  }
  if (failed) {
    return <MediaNote>Couldn't load “{alt || src}”.</MediaNote>;
  }
  if (m.video) {
    return (
      <video
        src={m.url}
        controls
        preload="metadata"
        aria-label={alt || undefined}
        title={title ?? (alt || undefined)}
        onError={() => setFailed(true)}
        className="not-prose my-4 block max-h-[70vh] w-full rounded bg-black"
      />
    );
  }
  return <img src={m.url} alt={alt} title={title} loading="lazy" onError={() => setFailed(true)} className="max-w-full" />;
}

function MediaNote({ children }: { children: React.ReactNode }) {
  return <span className="not-prose my-2 block rounded border border-amber-900 bg-amber-950/30 px-3 py-2 text-xs text-amber-200">{children}</span>;
}
