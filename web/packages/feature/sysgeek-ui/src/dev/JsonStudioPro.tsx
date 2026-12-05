import React, { useMemo, useState } from "react";
import { Braces, Copy, Sparkles, Wand2 } from "lucide-react";
import { jsonrepair } from "jsonrepair";
import { jsonpath } from "json-p3";
import jmespath from "jmespath";
import { useAppEnvironment, useTraceState, useTraceString } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import { MoteBadge, MoteButton, MoteInput, MoteSelect, showMoteToast } from "@mote/core-design-system";
import { CodeMirrorEditor } from "./CodeMirrorEditor";

function sortJsonDeep(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(sortJsonDeep);
  if (v && typeof v === "object") {
    return Object.fromEntries(
      Object.keys(v as Record<string, unknown>)
        .sort()
        .map((k) => [k, sortJsonDeep((v as Record<string, unknown>)[k])]),
    );
  }
  return v;
}

function generateTypeScript(obj: unknown, rootName = "RootObject"): string {
  const defs: string[] = [];
  const infer = (val: unknown, name: string): string => {
    if (val === null) return "null";
    if (Array.isArray(val)) {
      if (val.length === 0) return "unknown[]";
      return `${infer(val[0], name + "Item")}[]`;
    }
    if (typeof val === "object") {
      const fields = Object.entries(val as Record<string, unknown>).map(
        ([k, v]) => `  ${/^[a-zA-Z_$][\w$]*$/.test(k) ? k : JSON.stringify(k)}: ${infer(v, k.charAt(0).toUpperCase() + k.slice(1))};`,
      );
      defs.push(`export interface ${name} {\n${fields.join("\n")}\n}`);
      return name;
    }
    return typeof val;
  };
  infer(obj, rootName);
  return defs.reverse().join("\n\n") || `export type ${rootName} = ${typeof obj};`;
}

function generateGoStruct(obj: unknown, rootName = "RootObject"): string {
  const defs: string[] = [];
  const toExported = (k: string) =>
    k
      .split(/[^a-zA-Z0-9]+/)
      .filter(Boolean)
      .map((p) => p.charAt(0).toUpperCase() + p.slice(1))
      .join("") || "Field";

  const infer = (val: unknown, name: string): string => {
    if (val === null) return "any";
    if (Array.isArray(val)) {
      if (val.length === 0) return "[]any";
      return "[]" + infer(val[0], name + "Item");
    }
    if (typeof val === "number") return Number.isInteger(val) ? "int64" : "float64";
    if (typeof val === "boolean") return "bool";
    if (typeof val === "string") return "string";
    if (typeof val === "object") {
      const lines = Object.entries(val as Record<string, unknown>).map(
        ([k, v]) => `\t${toExported(k)} ${infer(v, toExported(k))} \`json:"${k}"\``,
      );
      defs.push(`type ${name} struct {\n${lines.join("\n")}\n}`);
      return name;
    }
    return "any";
  };
  infer(obj, rootName);
  return defs.reverse().join("\n\n") || `type ${rootName} any`;
}

const normalizeJsonQueryMode = (raw: string): "jsonpath" | "jmespath" | "ts" | "go" =>
  raw === "jmespath" || raw === "ts" || raw === "go" ? raw : "jsonpath";

export const JsonStudioPro: React.FC<{ readonly initialText?: string }> = ({ initialText }) => {
  const env = useAppEnvironment();
  const [source, setSource] = useState(
    initialText ||
      `{
  "service": "mote-desktop",
  "version": "2.0.0",
  "engines": [
    { "id": "ffmpeg", "ready": true, "sizeMb": 42.5 },
    { "id": "ripgrep", "ready": true, "sizeMb": 2.4 }
  ]
}`,
  );
  const [queryMode, setQueryMode] = useTraceState<"jsonpath" | "jmespath" | "ts" | "go">(
    OperationTraceKeys.sysgeekDevJsonMode,
    normalizeJsonQueryMode,
  );
  const [queryExpr, setQueryExpr] = useTraceString(OperationTraceKeys.sysgeekDevJsonExpr);

  const parsed = useMemo(() => {
    try {
      return { ok: true as const, value: JSON.parse(source) as unknown };
    } catch (err) {
      return { ok: false as const, error: err instanceof Error ? err.message : "JSON 语法错误" };
    }
  }, [source]);

  const rightOutput = useMemo(() => {
    if (!parsed.ok) return `// 解析错误：${parsed.error}\n// 点击上方「智能修复」可自动修复单引号、尾部逗号、注释等脏 JSON`;
    try {
      if (queryMode === "ts") return generateTypeScript(parsed.value);
      if (queryMode === "go") return generateGoStruct(parsed.value);
      if (queryMode === "jsonpath") {
        const res = jsonpath.query(queryExpr || "$", parsed.value as never).values();
        return JSON.stringify(res, null, 2);
      }
      const res = jmespath.search(parsed.value as never, queryExpr || "@");
      return JSON.stringify(res, null, 2);
    } catch (err) {
      return `// 查询表达式错误：${err instanceof Error ? err.message : String(err)}`;
    }
  }, [parsed, queryMode, queryExpr]);

  const handleRepairFormat = () => {
    try {
      const repaired = jsonrepair(source);
      setSource(JSON.stringify(JSON.parse(repaired), null, 2));
      showMoteToast("已自动修复并格式化 JSON");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "无法修复该文本");
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <MoteButton size="sm" variant="primary" icon={<Wand2 size={12} />} onClick={handleRepairFormat}>
            智能修复 + 美化
          </MoteButton>
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={!parsed.ok}
            onClick={() => parsed.ok && setSource(JSON.stringify(parsed.value))}
          >
            压缩一行
          </MoteButton>
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={!parsed.ok}
            onClick={() => parsed.ok && setSource(JSON.stringify(sortJsonDeep(parsed.value), null, 2))}
          >
            Key 字母排序
          </MoteButton>
          <MoteBadge tone={parsed.ok ? "success" : "danger"} dot>
            {parsed.ok ? "JSON 有效" : "语法待修复"}
          </MoteBadge>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <MoteSelect value={queryMode} onChange={(e) => setQueryMode(e.target.value as typeof queryMode)}>
            <option value="jsonpath">JSONPath 查询</option>
            <option value="jmespath">JMESPath 查询</option>
            <option value="ts">生成 TypeScript Interface</option>
            <option value="go">生成 Go Struct</option>
          </MoteSelect>
          {(queryMode === "jsonpath" || queryMode === "jmespath") && (
            <MoteInput
              value={queryExpr}
              onChange={(e) => setQueryExpr(e.target.value)}
              placeholder={queryMode === "jsonpath" ? "$.engines[*].id" : "engines[].id"}
              className="h-8 w-52 font-mono text-xs"
            />
          )}
          <MoteButton
            size="sm"
            variant="soft"
            icon={<Copy size={12} />}
            onClick={() => {
              void env.backend.call("host.writeClipboard", { text: rightOutput });
              showMoteToast("已复制右侧输出结果");
            }}
          >
            复制结果
          </MoteButton>
        </div>
      </div>

      <div className="grid min-h-0 flex-1 gap-3 lg:grid-cols-2">
        <div className="flex min-h-0 flex-col gap-1">
          <span className="flex items-center gap-1.5 text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
            <Braces size={12} /> CodeMirror 6 JSON 源码编辑器（支持 Ctrl+F 查找与代码折叠）
          </span>
          <CodeMirrorEditor value={source} onChange={setSource} language="json" className="min-h-0 flex-1" />
        </div>

        <div className="flex min-h-0 flex-col gap-1">
          <span className="flex items-center gap-1.5 text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
            <Sparkles size={12} /> 实时查询 / 代码生成输出
          </span>
          <CodeMirrorEditor
            value={rightOutput}
            readOnly
            language={queryMode === "ts" ? "javascript" : queryMode === "go" ? "plain" : "json"}
            className="min-h-0 flex-1"
          />
        </div>
      </div>
    </div>
  );
};
