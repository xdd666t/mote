import React, { useEffect, useMemo, useState } from "react";
import { Copy, Fingerprint, Key, Lock, RefreshCw, ShieldCheck } from "lucide-react";
import { sm2, sm3, sm4 } from "sm-crypto-v2";
import { v4 as uuidv4, v7 as uuidv7 } from "uuid";
import { ulid } from "ulid";
import { nanoid } from "nanoid";
import * as OTPAuth from "otpauth";
import { ZxcvbnFactory } from "@zxcvbn-ts/core";
import * as zxcvbnCommon from "@zxcvbn-ts/language-common";
import { useAppEnvironment, useTraceState } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";

const zxcvbnEngine = new ZxcvbnFactory({
  graphs: zxcvbnCommon.adjacencyGraphs,
  dictionary: { ...zxcvbnCommon.dictionary },
});

async function digestHex(algo: "SHA-256" | "SHA-512", input: string): Promise<string> {
  const buf = await crypto.subtle.digest(algo, new TextEncoder().encode(input));
  return Array.from(new Uint8Array(buf))
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}

async function hmacSha256Hex(secret: string, input: string): Promise<string> {
  const key = await crypto.subtle.importKey(
    "raw",
    new TextEncoder().encode(secret),
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["sign"],
  );
  const sig = await crypto.subtle.sign("HMAC", key, new TextEncoder().encode(input));
  return Array.from(new Uint8Array(sig))
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}

const normalizeCryptoSub = (raw: string): "hash" | "sm" | "identity" =>
  raw === "sm" || raw === "identity" ? raw : "hash";

const normalizeSmAlgo = (raw: string): "sm4" | "sm2" => (raw === "sm2" ? "sm2" : "sm4");

export const CryptoIdentityStudio: React.FC = () => {
  const env = useAppEnvironment();
  const [sub, setSub] = useTraceState<"hash" | "sm" | "identity">(
    OperationTraceKeys.sysgeekDevCryptoSub,
    normalizeCryptoSub,
  );

  // Hash & HMAC & AES
  const [plain, setPlain] = useState("hello mote zero-trust");
  const [hmacKey, setHmacKey] = useState("my-secret-key");
  const [hashes, setHashes] = useState({ sha256: "", sha512: "", hmac: "", sm3: "" });

  // 国密 SM2/SM4
  const [smAlgo, setSmAlgo] = useTraceState<"sm4" | "sm2">(OperationTraceKeys.sysgeekDevSmAlgo, normalizeSmAlgo);
  const [sm4Key, setSm4Key] = useState("0123456789abcdeffedcba9876543210"); // 32 hex chars = 128-bit
  const [smInput, setSmInput] = useState("国密 SM4/SM2 本地离线加解密测试");
  const [smOutput, setSmOutput] = useState("");
  const [sm2Keys, setSm2Keys] = useState<{ pub: string; priv: string } | null>(null);

  // Identity + TOTP + Password Strength
  const [ids, setIds] = useState<string[]>([]);
  const [totpSecret, setTotpSecret] = useState("JBSWY3DPEHPK3PXP");
  const [totpCode, setTotpCode] = useState("");
  const [totpRemain, setTotpRemain] = useState(30);
  const [pwdTest, setPwdTest] = useState("Mote#2026!Studio");

  useEffect(() => {
    void (async () => {
      const [s256, s512, hm] = await Promise.all([
        digestHex("SHA-256", plain),
        digestHex("SHA-512", plain),
        hmacSha256Hex(hmacKey || "key", plain),
      ]);
      setHashes({ sha256: s256, sha512: s512, hmac: hm, sm3: sm3(plain) });
    })();
  }, [plain, hmacKey]);

  const regenerateIds = () => {
    setIds([
      `UUID v4: ${uuidv4()}`,
      `UUID v7: ${uuidv7()}`,
      `ULID:    ${ulid()}`,
      `NanoID:  ${nanoid(21)}`,
    ]);
  };

  useEffect(() => {
    regenerateIds();
  }, []);

  useEffect(() => {
    const tick = () => {
      try {
        const totp = new OTPAuth.TOTP({
          secret: OTPAuth.Secret.fromBase32(totpSecret.replace(/\s+/g, "").toUpperCase()),
          digits: 6,
          period: 30,
        });
        setTotpCode(totp.generate());
        setTotpRemain(30 - (Math.floor(Date.now() / 1000) % 30));
      } catch {
        setTotpCode("INVALID");
      }
    };
    tick();
    const timer = setInterval(tick, 1000);
    return () => clearInterval(timer);
  }, [totpSecret]);

  const pwdScore = useMemo(() => zxcvbnEngine.check(pwdTest), [pwdTest]);

  const toText = (v: string | Uint8Array): string =>
    typeof v === "string" ? v : new TextDecoder().decode(v);

  const runSmCrypto = (action: "enc" | "dec") => {
    try {
      if (smAlgo === "sm4") {
        const hexKey = sm4Key.trim();
        if (hexKey.length !== 32) {
          showMoteToast("SM4 密钥须为 32 位十六进制字符 (128-bit)");
          return;
        }
        const raw = action === "enc" ? sm4.encrypt(smInput, hexKey) : sm4.decrypt(smInput, hexKey);
        setSmOutput(toText(raw as string | Uint8Array));
      } else {
        let pair = sm2Keys;
        if (!pair) {
          const kp = sm2.generateKeyPairHex();
          pair = { pub: kp.publicKey, priv: kp.privateKey };
          setSm2Keys(pair);
        }
        const raw =
          action === "enc"
            ? sm2.doEncrypt(smInput, pair.pub, 1)
            : sm2.doDecrypt(smInput, pair.priv, 1);
        setSmOutput(toText(raw as string | Uint8Array));
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "国密运算失败");
    }
  };

  const copyText = (val: string) => {
    void env.backend.call("host.writeClipboard", { text: val });
    showMoteToast("已复制到剪贴板");
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 overflow-y-auto p-4">
      <MoteSegmentedTabs
        variant="subtle"
        value={sub}
        onChange={setSub}
        items={[
          { id: "hash", label: "SHA-256 / SHA-512 / HMAC / SM3", icon: <ShieldCheck size={12} /> },
          { id: "sm", label: "国密 SM2 / SM4 加解密", icon: <Lock size={12} /> },
          { id: "identity", label: "UUID / ULID / TOTP / 密码熵", icon: <Fingerprint size={12} /> },
        ]}
      />

      {sub === "hash" && (
        <div className="flex flex-col gap-3 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
          <textarea
            value={plain}
            onChange={(e) => setPlain(e.target.value)}
            rows={3}
            placeholder="输入待计算摘要文本..."
            className="rounded-[9px] p-3 font-mono text-xs outline-none"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          />
          <MoteInput value={hmacKey} onChange={(e) => setHmacKey(e.target.value)} placeholder="HMAC-SHA256 密钥..." className="font-mono text-xs" />
          <div className="flex flex-col gap-2 text-xs">
            {[
              { label: "SHA-256", val: hashes.sha256 },
              { label: "SHA-512", val: hashes.sha512 },
              { label: "HMAC-SHA256", val: hashes.hmac },
              { label: "国密 SM3", val: hashes.sm3 },
            ].map((row) => (
              <div key={row.label} className="flex items-center justify-between gap-2 rounded-[9px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                <span className="w-28 shrink-0 font-semibold">{row.label}</span>
                <span className="min-w-0 flex-1 truncate font-mono text-[11px]">{row.val}</span>
                <MoteButton size="sm" variant="ghost" icon={<Copy size={11} />} onClick={() => copyText(row.val)} />
              </div>
            ))}
          </div>
        </div>
      )}

      {sub === "sm" && (
        <div className="flex flex-col gap-3 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
          <div className="flex flex-wrap items-center gap-2">
            <MoteSelect value={smAlgo} onChange={(e) => setSmAlgo(e.target.value as "sm4" | "sm2")}>
              <option value="sm4">国密 SM4 对称分组加密 (ECB)</option>
              <option value="sm2">国密 SM2 非对称椭圆曲线 (C1C3C2)</option>
            </MoteSelect>
            {smAlgo === "sm4" ? (
              <MoteInput value={sm4Key} onChange={(e) => setSm4Key(e.target.value)} placeholder="32位 Hex 密钥" className="flex-1 font-mono text-xs" />
            ) : (
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<Key size={12} />}
                onClick={() => {
                  const kp = sm2.generateKeyPairHex();
                  setSm2Keys({ pub: kp.publicKey, priv: kp.privateKey });
                  showMoteToast("已生成新 SM2 公私钥对");
                }}
              >
                生成新 SM2 密钥对
              </MoteButton>
            )}
            <MoteButton size="sm" variant="primary" onClick={() => runSmCrypto("enc")}>加密</MoteButton>
            <MoteButton size="sm" variant="secondary" onClick={() => runSmCrypto("dec")}>解密</MoteButton>
          </div>
          {smAlgo === "sm2" && sm2Keys && (
            <div className="rounded-[9px] p-2.5 font-mono text-[10px] break-all" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div>Pub: {sm2Keys.pub}</div>
              <div className="mt-1">Priv: {sm2Keys.priv}</div>
            </div>
          )}
          <div className="grid gap-3 md:grid-cols-2">
            <textarea value={smInput} onChange={(e) => setSmInput(e.target.value)} rows={5} className="rounded-[9px] p-2.5 font-mono text-xs" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }} />
            <textarea readOnly value={smOutput} rows={5} placeholder="运算结果..." className="rounded-[9px] p-2.5 font-mono text-xs" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }} />
          </div>
        </div>
      )}

      {sub === "identity" && (
        <div className="grid gap-4 lg:grid-cols-2">
          <div className="flex flex-col gap-2.5 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold">UUID v4 / v7 · ULID · NanoID 批量生成</span>
              <MoteButton size="sm" variant="soft" icon={<RefreshCw size={12} />} onClick={regenerateIds}>刷新</MoteButton>
            </div>
            {ids.map((line) => (
              <div key={line} className="flex items-center justify-between rounded-[8px] px-3 py-2 font-mono text-xs" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                <span>{line}</span>
                <MoteButton size="sm" variant="ghost" icon={<Copy size={11} />} onClick={() => copyText(line.split(":").slice(1).join(":").trim())} />
              </div>
            ))}
          </div>

          <div className="flex flex-col gap-3 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
            <span className="text-xs font-semibold">TOTP 2FA 离线验证器 & zxcvbn 密码熵评估</span>
            <div className="flex items-center gap-2">
              <MoteInput value={totpSecret} onChange={(e) => setTotpSecret(e.target.value)} placeholder="Base32 Secret..." className="flex-1 font-mono text-xs" />
              <button
                type="button"
                onClick={() => copyText(totpCode)}
                className="rounded-[9px] px-3 py-1.5 font-mono text-sm font-bold tabular-nums cursor-pointer"
                style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
              >
                {totpCode} ({totpRemain}s)
              </button>
            </div>
            <div style={{ borderTop: "1px solid var(--mote-border)" }} />
            <MoteInput value={pwdTest} onChange={(e) => setPwdTest(e.target.value)} placeholder="输入密码实时测算破解熵强度..." className="font-mono text-xs" />
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <MoteBadge tone={pwdScore.score >= 3 ? "success" : pwdScore.score === 2 ? "warning" : "danger"}>
                强度评分 {pwdScore.score} / 4
              </MoteBadge>
              <span style={{ color: "var(--mote-text-secondary)" }}>
                有效熵值 ≈ {Math.round(pwdScore.guessesLog10 * 3.32)} bits · 猜测量级 10^{pwdScore.guessesLog10.toFixed(1)}
              </span>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
