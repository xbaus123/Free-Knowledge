// Parameter hints for Python: the popup that shows a function's parameters
// while you type a call. Monaco draws it but knows nothing about Python, so
// this reads the `def`s in the open file, plus a list of common built-ins.
// It's a text scan, not a type checker: when it can't tell, it shows nothing.

export interface PythonSignature {
  /** e.g. "ip_to_bytes" or "Stack.push" */
  name: string;
  params: string[];
  /** e.g. " -> bytes", or "" */
  returns: string;
  doc: string;
}

export interface PythonHint {
  signatures: PythonSignature[];
  /** Index of the argument being typed, or -1 if it matches no parameter. */
  activeParameter: (signature: PythonSignature) => number;
}

interface Definition extends PythonSignature {
  fn: string;
  /** The class a method belongs to. */
  owner?: string;
}

// Same-length stand-ins, so offsets in masked code match the original.
const STRING = "\u0001";
const COMMENT = "\u0002";

/** Blanks out strings and comments so their brackets and commas don't count. */
function mask(code: string): string {
  return code.replace(
    /#[^\r\n]*|("""|''')(?:\\[\s\S]|(?!\1)[\s\S])*(?:\1|$)|"(?:\\[\s\S]|[^"\\\r\n])*"?|'(?:\\[\s\S]|[^'\\\r\n])*'?/g,
    (m) => m.replace(/[^\r\n]/g, m[0] === "#" ? COMMENT : STRING),
  );
}

/** Offset of the bracket closing the one at `open`, or -1. */
function closingBracket(masked: string, open: number): number {
  let depth = 0;
  for (let i = open; i < masked.length; i++) {
    if ("([{".includes(masked[i])) depth++;
    else if (")]}".includes(masked[i]) && --depth === 0) return i;
  }
  return -1;
}

function splitParams(code: string, masked: string, start: number, end: number): string[] {
  const params: string[] = [];
  let depth = 0;
  let current = "";
  for (let i = start; i < end; i++) {
    const c = masked[i];
    if ("([{".includes(c)) depth++;
    else if (")]}".includes(c)) depth--;
    if (c === "," && depth === 0) {
      params.push(current);
      current = "";
    } else if (c !== COMMENT) current += code[i];
  }
  params.push(current);
  return params.map((p) => p.replace(/\s+/g, " ").trim()).filter(Boolean);
}

/** The docstring's first paragraph, if the body at `start` opens with one. */
function docstring(code: string, start: number): string {
  const m = /^(?:\s|#[^\n]*\n)*[rRuU]?(?:("""|''')([\s\S]*?)\1|(["'])((?:\\.|(?!\3)[^\\\n])*)\3)/.exec(code.slice(start));
  return (m?.[2] ?? m?.[4] ?? "").trim().split(/\n\s*\n/)[0].replace(/\s*\n\s*/g, " ");
}

function definitions(code: string, masked: string): Definition[] {
  const found: Definition[] = [];
  const scopes: { indent: number; owner?: string }[] = [];
  for (const m of masked.matchAll(/^([ \t]*)(?:(?:async[ \t]+)?(def)|class)[ \t]+(\w+)[ \t]*/gm)) {
    const indent = m[1].length;
    while (scopes.length && scopes[scopes.length - 1].indent >= indent) scopes.pop();
    const owner = scopes[scopes.length - 1]?.owner;
    const fn = m[3];
    scopes.push({ indent, owner: m[2] ? undefined : fn });
    const open = m.index + m[0].length;
    if (!m[2] || masked[open] !== "(") continue;
    const close = closingBracket(masked, open);
    if (close < 0) continue;

    const params = splitParams(code, masked, open + 1, close);
    const decorators = /(?:[ \t]*@[^\n]*\n)+$/.exec(masked.slice(0, m.index))?.[0] ?? "";
    // Python passes self/cls itself.
    if (owner && !/@staticmethod\b/.test(decorators)) params.shift();

    const after = /^\s*(->[^\n]*?)?\s*:(?=[^:\n]*(?:\n|$))/.exec(masked.slice(close + 1));
    const returns = after?.[1] ? code.slice(close + 1, close + 1 + after[0].length).replace(/:$/, "").trim() : "";
    found.push({
      fn,
      owner,
      name: !owner ? fn : fn === "__init__" ? owner : `${owner}.${fn}`,
      params,
      returns: returns && ` ${returns}`,
      doc: after ? docstring(code, close + 1 + after[0].length) : "",
    });
  }
  return found;
}

// One per line: signature, then what it does.
const BUILTINS = new Map(
  `abs(x) | The absolute value of a number.
all(iterable) | True if every item is true.
any(iterable) | True if at least one item is true.
bin(number) | The number as binary text, like '0b101'.
bool(x=False) | True or False, by whether x counts as true.
bytearray(source=b'', encoding, errors) | A changeable sequence of bytes.
bytes(source=b'', encoding, errors) | An unchangeable sequence of bytes.
callable(obj) | True if obj can be called like a function.
chr(i) | The character with this code point.
dict(mapping_or_iterable=(), **kwargs) | A new dictionary.
divmod(a, b) | The pair (a // b, a % b).
enumerate(iterable, start=0) | Pairs of (index, item).
filter(function, iterable) | The items for which function returns true.
float(x=0.0) | A number or text as a floating-point number.
format(value, format_spec='') | The value formatted as text.
frozenset(iterable=()) | An unchangeable set.
getattr(obj, name, default) | An attribute by name, or default if it's missing.
hasattr(obj, name) | True if obj has an attribute with this name.
hash(obj) | The object's hash value.
hex(number) | The number as hexadecimal text, like '0xff'.
id(obj) | A number identifying this object.
input(prompt='') | Reads a line of text from standard input.
int(x=0, base=10) | A number or text as an integer. base is only for text.
isinstance(obj, class_or_tuple) | True if obj is an instance of the class.
issubclass(cls, class_or_tuple) | True if cls is a subclass.
iter(iterable) | An iterator over the items.
len(obj) | The number of items.
list(iterable=()) | A new list.
map(function, *iterables) | Calls function on each item.
max(iterable, *, key=None, default) | The largest item. Also takes separate values: max(a, b).
min(iterable, *, key=None, default) | The smallest item. Also takes separate values: min(a, b).
next(iterator, default) | The next item, or default when there are none left.
oct(number) | The number as octal text, like '0o17'.
open(file, mode='r', buffering=-1, encoding=None, errors=None, newline=None, closefd=True, opener=None) | Opens a file.
ord(c) | The code point of a single character.
pow(base, exp, mod=None) | base to the power exp, optionally modulo mod.
print(*values, sep=' ', end='\\n', file=None, flush=False) | Prints values, separated by sep.
repr(obj) | Text showing the object as code.
reversed(sequence) | The items in reverse order.
round(number, ndigits=None) | The number rounded to ndigits decimal places.
set(iterable=()) | A new set.
setattr(obj, name, value) | Sets an attribute by name.
sorted(iterable, /, *, key=None, reverse=False) | A new sorted list.
str(object='') | The object as text.
sum(iterable, /, start=0) | Adds the items to start.
tuple(iterable=()) | A new tuple.
type(obj) | The object's type.
zip(*iterables, strict=False) | Groups items that share a position.`
    .split("\n")
    .map((line): [string, PythonSignature] => {
      const [signature, doc] = line.split(" | ");
      const open = signature.indexOf("(");
      const name = signature.slice(0, open);
      const params = splitParams(signature, mask(signature), open + 1, signature.length - 1);
      return [name, { name, params, returns: "", doc }];
    }),
);
// range's parameters depend on how many you pass.
const RANGE: PythonSignature[] = [["stop"], ["start", "stop", "step=1"]].map((params) => ({
  name: "range",
  params,
  returns: "",
  doc: "Counts from start (0 if omitted) up to, but not including, stop.",
}));

const KEYWORDS = new Set("and as assert await del elif else except for from if import in is lambda not or raise return while with yield".split(" "));
// A line starting with one of these can't continue an unclosed call above it.
const STATEMENT = /^[ \t]*(?:def|class|return|raise|import|from|while|with|try|except|finally|elif|pass|break|continue|del|assert|global|nonlocal|@)/;

interface Call {
  /** Offset of the "(". */
  open: number;
  /** Text before the function's name, e.g. "self", or undefined if none. */
  receiver?: string;
  fn: string;
  /** Commas between the "(" and the cursor. */
  commas: number;
  /** The argument being typed, up to the cursor. */
  argument: string;
}

/** The innermost call whose parentheses contain the cursor. */
function enclosingCall(masked: string, offset: number): Call | undefined {
  if (masked[offset - 1] === COMMENT) return;
  let depth = 0;
  let commas = 0;
  let argStart = -1;
  for (let i = offset - 1; i >= 0; i--) {
    const c = masked[i];
    if (c === "\n" && STATEMENT.test(masked.slice(i + 1, offset))) return;
    if (")]}".includes(c)) depth++;
    else if (c === "," && depth === 0) {
      if (argStart < 0) argStart = i + 1;
      commas++;
    } else if ("([{".includes(c)) {
      if (depth > 0) {
        depth--;
        continue;
      }
      if (c === "(") {
        const line = masked.slice(masked.lastIndexOf("\n", i) + 1, i);
        const m = /(?:([\w\])\u0001]*)[ \t]*\.[ \t]*)?([A-Za-z_]\w*)[ \t]*$/.exec(line);
        if (m && /\b(?:def|class)[ \t]+$/.test(line.slice(0, m.index))) return;
        if (m && !KEYWORDS.has(m[2])) {
          return { open: i, receiver: m[1], fn: m[2], commas, argument: masked.slice(argStart < 0 ? i + 1 : argStart, offset) };
        }
      }
      // A tuple, list, or grouping: its commas aren't the call's.
      commas = 0;
      argStart = -1;
    }
  }
}

/** The class whose body contains `offset`, for `self.method(`. */
function enclosingClass(masked: string, offset: number): string | undefined {
  const lines = masked.slice(0, offset).split("\n");
  let indent = /^[ \t]*/.exec(lines[lines.length - 1])![0].length;
  for (let i = lines.length - 2; i >= 0; i--) {
    const m = /^([ \t]*)(?:(?:async[ \t]+)?def|class[ \t]+(\w+))\b/.exec(lines[i]);
    if (!m || m[1].length >= indent) continue;
    if (m[2]) return m[2];
    indent = m[1].length;
  }
}

function resolve(call: Call, defs: Definition[], masked: string): PythonSignature[] {
  const { fn, receiver } = call;
  if (receiver === undefined) {
    const own = defs.filter((d) => (d.owner ? d.fn === "__init__" && d.owner === fn : d.fn === fn));
    if (own.length) return own.slice(-1); // a later def replaces an earlier one
    if (fn === "range") return RANGE;
    const builtin = BUILTINS.get(fn);
    return builtin ? [builtin] : [];
  }
  const methods = defs.filter((d) => d.owner && d.fn === fn);
  const owner = receiver === "self" || receiver === "cls" ? enclosingClass(masked, call.open) : receiver;
  const exact = methods.filter((d) => d.owner === owner);
  // We don't know the receiver's type, so offer every class with this method.
  return exact.length ? exact.slice(-1) : methods;
}

function activeParameter(params: string[], call: Call): number {
  const keyword = /^\s*([A-Za-z_]\w*)\s*=(?!=)/.exec(call.argument)?.[1];
  if (keyword) {
    const i = params.findIndex((p) => /^\w+/.exec(p)?.[0] === keyword);
    return i >= 0 ? i : params.findIndex((p) => p.startsWith("**"));
  }
  let position = 0;
  for (let i = 0; i < params.length; i++) {
    if (params[i] === "/") continue;
    if (params[i] === "*" || params[i].startsWith("**")) return -1; // keyword-only from here
    if (params[i].startsWith("*") || position === call.commas) return i;
    position++;
  }
  return -1;
}

/** What to show for a cursor at `offset`, or undefined if it's not in a known call. */
export function pythonHint(code: string, offset: number): PythonHint | undefined {
  const masked = mask(code);
  const call = enclosingCall(masked, offset);
  if (!call) return;
  const signatures = resolve(call, definitions(code, masked), masked);
  if (!signatures.length) return;
  return { signatures, activeParameter: (s) => activeParameter(s.params, call) };
}
