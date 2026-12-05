import React, { useState } from "react";
import { ArrowLeftRight, Copy, Database } from "lucide-react";
import YAML from "yaml";
import * as TOML from "smol-toml";
import { XMLBuilder, XMLParser } from "fast-xml-parser";
import Papa from "papaparse";
import { format as formatSql } from "sql-formatter";
import { useAppEnvironment, useTraceState } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import {
  MoteButton,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import { CodeMirrorEditor, type CodeLang } from "./CodeMirrorEditor";

type DataFmt = "json" | "yaml" | "toml" | "xml" | "csv";

function parseData(raw: string, fmt: DataFmt): unknown {
  switch (fmt) {
    case "json":
      return JSON.parse(raw);
    case "yaml":
      return YAML.parse(raw);
    case "toml":
      return TOML.parse(raw);
    case "xml": {
      const parser = new XMLParser({ ignoreAttributes: false });
      return parser.parse(raw);
    }
    case "csv":
      return Papa.parse(raw, { header: true, skipEmptyLines: true }).data;
  }
}

function stringifyData(val: unknown, fmt: DataFmt): string {
  switch (fmt) {
    case "json":
      return JSON.stringify(val, null, 2);
    case "yaml":
      return YAML.stringify(val);
    case "toml":
      return TOML.stringify((typeof val === "object" && val !== null && !Array.isArray(val) ? val : { items: val }) as Record<string, unknown>);
    case "xml": {
      const builder = new XMLBuilder({ format: true, ignoreAttributes: false });
      return builder.build(typeof val === "object" && val !== null ? val : { root: val });
    }
    case "csv": {
      const arr = Array.isArray(val) ? val : [val];
      return Papa.unparse(arr as Record<string, unknown>[]);
    }
  }
}

const langForFmt = (f: DataFmt): CodeLang =>
  f === "json" ? "json" : f === "yaml" ? "yaml" : f === "xml" ? "xml" : "plain";

const normalizeConvertMode = (raw: string): "convert" | "sql" => (raw === "sql" ? "sql" : "convert");

const normalizeDataFmt = (raw: string): DataFmt =>
  raw === "yaml" || raw === "toml" || raw === "xml" || raw === "csv" ? raw : "json";

const normalizeSqlDialect = (raw: string): "sql" | "mysql" | "postgresql" | "sqlite" =>
  raw === "sql" || raw === "mysql" || raw === "sqlite" ? raw : "postgresql";

export const FormatConvertStudio: React.FC = () => {
  const env = useAppEnvironment();
  const [mode, setMode] = useTraceState<"convert" | "sql">(
    OperationTraceKeys.sysgeekDevConvertMode,
    normalizeConvertMode,
  );
  const [srcFmt, setSrcFmt] = useTraceState<DataFmt>(OperationTraceKeys.sysgeekDevConvertSrc, normalizeDataFmt);
  const [dstFmt, setDstFmt] = useTraceState<DataFmt>(OperationTraceKeys.sysgeekDevConvertDst, normalizeDataFmt);
  const [srcText, setSrcText] = useState(`{\n  "app": "mote",\n  "port": 19090,\n  "features": ["vision", "pdf", "media", "sysgeek"]\n}`);
  const [dstText, setDstText] = useState("");

  const [sqlDialect, setSqlDialect] = useTraceState<"sql" | "mysql" | "postgresql" | "sqlite">(
    OperationTraceKeys.sysgeekDevSqlDialect,
    normalizeSqlDialect,
  );
  const [sqlInput, setSqlInput] = useState("select u.id, u.name, count(o.id) as order_cnt from users u left join orders o on u.id = o.user_id where u.active = 1 group by u.id, u.name order by order_cnt desc limit 20;");
  const [sqlOutput, setSqlOutput] = useState("");

  const handleConvert = () => {
    try {
      const parsed = parseData(srcText, srcFmt);
      const out = stringifyData(parsed, dstFmt);
      setDstText(out);
      showMoteToast(`${srcFmt.toUpperCase()} → ${dstFmt.toUpperCase()} 转换完成`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "格式转换失败，请检查输入语法");
    }
  };

  const handleFormatSql = () => {
    try {
      setSqlOutput(formatSql(sqlInput, { language: sqlDialect, tabWidth: 2, keywordCase: "upper" }));
      showMoteToast("SQL 格式化完成");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "SQL 语法解析失败");
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <MoteSegmentedTabs
          variant="subtle"
          value={mode}
          onChange={setMode}
          items={[
            { id: "convert", label: "JSON / YAML / TOML / XML / CSV 互转", icon: <ArrowLeftRight size={12} /> },
            { id: "sql", label: "SQL 多方言专业美化", icon: <Database size={12} /> },
          ]}
        />
      </div>

      {mode === "convert" ? (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <MoteSelect value={srcFmt} onChange={(e) => setSrcFmt(e.target.value as DataFmt)}>
              <option value="json">源格式：JSON</option>
              <option value="yaml">源格式：YAML</option>
              <option value="toml">源格式：TOML</option>
              <option value="xml">源格式：XML</option>
              <option value="csv">源格式：CSV</option>
            </MoteSelect>
            <span className="text-xs">→</span>
            <MoteSelect value={dstFmt} onChange={(e) => setDstFmt(e.target.value as DataFmt)}>
              <option value="yaml">目标：YAML</option>
              <option value="toml">目标：TOML</option>
              <option value="json">目标：JSON</option>
              <option value="xml">目标：XML</option>
              <option value="csv">目标：CSV</option>
            </MoteSelect>
            <MoteButton size="sm" variant="primary" icon={<ArrowLeftRight size={12} />} onClick={handleConvert}>
              立即转换
            </MoteButton>
            {dstText && (
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<Copy size={12} />}
                onClick={() => {
                  void env.backend.call("host.writeClipboard", { text: dstText });
                  showMoteToast("已复制转换结果");
                }}
              >
                复制输出
              </MoteButton>
            )}
          </div>
          <div className="grid min-h-0 flex-1 gap-3 lg:grid-cols-2">
            <CodeMirrorEditor value={srcText} onChange={setSrcText} language={langForFmt(srcFmt)} className="min-h-0 flex-1" />
            <CodeMirrorEditor value={dstText} readOnly language={langForFmt(dstFmt)} className="min-h-0 flex-1" placeholder="点击「立即转换」查看输出..." />
          </div>
        </>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <MoteSelect value={sqlDialect} onChange={(e) => setSqlDialect(e.target.value as typeof sqlDialect)}>
              <option value="postgresql">PostgreSQL</option>
              <option value="mysql">MySQL</option>
              <option value="sqlite">SQLite</option>
              <option value="sql">Standard SQL</option>
            </MoteSelect>
            <MoteButton size="sm" variant="primary" onClick={handleFormatSql}>
              美化 SQL（大写关键字）
            </MoteButton>
            {sqlOutput && (
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<Copy size={12} />}
                onClick={() => {
                  void env.backend.call("host.writeClipboard", { text: sqlOutput });
                  showMoteToast("已复制美化后的 SQL");
                }}
              >
                复制 SQL
              </MoteButton>
            )}
          </div>
          <div className="grid min-h-0 flex-1 gap-3 lg:grid-cols-2">
            <CodeMirrorEditor value={sqlInput} onChange={setSqlInput} language="sql" className="min-h-0 flex-1" />
            <CodeMirrorEditor value={sqlOutput} readOnly language="sql" className="min-h-0 flex-1" />
          </div>
        </>
      )}
    </div>
  );
};
