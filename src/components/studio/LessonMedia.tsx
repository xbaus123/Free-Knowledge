import { useCallback, useEffect, useRef, useState, type DragEvent, type ReactNode } from "react";
import { MEDIA_ACCEPT, isMediaFileName } from "../../lib/media";
import * as studio from "../../lib/studio";

interface Props {
  courseId: string;
  lessonId: string;
  /** The lesson's Markdown, to mark media it doesn't use. */
  markdown: string;
  /** Inserts Markdown at the editor's cursor. */
  onInsert: (text: string) => void;
  /** Called after files are added or removed, so previews reload. */
  onChanged: () => void;
  onError: (message: string) => void;
  /** Changes when media or course settings change elsewhere, to reload the list. */
  rev?: number;
  /** The editor and preview. Pasting or dropping files on them uploads. */
  children: ReactNode;
}

const EXT_FOR_TYPE: Record<string, string> = {
  "image/png": ".png",
  "image/jpeg": ".jpg",
  "image/gif": ".gif",
  "image/webp": ".webp",
  "image/avif": ".avif",
  "image/svg+xml": ".svg",
  "video/mp4": ".mp4",
  "video/webm": ".webm",
};

/** A file's upload name. Pasted screenshots arrive as "image.png" (or nameless), so they get a dated one. */
function uploadName(f: File): string | undefined {
  const ext = EXT_FOR_TYPE[f.type];
  if (!f.name || /^image\.\w+$/i.test(f.name)) {
    if (!ext) return undefined;
    const stamp = new Date().toISOString().slice(0, 19).replace(/[-:]/g, "").replace("T", "-");
    return `pasted-${stamp}${ext}`;
  }
  return isMediaFileName(f.name) ? f.name : undefined;
}

const altText = (path: string) =>
  /^pasted-\d{8}-\d{6}/.test(path.replace(/^.*\//, ""))
    ? "Pasted image"
    : path
    .replace(/^.*\//, "")
    .replace(/\.\w+$/, "")
    .replace(/[-_]+/g, " ")
    .trim();

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

function formatSize(n: number) {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  if (n < 1024 ** 3) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 ** 3).toFixed(2)} GB`;
}

const hasFiles = (e: DragEvent) => Array.from(e.dataTransfer.types).includes("Files");

/** The Studio's media tools for a lesson: upload, paste, drop, list, insert, delete. */
export function LessonMedia({ courseId, lessonId, markdown, onInsert, onChanged, onError, rev, children }: Props) {
  const [assets, setAssets] = useState<studio.AssetList>();
  const [open, setOpen] = useState(false);
  const [shared, setShared] = useState(false); // upload target
  const [uploading, setUploading] = useState<string>();
  const [dragging, setDragging] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const dragDepth = useRef(0);

  const refresh = useCallback(
    () =>
      studio
        .listAssets(courseId, lessonId)
        .then(setAssets)
        .catch((e) => onError(String(e))),
    [courseId, lessonId, onError],
  );
  useEffect(() => {
    setAssets(undefined);
  }, [courseId, lessonId]);
  useEffect(() => {
    refresh();
  }, [refresh, rev]);
  const sharedOn = !!assets?.sharedAssets;
  const toShared = shared && sharedOn;

  const upload = async (files: File[]) => {
    const named = files.map((f) => ({ f, name: uploadName(f) }));
    const skipped = named.filter((x) => !x.name).map((x) => x.f.name || x.f.type || "file");
    const snippets: string[] = [];
    try {
      for (const { f, name } of named) {
        if (!name) continue;
        setUploading(name);
        const a = await studio.uploadAsset(courseId, toShared ? null : lessonId, f, name);
        snippets.push(`![${altText(a.path)}](${toShared ? "../" : ""}assets/${a.path})`);
      }
    } catch (e) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setUploading(undefined);
    }
    if (snippets.length) {
      onInsert(`\n${snippets.join("\n\n")}\n`);
      onChanged();
      refresh();
    }
    if (skipped.length) {
      onError(`Skipped ${skipped.join(", ")}: lessons can show png, jpg, gif, webp, avif, svg, mp4 and webm files.`);
    }
  };

  const remove = async (a: studio.Asset, isShared: boolean) => {
    const where = isShared ? "the course's shared media (every lesson that shows it will lose it)" : "this lesson";
    if (!(await studio.confirmDialog(`Delete ${a.path} from ${where}? This can't be undone.`))) return;
    try {
      await studio.deleteAsset(courseId, isShared ? null : lessonId, a.path);
      onChanged();
      refresh();
    } catch (e) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const used = (a: studio.Asset, isShared: boolean) =>
    new RegExp((isShared ? "\\.\\./" : "(?<!\\.\\./)") + "assets/" + escapeRe(a.path)).test(markdown);

  const count = (assets?.lesson.length ?? 0) + (assets?.course.length ?? 0);

  return (
    <div className="flex min-h-0 w-full flex-col">
      <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs">
        <button
          onClick={() => fileInput.current?.click()}
          disabled={!!uploading}
          className="rounded border border-zinc-700 px-2 py-0.5 text-zinc-200 hover:bg-zinc-800 disabled:opacity-40"
          title="Add images or videos. You can also paste or drop them into the editor."
        >
          + Image or video
        </button>
        <input
          ref={fileInput}
          type="file"
          accept={MEDIA_ACCEPT}
          multiple
          hidden
          onChange={(e) => {
            const files = Array.from(e.target.files ?? []);
            e.target.value = "";
            if (files.length) upload(files);
          }}
        />
        {sharedOn && (
          <select
            value={toShared ? "course" : "lesson"}
            onChange={(e) => setShared(e.target.value === "course")}
            className="rounded border border-zinc-700 bg-zinc-900 px-1.5 py-0.5 text-zinc-300"
            title="Where new files go: this lesson's assets/, or the course's shared assets/ that every lesson can use"
          >
            <option value="lesson">to this lesson</option>
            <option value="course">to shared course media</option>
          </select>
        )}
        <button onClick={() => setOpen((o) => !o)} className="text-zinc-400 hover:text-zinc-200">
          {open ? "▾" : "▸"} Media ({count})
        </button>
        <span className="text-zinc-500">{uploading ? `Uploading ${uploading}…` : "Paste or drop images and videos into the editor"}</span>
      </div>
      {open && assets && (
        <div className="max-h-48 shrink-0 overflow-auto border-b border-zinc-800 bg-zinc-950/60 px-3 py-2 text-xs">
          <AssetGroup title="This lesson (assets/)" list={assets.lesson} isShared={false} used={used} onInsert={onInsert} onDelete={remove} />
          {sharedOn && <AssetGroup title="Shared course media (../assets/)" list={assets.course} isShared used={used} onInsert={onInsert} onDelete={remove} />}
        </div>
      )}
      <div
        className="relative flex min-h-0 flex-1"
        onPasteCapture={(e) => {
          const files = Array.from(e.clipboardData.files);
          if (!files.length) return; // ordinary text paste
          e.preventDefault();
          e.stopPropagation();
          upload(files);
        }}
        onDragEnterCapture={(e) => {
          if (!hasFiles(e)) return;
          dragDepth.current++;
          setDragging(true);
        }}
        onDragLeaveCapture={(e) => {
          if (!hasFiles(e)) return;
          if (--dragDepth.current <= 0) setDragging(false);
        }}
        onDragOverCapture={(e) => {
          if (!hasFiles(e)) return;
          e.preventDefault();
          e.stopPropagation();
          e.dataTransfer.dropEffect = "copy";
        }}
        onDropCapture={(e) => {
          if (!hasFiles(e)) return;
          e.preventDefault();
          e.stopPropagation();
          dragDepth.current = 0;
          setDragging(false);
          upload(Array.from(e.dataTransfer.files));
        }}
      >
        {children}
        {dragging && (
          <div className="pointer-events-none absolute inset-0 z-20 flex items-center justify-center border-2 border-dashed border-indigo-500 bg-indigo-950/40 text-sm text-indigo-100">
            Drop to add to {toShared ? "shared course media" : "this lesson"}
          </div>
        )}
      </div>
    </div>
  );
}

function AssetGroup({
  title,
  list,
  isShared,
  used,
  onInsert,
  onDelete,
}: {
  title: string;
  list: studio.Asset[];
  isShared: boolean;
  used: (a: studio.Asset, isShared: boolean) => boolean;
  onInsert: (text: string) => void;
  onDelete: (a: studio.Asset, isShared: boolean) => void;
}) {
  return (
    <div className="mb-2 last:mb-0">
      <div className="mb-1 text-[11px] font-medium tracking-wide text-zinc-500 uppercase">{title}</div>
      {list.length === 0 ? (
        <p className="text-zinc-600">Nothing yet.</p>
      ) : (
        <ul className="space-y-0.5">
          {list.map((a) => (
            <li key={a.path} className="group flex items-center gap-2">
              <span className="w-4 text-center text-zinc-500">{a.video ? "▶" : "▣"}</span>
              <span className="truncate text-zinc-200">{a.path}</span>
              <span className="text-zinc-500">{formatSize(a.size)}</span>
              {!isShared && !used(a, false) && (
                <span className="rounded bg-zinc-800 px-1 text-[10px] text-zinc-400" title="lesson.md doesn't show this file">
                  unused
                </span>
              )}
              <span className="ml-auto flex gap-2 opacity-0 group-hover:opacity-100 focus-within:opacity-100">
                <button
                  onClick={() => onInsert(`\n![${altText(a.path)}](${isShared ? "../" : ""}assets/${a.path})\n`)}
                  className="text-indigo-300 hover:underline"
                >
                  Insert
                </button>
                <button onClick={() => onDelete(a, isShared)} className="text-zinc-400 hover:text-red-400">
                  Delete
                </button>
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
