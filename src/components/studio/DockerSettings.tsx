import { useState } from "react";
import type { DockerSpec } from "../../lib/engine";
import { CodeEditor } from "../CodeEditor";

interface Props {
  path: string;
  value?: DockerSpec;
  onChange: (v: DockerSpec) => void;
  onSave: () => void;
  onSubmit: () => void;
}

// Starting points for each kind of challenge: the "docker" object only. The
// files stay as they are, so change them to match.
const PRESETS: { label: string; hint: string; spec: DockerSpec }[] = [
  {
    label: "Dockerfile lint",
    hint: "Static checks only; no Docker needed",
    spec: {
      mode: "dockerfile_lint",
      lint_rules: { forbid_latest_tag: true, require_non_root_user: true, require_dockerignore: true, dockerignore_entries: [".git"] },
    },
  },
  {
    label: "Image build",
    hint: "Builds the image and checks its size, layers, ports",
    spec: {
      mode: "docker_build",
      lint_rules: { require_multistage: true, forbid_latest_tag: true },
      build_assertions: { max_size_mb: 50, max_layers: 12, expected_exposed_ports: ["8080"] },
    },
  },
  {
    label: "Running container",
    hint: "Builds, starts it on a random port, and calls it",
    spec: {
      mode: "docker_runtime",
      lint_rules: { require_non_root_user: true, require_healthcheck: true },
      build_assertions: { max_size_mb: 50 },
      runtime_assertions: {
        http_checks: [{ name: "The server answers", port: 8080, path: "/", body_contains: "Hello" }],
        exec_checks: [{ name: "Runs as a non-root user", command: ["id", "-u"], expect_exit_code: 0, stdout_matches: "^[1-9][0-9]*\\s*$" }],
      },
    },
  },
  {
    label: "Compose stack",
    hint: "Starts every service, then checks networks and volumes",
    spec: {
      mode: "docker_runtime",
      compose_file: "compose.yaml",
      service: "web",
      lint_rules: { forbid_latest_tag: true, required_services: ["web", "cache"], require_named_volumes: true },
      runtime_assertions: {
        http_checks: [{ service: "web", port: 8080, path: "/" }],
        network_checks: [{ from: "web", to: "cache", port: 6379, expect: "reachable" }],
      },
    },
  },
  {
    label: "CLI lab",
    hint: "Learners fix real containers in their terminal",
    spec: {
      mode: "daemon_verify",
      daemon_verify: {
        setup: {
          networks: [{ name: "fk-lab-net" }],
          containers: [{ name: "fk-lab-web", image: "busybox:1.36", command: ["httpd", "-f", "-p", "8080"], stopped: true }],
        },
        assertions: [
          { type: "container_running", container: "fk-lab-web" },
          { type: "network_attached", container: "fk-lab-web", network: "fk-lab-net" },
        ],
        solution: [
          ["docker", "start", "fk-lab-web"],
          ["docker", "network", "connect", "fk-lab-net", "fk-lab-web"],
        ],
      },
    },
  },
];

const MODES: Record<string, string> = {
  dockerfile_lint: "Reads the Dockerfile and Compose file without building anything.",
  docker_build: "Builds the image, then checks its size, layers, exposed ports, env, and user.",
  docker_runtime: "Builds and starts the container (or Compose stack) on an isolated network, then runs HTTP, exec, network, and volume checks.",
  daemon_verify: "A lab: the app creates fk-… containers on the learner's Docker, and checks them after the learner fixes them with the CLI.",
};

/** Edits a Docker lesson's grading setup as JSON; the engine validates it on save. */
export function DockerSettings({ path, value, onChange, onSave, onSubmit }: Props) {
  const [text, setText] = useState(() => (value ? JSON.stringify(value, null, 2) : ""));
  const [error, setError] = useState<string>();
  const [version, setVersion] = useState(0); // remounts the editor when a preset replaces the text

  const apply = (v: string) => {
    setText(v);
    try {
      const parsed = JSON.parse(v);
      if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) throw new Error("must be a JSON object");
      if (!parsed.mode) throw new Error(`needs a "mode"`);
      setError(undefined);
      onChange(parsed);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const mode = value?.mode ?? "";
  return (
    <div className="flex w-full flex-col">
      <div className="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-zinc-800 px-3 py-2 text-xs">
        <span className="mr-1 text-zinc-500">Start from:</span>
        {PRESETS.map((p) => (
          <button
            key={p.label}
            title={p.hint}
            onClick={() => {
              apply(JSON.stringify(p.spec, null, 2));
              setVersion((n) => n + 1);
            }}
            className="rounded border border-zinc-700 px-2 py-1 text-zinc-300 hover:border-indigo-500 hover:text-zinc-100"
          >
            {p.label}
          </button>
        ))}
      </div>
      <div className="min-h-0 flex-1">
        <CodeEditor key={version} path={`${path}#${version}`} language="javascript" value={text} onChange={apply} onSave={onSave} onSubmit={onSubmit} autoFocus={false} />
      </div>
      <div className="shrink-0 space-y-1 border-t border-zinc-800 px-4 py-2 text-xs text-zinc-400">
        {error ? (
          <p className="text-red-400">Invalid settings: {error}</p>
        ) : (
          <p>
            <span className="font-mono text-zinc-300">{mode || "mode"}</span>: {MODES[mode] ?? "one of " + Object.keys(MODES).join(", ")}
          </p>
        )}
        <p className="text-zinc-500">
          Keys: <code className="font-mono">mode</code>, <code className="font-mono">dockerfile</code>, <code className="font-mono">context_dir</code>,{" "}
          <code className="font-mono">compose_file</code>, <code className="font-mono">service</code>, <code className="font-mono">lint_rules</code>,{" "}
          <code className="font-mono">build_assertions</code>, <code className="font-mono">runtime_assertions</code>,{" "}
          <code className="font-mono">daemon_verify</code>. The README's "Docker lessons" section lists every option. Presets replace this JSON only, not your files.
        </p>
      </div>
    </div>
  );
}
