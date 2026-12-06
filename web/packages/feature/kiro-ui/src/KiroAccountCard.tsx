import React, { useState } from "react";
import { ExternalLink, Upload } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteInput, MoteProgressBar, MoteSelect, showMoteToast } from "@mote/core-design-system";
import {
  useAIStore,
  type PlatformCardRenderContext,
  type PlatformImportRenderContext,
} from "@mote/ai-sdk";
import { AccountCardFrame } from "@mote/ai-workbench";
import type { KiroPayload, KiroQuota } from "./types";

export const KiroAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<KiroPayload, KiroQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const q = account.quota;
  const p = account.payload;

  return (
    <AccountCardFrame
      ctx={ctx}
      body={
        <div className="flex flex-col gap-1.5 text-xs">
          <div className="flex items-center justify-between gap-2">
            <MoteBadge tone="neutral">{p?.authMethod === "IdC" ? "AWS IdC" : p?.loginProvider || "Social"}</MoteBadge>
            {q?.hasCredits ? (
              <span className="font-mono font-semibold">
                {q.creditsRemaining.toFixed(1)} / {q.creditsTotal.toFixed(0)} Cr
              </span>
            ) : (
              <span style={{ color: "var(--mote-text-tertiary)" }}>待刷新</span>
            )}
          </div>
          {q?.hasCredits && (
            <MoteProgressBar
              percent={q.remainingPercent}
              tone={q.remainingPercent < 20 ? "danger" : q.remainingPercent < 45 ? "warning" : "success"}
            />
          )}
          {q?.hasBonus && (q.bonusRemaining ?? 0) > 0 && (
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              赠送 Bonus 剩余 {q.bonusRemaining?.toFixed(1)} Cr
            </div>
          )}
        </div>
      }
    />
  );
};

export const KiroOAuthWizardExtras: React.FC<{ readonly ctx: PlatformImportRenderContext }> = () => {
  const env = useAppEnvironment();
  const startOAuth = useAIStore((s) => s.startOAuth);
  const [mode, setMode] = useState("google");
  const [region, setRegion] = useState("us-east-1");
  const [startUrl, setStartUrl] = useState("");
  const [busy, setBusy] = useState(false);

  const handleLaunch = async () => {
    setBusy(true);
    try {
      const sess = await startOAuth("kiro", {
        mode,
        extra: { region: region.trim() || "us-east-1", startUrl: startUrl.trim() || undefined },
      });
      if (sess.authUrl) {
        await env.backend.call("host.openExternal", { url: sess.authUrl }).catch(() => {});
      }
      showMoteToast("已发起 Kiro 授权会话");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动 Kiro 授权失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="flex flex-col gap-2.5 rounded-[12px] p-3 text-xs"
      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="font-medium">Kiro 认证模式</span>
        <div className="w-44">
          <MoteSelect
            value={mode}
            options={[
              { value: "google", label: "Google Social" },
              { value: "github", label: "GitHub Social" },
              { value: "builder_id", label: "AWS Builder ID (Device)" },
              { value: "idc", label: "Enterprise IdC (SSO)" },
            ]}
            onValueChange={setMode}
          />
        </div>
      </div>
      {(mode === "builder_id" || mode === "idc") && (
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <MoteInput value={region} onChange={(e) => setRegion(e.target.value)} placeholder="AWS Region (us-east-1)" />
          {mode === "idc" && (
            <MoteInput value={startUrl} onChange={(e) => setStartUrl(e.target.value)} placeholder="Enterprise Start URL" />
          )}
        </div>
      )}
      <div className="flex justify-end">
        <MoteButton size="sm" variant="secondary" disabled={busy} icon={<ExternalLink size={12} />} onClick={() => void handleLaunch()}>
          按此方式发起 Kiro 登录
        </MoteButton>
      </div>
    </div>
  );
};

export const KiroTokenImportTab: React.FC<{ readonly ctx: PlatformImportRenderContext }> = ({ ctx }) => {
  const env = useAppEnvironment();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);

  const handleImport = async () => {
    if (!text.trim()) return;
    setBusy(true);
    try {
      const res = await env.backend.call("kiro.importTokens", { text: text.trim() });
      showMoteToast(`Kiro 凭据导入完成：新增 ${res.added}，更新 ${res.updated}`);
      ctx.onDone();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导入失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 text-xs" data-testid="kiro-token-import-tab">
      <textarea
        rows={5}
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="粘贴 ~/.aws/sso/cache/kiro-auth-token.json、refreshToken 或 JSON 数组..."
        className="w-full rounded-[12px] p-3 font-mono text-xs outline-none"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
      />
      <div className="flex justify-end">
        <MoteButton size="sm" variant="primary" disabled={busy || !text.trim()} icon={<Upload size={12} />} onClick={() => void handleImport()}>
          {busy ? "导入中..." : "导入 Kiro 凭据"}
        </MoteButton>
      </div>
    </div>
  );
};
