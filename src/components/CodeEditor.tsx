import Editor, { type Monaco, type OnMount } from "@monaco-editor/react";
import { useEffect, useRef, useState } from "react";
import { monacoLanguage } from "../lib/monaco";

interface Props {
  /** Unique per lesson, so each keeps its own undo history. */
  path: string;
  language: string;
  value: string;
  onChange: (value: string) => void;
  /** ⌘/Ctrl+Enter */
  onSubmit?: () => void;
  /** ⇧⌘/Ctrl+Enter; without it the key keeps Monaco's "insert line above". */
  onRun?: () => void;
  /** ⌘/Ctrl+S */
  onSave?: () => void;
  autoFocus?: boolean;
  /** Locks editing, e.g. a lesson's read-only helper files. */
  readOnly?: boolean;
  /** Problems to underline, e.g. a Dockerfile's lint failures (1-based lines). */
  markers?: EditorMarker[];
  /** Receives the editor once it's mounted, e.g. to insert text at the cursor. */
  onEditor?: (editor: MonacoEditor | undefined) => void;
}

export type MonacoEditor = import("monaco-editor").editor.IStandaloneCodeEditor;
type MonacoModel = import("monaco-editor").editor.ITextModel;

export interface EditorMarker {
  line: number;
  message: string;
  severity?: "error" | "warning";
}

export function CodeEditor({ path, language, value, onChange, onSubmit, onRun, onSave, autoFocus = true, readOnly = false, markers, onEditor }: Props) {
  const [monaco, setMonaco] = useState<Monaco>();
  // Monaco binds commands once at mount; read the latest callbacks through refs.
  const submitRef = useRef(onSubmit);
  submitRef.current = onSubmit;
  const runRef = useRef(onRun);
  runRef.current = onRun;
  const saveRef = useRef(onSave);
  saveRef.current = onSave;
  const onEditorRef = useRef(onEditor);
  onEditorRef.current = onEditor;

  const handleMount: OnMount = (editor, monaco) => {
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter, () => submitRef.current?.());
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyMod.Shift | monaco.KeyCode.Enter, () =>
      runRef.current ? runRef.current() : editor.trigger("keyboard", "editor.action.insertLineBefore", null),
    );
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => saveRef.current?.());
    if (autoFocus) editor.focus();
    setMonaco(monaco);
    onEditorRef.current?.(editor);
    editor.onDidDispose(() => onEditorRef.current?.(undefined));
  };

  // Markers belong to the file's model, which Monaco keys by `path`.
  useEffect(() => {
    if (!monaco) return;
    const model = monaco.editor.getModels().find((m: MonacoModel) => m.uri.path === monaco.Uri.parse(path).path);
    if (!model) return;
    monaco.editor.setModelMarkers(
      model,
      "freeknowledge",
      (markers ?? []).map((m) => {
        const line = Math.min(Math.max(1, m.line), model.getLineCount());
        return {
          startLineNumber: line,
          endLineNumber: line,
          startColumn: model.getLineFirstNonWhitespaceColumn(line) || 1,
          endColumn: model.getLineMaxColumn(line),
          message: m.message,
          severity: m.severity === "warning" ? monaco.MarkerSeverity.Warning : monaco.MarkerSeverity.Error,
        };
      }),
    );
  }, [monaco, path, value, markers]);

  return (
    <Editor
      path={path}
      language={monacoLanguage(language)}
      value={value}
      onChange={(v) => onChange(v ?? "")}
      onMount={handleMount}
      theme="freeknowledge"
      loading={<div className="p-4 text-sm text-zinc-500">Loading editor…</div>}
      options={{
        fontSize: 14,
        minimap: { enabled: false },
        scrollBeyondLastLine: false,
        automaticLayout: true,
        tabSize: language === "python" || language === "rust" || language === "c" || language === "assembly" ? 4 : 2,
        insertSpaces: language !== "go",
        wordWrap: language === "markdown" ? "on" : "off",
        padding: { top: 12 },
        renderLineHighlight: "line",
        readOnly,
        readOnlyMessage: { value: "This file is read-only in this lesson." },
      }}
    />
  );
}
