import React, { useEffect, useMemo, useRef, useState } from "react";
import { Copy, GitCompare, Plus, Trash2, Workflow } from "lucide-react";
import { MergeView } from "@codemirror/merge";
import { EditorView, lineNumbers } from "@codemirror/view";
import { useAppEnvironment, useTraceState } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import { MoteButton, MoteSegmentedTabs, MoteSelect, showMoteToast } from "@mote/core-design-system";

type PipeOp =
  | "base64_enc"
  | "base64_dec"
  | "url_enc"
  | "url_dec"
  | "hex_enc"
  | "hex_dec"
  | "json_pretty"
  | "upper"
  | "lower"
  | "trim";

const PIPE_OPS: readonly { id: PipeOp; label: string }[] = [
  { id: "base64_enc", label: "Base64 编码 (UTF-8)" },
  { id: "base64_dec", label: "Base64 解码" },
  { id: "url_enc", label: "URL Encode" },
  { id: "url_dec", label: "URL Decode" },
  { id: "hex_enc", label: "Hex 编码" },
  { id: "hex_dec", label: "Hex 解码" },
  { id: "json_pretty", label: "JSON 美化" },
  { id: "upper", label: "全部大写" },
  { id: "lower", label: "全部小写" },
  { id: "trim", label: "去除首尾空白" },
];

function runPipeOp(val: string, op: PipeOp): string {
  switch (op) {
    case "base64_enc": {
      const bytes = new TextEncoder().encode(val);
      let bin = "";
      bytes.forEach((b) => (bin += String.fromCharCode(b)));
      return btoa(bin);
    }
    case "base64_dec": {
      const bin = atob(val.trim());
      const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
      return new TextDecoder().decode(bytes);
    }
    case "url_enc":
      return encodeURIComponent(val);
    case "url_dec":
      return decodeURIComponent(val);
    case "hex_enc":
      return Array.from(new TextEncoder().encode(val))
        .map((b) => b.toString(16).padStart(2, "0"))
        .join("");
    case "hex_dec": {
      const clean = val.replace(/\s+/g, "");
      const out = new Uint8Array(Math.floor(clean.length / 2));
      for (let i = 0; i < out.length; i++) out[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
      return new TextDecoder().decode(out);
    }
    case "json_pretty":
      return JSON.stringify(JSON.parse(val), null, 2);
    case "upper":
      return val.toUpperCase();
    case "lower":
      return val.toLowerCase();
    case "trim":
      return val.trim();
  }
}

const normalizeDiffSub = (raw: string): "diff" | "pipeline" => (raw === "pipeline" ? "pipeline" : "diff");

export const DiffPipelineStudio: React.FC = () => {
  const env = useAppEnvironment();
  const [sub, setSub] = useTraceState<"diff" | "pipeline">(
    OperationTraceKeys.sysgeekDevDiffSub,
    normalizeDiffSub,
  );
  const mergeHostRef = useRef<HTMLDivElement | null>(null);

  const [pipeInput, setPipeInput] = useState('{"token":"mote_2026","lang":"中文"}');
  const [pipeSteps, setPipeSteps] = useState<PipeOp[]>(["base64_enc", "url_enc"]);
  const [nextOp, setNextOp] = useState<PipeOp>("base64_dec");

  useEffect(() => {
    if (sub !== "diff" || !mergeHostRef.current) return;
    mergeHostRef.current.innerHTML = "";
    const view = new MergeView({
      a: {
        doc: `server {\n  listen 8080;\n  server_name mote.local;\n  gzip off;\n}\n`,
        extensions: [lineNumbers(), EditorView.lineWrapping],
      },
      b: {
        doc: `server {\n  listen 19090;\n  server_name mote.local;\n  gzip on;\n  client_max_body_size 512M;\n}\n`,
        extensions: [lineNumbers(), EditorView.lineWrapping],
      },
      parent: mergeHostRef.current,
    });
    return () => view.destroy();
  }, [sub]);

  const pipeResult = useMemo(() => {
    let cur = pipeInput;
    try {
      for (const op of pipeSteps) {
        cur = runPipeOp(cur, op);
      }
      return { ok: true as const, value: cur };
    } catch (err) {
      return { ok: false as const, error: err instanceof Error ? err.message : "管道执行出错" };
    }
  }, [pipeInput, pipeSteps]);

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <MoteSegmentedTabs
        variant="subtle"
        value={sub}
        onChange={setSub}
        items={[
          { id: "diff", label: "CodeMirror 6 双栏代码对比 (@codemirror/merge)", icon: <GitCompare size={12} /> },
          { id: "pipeline", label: "链式编解码管道 (Chain Pipeline)", icon: <Workflow size={12} /> },
        ]}
      />

      {sub === "diff" ? (
        <div
          ref={mergeHostRef}
          className="min-h-0 flex-1 overflow-auto rounded-[12px] font-mono text-xs"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        />
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-3">
          <div className="flex flex-wrap items-center gap-2 rounded-[12px] p-3" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
            <MoteSelect value={nextOp} onChange={(e) => setNextOp(e.target.value as PipeOp)}>
              {PIPE_OPS.map((o) => (
                <option key={o.id} value={o.id}>{o.label}</option>
              ))}
            </MoteSelect>
            <MoteButton size="sm" variant="primary" icon={<Plus size={12} />} onClick={() => setPipeSteps((prev) => [...prev, nextOp])}>
              追加步骤
            </MoteButton>
            <div className="flex flex-wrap items-center gap-1.5">
              {pipeSteps.map((st, idx) => (
                <span
                  key={`${st}-${idx}`}
                  className="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium"
                  style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
                >
                  {idx + 1}. {PIPE_OPS.find((o) => o.id === st)?.label}
                  <button
                    type="button"
                    onClick={() => setPipeSteps((prev) => prev.filter((_, i) => i !== idx))}
                    className="cursor-pointer opacity-75 hover:opacity-100"
                    aria-label="删除步骤"
                  >
                    <Trash2 size={10} />
                  </button>
                </span>
              ))}
            </div>
          </div>

          <div className="grid min-h-0 flex-1 gap-3 md:grid-cols-2">
            <textarea
              value={pipeInput}
              onChange={(e) => setPipeInput(e.target.value)}
              className="rounded-[12px] p-3.5 font-mono text-xs leading-6 outline-none"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            />
            <div className="relative flex flex-col">
              <textarea
                readOnly
                value={pipeResult.ok ? pipeResult.value : `错误：${pipeResult.error}`}
                className="min-h-0 flex-1 rounded-[12px] p-3.5 font-mono text-xs leading-6 outline-none"
                style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
              />
              {pipeResult.ok && (
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<Copy size={12} />}
                  className="absolute right-3 top-3"
                  onClick={() => {
                    void env.backend.call("host.writeClipboard", { text: pipeResult.value });
                    showMoteToast("已复制管道输出");
                  }}
                >
                  复制
                </MoteButton>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
