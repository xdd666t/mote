import React, { useEffect, useMemo, useState } from "react";
import { Clock, KeyRound, Regex as RegexIcon, ShieldAlert, ShieldCheck } from "lucide-react";
import { SignJWT, decodeJwt, decodeProtectedHeader, jwtVerify } from "jose";
import { isSafe as checkRedosSafe } from "redos-detector";
import { Cron } from "croner";
import cronstrue from "cronstrue/i18n";
import { useAppEnvironment, useTraceState, useTraceString } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import { CodeMirrorEditor } from "./CodeMirrorEditor";

const REGEX_PRESETS = [
  { label: "中国手机号", pattern: "1[3-9]\\d{9}" },
  { label: "电子邮箱", pattern: "[\\w.-]+@[\\w.-]+\\.[a-zA-Z]{2,}" },
  { label: "IPv4 地址", pattern: "\\b(?:\\d{1,3}\\.){3}\\d{1,3}\\b" },
  { label: "URL 链接", pattern: "https?:\\/\\/[^\\s]+" },
  { label: "ReDoS 危险示例", pattern: "(a+)+$" },
];

const normalizeJwtSub = (raw: string): "jwt" | "regex" | "cron" =>
  raw === "regex" || raw === "cron" ? raw : "jwt";

const normalizeJwtAlg = (raw: string): "HS256" | "HS384" | "HS512" =>
  raw === "HS384" || raw === "HS512" ? raw : "HS256";

export const JwtRegexCronStudio: React.FC<{ readonly initialSub?: "jwt" | "regex" | "cron"; readonly initialText?: string }> = ({
  initialSub,
  initialText,
}) => {
  const env = useAppEnvironment();
  const [sub, setSub] = useTraceState<"jwt" | "regex" | "cron">(
    OperationTraceKeys.sysgeekDevJwtSub,
    normalizeJwtSub,
  );

  // JWT
  const [jwtToken, setJwtToken] = useState(initialSub === "jwt" && initialText ? initialText : "");
  const [jwtSecret, setJwtSecret] = useState("mote-local-dev-secret-key-256");
  const [jwtAlg, setJwtAlg] = useTraceState<"HS256" | "HS384" | "HS512">(
    OperationTraceKeys.sysgeekDevJwtAlg,
    normalizeJwtAlg,
  );
  const [jwtPayloadDraft, setJwtPayloadDraft] = useState(`{\n  "sub": "user_1001",\n  "role": "admin",\n  "scope": ["read", "write"]\n}`);
  const [jwtVerifyStatus, setJwtVerifyStatus] = useState<{ ok: boolean; msg: string } | null>(null);

  // Regex
  const [regexPat, setRegexPat] = useState("[\\w.-]+@[\\w.-]+\\.[a-zA-Z]{2,}");
  const [regexFlags, setRegexFlags] = useTraceString(OperationTraceKeys.sysgeekDevRegexFlags);
  const [regexText, setRegexText] = useState("联系邮箱：alice@example.com 或 dev.ops@mote.local，手机 13800138000");

  // Cron & Timestamp
  const [cronExpr, setCronExpr] = useTraceString(OperationTraceKeys.sysgeekDevCronExpr);
  const [tsInput, setTsInput] = useState(String(Math.floor(Date.now() / 1000)));

  useEffect(() => {
    if (initialSub) setSub(initialSub);
    if (initialSub === "cron" && initialText) setCronExpr(initialText);
    if (initialSub === "jwt" && initialText) setJwtToken(initialText);
  }, [initialSub, initialText, setSub, setCronExpr]);

  const jwtDecoded = useMemo(() => {
    if (!jwtToken.trim()) return null;
    try {
      const header = decodeProtectedHeader(jwtToken.trim());
      const payload = decodeJwt(jwtToken.trim());
      return { ok: true as const, header, payload };
    } catch (err) {
      return { ok: false as const, error: err instanceof Error ? err.message : "无效 JWT" };
    }
  }, [jwtToken]);

  const handleSignJwt = async () => {
    try {
      const payload = JSON.parse(jwtPayloadDraft) as Record<string, unknown>;
      const secretBytes = new TextEncoder().encode(jwtSecret);
      const token = await new SignJWT(payload)
        .setProtectedHeader({ alg: jwtAlg, typ: "JWT" })
        .setIssuedAt()
        .setExpirationTime("2h")
        .sign(secretBytes);
      setJwtToken(token);
      setJwtVerifyStatus({ ok: true, msg: `已使用 ${jwtAlg} 签发新 JWT（2 小时有效）` });
      void env.backend.call("host.writeClipboard", { text: token });
      showMoteToast("JWT 已签发并复制到剪贴板");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "JWT 签发失败");
    }
  };

  const handleVerifyJwt = async () => {
    if (!jwtToken.trim()) return;
    try {
      const secretBytes = new TextEncoder().encode(jwtSecret);
      await jwtVerify(jwtToken.trim(), secretBytes);
      setJwtVerifyStatus({ ok: true, msg: "HMAC 签名校验通过 · 未过期" });
    } catch (err) {
      setJwtVerifyStatus({ ok: false, msg: err instanceof Error ? err.message : "验签失败" });
    }
  };

  const regexEval = useMemo(() => {
    if (!regexPat) return { ok: true as const, matches: [] as RegExpExecArray[], redosSafe: true, redosDetail: "安全" };
    let redosSafe = true;
    let redosDetail = "无灾难性回溯风险";
    try {
      const check = checkRedosSafe(new RegExp(regexPat, regexFlags));
      redosSafe = check.safe;
      redosDetail = check.safe ? "安全（线性时间）" : "警告：存在 ReDoS 指数回溯风险！";
    } catch {
      // ignore syntax err handled below
    }
    try {
      const flags = regexFlags.includes("g") ? regexFlags : regexFlags + "g";
      const re = new RegExp(regexPat, flags);
      const matches: RegExpExecArray[] = [];
      let m: RegExpExecArray | null;
      let guard = 0;
      while ((m = re.exec(regexText)) !== null && guard < 100) {
        matches.push(m);
        if (m[0].length === 0) re.lastIndex++;
        guard++;
      }
      return { ok: true as const, matches, redosSafe, redosDetail };
    } catch (err) {
      return { ok: false as const, error: err instanceof Error ? err.message : "无效正则", redosSafe: true, redosDetail: "" };
    }
  }, [regexPat, regexFlags, regexText]);

  const cronEval = useMemo(() => {
    try {
      const desc = cronstrue.toString(cronExpr.trim(), { locale: "zh_CN", use24HourTimeFormat: true });
      const job = new Cron(cronExpr.trim());
      const nextRuns = job.nextRuns(10).map((d) => d.toLocaleString("zh-CN", { hour12: false }));
      return { ok: true as const, desc, nextRuns };
    } catch (err) {
      return { ok: false as const, error: err instanceof Error ? err.message : "Cron 表达式无效", nextRuns: [] as string[] };
    }
  }, [cronExpr]);

  const parsedTs = useMemo(() => {
    const num = Number(tsInput.trim());
    if (!Number.isFinite(num) || tsInput.trim() === "") return null;
    const ms = tsInput.trim().length <= 10 ? num * 1000 : num;
    const d = new Date(ms);
    if (Number.isNaN(d.getTime())) return null;
    return {
      local: d.toLocaleString("zh-CN", { hour12: false }),
      iso: d.toISOString(),
      sec: Math.floor(ms / 1000),
      ms,
    };
  }, [tsInput]);

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 overflow-y-auto p-4">
      <MoteSegmentedTabs
        variant="subtle"
        value={sub}
        onChange={setSub}
        items={[
          { id: "jwt", label: "JWT 签发与验签 (jose)", icon: <KeyRound size={12} /> },
          { id: "regex", label: "正则实验室 & ReDoS 检测", icon: <RegexIcon size={12} /> },
          { id: "cron", label: "Cron 未来 10 次触发 & 时间戳", icon: <Clock size={12} /> },
        ]}
      />

      {sub === "jwt" && (
        <div className="grid gap-3 lg:grid-cols-2">
          <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
            <span className="text-xs font-semibold">JWT Token（粘贴即可解码，或由右侧载荷签发）</span>
            <textarea
              value={jwtToken}
              onChange={(e) => setJwtToken(e.target.value)}
              rows={4}
              placeholder="eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
              className="rounded-[9px] p-2.5 font-mono text-[11px] outline-none"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            />
            <div className="flex flex-wrap items-center gap-2">
              <MoteSelect value={jwtAlg} onChange={(e) => setJwtAlg(e.target.value as typeof jwtAlg)}>
                <option value="HS256">HS256</option>
                <option value="HS384">HS384</option>
                <option value="HS512">HS512</option>
              </MoteSelect>
              <MoteInput value={jwtSecret} onChange={(e) => setJwtSecret(e.target.value)} placeholder="HMAC 密钥..." className="flex-1 font-mono text-xs" />
              <MoteButton size="sm" variant="secondary" onClick={() => void handleVerifyJwt()}>验签</MoteButton>
              <MoteButton size="sm" variant="primary" onClick={() => void handleSignJwt()}>签发</MoteButton>
            </div>
            {jwtVerifyStatus && (
              <MoteBadge tone={jwtVerifyStatus.ok ? "success" : "danger"}>{jwtVerifyStatus.msg}</MoteBadge>
            )}
            <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>待签发 Payload JSON</span>
            <CodeMirrorEditor value={jwtPayloadDraft} onChange={setJwtPayloadDraft} language="json" className="h-[160px]" />
          </div>

          <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
            <span className="text-xs font-semibold">实时解码 Header & Payload</span>
            {jwtDecoded?.ok ? (
              <>
                <CodeMirrorEditor value={JSON.stringify(jwtDecoded.header, null, 2)} readOnly language="json" className="h-[110px]" />
                <CodeMirrorEditor value={JSON.stringify(jwtDecoded.payload, null, 2)} readOnly language="json" className="h-[220px]" />
              </>
            ) : (
              <div className="py-16 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                {jwtDecoded ? jwtDecoded.error : "粘贴 JWT Token 或点击「签发」即时生成并验签"}
              </div>
            )}
          </div>
        </div>
      )}

      {sub === "regex" && (
        <div className="flex flex-col gap-3 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
          <div className="flex flex-wrap items-center gap-2">
            <MoteInput value={regexPat} onChange={(e) => setRegexPat(e.target.value)} placeholder="正则表达式..." className="min-w-[240px] flex-1 font-mono text-xs" />
            <MoteInput value={regexFlags} onChange={(e) => setRegexFlags(e.target.value)} placeholder="flags (gi)" className="w-20 font-mono text-xs" />
            <MoteBadge tone={regexEval.redosSafe ? "success" : "danger"} dot>
              {regexEval.redosSafe ? <ShieldCheck size={11} className="mr-1 inline" /> : <ShieldAlert size={11} className="mr-1 inline" />}
              {regexEval.redosDetail || "检测中"}
            </MoteBadge>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {REGEX_PRESETS.map((p) => (
              <MoteButton key={p.label} size="sm" variant="soft" onClick={() => setRegexPat(p.pattern)}>
                {p.label}
              </MoteButton>
            ))}
          </div>
          <textarea
            value={regexText}
            onChange={(e) => setRegexText(e.target.value)}
            rows={4}
            className="rounded-[10px] p-3 font-mono text-xs leading-6 outline-none"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          />
          {regexEval.ok ? (
            <div className="flex flex-col gap-1.5 text-xs">
              <span className="font-semibold">命中结果 ({regexEval.matches.length} 处)</span>
              <div className="flex flex-wrap gap-1.5">
                {regexEval.matches.map((m, i) => (
                  <MoteBadge key={i} tone="accent">
                    #{i + 1} [{m.index}] {m[0]}
                  </MoteBadge>
                ))}
              </div>
            </div>
          ) : (
            <MoteBadge tone="danger">{regexEval.error}</MoteBadge>
          )}
        </div>
      )}

      {sub === "cron" && (
        <div className="grid gap-4 lg:grid-cols-2">
          <div className="flex flex-col gap-3 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
            <span className="text-xs font-semibold">Cron 计划解析与未来 10 次触发时间 (croner)</span>
            <MoteInput value={cronExpr} onChange={(e) => setCronExpr(e.target.value)} className="font-mono text-xs" />
            <div className="flex flex-wrap gap-1.5">
              {["*/5 * * * *", "0 9 * * 1-5", "0 0 1 * *", "30 23 * * 0"].map((ex) => (
                <MoteButton key={ex} size="sm" variant="soft" onClick={() => setCronExpr(ex)}>
                  {ex}
                </MoteButton>
              ))}
            </div>
            {cronEval.ok ? (
              <>
                <div className="rounded-[9px] px-3 py-2 text-xs font-medium" style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}>
                  {cronEval.desc}
                </div>
                <div className="grid grid-cols-2 gap-1.5 font-mono text-[11px]">
                  {cronEval.nextRuns.map((r, i) => (
                    <div key={i} className="rounded-[7px] px-2.5 py-1.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                      #{i + 1} {r}
                    </div>
                  ))}
                </div>
              </>
            ) : (
              <MoteBadge tone="danger">{cronEval.error}</MoteBadge>
            )}
          </div>

          <div className="flex flex-col gap-3 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
            <span className="text-xs font-semibold">Unix 时间戳双向转换</span>
            <div className="flex gap-2">
              <MoteInput value={tsInput} onChange={(e) => setTsInput(e.target.value)} className="flex-1 font-mono text-xs" />
              <MoteButton size="sm" variant="secondary" onClick={() => setTsInput(String(Math.floor(Date.now() / 1000)))}>
                当前秒
              </MoteButton>
              <MoteButton size="sm" variant="secondary" onClick={() => setTsInput(String(Date.now()))}>
                当前毫秒
              </MoteButton>
            </div>
            {parsedTs && (
              <div className="flex flex-col gap-2 rounded-[10px] p-3 font-mono text-xs" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                <div>本地时间：{parsedTs.local}</div>
                <div>ISO 8601：{parsedTs.iso}</div>
                <div>秒级时间戳：{parsedTs.sec}</div>
                <div>毫秒时间戳：{parsedTs.ms}</div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
