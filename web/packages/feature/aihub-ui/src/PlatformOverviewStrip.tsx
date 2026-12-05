import React from "react";
import {
  AlertTriangle,
  CalendarCheck2,
  FolderInput,
  Globe,
  Loader2,
  RotateCw,
  ScanSearch,
} from "lucide-react";
import type { AIHubSnapshot, AIPlatformId, PlatformClientStatus } from "@mote/domain";
import { MoteBadge, MoteButton } from "@mote/core-design-system";
import { PlatformList, PlatformLogoIcon, PlatformMetaMap, formatCredits, maskIdentity } from "./platformMeta";

export const PlatformOverviewStrip: React.FC<{
  readonly snapshot: AIHubSnapshot;
  readonly importingPlatform: AIPlatformId | null;
  readonly batchBusy: boolean;
  readonly onSelectPlatform: (platform: AIPlatformId) => void;
  readonly onImportLocal: (platform: AIPlatformId) => void;
  readonly onCheckinAllWorkBuddy: () => void;
}> = ({
  snapshot,
  importingPlatform,
  batchBusy,
  onSelectPlatform,
  onImportLocal,
  onCheckinAllWorkBuddy,
}) => {
  const privacy = snapshot.settings.privacyMode;
  const clientByPlatform = new Map<AIPlatformId, PlatformClientStatus>();
  for (const c of snapshot.clients) {
    clientByPlatform.set(c.platform, c);
  }

  return (
    <div
      className="grid gap-3"
      style={{ gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))" }}
      data-testid="platform-overview-strip"
    >
      {PlatformList.map((pid) => {
        const meta = PlatformMetaMap[pid];
        const client = clientByPlatform.get(pid);
        const count =
          pid === "codex"
            ? snapshot.summary.codexCount
            : pid === "antigravity"
              ? snapshot.summary.antigravityCount
              : snapshot.summary.workBuddyCount;
        const importing = importingPlatform === pid;
        const targets = client?.targets ?? [];

        return (
          <div
            key={pid}
            role="button"
            tabIndex={0}
            data-testid={`overview-card-${pid}`}
            onClick={() => onSelectPlatform(pid)}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                onSelectPlatform(pid);
              }
            }}
            className="mote-focus-ring flex flex-col justify-between gap-2.5 rounded-[14px] p-3.5 text-left transition-colors duration-150 cursor-pointer hover:border-[var(--mote-accent-ring)]"
            style={{
              backgroundColor: "var(--mote-surface)",
              border: "1px solid var(--mote-border)",
              boxShadow: "var(--mote-shadow-card)",
            }}
          >
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2.5">
                <span
                  className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px]"
                  style={{ backgroundColor: meta.softBg, color: meta.accent }}
                >
                  <PlatformLogoIcon platform={pid} size={16} />
                </span>
                <div className="min-w-0">
                  <div className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                    {meta.label}
                  </div>
                  <div className="truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {meta.subtitle}
                  </div>
                </div>
              </div>
              <MoteBadge tone={client?.detected ? "success" : "neutral"} dot>
                {client?.running ? "运行中" : client?.detected ? "已对账" : "未检测"}
              </MoteBadge>
            </div>

            {targets.length > 1 && (
              <div className="flex flex-wrap items-center gap-1">
                {targets.map((t) => (
                  <span
                    key={t.id}
                    className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] font-medium"
                    style={{
                      backgroundColor: t.detected && !t.synced ? "var(--mote-warning-soft)" : "var(--mote-surface-subtle)",
                      color: t.detected ? (t.synced ? "var(--mote-text-secondary)" : "var(--mote-warning)") : "var(--mote-text-tertiary)",
                    }}
                  >
                    <span
                      className="h-1.5 w-1.5 rounded-full"
                      style={{
                        backgroundColor: t.running
                          ? "var(--mote-success)"
                          : t.detected
                            ? t.synced
                              ? "var(--mote-accent)"
                              : "var(--mote-warning)"
                            : "var(--mote-border-strong)",
                      }}
                    />
                    {t.label}
                  </span>
                ))}
              </div>
            )}

            <div className="flex items-end justify-between gap-2 pt-0.5">
              <div className="min-w-0 flex-1 text-xs">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono tabular-nums">
                  <span className="whitespace-nowrap font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                    {count} 个账号
                  </span>
                  {pid === "workbuddy" && snapshot.summary.workBuddyTotalLeft > 0 && (
                    <span className="whitespace-nowrap" style={{ color: "var(--mote-text-secondary)" }}>
                      剩 {formatCredits(snapshot.summary.workBuddyTotalLeft)} 积分
                    </span>
                  )}
                  {pid === "workbuddy" && snapshot.summary.workBuddyCount > 0 && (
                    <span className="whitespace-nowrap text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      已签 {snapshot.summary.workBuddyCheckedIn}/{snapshot.summary.workBuddyCount}
                    </span>
                  )}
                  {pid === "workbuddy" && snapshot.summary.workBuddyExpiring > 0 && (
                    <span className="whitespace-nowrap font-semibold" style={{ color: "var(--mote-warning)" }}>
                      24h到期 {formatCredits(snapshot.summary.workBuddyExpiring)}
                    </span>
                  )}
                </div>
                <div className="mt-1 truncate text-[11px]" style={{ color: client?.syncWarning ? "var(--mote-warning)" : "var(--mote-text-tertiary)" }}>
                  {client?.syncWarning
                    ? client.syncWarning
                    : client?.activeLabel
                      ? `当前：${maskIdentity(client.activeLabel, privacy)}`
                      : client?.detail || "点击查看或导入账号"}
                </div>
              </div>

              <div className="flex shrink-0 items-center gap-1" onClick={(e) => e.stopPropagation()}>
                {pid === "workbuddy" && count > 0 && (
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    disabled={batchBusy}
                    icon={<CalendarCheck2 size={12} />}
                    onClick={onCheckinAllWorkBuddy}
                  >
                    全签
                  </MoteButton>
                )}
                {client?.detected && (
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    disabled={importing}
                    icon={importing ? <Loader2 size={12} className="animate-spin" /> : <FolderInput size={12} />}
                    onClick={() => onImportLocal(pid)}
                  >
                    导入
                  </MoteButton>
                )}
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
};

export const FocusedClientBar: React.FC<{
  readonly platform: AIPlatformId;
  readonly client: PlatformClientStatus;
  readonly privacyMode: boolean;
  readonly reconciling: boolean;
  readonly batchBusy: boolean;
  readonly wbCount: number;
  readonly onReconcile: () => void;
  readonly onRestartClient: (target?: string) => void;
  readonly onImportLocal: () => void;
  readonly onOpenOAuth: () => void;
  readonly onCheckinAllWorkBuddy: () => void;
}> = ({
  platform,
  client,
  privacyMode,
  reconciling,
  batchBusy,
  wbCount,
  onReconcile,
  onRestartClient,
  onImportLocal,
  onOpenOAuth,
  onCheckinAllWorkBuddy,
}) => (
  <div
    className="flex flex-col gap-2 rounded-[12px] px-3.5 py-2.5 text-xs"
    style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
  >
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        <span
          className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px]"
          style={{ backgroundColor: PlatformMetaMap[platform].softBg, color: PlatformMetaMap[platform].accent }}
        >
          <PlatformLogoIcon platform={platform} size={13} />
        </span>
        <MoteBadge tone={client.detected ? "success" : "neutral"} dot>
          {client.diskMatched ? "磁盘已对账" : client.detected ? "本机凭据就绪" : "未检测到本机登录"}
        </MoteBadge>
        {client.targets &&
          client.targets.map((t) => (
            <span
              key={t.id}
              title={t.path || t.label}
              className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px]"
              style={{
                backgroundColor: t.synced ? "var(--mote-surface-subtle)" : "var(--mote-warning-soft)",
                color: t.synced ? "var(--mote-text-secondary)" : "var(--mote-warning)",
              }}
            >
              <span
                className="h-1.5 w-1.5 rounded-full"
                style={{
                  backgroundColor: t.running
                    ? "var(--mote-success)"
                    : t.detected
                      ? "var(--mote-accent)"
                      : "var(--mote-border-strong)",
                }}
              />
              {t.label}
              {t.activeLabel ? `: ${maskIdentity(t.activeLabel, privacyMode)}` : t.detected ? "" : " (未检出)"}
            </span>
          ))}
      </div>

      <div className="flex shrink-0 flex-wrap items-center gap-1.5">
        {platform === "workbuddy" && wbCount > 0 && (
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={batchBusy}
            icon={<CalendarCheck2 size={12} />}
            onClick={onCheckinAllWorkBuddy}
          >
            一键全签
          </MoteButton>
        )}
        <MoteButton size="sm" variant="ghost" disabled={reconciling} icon={<ScanSearch size={12} />} onClick={onReconcile}>
          对账
        </MoteButton>
        {client.clientExeExists && (
          <MoteButton size="sm" variant="ghost" icon={<RotateCw size={12} />} onClick={() => onRestartClient()}>
            重启客户端
          </MoteButton>
        )}
        <MoteButton size="sm" variant="secondary" icon={<FolderInput size={12} />} onClick={onImportLocal}>
          导入本机
        </MoteButton>
        <MoteButton size="sm" variant="ghost" icon={<Globe size={12} />} onClick={onOpenOAuth}>
          OAuth 登录
        </MoteButton>
      </div>
    </div>

    {client.syncWarning && (
      <div
        className="flex items-center gap-1.5 rounded-[8px] px-2.5 py-1.5 text-[11px]"
        style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}
      >
        <AlertTriangle size={12} className="shrink-0" />
        <span>{client.syncWarning}</span>
      </div>
    )}
  </div>
);
