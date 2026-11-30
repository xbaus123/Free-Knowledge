/** Formats a byte count the way Docker does: decimal units (1 MB = 1,000,000 bytes). */
export function formatBytes(n: number): string {
  if (n < 1000) return `${n} B`;
  if (n < 1e6) return `${(n / 1e3).toFixed(n < 1e4 ? 1 : 0)} kB`;
  if (n < 1e9) return `${(n / 1e6).toFixed(n < 1e7 ? 1 : 0)} MB`;
  return `${(n / 1e9).toFixed(2)} GB`;
}

/** A Dockerfile or Compose problem the grader reported as "path:line: message". */
export interface FileProblem {
  path: string;
  line: number;
  message: string;
}

const PROBLEM = /^([^\s:][^:]*):(\d+): (.+)$/;

/** Pulls "path:line: message" problems out of check messages, for editor markers. */
export function fileProblems(messages: (string | undefined)[]): FileProblem[] {
  const out: FileProblem[] = [];
  for (const m of messages) {
    for (const line of (m ?? "").split("\n")) {
      const hit = PROBLEM.exec(line.trim());
      if (hit) out.push({ path: hit[1], line: Number(hit[2]), message: hit[3] });
    }
  }
  return out;
}
