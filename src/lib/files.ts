// File-name rules for lesson files, mirroring the engine's
// course.ValidFilePath and course.ReservedFor.

const SEGMENT = /^[A-Za-z0-9_.][A-Za-z0-9._-]{0,63}$/;

/** Limits on the files a learner adds to a Docker lesson (grader.MaxAddedFiles…). */
export const MAX_ADDED_FILES = 20;
export const MAX_ADDED_FILE_BYTES = 256 << 10;

/** Why `path` can't be a new file, or undefined if it can. */
export function fileNameProblem(path: string, existing: Record<string, string>, docker = false): string | undefined {
  const parts = path.split("/");
  if (!path) return "Enter a file name";
  if (parts.length > 4 || path.length > 200 || parts.some((p) => p === "." || !SEGMENT.test(p) || p.includes(".."))) {
    return "Use letters, digits, . _ - and / for folders (up to 4 deep)";
  }
  const base = parts[parts.length - 1];
  if (docker ? base.startsWith(".fk-") : path === "go.mod" || path === "package.json" || base.startsWith("solution_test.") || base.startsWith("fk_"))
    return "That name is reserved for the grader";
  if (path in existing) return "That file already exists";
}
