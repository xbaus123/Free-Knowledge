# FreeKnowledge

A free, open-source, offline-first desktop app for learning programming, systems engineering, and system design. Lessons run entirely on your machine using the compilers and runtimes you already have installed. No cloud sandboxes, accounts, or internet connection required.

> **Status:** early. You can take courses end to end (lesson reader, code editor, hidden-test grading, saved progress) and write your own in Creator Studio, then share them as `.dojo` files. System design lessons (draw an architecture, then simulate traffic through it) are in progress; the AI tutor is next.

## Architecture

```
┌────────────── Tauri v2 (Rust) ──────────────┐
│  React + TS + Tailwind webview              │
│      │  HTTP / WebSocket (bearer token)     │
│      ▼                                      │
│  Go engine sidecar  ── 127.0.0.1:14200      │
│   • runs code in temp workspaces            │
│   • per-run timeouts, process-group kill    │
│   • exits when Tauri's stdin pipe closes    │
└─────────────────────────────────────────────┘
```

- `src/`: React frontend. `src/lib/engine.ts` is the engine client; `src/components/` has the home screen and lesson workspace.
- `src-tauri/`: Rust shell. It starts the engine with a random per-launch token and gives that token to the webview through the `engine_info` command.
- `sidecar-go/`: the engine. `internal/runner` runs code, `internal/course` reads course packs, `internal/grader` runs hidden tests, `internal/progress` stores progress in SQLite, `internal/studio` edits courses and reads/writes `.dojo` files, `internal/simulator` runs system design traffic simulations, `internal/docker` grades Docker and Compose lessons against the local Docker daemon, and `internal/server` handles HTTP/WS, auth, and CORS.
- `courses/`: course packs bundled with the app.
- `scripts/build-sidecar.mjs`: compiles the engine to `src-tauri/binaries/engine-<target-triple>`.

### Engine API

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/health` | none | `{status, version}` |
| GET | `/runtimes` | token | Supported languages and whether each toolchain is installed |
| POST | `/run` | token | `{language, code, stdin?, timeoutMs?}` → `{phase, exitCode, stdout, stderr, timedOut, truncated, durationMs}` |
| GET | `/courses` | token | All courses (user courses override bundled ones with the same ID) |
| GET | `/courses/{course}` | token | One course and its lesson list |
| GET | `/courses/{course}/lessons/{lesson}` | token | Lesson markdown and starter code (never the tests) |
| POST | `/courses/{course}/lessons/{lesson}/submit` | token | `{code}` → `{passed, tests: [{name, status, message, durationMs}], stdout, stderr, …}` |
| POST | `/courses/{course}/lessons/{lesson}/validate` | token | Grades the lesson's `reference.*` solution, so authors can check their tests |
| GET, POST, DELETE | `/courses/{course}/lessons/{lesson}/telemetry`, `GET /telemetry` | token | Local learning insights (only for lessons with telemetry on) |
| GET | `/progress` | token | Streak, lessons completed, and per-lesson progress for every course |
| GET | `/courses/{course}/lessons/{lesson}/progress` | token | Saved code, attempts, and completion for one lesson |
| PUT / DELETE | `/courses/{course}/lessons/{lesson}/progress/code` | token | Autosave `{code}`, or reset to the starter |
| GET, POST | `/courses/{course}/vocab` | token | The course's words merged with the learner's own, or add one: `{term, definition, override?}` (`override` lets it replace the course's definition) |
| PUT, DELETE | `/courses/{course}/vocab/{id}` | token | Change or remove a saved word |
| POST | `/simulate` | token | `{course?, lesson?, graph: {nodes, edges}}` → `{passed, message, issues, metrics, nodes}`; with a lesson, its targets apply and progress is recorded |
| POST, PUT, DELETE | `/studio/...` | token | Creator Studio: create and edit courses and lessons (user courses only), `check` a lesson, `export` a course to a `.dojo` path, `import` one |
| GET | `/docker/status?course=…` | token | `{available, version, os, compose, cli, error?, missingImages}`; `cli` is whether the `docker` command was found; `missingImages` are the course's `precache_images` not yet downloaded |
| GET | `/docker/lab?course=…&lesson=…` | token | A `daemon_verify` lab's live state: `{exists, containers: [{name, image, exists, state, health, networks}]}` |
| GET, DELETE | `/docker/build-cache` | token | `{totalBytes, reclaimableBytes, freedBytes}`; DELETE clears Docker's whole build cache (it's shared by every project on the machine) |
| POST | `/docker/compose/topology` | token | `{content}` (a Compose file) → `{services, networks, volumes}` for the topology diagram |
| GET | `/ws/run?token=…` | token | Send `{"type":"run",…}` or `{"type":"submit","course","lesson","code"}`; receive streamed `output` messages, then a `result` or `grade` message. Send `{"type":"cancel"}` to stop. Docker jobs: `{"type":"docker_pull","course"}` (→ `pull_progress` messages, then `pull_done`), `{"type":"lab_reset","course","lesson"}` (→ `output`, then `lab_ready`), `{"type":"lab_clean",…}` (→ `lab_cleaned`). A docker lesson's `grade` adds `docker: {image: {sizeBytes, budgetBytes, layers}, topology, logs}`. |

Supported languages: Python, JavaScript (Node), Go, C (gcc), Rust (rustc).

## Writing a course

A course is a folder of lesson folders. The folder names are the IDs.

```
courses/my-course/
  course.json            {"title", "description", "author", "version", "language"?, "lessons"?: [ids]}
  vocab.json             optional words learners can click (see Vocab)
  01-first-lesson/
    lesson.md            instructions (the first "# " heading is the default title)
    config.json          {"title", "language", "languages"?, "timeoutMs"}
    starter.py           code the learner starts from
    solution_test.py     hidden tests
    reference.py         your solution; `validate` checks that it passes
```

Lessons are ordered by `course.json`'s `lessons` list, or by folder name if it's absent. The learner's code is saved as `solution.<ext>` next to the tests. Tests use only each language's standard tooling:

| Language | Tests | Importing the learner's code |
|---|---|---|
| Python | `unittest` (docstrings become test names) | `from solution import greet` |
| JavaScript | `node:test` + `node:assert` (ES modules) | `import { sum } from "./solution.js"` |
| Go | `testing` (subtests are reported individually) | same package |
| C | `#include "fk_test.h"`, then `TEST(name) { EXPECT_EQ_INT(a, b); }` | declare the prototype; don't write `main` |
| Rust | `#[test]` functions | `use super::*;` |

See `courses/getting-started` for one example of each.

Each lesson sets its own `language`; a course doesn't need one (`course.json`'s `language` is only a fallback for older packs).

#### Lessons in several languages

A full-stack lesson can mix languages, for example a Python backend and a JavaScript frontend. List them in `config.json`, main language first, and turn on multiple files:

```json
{ "title": "Prices, end to end", "languages": ["python", "javascript"], "capabilities": { "multi_file": true } }
```

Give each language its own tests (`solution_test.py`, `solution_test.js`). The grader runs each language's tests in turn against the same files, and shows every test labeled with its language. The lesson passes when all of them do. In Creator Studio, use **+ Add language** in a code lesson's header: it adds a working starter file and example tests for that language, and a Tests tab for each one. Files of other kinds (HTML, CSS, SQL, YAML, …) can sit in the file tree too, with syntax highlighting.

### Optional lessons

Set `"optional": true` in a lesson's `config.json` (or tick **Optional** in Creator Studio) for extra challenges. Learners see an **Optional** label and can open the lesson like any other, but it isn't numbered, and they can finish the course without it.

### Vocab

Put a `vocab.json` beside `course.json` to give a course a glossary. Its words highlight on hover in every lesson, and clicking one shows the definition. Learners can add their own words, or their own version of yours.

```json
[
  { "term": "Frame Check Sequence", "aliases": ["FCS"], "definition": "A checksum at the end of a frame." },
  { "term": "Autonomous system", "exact": ["AS"], "definition": "A network run by one organization." }
]
```

Whole words match in any case, and so do simple plurals. `aliases` are other names for the same thing. Names in `exact` only match in exactly that case, for ones that are also ordinary words. See `courses/internetworking/vocab.json`.

### Lesson capabilities

Any lesson can turn on optional features in `config.json` (or with the toggles in Creator Studio):

```json
"capabilities": { "scratchpad": true, "multi_file": true, "telemetry": true, "read_only_files": ["text_utils.py"] }
```

- **`scratchpad`**: a slide-over code runner in any of the five languages, for trying things out. It isn't graded. In the lesson's language, the learner's current lesson files are importable (single-file lessons as `solution.<ext>`).
- **`multi_file`** (code lessons): learners get a file tree and tabs. The starting files live in the lesson's `starter/` folder, nested folders allowed. Your solution versions of the editable files go in `reference/`. Files in `read_only_files` are locked in the editor, and grading always uses the lesson's copy, so editing a helper can't change the result.
- **`telemetry`**: records reading and typing time, attempts, scratchpad runs, and error types (syntax, compile, failed assertion, runtime, timeout) in the local progress database. It never records code. Learners see it under **Insights**, can clear it, and can turn recording off.

See `courses/getting-started/08-modules` for a lesson using all three.

### Article and quiz lessons

For a reading-only lesson, set `"type": "article"` in `config.json`; the lesson is just `lesson.md`, and learners finish it with **Mark Complete**.

For multiple-choice questions, set `"type": "quiz"`. Questions go in `config.json`; answers go in the hidden `solution.json`, with an optional explanation that learners see once they answer correctly:

```json
// config.json
{ "type": "quiz", "title": "Big-O", "questions": [{ "prompt": "Binary search runs in…", "options": ["O(n)", "O(log n)"] }] }
// solution.json
{ "answers": [{ "correct_index": 1, "explanation": "Each step halves the range." }] }
```

A single question can use a shorter form instead: `"options": [...]` in `config.json` with the question in `lesson.md`, and `{"correct_index": 0, "explanation": "…"}` in `solution.json`. Learners submit `{"answers": [1]}` to the lesson's `submit` endpoint. Each question is marked right or wrong, but a wrong answer doesn't reveal the right one. True/false questions are a question with two options.

Add `"immediate_feedback": true` to check each answer as soon as the learner picks it (through the lesson's `check` endpoint, `{"question": 0, "answer": 1}`), instead of all at once on submit. A question locks once it's answered correctly, and the quiz completes when every question is right. The Studio's quiz editor has a checkbox for it. Every quiz in the System Design course uses it.

**Click questions** ask the learner to click the right part of some text or code: a field in a packet, or the line with the bug. Put the text in `content` and wrap each clickable part in `«…»`. Without any marks, every line is clickable. `language` adds syntax highlighting:

```json
// config.json
{ "type": "click", "prompt": "Click the destination port.", "content": "«c7 38» «00 50» «00 05»" }
{ "type": "click", "prompt": "Select every system call.", "multiple": true, "language": "c", "content": "int fd = open(name, 0);\nprintf(\"hi\");\nclose(fd);" }
// solution.json
{ "correct_parts": [1], "explanation": "00 50 is port 80." }
{ "correct_parts": [0, 2] }
```

`correct_parts` counts from 0: marked parts in reading order, or lines (blank ones included, though they can't be clicked). With `"multiple": true`, learners select every right part and then press **Check**; a wrong answer tells them whether something doesn't belong or there's more to find, but not which part. Learners' answers are sent as a list, such as `{"answers": [[1], [0, 2]]}`. Mark some plausible wrong parts too, or the marks give the answer away.

**Journeys** follow a packet across a network map. Add a `diagram` to a quiz, and learners see one question at a time, with the next one unlocking when they get it right. Each question can have a `scene`, which says where the packet is and what its headers hold. When the scene changes, the packet moves across the map, and header values that changed are marked:

```json
// config.json
{
  "type": "quiz",
  "diagram": {
    "nodes": [
      { "id": "laptop", "label": "Laptop", "kind": "laptop", "x": 5, "y": 50, "detail": "10.0.1.5" },
      { "id": "r1", "label": "Router", "kind": "router", "x": 50, "y": 50 },
      { "id": "server", "label": "Server", "kind": "server", "x": 95, "y": 50 }
    ],
    "links": [["laptop", "r1"], ["r1", "server"]]
  },
  "questions": [
    { "type": "click", "on_diagram": true, "prompt": "Who gets the frame next?",
      "scene": { "at": "laptop", "note": "The laptop sends a packet.", "packet": [{ "name": "TTL", "value": "64" }] } },
    { "type": "written", "prompt": "What will the TTL be when it leaves?", "scene": { "at": "r1", "packet": [{ "name": "TTL", "value": "64" }] } }
  ]
}
// solution.json
{ "answers": [{ "correct_parts": [1] }, { "accepted_answers": ["63"] }] }
```

`x` and `y` are percentages of the map. `kind` picks the icon: `laptop`, `phone`, `server`, `printer`, `switch`, `router`, `firewall`, or `cloud`. A question without a `scene` keeps the previous one. Set `"new_packet": true` on a scene that starts following a different packet, so it doesn't count as the old one moving. A scene can also have `tables`, which show what a device knows:

```json
"tables": [{ "name": "MAC address table", "columns": ["MAC address", "Port"], "rows": [["Laptop", "1"]] }]
```

A table stays on show, found by its `name`, until a later scene replaces it, and rows that are new get marked. Give it empty `rows` to start with, and learners see it fill in.

With `"on_diagram": true`, a click question is answered on the map, and `correct_parts` counts the `nodes` from 0. The other question types work too. Answers are always checked one at a time, whatever `immediate_feedback` says. Learners' apps receive every scene at the start, so keep a scene from giving away its own question's answer.

### System design lessons

Set `"type": "system-design"` in a lesson's `config.json`, with `maxLatencyMs` as the p99 target. Instead of code files, the lesson has `starter.json` (the diagram learners start from) and `solution.json` (a reference design that must pass). Both are React Flow graphs of nodes and edges. **Simulate Traffic** sends 1,000 requests over one second through the learner's diagram by default. An optional `"simulation"` object in `config.json` sets up a richer scenario: `palette` (which node types the canvas offers: `client`, `cdn`, `rateLimiter`, `loadBalancer`, `server`, `cache`, `database`, `replica`, `queue`, `searchIndex`, `lock`, `schemaRegistry`), `traffic` (request count, read/write/static mix, keys, read-your-writes follow-ups, spikes, client app versions, write fan-out cost), graded `faults` (crashes and cut connections), a rolling deploy with a `schema` to evolve, and `goals` (stale reads, failed requests, write latency, queue wait, required node types). `"kind": "fencing"` runs the distributed lock scenario instead. The Studio edits it on the lesson's Simulation tab; `sidecar-go/internal/simulator/scenario.go` documents every field. Grading is by behavior (overloaded servers, p99 latency, unanswered requests), so any design with enough capacity passes. Add `"max_budget": 95` to cap the monthly cost; the engine prices each node (Load Balancer $20, Server $10 plus $10 per connection-pool slot past 4, Database $50 plus $40 for a replica) and fails designs over budget. `GET /simulate/catalog` lists the prices.

Learners can double-click a node to change its settings (a server's connection pool, a database's sync/async replication, a load balancer's algorithm). Every run returns a **timeline** of frames (per-node CPU, pool use, and queue; per-connection traffic) plus events, which the canvas replays with glowing hot spots and a scrubber. The **Chaos** toolkit crashes nodes or cuts connections 30% into the run: load balancers route around failures after health checks notice, and replicated databases fail over. Chaos runs are experiments and don't count as lesson attempts.

See `courses/system-design`. In development the app reads `courses/` live; user courses go in the app data folder (`~/Library/Application Support/dev.freeknowledge.app/courses` on macOS).

### Docker lessons

Set `"type": "docker"` and add a `"docker"` block to `config.json`. These lessons need Docker running locally (Docker Desktop, Colima, OrbStack, …), except lint-only ones. The files learners edit (`Dockerfile`, `.dockerignore`, `docker-compose.yml`, app source) go in `starter/`, and your versions go in `reference/`, like a multi-file lesson. Learners can also add files of their own (a script, a config file): up to 20, 256 KB each, with the same path rules as lesson files and none of the lesson's reserved names. Line endings are normalized to LF before building, and files that start with `#!` are made executable, so scripts written on Windows still run in a container.

```json
{
  "type": "docker",
  "timeoutMs": 300000,
  "docker": {
    "mode": "docker_runtime",
    "context_dir": ".", "dockerfile": "Dockerfile", "compose_file": "docker-compose.yml",
    "lint_rules": { "require_multistage": true, "require_non_root_user": true, "forbid_latest_tag": true,
                    "require_healthcheck": true, "require_dockerignore": true, "forbidden_instructions": ["ADD"] },
    "build_assertions": { "max_size_mb": 30, "max_layers": 8, "expected_exposed_ports": ["8080"], "expected_env": { "PORT": "8080" } },
    "runtime_assertions": {
      "http_checks": [{ "service": "web", "port": 8080, "path": "/health", "expect_status": 200, "body_contains": "ok" }],
      "network_checks": [{ "from": "web", "to": "db", "port": 5432, "expect": "reachable" }],
      "volume_persistence_checks": [{ "service": "db", "write": ["sh", "-c", "echo x > /data/f"], "read": ["cat", "/data/f"], "expect_stdout": "x" }],
      "exec_checks": [{ "service": "web", "command": ["id", "-u"], "expect_exit_code": 0, "stdout_matches": "^[1-9]" }]
    }
  }
}
```

The modes build on each other. `dockerfile_lint` only reads the files. `docker_build` also builds the image with BuildKit, streaming the build output, then checks `build_assertions` and returns a breakdown of the final image's layers (a multi-stage build's earlier stages aren't in it). Sizes are the layers' uncompressed total, in MB of 10⁶ bytes as `docker images` shows them. `docker_runtime` also starts the stack and runs the checks: without a Compose file the image runs as one container, service `app` (configure it with `"container": {"env", "command", "volumes"}`). Network checks run `nc`/`nslookup` from a busybox container sharing the source service's network. Volume checks write data, recreate the containers, and read it back.

Every run gets its own Compose project (`fk-<session>`) and labels on everything it creates (`com.freeknowledge.ephemeral=true`, `com.freeknowledge.session=<id>`). Published ports are moved to random ports on 127.0.0.1, and `container_name` is dropped, so runs never collide. Afterwards `docker compose down -v --remove-orphans` runs, then a sweep by label, whether the run passed or failed; the engine also sweeps leftovers when it starts. Compose files that would reach the host (privileged, host networking or PID, `cap_add`, devices, the Docker socket, bind mounts outside the lesson files) are refused before anything runs, and so are stacks with more than 8 services or more than 3 replicas of one. Each service is capped at 512 MB of memory and 512 processes (a lesson's own lower `mem_limit`, `pids_limit`, or `deploy.resources.limits` wins).

`daemon_verify` lessons are troubleshooting drills on the learner's own Docker. `setup` declares networks, volumes, and containers (all named `fk-…`, ports on 127.0.0.1 above 1024, no scripts) to create in a broken state; **Reset Lab Environment** creates them. The learner fixes things with `docker` commands in their terminal, and **Verify My Fix** checks `assertions` (`container_running`, `container_healthy`, `network_attached`, `network_detached`, `port_published`, `volume_mounted`, `command_succeeds`) without changing anything. `command_succeeds` runs your `command` inside a container and passes if it exits 0 and prints `stdout_contains`, so a lab can check what matters (`["wget", "-T", "4", "-qO-", "http://intranet"]` from the laptop) rather than how the learner fixed it. Use a command that only looks. If it fails, the assertions after it are skipped, because their messages would give the answer away, so put it first. A container's `aliases` are extra names the others can reach it by. `solution` is your fix as `docker` commands, which **Check lesson** runs after a reset; only a few commands are allowed (start, stop, rm, run, exec, network connect, …), and only on `fk-` resources. While a lab is up, the lesson shows each container's live state and health. A lab is removed when the learner leaves the lesson after fixing it, and any lab untouched for 24 hours is removed when the engine starts.

The engine finds the `docker` command even when the app is launched from the Dock with a minimal `PATH` (it also looks in Docker Desktop's, OrbStack's, and Rancher Desktop's install folders), and finds the daemon through `DOCKER_HOST`, the current Docker context, or the usual sockets for Docker Desktop, Colima, OrbStack, rootless Docker, and Podman. If Docker isn't running, the CLI is missing, or Docker is in Windows-containers mode, the lesson says so and checks again every few seconds.

A course's `course.json` can list `"precache_images": ["alpine:3.20", "python:3.12-slim"]`; the app offers to pull missing ones in one click. `sidecar-go/internal/docker/spec.go` documents every field.

## Creator Studio and `.dojo` files

Open **Creator Studio** from the home screen to write courses without touching the file system. Add lessons of any type (code exercise, article, quiz, or system design); each starts from a working example. Quizzes have a question builder, and system design lessons use the same diagram canvas learners do, with a tab each for the starter and solution diagrams. **Check lesson** runs your reference solution (it must pass) and the starter code (it should fail) against your tests. **Export .dojo** checks every lesson and refuses to export until each reference solution passes. Bundled courses are read-only; use **Make an editable copy** to remix one.

A `.dojo` file is a zip of one course folder plus a `dojo.json` manifest (`{"format": 1, "id": "<course-id>", ...}`). It includes reference solutions. Importing accepts only the files in the course layout above, enforces size limits, and never runs anything. Imported courses go in your user course folder; a course with the same ID asks before replacing.

> Lesson tests run on your computer when you submit, like any code you download. Only import courses from people you trust.

## Development

Requirements: Node 20+, Rust (stable), Go 1.22+. Install whichever language toolchains you want to run code in.

```bash
npm install
npm run tauri dev       # builds the engine, then starts the app
npm run test:sidecar    # Go engine tests
npm run tauri build     # release bundle
```

To work on the UI in a regular browser (faster reloads, browser dev tools), run these in two terminals and open http://localhost:1430 (they use their own ports, so they can run alongside `npm run tauri dev`):

```bash
npm run dev:engine   # engine on :14210 with token "dev"; progress and your courses in .dev-data/
npm run dev:web      # Vite with the matching token
```

Progress is stored in `progress.db` in the app data folder (`~/Library/Application Support/dev.freeknowledge.app/` on macOS).

## License

[MIT](LICENSE)
