import React, { useEffect, useMemo, useState } from "react";
import cronstrue from "cronstrue/i18n";
import { jsonrepair } from "jsonrepair";
import QRCode from "qrcode";
import YAML from "yaml";
import { Braces, Clock, Copy, KeyRound, QrCode, Regex, ShieldCheck } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteCard, MoteInput, showMoteToast } from "@mote/core-design-system";

type DevToolId = "json" | "jwt" | "cron" | "regex" | "qr_hash";

function decodeBase64Url(segment: string): string {
  const padded = segment.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((segment.length + 3) % 4);
  const bin = atob(padded);
  const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}

export const DevToolkitTab: React.FC = () => {
  const env = useAppEnvironment();
  const [tool, setTool] = useState<DevToolId>("json");

  // JSON / YAML
  const [jsonInput, setJsonInput] = useState(`{name: "Mote", localOnly: true, workshops: ["AI", "Vision", "Doc", "Media", "Sys"],}`);
  const [jsonOutput, setJsonOutput] = useState("");
  const [jsonError, setJsonError] = useState("");

  // JWT
  const [jwtToken, setJwtToken] = useState(
    "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJtb3RlLWxvY2FsIiwibmFtZSI6Ik1vdGUgRGVza3RvcCIsImlhdCI6MTc3MDAwMDAwMCwiZXhwIjoxODkzNDU2MDAwfQ.local-demo-signature",
  );

  // Cron
  const [cronExpr, setCronExpr] = useState("0 9 * * 1-5");

  // Regex
  const [regexPattern, setRegexPattern] = useState(`\\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}\\b`);
  const [regexFlags, setRegexFlags] = useState("g");
  const [regexSample, setRegexSample] = useState("联系邮箱：ops@mote.local 或 security@example.org（仅本机解析）");

  // QR + SHA-256
  const [qrInput, setQrInput] = useState("https://github.com/xdd666t/mote");
  const [qrDataUrl, setQrDataUrl] = useState("");
  const [sha256Hex, setSha256Hex] = useState("");

  const copyText = (text: string, label: string) => {
    if (!text) return;
    void env.backend.call("host.writeClipboard", { text }).then(() => showMoteToast(`已复制${label}`)).catch(() => {
      void navigator.clipboard?.writeText(text);
      showMoteToast(`已复制${label}`);
    });
  };

  const runJsonFormat = (mode: "format" | "minify" | "to_yaml" | "from_yaml") => {
    setJsonError("");
    try {
      if (mode === "from_yaml") {
        const parsed = YAML.parse(jsonInput);
        setJsonOutput(JSON.stringify(parsed, null, 2));
        return;
      }
      const repaired = jsonrepair(jsonInput);
      const parsed = JSON.parse(repaired);
      if (mode === "format") setJsonOutput(JSON.stringify(parsed, null, 2));
      else if (mode === "minify") setJsonOutput(JSON.stringify(parsed));
      else setJsonOutput(YAML.stringify(parsed));
    } catch (err) {
      setJsonError(err instanceof Error ? err.message : String(err));
    }
  };

  const jwtDecoded = useMemo(() => {
    const parts = jwtToken.trim().split(".");
    if (parts.length < 2) return { ok: false as const, error: "标准 JWT 需包含至少两段点分 Base64URL 字符串" };
    try {
      const header = JSON.stringify(JSON.parse(decodeBase64Url(parts[0]!)), null, 2);
      const payloadObj = JSON.parse(decodeBase64Url(parts[1]!)) as Record<string, unknown>;
      const payload = JSON.stringify(payloadObj, null, 2);
      const exp = typeof payloadObj.exp === "number" ? payloadObj.exp * 1000 : null;
      const expired = exp !== null && exp < Date.now();
      return { ok: true as const, header, payload, exp, expired };
    } catch (err) {
      return { ok: false as const, error: err instanceof Error ? err.message : "JWT 解析失败" };
    }
  }, [jwtToken]);

  const cronExplain = useMemo(() => {
    const trimmed = cronExpr.trim();
    if (!trimmed) return { ok: false, text: "请输入 5 位或 6 位 Cron 表达式" };
    try {
      return { ok: true, text: cronstrue.toString(trimmed, { locale: "zh_CN", use24HourTimeFormat: true }) };
    } catch (err) {
      return { ok: false, text: err instanceof Error ? err.message : String(err) };
    }
  }, [cronExpr]);

  const regexMatches = useMemo(() => {
    if (!regexPattern) return { ok: true as const, matches: [] as string[] };
    try {
      const safeFlags = regexFlags.includes("g") ? regexFlags : `${regexFlags}g`;
      const re = new RegExp(regexPattern, safeFlags);
      const list: string[] = [];
      let m: RegExpExecArray | null;
      let guard = 0;
      while ((m = re.exec(regexSample)) !== null && guard < 100) {
        guard += 1;
        list.push(m[0]);
        if (m[0].length === 0) re.lastIndex += 1;
      }
      return { ok: true as const, matches: list };
    } catch (err) {
      return { ok: false as const, error: err instanceof Error ? err.message : String(err) };
    }
  }, [regexPattern, regexFlags, regexSample]);

  useEffect(() => {
    if (tool !== "qr_hash") return;
    let active = true;
    const text = qrInput.trim();
    if (!text) {
      setQrDataUrl("");
      setSha256Hex("");
      return;
    }
    void QRCode.toDataURL(text, { width: 200, margin: 1 })
      .then((url) => {
        if (active) setQrDataUrl(url);
      })
      .catch(() => {});

    if (typeof crypto !== "undefined" && crypto.subtle) {
      const encoded = new TextEncoder().encode(text);
      void crypto.subtle
        .digest("SHA-256", encoded)
        .then((buf) => {
          if (!active) return;
          const hex = Array.from(new Uint8Array(buf))
            .map((b) => b.toString(16).padStart(2, "0"))
            .join("");
          setSha256Hex(hex);
        })
        .catch(() => {});
    }
    return () => {
      active = false;
    };
  }, [tool, qrInput]);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        {(
          [
            { id: "json", label: "JSON 修复 & YAML 互转", icon: <Braces size={13} /> },
            { id: "jwt", label: "JWT 离线解码", icon: <KeyRound size={13} /> },
            { id: "cron", label: "Cron 中文语义", icon: <Clock size={13} /> },
            { id: "regex", label: "正则实时测试", icon: <Regex size={13} /> },
            { id: "qr_hash", label: "离线二维码 & SHA-256", icon: <QrCode size={13} /> },
          ] as const
        ).map((item) => (
          <button
            key={item.id}
            type="button"
            data-testid={`devtool-${item.id}`}
            onClick={() => setTool(item.id)}
            className="inline-flex h-8 items-center gap-1.5 rounded-[8px] px-3 text-xs font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: tool === item.id ? "var(--mote-accent-soft)" : "var(--mote-surface)",
              color: tool === item.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              border: tool === item.id ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
            }}
          >
            {item.icon}
            <span>{item.label}</span>
          </button>
        ))}
      </div>

      {tool === "json" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              内置 jsonrepair 容错引擎（支持尾逗号、无引号键名、单引号自动修复），全程零联网
            </span>
            <div className="flex flex-wrap items-center gap-2">
              <MoteButton variant="primary" size="sm" onClick={() => runJsonFormat("format")}>修复并美化</MoteButton>
              <MoteButton size="sm" variant="secondary" onClick={() => runJsonFormat("minify")}>压缩单行</MoteButton>
              <MoteButton size="sm" variant="secondary" onClick={() => runJsonFormat("to_yaml")}>转为 YAML</MoteButton>
              <MoteButton size="sm" variant="secondary" onClick={() => runJsonFormat("from_yaml")}>YAML 转 JSON</MoteButton>
              <MoteButton size="sm" variant="secondary" disabled={!jsonOutput} onClick={() => copyText(jsonOutput, "结果")}>
                <Copy size={13} /> 复制结果
              </MoteButton>
            </div>
          </div>
          {jsonError && <div className="text-xs" style={{ color: "var(--mote-danger)" }}>{jsonError}</div>}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <textarea
              value={jsonInput}
              onChange={(e) => setJsonInput(e.target.value)}
              rows={11}
              className="w-full rounded-[8px] p-3 font-mono text-xs outline-none"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
            />
            <textarea
              readOnly
              value={jsonOutput}
              placeholder="点击上方按钮输出格式化 JSON / YAML..."
              rows={11}
              className="w-full rounded-[8px] p-3 font-mono text-xs outline-none"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
            />
          </div>
        </MoteCard>
      )}

      {tool === "jwt" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              本地内存瞬时解码，绝不向第三方 JWT 网站上传您的生产 Token
            </span>
            {jwtDecoded.ok && jwtDecoded.exp !== null && (
              <MoteBadge tone={jwtDecoded.expired ? "danger" : "success"}>
                {jwtDecoded.expired ? "已过期" : "有效期内"} · {new Date(jwtDecoded.exp).toLocaleString()}
              </MoteBadge>
            )}
          </div>
          <textarea
            value={jwtToken}
            onChange={(e) => setJwtToken(e.target.value)}
            rows={3}
            className="w-full rounded-[8px] p-3 font-mono text-xs outline-none"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
          />
          {jwtDecoded.ok ? (
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <div>
                <div className="mb-1 text-[11px] font-semibold" style={{ color: "var(--mote-text-tertiary)" }}>HEADER</div>
                <pre
                  className="overflow-auto rounded-[8px] p-3 font-mono text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  {jwtDecoded.header}
                </pre>
              </div>
              <div>
                <div className="mb-1 text-[11px] font-semibold" style={{ color: "var(--mote-text-tertiary)" }}>PAYLOAD</div>
                <pre
                  className="overflow-auto rounded-[8px] p-3 font-mono text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  {jwtDecoded.payload}
                </pre>
              </div>
            </div>
          ) : (
            <div className="text-xs" style={{ color: "var(--mote-danger)" }}>{jwtDecoded.error}</div>
          )}
        </MoteCard>
      )}

      {tool === "cron" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex flex-wrap items-center gap-2">
            <MoteInput value={cronExpr} onChange={(e) => setCronExpr(e.target.value)} placeholder="例如：0 9 * * 1-5" />
            {["*/15 * * * *", "0 9 * * 1-5", "30 2 1 * *"].map((presetExpr) => (
              <MoteButton key={presetExpr} size="sm" variant="secondary" onClick={() => setCronExpr(presetExpr)}>
                {presetExpr}
              </MoteButton>
            ))}
          </div>
          <div
            className="rounded-[10px] p-4 text-sm font-medium"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px solid var(--mote-border)",
              color: cronExplain.ok ? "var(--mote-text-primary)" : "var(--mote-danger)",
            }}
          >
            {cronExplain.text}
          </div>
        </MoteCard>
      )}

      {tool === "regex" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-4">
            <div className="sm:col-span-3">
              <label className="mb-1 block text-xs" style={{ color: "var(--mote-text-secondary)" }}>正则表达式</label>
              <MoteInput value={regexPattern} onChange={(e) => setRegexPattern(e.target.value)} />
            </div>
            <div>
              <label className="mb-1 block text-xs" style={{ color: "var(--mote-text-secondary)" }}>标志 (Flags)</label>
              <MoteInput value={regexFlags} onChange={(e) => setRegexFlags(e.target.value)} />
            </div>
          </div>
          <textarea
            value={regexSample}
            onChange={(e) => setRegexSample(e.target.value)}
            rows={4}
            className="w-full rounded-[8px] p-3 font-mono text-xs outline-none"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
          />
          <div className="flex flex-wrap items-center gap-2">
            {regexMatches.ok ? (
              <>
                <MoteBadge tone="accent">命中 {regexMatches.matches.length} 处</MoteBadge>
                {regexMatches.matches.map((hit, idx) => (
                  <code
                    key={`${hit}-${idx}`}
                    className="rounded px-2 py-0.5 font-mono text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                  >
                    {hit}
                  </code>
                ))}
              </>
            ) : (
              <span className="text-xs" style={{ color: "var(--mote-danger)" }}>{regexMatches.error}</span>
            )}
          </div>
        </MoteCard>
      )}

      {tool === "qr_hash" && (
        <MoteCard className="grid grid-cols-1 gap-4 p-4 md:grid-cols-3">
          <div className="flex flex-col gap-3 md:col-span-2">
            <label className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              输入文本、Wi-Fi 配置或 URL（实时离线渲染二维码与 SHA-256 摘要）
            </label>
            <textarea
              value={qrInput}
              onChange={(e) => setQrInput(e.target.value)}
              rows={5}
              className="w-full rounded-[8px] p-3 font-mono text-xs outline-none"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
            />
            <div
              className="flex items-center justify-between gap-2 rounded-[8px] px-3 py-2"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div className="min-w-0">
                <div className="flex items-center gap-1 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  <ShieldCheck size={12} /> SHA-256
                </div>
                <div className="truncate font-mono text-xs">{sha256Hex || "-"}</div>
              </div>
              <MoteButton size="sm" variant="secondary" disabled={!sha256Hex} onClick={() => copyText(sha256Hex, "SHA-256")}>
                <Copy size={12} />
              </MoteButton>
            </div>
          </div>

          <div
            className="flex flex-col items-center justify-center rounded-[10px] p-4"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            {qrDataUrl ? (
              <img src={qrDataUrl} alt="离线二维码" className="h-[180px] w-[180px] rounded-[8px] bg-white p-1.5" />
            ) : (
              <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>输入内容后即时生成</span>
            )}
          </div>
        </MoteCard>
      )}
    </div>
  );
};
