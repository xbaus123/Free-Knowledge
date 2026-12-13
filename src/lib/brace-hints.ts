// Parameter hints for JavaScript/TypeScript, Go, C, and Rust. Like
// python-hints.ts, this scans the open file's text for function definitions
// and adds a list of common library functions; it doesn't check types.
import { blank, closingBracket, COMMENT, enclosingCall, parseLibrary, splitParams, STRING, type Call, type CallSyntax, type Hint, type Signature } from "./hints";

interface Definition {
  fn: string;
  /** The class, struct, or trait a method belongs to. */
  owner?: string;
  /** Called by its owner's name: new Stack(3). */
  constructs?: boolean;
  /** Rust's self parameter; calls with "." pass it themselves. */
  self?: string;
  /** Written before the name: C's return type. */
  prefix?: string;
  params: string[];
  returns: string;
  doc: string;
}

interface Scope {
  start: number;
  end: number;
  owner: string;
}

interface Language {
  mask: (code: string) => string;
  syntax: CallSyntax;
  /** Classes and impl blocks, for methods and for calls on this/self. */
  scopes: (masked: string) => Scope[];
  definitions: (code: string, masked: string, scopes: Scope[]) => Definition[];
  library: Map<string, Signature>;
}

const words = (list: string) => new Set(list.split(" "));
const isComment = (token: string) => token.startsWith("//") || token.startsWith("/*");
const maskWith = (tokens: RegExp) => (code: string) => code.replace(tokens, (m) => blank(m, isComment(m) ? COMMENT : STRING));

/** The comment directly above the line at `index`: its first paragraph. */
function commentAbove(code: string, masked: string, index: number): string {
  const lines: string[] = [];
  let end = masked.lastIndexOf("\n", index - 1);
  while (end >= 0) {
    const start = masked.lastIndexOf("\n", end - 1) + 1;
    const line = masked.slice(start, end);
    if (/^[\s\u0002]*\u0002[\s\u0002]*$/.test(line)) lines.unshift(code.slice(start, end));
    else if (!/^\s*#\[/.test(line)) break; // Rust attributes sit in between
    end = start - 1;
  }
  return lines
    .map((l) => l.replace(/^\s*(?:\/\/[/!]?|\/\*+|\*(?!\/))?/, "").replace(/\*+\/\s*$/, "").trim())
    .join("\n")
    .trim()
    .split(/\n\s*\n|\n?@\w/)[0]
    .replace(/\s*\n\s*/g, " ");
}

/** Reads the parameter list at or after `at`, skipping generics like <T> or [T any]. */
function readParams(code: string, masked: string, at: number, angles: boolean) {
  const skipSpace = () => {
    while (/\s/.test(masked[at] ?? "")) at++;
  };
  skipSpace();
  if (masked[at] === "<" || masked[at] === "[") {
    const close = closingBracket(masked, at);
    if (close < 0) return;
    at = close + 1;
    skipSpace();
  }
  if (masked[at] !== "(") return;
  const close = closingBracket(masked, at);
  if (close < 0) return;
  return { params: splitParams(code, masked, at + 1, close, angles), end: close + 1 };
}

/** Finds blocks whose header `pattern` matches up to its "{"; group 1 names the owner. */
function findScopes(masked: string, pattern: RegExp): Scope[] {
  return [...masked.matchAll(pattern)].map((m) => {
    const start = m.index + m[0].length - 1;
    const end = closingBracket(masked, start);
    return { start, end: end < 0 ? masked.length : end, owner: m[1] };
  });
}

/** The innermost scope around `offset`. */
const ownerAt = (scopes: Scope[], offset: number) => scopes.filter((s) => s.start < offset && offset <= s.end).pop()?.owner;

const tidy = (text: string) => text.replace(/\s+/g, " ").trim();
const NO_SCOPES = () => [];

// --- JavaScript and TypeScript ----------------------------------------------

const JS_TOKENS =
  /\/\/[^\r\n]*|\/\*[\s\S]*?(?:\*\/|$)|`(?:\\[\s\S]|[^`\\])*`?|"(?:\\[\s\S]|[^"\\\r\n])*"?|'(?:\\[\s\S]|[^'\\\r\n])*'?|([=(,:!&|?;][ \t]*)(\/(?:\\.|\[(?:\\.|[^\]\\\r\n])*\]|[^/*\\\r\n[])(?:\\.|\[(?:\\.|[^\]\\\r\n])*\]|[^/\\\r\n[])*\/)/g;

const maskJs = (code: string) =>
  code.replace(JS_TOKENS, (m, before?: string, regex?: string) => (regex ? before + blank(regex, STRING) : blank(m, isComment(m) ? COMMENT : STRING)));

const JS_KEYWORDS = words("if for while switch catch return typeof await function super import in of void delete throw case do else yield async");

const javascript: Language = {
  mask: maskJs,
  syntax: {
    callee: /(?:([\w$\])\u0001?]*)[ \t]*(\.)[ \t]*#?)?([A-Za-z_$][\w$]*)(?:<[^()]*>)?[ \t]*$/,
    keywords: JS_KEYWORDS,
    statement: /^[ \t]*(?:return|const|let|var|import|export|if|for|while|switch|throw|break|continue)\b/,
    declares: (before) => /\bfunction[ \t]*\*?[ \t]*$/.test(before),
    opensBlock: (before) => /(?:\)|=>)[ \t]*(?::[^,(]*)?$/.test(before),
  },
  scopes: (masked) => findScopes(masked, /\bclass\s+([\w$]+)[^{;()]*\{/g),
  definitions(code, masked, scopes) {
    const found: Definition[] = [];
    const add = (index: number, fn: string, at: number, kind: "function" | "value" | "method") => {
      const read = readParams(code, masked, at, true);
      if (!read) return;
      const after = /^\s*(?::\s*([^;={]+?|\{[^}]*\}))?\s*(=>|\{|;)/.exec(masked.slice(read.end, read.end + 400));
      if (kind === "value" && after?.[2] !== "=>") return;
      if (kind === "method" && after?.[2] !== "{") return;
      const owner = kind === "method" ? ownerAt(scopes, index) : undefined;
      if (kind === "method" && !owner) return;
      const constructs = fn === "constructor";
      found.push({ fn, owner, constructs, params: read.params, returns: after?.[1] ? `: ${tidy(after[1])}` : "", doc: commentAbove(code, masked, index) });
    };
    for (const m of masked.matchAll(/\bfunction\s*\*?\s*([\w$]+)/g)) add(m.index, m[1], m.index + m[0].length, "function");
    for (const m of masked.matchAll(/\b(?:const|let|var)\s+([\w$]+)\s*(?::[^=\n]+)?=\s*(?:async\b\s*)?(?:(function\b\s*\*?\s*[\w$]*)|([\w$]+)\s*=>)?/g)) {
      if (m[3]) found.push({ fn: m[1], params: [m[3]], returns: "", doc: commentAbove(code, masked, m.index) });
      else add(m.index, m[1], m.index + m[0].length, m[2] ? "function" : "value");
    }
    if (scopes.length) {
      for (const m of masked.matchAll(/(?:^|[{};])([ \t]*(?:(?:static|async|public|private|protected|override)[ \t]+)*[*#]?)([\w$]+)[ \t]*(?=[(<])/gm)) {
        if (!/^(?:if|for|while|switch|catch|function)$/.test(m[2])) add(m.index + m[0].length - m[2].length, m[2], m.index + m[0].length, "method");
      }
    }
    return found;
  },
  // A name starting with "." is a method on any value.
  library: parseLibrary(
    `
console.log(...values) | Prints values, separated by spaces.
console.error(...values) | Prints values to standard error.
parseInt(text, radix) | Text as an integer. radix is the base, usually 10.
parseFloat(text) | Text as a number.
Number(value) | The value converted to a number.
String(value) | The value converted to text.
Boolean(value) | true or false, by whether value counts as true.
isNaN(value) | true if value isn't a number.
setTimeout(callback, delay, ...args) | Calls callback once, after delay milliseconds.
setInterval(callback, delay, ...args) | Calls callback every delay milliseconds.
clearTimeout(id) | Cancels a setTimeout.
clearInterval(id) | Stops a setInterval.
fetch(url, options) | Requests a URL. Returns a promise of the response.
Promise(executor) | executor receives resolve and reject functions.
Promise.all(promises) | Waits for every promise, or the first failure.
Promise.race(promises) | Settles with the first promise to settle.
Promise.resolve(value) | A promise already fulfilled with value.
Promise.reject(reason) | A promise already rejected with reason.
Error(message, options) | An error to throw.
Map(entries) | A map, optionally filled from [key, value] pairs.
Set(values) | A set, optionally filled from values.
Array.from(iterable, mapFn) | An array of the items, optionally each passed through mapFn.
Array.isArray(value) | true if value is an array.
Object.keys(object) | An array of the object's keys.
Object.values(object) | An array of the object's values.
Object.entries(object) | An array of [key, value] pairs.
Object.fromEntries(entries) | An object built from [key, value] pairs.
Object.assign(target, ...sources) | Copies properties from sources into target.
Object.freeze(object) | Stops the object from being changed.
JSON.stringify(value, replacer, space) | The value as JSON text. space sets the indentation.
JSON.parse(text, reviver) | The value that JSON text describes.
Math.max(...values) | The largest value.
Math.min(...values) | The smallest value.
Math.floor(x) | x rounded down.
Math.ceil(x) | x rounded up.
Math.round(x) | x rounded to the nearest integer.
Math.trunc(x) | x without its fraction.
Math.abs(x) | The absolute value of x.
Math.sqrt(x) | The square root of x.
Math.pow(base, exponent) | base to the power exponent.
.map(callback) | A new array of callback's result for each item. callback gets (item, index, array).
.filter(callback) | A new array of the items for which callback returns true. callback gets (item, index, array).
.reduce(callback, initialValue) | Combines the items into one value. callback gets (total, item, index, array).
.forEach(callback) | Calls callback for each item.
.find(callback) | The first item for which callback returns true, or undefined.
.findIndex(callback) | The index of the first item for which callback returns true, or -1.
.some(callback) | true if callback returns true for at least one item.
.every(callback) | true if callback returns true for every item.
.push(...items) | Adds items to the end. Returns the new length.
.unshift(...items) | Adds items to the start. Returns the new length.
.splice(start, deleteCount, ...items) | Removes deleteCount items at start and inserts items there.
.slice(start, end) | A copy from start up to, but not including, end.
.sort(compare) | Sorts in place. compare(a, b) is negative when a comes first.
.join(separator) | The items as text, with separator between them.
.split(separator, limit) | An array of the pieces between separators.
.includes(value, start) | true if value is inside.
.indexOf(value, start) | Where value first appears, or -1.
.replace(pattern, replacement) | New text with the first match replaced, or every match of a /g regex.
.replaceAll(pattern, replacement) | New text with every match replaced.
.padStart(length, fill) | The text padded at the start to length.
.padEnd(length, fill) | The text padded at the end to length.
.startsWith(text, start) | true if it begins with text.
.endsWith(text, end) | true if it ends with text.
.repeat(count) | The text repeated count times.
.then(onFulfilled, onRejected) | Runs when the promise settles.
.catch(onRejected) | Runs if the promise fails.`,
    maskJs,
  ),
};

// --- Go ---------------------------------------------------------------------

const maskGo = maskWith(/\/\/[^\r\n]*|\/\*[\s\S]*?(?:\*\/|$)|`[^`]*`?|"(?:\\.|[^"\\\r\n])*"?|'(?:\\.|[^'\\\r\n])*'?/g);

const go: Language = {
  mask: maskGo,
  syntax: {
    callee: /(?:([\w\])\u0001]*)[ \t]*(\.)[ \t]*)?([A-Za-z_]\w*)(?:\[[^()]*\])?[ \t]*$/,
    keywords: words("if for switch select return func go defer range case var const type import interface struct map chan else"),
    statement: /^[ \t]*(?:return|var|const|type|import|package|if|for|switch|select|defer|go|break|continue|func[ \t]+\w)\b/,
    declares: (before) => /\bfunc[ \t]*(?:\([^)]*\)[ \t]*)?$/.test(before),
    opensBlock: (before) => /\)[ \t]*(?:[\w.*[\]]+[ \t]*)?$/.test(before),
  },
  scopes: NO_SCOPES,
  definitions(code, masked) {
    const found: Definition[] = [];
    const pattern = /^func[ \t]+(?:\([ \t]*(?:\w+[ \t]+)?\*?[ \t]*(\w+)(?:\[[^\]]*\])?[ \t]*\)[ \t]*)?(\w+)|\b(\w+)[ \t]*(?::=|=)[ \t]*func\b/gm;
    for (const m of masked.matchAll(pattern)) {
      const read = readParams(code, masked, m.index + m[0].length, false);
      if (!read) continue;
      const returns = tidy(/^[^\n{]*/.exec(masked.slice(read.end))![0].replace(/[\u0001\u0002]/g, ""));
      found.push({ fn: m[2] ?? m[3], owner: m[1], params: read.params, returns: returns && ` ${returns}`, doc: commentAbove(code, masked, m.index) });
    }
    return found;
  },
  library: parseLibrary(
    `
append(slice []T, items ...T) []T | The slice with items added. Assign the result back.
cap(v) int | How many items v can hold before it must grow.
clear(v) | Empties a map, or zeroes a slice.
close(channel) | Closes a channel: no more sends.
copy(dst, src []T) int | Copies items from src into dst. Returns how many.
delete(m map[K]V, key K) | Removes key from the map.
len(v) int | The number of items, or bytes in a string.
make(type, size ...int) | Creates a slice, map, or channel.
max(x T, rest ...T) T | The largest value.
min(x T, rest ...T) T | The smallest value.
new(type) | A pointer to a new zero value.
panic(v any) | Stops normal execution with an error.
fmt.Println(a ...any) (n int, err error) | Prints values with spaces between and a newline after.
fmt.Print(a ...any) (n int, err error) | Prints values.
fmt.Printf(format string, a ...any) (n int, err error) | Prints text with verbs like %d, %s, and %v filled in.
fmt.Sprintf(format string, a ...any) string | Like Printf, but returns the text.
fmt.Sprint(a ...any) string | Like Print, but returns the text.
fmt.Errorf(format string, a ...any) error | A formatted error. %w wraps another error.
fmt.Fprintf(w io.Writer, format string, a ...any) (n int, err error) | Like Printf, but writes to w.
fmt.Fprintln(w io.Writer, a ...any) (n int, err error) | Like Println, but writes to w.
errors.New(text string) error | An error with this message.
errors.Is(err, target error) bool | true if err is, or wraps, target.
errors.As(err error, target any) bool | Finds an error of target's type and stores it there.
strings.Contains(s, substr string) bool | true if substr is in s.
strings.HasPrefix(s, prefix string) bool | true if s begins with prefix.
strings.HasSuffix(s, suffix string) bool | true if s ends with suffix.
strings.Index(s, substr string) int | Where substr first appears, or -1.
strings.Split(s, sep string) []string | The pieces of s between separators.
strings.Join(elems []string, sep string) string | The pieces joined, with sep between them.
strings.Fields(s string) []string | The words of s, split on whitespace.
strings.Repeat(s string, count int) string | s repeated count times.
strings.ReplaceAll(s, old, new string) string | s with every old replaced by new.
strings.ToLower(s string) string | s in lower case.
strings.ToUpper(s string) string | s in upper case.
strings.TrimSpace(s string) string | s without whitespace at either end.
strconv.Itoa(i int) string | An integer as decimal text.
strconv.Atoi(s string) (int, error) | Decimal text as an integer.
strconv.ParseInt(s string, base int, bitSize int) (int64, error) | Text in the given base as an integer.
strconv.ParseFloat(s string, bitSize int) (float64, error) | Text as a number.
sort.Ints(x []int) | Sorts in place.
sort.Strings(x []string) | Sorts in place.
sort.Slice(x any, less func(i, j int) bool) | Sorts in place. less says whether item i comes before item j.
math.Sqrt(x float64) float64 | The square root of x.
math.Pow(x, y float64) float64 | x to the power y.
math.Abs(x float64) float64 | The absolute value of x.
math.Max(x, y float64) float64 | The larger value.
math.Min(x, y float64) float64 | The smaller value.
time.Sleep(d time.Duration) | Pauses this goroutine.
time.Since(t time.Time) time.Duration | The time passed since t.
time.After(d time.Duration) <-chan time.Time | A channel that receives once, after d.
os.ReadFile(name string) ([]byte, error) | The whole contents of a file.
os.WriteFile(name string, data []byte, perm os.FileMode) error | Writes data to a file, replacing it.
os.Open(name string) (*os.File, error) | Opens a file for reading.
os.Getenv(key string) string | An environment variable, or "".
os.Exit(code int) | Ends the program. 0 means success.
log.Println(v ...any) | Logs values with a timestamp.
log.Printf(format string, v ...any) | Logs formatted text with a timestamp.
log.Fatal(v ...any) | Logs values, then exits with status 1.
http.HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) | Calls handler for requests matching pattern.
http.ListenAndServe(addr string, handler http.Handler) error | Serves HTTP on addr. A nil handler uses HandleFunc's routes.
http.Get(url string) (*http.Response, error) | Requests a URL.
http.Error(w http.ResponseWriter, error string, code int) | Replies with an error message and status code.`,
    maskGo,
  ),
};

// --- C ----------------------------------------------------------------------

const maskC = maskWith(/\/\/[^\r\n]*|\/\*[\s\S]*?(?:\*\/|$)|"(?:\\[\s\S]|[^"\\\r\n])*"?|'(?:\\.|[^'\\\r\n])*'?/g);

const c: Language = {
  mask: maskC,
  syntax: {
    callee: /(?:([\w\])]*)[ \t]*(\.|->)[ \t]*)?([A-Za-z_]\w*)[ \t]*$/,
    keywords: words("if for while switch return sizeof case else do int char long short unsigned signed float double void"),
    statement: /^[ \t]*(?:(?:return|if|for|while|switch|do|else|break|continue|goto|case|typedef|struct)\b|#)/,
    // "int max_of(" at the left margin, or a macro being defined.
    declares: (before) => /^(?!return\b|else\b)[A-Za-z_][\w \t*]*[ \t*]$/.test(before) || /^[ \t]*#[ \t]*define[ \t]+$/.test(before),
    opensBlock: (before) => /\)[ \t]*$/.test(before) && !/[=(,][ \t]*\([\w \t*[\]]*\)[ \t]*$/.test(before), // (struct point){1, 2} is a value
  },
  scopes: NO_SCOPES,
  definitions(code, masked) {
    const found: Definition[] = [];
    for (const m of masked.matchAll(/^([A-Za-z_][\w \t*]*?[ \t*])(\w+)[ \t]*(?=\()|^[ \t]*#[ \t]*define[ \t]+(\w+)(?=\()/gm)) {
      if (m[1] && /^(?:return|else|typedef)\b/.test(m[1])) continue;
      const read = readParams(code, masked, m.index + m[0].length, false);
      if (!read || (m[1] && !/^[\s\u0002]*[{;]/.test(masked.slice(read.end, read.end + 400)))) continue;
      const type = m[1]?.replace(/\b(?:static|inline|extern)\b/g, "").replace(/\s+/g, " ").trimStart();
      const params = read.params.length === 1 && read.params[0] === "void" ? [] : read.params;
      found.push({ fn: m[2] ?? m[3], prefix: type, params, returns: "", doc: commentAbove(code, masked, m.index) });
    }
    return found;
  },
  library: parseLibrary(
    `
printf(const char *format, ...) int | Prints text with %d, %s, and so on filled in.
fprintf(FILE *stream, const char *format, ...) int | Like printf, but writes to stream.
snprintf(char *buffer, size_t size, const char *format, ...) int | Like printf, but writes at most size bytes to buffer.
sprintf(char *buffer, const char *format, ...) int | Like printf into buffer, with no size check. Prefer snprintf.
scanf(const char *format, ...) int | Reads values into pointers. Returns how many it read.
sscanf(const char *text, const char *format, ...) int | Like scanf, but reads from text.
puts(const char *s) int | Prints s and a newline.
putchar(int c) int | Prints one character.
fgets(char *buffer, int size, FILE *stream) char * | Reads a line of at most size - 1 characters.
fopen(const char *path, const char *mode) FILE * | Opens a file. NULL on failure.
fclose(FILE *stream) int | Closes a file.
fread(void *buffer, size_t size, size_t count, FILE *stream) size_t | Reads count items of size bytes.
fwrite(const void *data, size_t size, size_t count, FILE *stream) size_t | Writes count items of size bytes.
perror(const char *message) void | Prints message and the last error.
malloc(size_t size) void * | Allocates size bytes, uninitialized. NULL on failure.
calloc(size_t count, size_t size) void * | Allocates count items of size bytes, set to zero.
realloc(void *ptr, size_t size) void * | Resizes an allocation. It may move.
free(void *ptr) void | Releases an allocation.
exit(int status) void | Ends the program. 0 means success.
atoi(const char *s) int | Text as an integer, or 0 if it isn't one.
strtol(const char *s, char **end, int base) long | Text as an integer. end is set to where reading stopped.
abs(int n) int | The absolute value of n.
qsort(void *base, size_t count, size_t size, int (*compare)(const void *, const void *)) void | Sorts an array in place.
strlen(const char *s) size_t | The length of s, without its final zero byte.
strcmp(const char *a, const char *b) int | 0 if equal, negative if a comes first, positive if b does.
strncmp(const char *a, const char *b, size_t n) int | Like strcmp, for at most n characters.
strcpy(char *dst, const char *src) char * | Copies src to dst, with no size check.
strncpy(char *dst, const char *src, size_t n) char * | Copies at most n characters. It may leave out the final zero byte.
strcat(char *dst, const char *src) char * | Adds src to the end of dst, with no size check.
strchr(const char *s, int c) char * | The first c in s, or NULL.
strstr(const char *haystack, const char *needle) char * | The first needle in haystack, or NULL.
strdup(const char *s) char * | A copy of s to free later.
memcpy(void *dst, const void *src, size_t n) void * | Copies n bytes. The two must not overlap.
memmove(void *dst, const void *src, size_t n) void * | Copies n bytes. The two may overlap.
memset(void *dst, int byte, size_t n) void * | Sets n bytes to the same value.
memcmp(const void *a, const void *b, size_t n) int | Compares n bytes. 0 if equal.
assert(expression) void | Stops the program if expression is false.
sqrt(double x) double | The square root of x.
pow(double x, double y) double | x to the power y.`,
    maskC,
  ),
};
// Show the return type in front, as C declarations do.
for (const s of c.library.values()) {
  const type = s.returns.trim();
  s.name = type.endsWith("*") ? `${type}${s.name}` : `${type} ${s.name}`;
  s.returns = "";
}

// --- Rust -------------------------------------------------------------------

const RUST_TOKENS =
  /\/\/[^\r\n]*|\/\*[\s\S]*?(?:\*\/|$)|\bb?r(#*)"[\s\S]*?"\1|"(?:\\[\s\S]|[^"\\])*"?|'(?:\\'|\\[^'\r\n]+|[^'\\\r\n])'|((?:[(,=]|\bmove)\s*)(\|[^|\r\n]*\|)/g;

const maskRust = (code: string) =>
  code.replace(RUST_TOKENS, (m, _hashes?: string, before?: string, closure?: string) =>
    // A closure's |a, b| isn't a pair of arguments.
    closure ? before + closure.replace(/,/g, STRING) : blank(m, isComment(m) ? COMMENT : STRING),
  );

const rust: Language = {
  mask: maskRust,
  syntax: {
    callee: /(?:([\w\])>\u0001?]*)[ \t]*(\.|::)[ \t]*)?([A-Za-z_]\w*!?)(?:::<[^()]*>)?[ \t]*$/,
    keywords: words("if for while match return fn in let mut move as else loop where impl pub crate"),
    statement: /^[ \t]*(?:let|return|use|mod|pub|fn|impl|struct|enum|trait|for|while|loop|break|continue)\b/,
    declares: (before) => /\bfn[ \t]+$/.test(before),
    opensBlock: (before) => /(?:\)|\|)[ \t]*(?:->[^,(]*)?$/.test(before),
  },
  scopes: (masked) =>
    // impl Stack, impl<T> Stack<T>, impl Display for Stack, trait Shape
    findScopes(masked, /^[ \t]*(?:pub(?:\([^)]*\))?[ \t]+)?(?:unsafe[ \t]+)?(?:impl\b(?:[ \t]*<[^{\n]*?>(?=[ \t]))?(?:[^{;\n]*?[ \t]for)?|trait)[ \t]+(\w+)[^{;]*\{/gm),
  definitions(code, masked, scopes) {
    const found: Definition[] = [];
    for (const m of masked.matchAll(/\bfn[ \t]+(\w+)/g)) {
      const read = readParams(code, masked, m.index + m[0].length, true);
      if (!read) continue;
      const self = /^(?:&\s*(?:'\w+\s+)?)?(?:mut\s+)?self\b/.test(read.params[0] ?? "") ? read.params.shift() : undefined;
      const returns = tidy(/^\s*(->[^{;]*?)?\s*(?:\bwhere\b|[{;]|$)/.exec(masked.slice(read.end, read.end + 400))?.[1] ?? "");
      found.push({ fn: m[1], owner: ownerAt(scopes, m.index), self, params: read.params, returns: returns && ` ${returns}`, doc: commentAbove(code, masked, m.index) });
    }
    return found;
  },
  library: parseLibrary(
    `
println!(format, args...) | Prints text with each {} filled in, and a newline.
print!(format, args...) | Prints text with each {} filled in.
eprintln!(format, args...) | Like println!, but to standard error.
format!(format, args...) | Like println!, but returns a String.
write!(destination, format, args...) | Writes formatted text. Returns a Result.
writeln!(destination, format, args...) | Like write!, with a newline.
panic!(format, args...) | Stops the thread with an error message.
assert!(condition, message...) | Panics if condition is false.
assert_eq!(left, right, message...) | Panics if the two aren't equal.
assert_ne!(left, right, message...) | Panics if the two are equal.
todo!(message...) | Marks unfinished code. Panics if it runs.
Some(value: T) -> Option<T> | An Option that holds a value.
Ok(value: T) -> Result<T, E> | A successful Result.
Err(error: E) -> Result<T, E> | A failed Result.
drop(value: T) | Drops a value before its scope ends.
String::from(text: &str) -> String | An owned String copied from text.
String::with_capacity(capacity: usize) -> String | An empty String with room for capacity bytes.
Vec::with_capacity(capacity: usize) -> Vec<T> | An empty Vec with room for capacity items.
Box::new(value: T) -> Box<T> | Moves value to the heap.
Rc::new(value: T) -> Rc<T> | A reference-counted pointer to value.
Rc::clone(pointer: &Rc<T>) -> Rc<T> | Another pointer to the same value.
Arc::new(value: T) -> Arc<T> | Like Rc, but shareable between threads.
Arc::clone(pointer: &Arc<T>) -> Arc<T> | Another pointer to the same value.
Cell::new(value: T) -> Cell<T> | A value that can change behind a shared reference.
RefCell::new(value: T) -> RefCell<T> | A value whose borrows are checked at run time.
Mutex::new(value: T) -> Mutex<T> | A value only one thread can use at a time.
thread::spawn(f: F) -> JoinHandle<T> | Runs a closure on a new thread.
thread::sleep(duration: Duration) | Pauses this thread.
Duration::from_secs(seconds: u64) -> Duration | A length of time.
Duration::from_millis(millis: u64) -> Duration | A length of time.
fs::read_to_string(path: P) -> io::Result<String> | The whole contents of a text file.
fs::write(path: P, contents: C) -> io::Result<()> | Writes a file, replacing it.
mem::swap(a: &mut T, b: &mut T) | Swaps two values.
mem::replace(destination: &mut T, value: T) -> T | Puts in a new value and returns the old one.
mem::take(destination: &mut T) -> T | Takes the value, leaving the default behind.`,
    maskRust,
  ),
};

// --- Lookup -----------------------------------------------------------------

/** A definition as this call sees it. */
function toSignature(d: Definition, call: Call): Signature {
  const viaPath = call.separator === "::";
  const params = d.self && viaPath ? [d.self, ...d.params] : d.params;
  const name = d.constructs ? d.owner! : d.owner ? `${d.owner}${viaPath ? "::" : "."}${d.fn}` : `${d.prefix ?? ""}${d.fn}`;
  return { name, params, returns: d.returns, doc: d.doc };
}

function resolve(language: Language, call: Call, defs: Definition[], scopes: Scope[]): Signature[] {
  const { receiver, separator, fn } = call;
  const show = (found: Definition[]) => found.map((d) => toSignature(d, call));
  const known = (name: string) => {
    const signature = language.library.get(name);
    return signature ? [signature] : [];
  };
  const plain = defs.filter((d) => (d.constructs ? d.owner === fn : !d.owner && d.fn === fn)).slice(-1);
  if (receiver === undefined) return plain.length ? show(plain) : known(fn);
  if (separator === "->") return []; // a C function pointer

  // obj.method( can't reach a Rust function without self.
  const methods = defs.filter((d) => d.owner && !d.constructs && d.fn === fn && (language !== rust || separator === "::" || d.self));
  const owner = /^(?:this|self|Self)$/.test(receiver) ? ownerAt(scopes, call.open) : receiver;
  const exact = methods.filter((d) => d.owner === owner).slice(-1);
  if (exact.length) return show(exact);
  const qualified = known(`${receiver}${separator}${fn}`);
  if (qualified.length) return qualified;
  if (separator === "::") return /^[a-z]/.test(receiver) ? show(plain) : []; // module::function
  // We don't know the receiver's type, so offer every type with this method.
  return methods.length ? show(methods) : known(`.${fn}`);
}

function activeParameter(params: string[], call: Call): number {
  if (call.commas < params.length) return call.commas;
  return params[params.length - 1]?.includes("...") ? params.length - 1 : -1;
}

const hintFor = (language: Language) => (code: string, offset: number): Hint | undefined => {
  const masked = language.mask(code);
  const call = enclosingCall(masked, offset, language.syntax);
  if (!call) return;
  const scopes = language.scopes(masked);
  const signatures = resolve(language, call, language.definitions(code, masked, scopes), scopes);
  if (!signatures.length) return;
  return { signatures, activeParameter: (s) => activeParameter(s.params, call) };
};

export const javascriptHint = hintFor(javascript);
export const goHint = hintFor(go);
export const cHint = hintFor(c);
export const rustHint = hintFor(rust);
