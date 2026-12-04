import React, { useEffect, useRef } from "react";
import { EditorState, type Extension } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, highlightActiveLine, drawSelection, placeholder as cmPlaceholder } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { defaultHighlightStyle, syntaxHighlighting, bracketMatching, foldGutter } from "@codemirror/language";
import { searchKeymap, highlightSelectionMatches } from "@codemirror/search";
import { json } from "@codemirror/lang-json";
import { yaml } from "@codemirror/lang-yaml";
import { xml } from "@codemirror/lang-xml";
import { sql } from "@codemirror/lang-sql";
import { javascript } from "@codemirror/lang-javascript";
import { markdown } from "@codemirror/lang-markdown";

export type CodeLang = "json" | "yaml" | "xml" | "sql" | "javascript" | "markdown" | "plain";

function langExtension(lang: CodeLang): Extension[] {
  switch (lang) {
    case "json":
      return [json()];
    case "yaml":
      return [yaml()];
    case "xml":
      return [xml()];
    case "sql":
      return [sql()];
    case "javascript":
      return [javascript({ typescript: true })];
    case "markdown":
      return [markdown()];
    default:
      return [];
  }
}

const moteEditorTheme = EditorView.theme({
  "&": {
    height: "100%",
    fontSize: "12px",
    fontFamily: "var(--mote-font-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace)",
    backgroundColor: "var(--mote-surface)",
    color: "var(--mote-text-primary)",
  },
  ".cm-scroller": {
    overflow: "auto",
    lineHeight: "1.6",
  },
  ".cm-gutters": {
    backgroundColor: "var(--mote-surface-subtle)",
    color: "var(--mote-text-tertiary)",
    borderRight: "1px solid var(--mote-border)",
  },
  ".cm-activeLine": {
    backgroundColor: "var(--mote-surface-subtle)",
  },
  ".cm-cursor": {
    borderLeftColor: "var(--mote-accent)",
  },
});

export const CodeMirrorEditor: React.FC<{
  readonly value: string;
  readonly onChange?: (next: string) => void;
  readonly language?: CodeLang;
  readonly readOnly?: boolean;
  readonly placeholder?: string;
  readonly className?: string;
}> = ({ value, onChange, language = "plain", readOnly = false, placeholder = "", className = "h-[280px]" }) => {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  useEffect(() => {
    const el = hostRef.current;
    if (!el) return;

    const extensions: Extension[] = [
      lineNumbers(),
      foldGutter(),
      drawSelection(),
      highlightActiveLine(),
      bracketMatching(),
      highlightSelectionMatches(),
      history(),
      syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
      keymap.of([...defaultKeymap, ...historyKeymap, ...searchKeymap]),
      moteEditorTheme,
      ...langExtension(language),
      EditorState.readOnly.of(readOnly),
      EditorView.editable.of(!readOnly),
      EditorView.lineWrapping,
      EditorView.updateListener.of((u) => {
        if (u.docChanged && onChangeRef.current) {
          onChangeRef.current(u.state.doc.toString());
        }
      }),
    ];
    if (placeholder) {
      extensions.push(cmPlaceholder(placeholder));
    }

    const view = new EditorView({
      state: EditorState.create({ doc: value, extensions }),
      parent: el,
    });
    viewRef.current = view;
    return () => {
      view.destroy();
      viewRef.current = null;
    };
  }, [language, readOnly, placeholder]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    const current = view.state.doc.toString();
    if (current !== value) {
      view.dispatch({
        changes: { from: 0, to: current.length, insert: value },
      });
    }
  }, [value]);

  return (
    <div
      ref={hostRef}
      className={`overflow-hidden rounded-[10px] ${className}`}
      style={{ border: "1px solid var(--mote-border)" }}
    />
  );
};
