// Shared by the parameter-hint scanners (python-hints.ts, brace-hints.ts):
// finding the call around the cursor and reading parameter lists out of code
// whose strings and comments have been masked.

export interface Signature {
  /** Everything before the "(", e.g. "ip_to_bytes", "Stack.push", "int max_of". */
  name: string;
  params: string[];
  /** e.g. " -> bytes", or "" */
  returns: string;
  doc: string;
}

export interface Hint {
  signatures: Signature[];
  /** Index of the argument being typed, or -1 if it matches no parameter. */
  activeParameter: (signature: Signature) => number;
}

// Same-length stand-ins, so offsets in masked code match the original.
export const STRING = "\u0001";
export const COMMENT = "\u0002";
export const blank = (text: string, fill: string) => text.replace(/[^\r\n]/g, fill);

const CLOSERS: Record<string, string> = { "(": ")", "[": "]", "{": "}", "<": ">" };

/** Offset of the bracket closing the one at `open`, or -1. */
export function closingBracket(masked: string, open: number): number {
  const opener = masked[open];
  const closer = CLOSERS[opener];
  let depth = 0;
  for (let i = open; i < masked.length; i++) {
    if (masked[i] === opener) depth++;
    // The ">" of "->" and "=>" closes nothing.
    else if (masked[i] === closer && !(closer === ">" && /[-=]/.test(masked[i - 1])) && --depth === 0) return i;
  }
  return -1;
}

/** Splits a parameter list on its top-level commas. `angles`: <> nest too, as in Map<K, V>. */
export function splitParams(code: string, masked: string, start: number, end: number, angles = false): string[] {
  const params: string[] = [];
  let depth = 0;
  let current = "";
  for (let i = start; i < end; i++) {
    const c = masked[i];
    if ("([{".includes(c) || (angles && c === "<")) depth++;
    else if (")]}".includes(c) || (angles && c === ">" && !/[-=]/.test(masked[i - 1]))) depth--;
    if (c === "," && depth === 0) {
      params.push(current);
      current = "";
    } else if (c !== COMMENT) current += code[i];
  }
  params.push(current);
  return params.map((p) => p.replace(/\s+/g, " ").trim()).filter(Boolean);
}

/** Reads a built-ins list, one "name(params) returns | what it does" per line. */
export function parseLibrary(lines: string, mask: (code: string) => string): Map<string, Signature> {
  return new Map(
    lines
      .trim()
      .split("\n")
      .map((line): [string, Signature] => {
        const split = line.indexOf(" | ");
        const signature = line.slice(0, split);
        const masked = mask(signature);
        const open = signature.indexOf("(");
        const close = closingBracket(masked, open);
        const name = signature.slice(0, open);
        return [name, { name: name.replace(/^\./, ""), params: splitParams(signature, masked, open + 1, close), returns: signature.slice(close + 1), doc: line.slice(split + 3) }];
      }),
  );
}

export interface CallSyntax {
  /** Matches the function's name at the end of the text before a "(": receiver, separator, name. */
  callee: RegExp;
  /** Words that can precede "(" without being a call, like "if". */
  keywords: Set<string>;
  /** A line starting like this can't continue an unclosed call above it. */
  statement: RegExp;
  /** Whether the text before the name makes this a definition, not a call. */
  declares: (before: string) => boolean;
  /** Whether a "{" after this text opens a block of statements, not a value. */
  opensBlock?: (before: string) => boolean;
}

export interface Call {
  /** Offset of the "(". */
  open: number;
  /** Text before the separator, e.g. "self", or undefined for a plain call. */
  receiver?: string;
  /** "." or "::" */
  separator?: string;
  fn: string;
  /** Commas between the "(" and the cursor. */
  commas: number;
  /** The argument being typed, up to the cursor. */
  argument: string;
}

/** The innermost call whose parentheses contain the cursor. */
export function enclosingCall(masked: string, offset: number, syntax: CallSyntax): Call | undefined {
  if (masked[offset - 1] === COMMENT) return;
  let depth = 0;
  let commas = 0;
  let argStart = -1;
  for (let i = offset - 1; i >= 0; i--) {
    const c = masked[i];
    if (c === "\n" && syntax.statement.test(masked.slice(i + 1, offset))) return;
    if (c === ";" && depth === 0) return;
    if (")]}".includes(c)) depth++;
    else if (c === "," && depth === 0) {
      if (argStart < 0) argStart = i + 1;
      commas++;
    } else if ("([{".includes(c)) {
      if (depth > 0) {
        depth--;
        continue;
      }
      const line = masked.slice(masked.lastIndexOf("\n", i - 1) + 1, i);
      if (c === "{" && syntax.opensBlock?.(line)) return;
      if (c === "(") {
        const m = syntax.callee.exec(line);
        if (m && syntax.declares(line.slice(0, m.index))) return;
        // After a ".", any word is a method name: promise.catch(
        if (m && (m[2] || !syntax.keywords.has(m[3]))) {
          return { open: i, receiver: m[1], separator: m[2], fn: m[3], commas, argument: masked.slice(argStart < 0 ? i + 1 : argStart, offset) };
        }
      }
      // A tuple, list, or grouping: its commas aren't the call's.
      commas = 0;
      argStart = -1;
    }
  }
}
