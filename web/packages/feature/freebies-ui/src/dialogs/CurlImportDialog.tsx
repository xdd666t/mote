import React, { useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteInput, showMoteToast } from "@mote/core-design-system";
import { FreebiesStoreContext } from "../store/freebiesStore";
import type { CurlParseResult } from "../types";

export interface CurlImportDialogProps {
  readonly open: boolean;
  readonly onClose: () => void;
}

export const CurlImportDialog: React.FC<CurlImportDialogProps> = ({ open, onClose }) => {
  const env = useAppEnvironment();
  const upsertTask = FreebiesStoreContext.useSelector((s) => s.upsertTask);
  const upsertAccount = FreebiesStoreContext.useSelector((s) => s.upsertAccount);

  const [rawCurl, setRawCurl] = useState("");
  const [parsed, setParsed] = useState<CurlParseResult | null>(null);
  const [taskName, setTaskName] = useState("");
  const [accountLabel, setAccountLabel] = useState("主账号");
  const [busy, setBusy] = useState(false);

  const handleParse = async () => {
    if (!rawCurl.trim()) return;
    setBusy(true);
    try {
      const res = (await env.backend.call("freebies.parseCurl", {
        raw: rawCurl,
      })) as unknown as CurlParseResult;
      setParsed(res);
      setTaskName(res.suggestedName || "每日签到");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解析 cURL 失败", { tone: "error" });
    } finally {
      setBusy(false);
    }
  };

  const handleCreate = async () => {
    if (!parsed || !taskName.trim()) return;
    setBusy(true);
    try {
      const task = await upsertTask({
        name: taskName.trim(),
        siteUrl: parsed.siteUrl,
        category: "daily",
        mode: "http",
        enabled: true,
        resetHour: 0,
        httpConfig: parsed.httpConfig,
      });
      if (!task) return;
      const ok = await upsertAccount({
        taskId: task.id,
        label: accountLabel.trim() || "主账号",
        enabled: true,
        credentials: parsed.extractedSecrets,
      });
      if (ok) {
        setRawCurl("");
        setParsed(null);
        onClose();
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="粘贴 cURL 一键导入签到任务"
      subtitle="支持 Chrome / Edge DevTools 的 Copy as cURL (bash / cmd)，自动剥离 Cookie / Authorization 等敏感头并经 DPAPI 加密入库"
      size="lg"
      footer={
        <>
          <MoteButton size="sm" variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          {!parsed ? (
            <MoteButton size="sm" variant="primary" disabled={busy || !rawCurl.trim()} onClick={() => void handleParse()}>
              解析预览
            </MoteButton>
          ) : (
            <MoteButton size="sm" variant="primary" disabled={busy || !taskName.trim()} onClick={() => void handleCreate()}>
              创建任务并加密保存账号
            </MoteButton>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-3 text-xs">
        <textarea
          value={rawCurl}
          onChange={(e) => {
            setRawCurl(e.target.value);
            if (parsed) setParsed(null);
          }}
          rows={7}
          placeholder="在此粘贴浏览器网络面板复制的 curl 'https://.../api/user/checkin' -H 'Cookie: ...' ..."
          className="mote-focus-ring w-full rounded-[10px] p-3 font-mono text-[11px] leading-5"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            color: "var(--mote-text-primary)",
            border: "1px solid var(--mote-border)",
          }}
        />

        {parsed && (
          <div
            className="flex flex-col gap-2.5 rounded-[11px] p-3"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex flex-wrap items-center gap-2">
              <MoteBadge tone="accent">{parsed.httpConfig.method}</MoteBadge>
              <span className="truncate font-mono text-[11px]">{parsed.httpConfig.url}</span>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                已剥离并准备加密的凭据字段：
              </span>
              {parsed.detectedSecretNames.length === 0 ? (
                <MoteBadge tone="warning">未检测到凭据头</MoteBadge>
              ) : (
                parsed.detectedSecretNames.map((n) => (
                  <MoteBadge key={n} tone="success">
                    {n}
                  </MoteBadge>
                ))
              )}
            </div>
            {parsed.httpConfig.balanceUrl && (
              <div className="text-[11px]" style={{ color: "var(--mote-success)" }}>
                已自动识别 NewAPI/OneAPI 协议，顺带配置余额接口：{parsed.httpConfig.balanceUrl}
              </div>
            )}
            {(parsed.warnings ?? []).map((w) => (
              <div key={w} className="text-[11px]" style={{ color: "var(--mote-warning)" }}>
                {w}
              </div>
            ))}
            <div className="grid grid-cols-2 gap-2 pt-1">
              <MoteInput value={taskName} onChange={(e) => setTaskName(e.target.value)} placeholder="任务名称" />
              <MoteInput value={accountLabel} onChange={(e) => setAccountLabel(e.target.value)} placeholder="首号备注（如 主号）" />
            </div>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
