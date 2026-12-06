import React, { useEffect, useState } from "react";
import { CalendarCheck2, FolderOpen, Link2, RotateCcw, Settings2, Trash2 } from "lucide-react";
import { DefaultAntigravitySmartRefreshSettings, type AIHubSettings, type AntigravitySmartRefreshSettings, type PlatformClientStatus, type WorkBuddyCheckinLogRecord } from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteInput, MoteSegmentedTabs, MoteSwitch } from "@mote/core-design-system";
import type { CheckinPlatformId } from "../AIHubCheckinActions";
import type { SettingsUpdatePatch } from "../AIHubViewModel";
import { PlatformMetaMap, formatShortDateTime } from "../platformMeta";
import { SmartRefreshSettingsCard } from "./SmartRefreshSettingsCard";

export interface AIHubSettingsDialogProps {
  readonly open: boolean;
  readonly settings: AIHubSettings;
  readonly clients: readonly PlatformClientStatus[];
  readonly onClose: () => void;
  readonly onSave: (patch: SettingsUpdatePatch) => Promise<void>;
  readonly onPickClientExe: (label: string) => Promise<string | null>;
  readonly onPickDirectory: (title: string) => Promise<string | null>;
  readonly onCheckinAllWorkBuddy: () => Promise<void>;
  readonly onCheckinAllPlatform?: (platform: CheckinPlatformId) => Promise<void>;
  readonly onListCheckinLogs: (platform?: CheckinPlatformId) => Promise<readonly WorkBuddyCheckinLogRecord[]>;
  readonly onClearCheckinLogs: (platform?: CheckinPlatformId) => Promise<boolean>;
}

const PathKeys: readonly { readonly key: string; readonly label: string }[] = [
  { key: "codex", label: "Codex" },
  { key: "antigravity", label: "Antigravity Desktop" },
  { key: "antigravity_ide", label: "Antigravity IDE" },
  { key: "antigravity_cli", label: "Antigravity CLI (agy)" },
  { key: "workbuddy", label: "WorkBuddy" },
  { key: "trae", label: "Trae" },
  { key: "qoder", label: "Qoder" },
  { key: "kiro", label: "Kiro" },
  { key: "cursor", label: "Cursor" },
];

export const AIHubSettingsDialog: React.FC<AIHubSettingsDialogProps> = ({
  open,
  settings,
  clients,
  onClose,
  onSave,
  onPickClientExe,
  onPickDirectory,
  onCheckinAllWorkBuddy,
  onCheckinAllPlatform,
  onListCheckinLogs,
  onClearCheckinLogs,
}) => {
  const [tab, setTab] = useState<"general" | "linkage" | "checkin">("general");
  const [checkinPlatform, setCheckinPlatform] = useState<CheckinPlatformId>("workbuddy");
  const [activeInterval, setActiveIntervalVal] = useState(settings.activeRefreshMinutes ?? 0);
  const [interval, setIntervalVal] = useState(settings.autoRefreshMinutes);
  const [codexPlanFilter, setCodexPlanFilter] = useState<string[]>([...(settings.codexRefreshPlanFilter ?? [])]);
  const [restartOnSwitch, setRestartOnSwitch] = useState(settings.restartOnSwitch);
  const [privacyMode, setPrivacyMode] = useState(settings.privacyMode);
  const [paths, setPaths] = useState<Record<string, string>>({});

  const [agSyncIde, setAgSyncIde] = useState(settings.antigravitySyncIde);
  const [agSyncCli, setAgSyncCli] = useState(settings.antigravitySyncCli);
  const [agStrictCli, setAgStrictCli] = useState(Boolean(settings.antigravityStrictCliMode));
  const [agSmartRefresh, setAgSmartRefresh] = useState<AntigravitySmartRefreshSettings>(
    settings.antigravitySmartRefresh ?? DefaultAntigravitySmartRefreshSettings,
  );
  const [codexSyncWsl, setCodexSyncWsl] = useState(settings.codexSyncWsl);
  const [codexWslDir, setCodexWslDir] = useState(settings.codexWslConfigDir ?? "");
  const [codexRestartApp, setCodexRestartApp] = useState(settings.codexRestartAppOnSwitch);
  const [codexAppPath, setCodexAppPath] = useState(settings.codexSpecifiedAppPath ?? "");

  const [wbAutoEnabled, setWbAutoEnabled] = useState(settings.workbuddyAutoCheckin.enabled);
  const [wbStart, setWbStart] = useState(settings.workbuddyAutoCheckin.startTime || "08:30");
  const [wbEnd, setWbEnd] = useState(settings.workbuddyAutoCheckin.endTime || "10:30");
  const [traeAutoEnabled, setTraeAutoEnabled] = useState(settings.traeAutoCheckin?.enabled ?? false);
  const [traeStart, setTraeStart] = useState(settings.traeAutoCheckin?.startTime || "08:30");
  const [traeEnd, setTraeEnd] = useState(settings.traeAutoCheckin?.endTime || "10:30");
  const [qoderAutoEnabled, setQoderAutoEnabled] = useState(settings.qoderAutoCheckin?.enabled ?? false);
  const [qoderStart, setQoderStart] = useState(settings.qoderAutoCheckin?.startTime || "08:30");
  const [qoderEnd, setQoderEnd] = useState(settings.qoderAutoCheckin?.endTime || "10:30");
  const [checkinLogs, setCheckinLogs] = useState<readonly WorkBuddyCheckinLogRecord[]>([]);

  const reloadLogs = async (plat: CheckinPlatformId = checkinPlatform) => {
    try {
      setCheckinLogs(await onListCheckinLogs(plat));
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    if (!open) return;
    setTab("general");
    setCheckinPlatform("workbuddy");
    setActiveIntervalVal(settings.activeRefreshMinutes ?? 0);
    setIntervalVal(settings.autoRefreshMinutes);
    setCodexPlanFilter([...(settings.codexRefreshPlanFilter ?? [])]);
    setRestartOnSwitch(settings.restartOnSwitch);
    setPrivacyMode(settings.privacyMode);
    setPaths({ ...(settings.customClientPaths ?? {}) });
    setAgSyncIde(settings.antigravitySyncIde);
    setAgSyncCli(settings.antigravitySyncCli);
    setAgStrictCli(Boolean(settings.antigravityStrictCliMode));
    setAgSmartRefresh(settings.antigravitySmartRefresh ?? DefaultAntigravitySmartRefreshSettings);
    setCodexSyncWsl(settings.codexSyncWsl);
    setCodexWslDir(settings.codexWslConfigDir ?? "");
    setCodexRestartApp(settings.codexRestartAppOnSwitch);
    setCodexAppPath(settings.codexSpecifiedAppPath ?? "");
    setWbAutoEnabled(settings.workbuddyAutoCheckin.enabled);
    setWbStart(settings.workbuddyAutoCheckin.startTime || "08:30");
    setWbEnd(settings.workbuddyAutoCheckin.endTime || "10:30");
    setTraeAutoEnabled(settings.traeAutoCheckin?.enabled ?? false);
    setTraeStart(settings.traeAutoCheckin?.startTime || "08:30");
    setTraeEnd(settings.traeAutoCheckin?.endTime || "10:30");
    setQoderAutoEnabled(settings.qoderAutoCheckin?.enabled ?? false);
    setQoderStart(settings.qoderAutoCheckin?.startTime || "08:30");
    setQoderEnd(settings.qoderAutoCheckin?.endTime || "10:30");
    void reloadLogs("workbuddy");
  }, [open, settings]);

  useEffect(() => {
    if (!open || tab !== "checkin") return;
    void reloadLogs(checkinPlatform);
  }, [open, tab, checkinPlatform]);

  const handleSave = async () => {
    await onSave({
      activeRefreshMinutes: activeInterval,
      autoRefreshMinutes: interval,
      codexRefreshPlanFilter: codexPlanFilter,
      restartOnSwitch,
      privacyMode,
      customClientPaths: paths,
      antigravitySyncIde: agSyncIde,
      antigravitySyncCli: agSyncCli,
      antigravityStrictCliMode: agStrictCli,
      antigravitySmartRefresh: agSmartRefresh,
      codexSyncWsl,
      codexWslConfigDir: codexWslDir.trim(),
      codexRestartAppOnSwitch: codexRestartApp,
      codexSpecifiedAppPath: codexAppPath.trim(),
      workbuddyAutoCheckin: {
        enabled: wbAutoEnabled,
        startTime: wbStart.trim() || "08:30",
        endTime: wbEnd.trim() || "10:30",
      },
      traeAutoCheckin: {
        enabled: traeAutoEnabled,
        startTime: traeStart.trim() || "08:30",
        endTime: traeEnd.trim() || "10:30",
      },
      qoderAutoCheckin: {
        enabled: qoderAutoEnabled,
        startTime: qoderStart.trim() || "08:30",
        endTime: qoderEnd.trim() || "10:30",
      },
    });
    onClose();
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="AI 额度中心设置"
      subtitle="配置后台刷新、三端联动、WSL 同步与 WorkBuddy / Trae CN / Qoder CN 错峰自动签到"
      size="md"
      fixedHeight="580px"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>取消</MoteButton>
          <MoteButton variant="primary" data-testid="aihub-settings-save" onClick={() => void handleSave()}>
            保存设置
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3.5">
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "general", label: "常规与路径", icon: <Settings2 size={13} /> },
            { id: "linkage", label: "三端与 WSL 联动", icon: <Link2 size={13} /> },
            { id: "checkin", label: "自动签到与日志", icon: <CalendarCheck2 size={13} /> },
          ]}
        />

        {tab === "general" && (
          <div className="flex flex-col gap-3.5">
            <div className="flex flex-col gap-3 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>当前活跃账号自动刷新</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>默认关闭以降低风控（切回前台会自动安全刷一次）；如需定时可设 ≥15m</div>
                </div>
                <div
                  role="radiogroup"
                  aria-label="活跃账号高频刷新间隔"
                  className="inline-flex shrink-0 items-center gap-0.5 rounded-full p-0.5"
                  style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
                >
                  {[
                    { val: 0, label: "关闭" },
                    { val: 15, label: "15m" },
                    { val: 30, label: "30m" },
                    { val: 60, label: "60m" },
                  ].map((opt) => (
                    <button
                      key={opt.val}
                      type="button"
                      role="radio"
                      aria-checked={activeInterval === opt.val}
                      onClick={() => setActiveIntervalVal(opt.val)}
                      className="mote-focus-ring h-6 rounded-full px-2.5 font-mono text-[11px] font-medium cursor-pointer transition-colors"
                      style={{
                        backgroundColor: activeInterval === opt.val ? "var(--mote-accent-soft)" : "transparent",
                        color: activeInterval === opt.val ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      }}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>全量账号池串行巡检</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>严格单线程串行 + 随机抖动并自动跳过异常账号，推荐 30m 或关闭</div>
                </div>
                <div
                  role="radiogroup"
                  aria-label="后台定时自动刷新间隔"
                  className="inline-flex shrink-0 items-center gap-0.5 rounded-full p-0.5"
                  style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
                >
                  {[
                    { val: 0, label: "关闭" },
                    { val: 30, label: "30m" },
                    { val: 60, label: "60m" },
                    { val: 120, label: "120m" },
                  ].map((opt) => (
                    <button
                      key={opt.val}
                      type="button"
                      role="radio"
                      aria-checked={interval === opt.val}
                      onClick={() => setIntervalVal(opt.val)}
                      className="mote-focus-ring h-6 rounded-full px-2.5 font-mono text-[11px] font-medium cursor-pointer transition-colors"
                      style={{
                        backgroundColor: interval === opt.val ? "var(--mote-accent-soft)" : "transparent",
                        color: interval === opt.val ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      }}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>Codex 后台巡检套餐范围</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>不选则巡检全部套餐；可跳过 Free 节省请求</div>
                </div>
                <div className="flex items-center gap-1">
                  {["PRO", "PLUS", "TEAM", "FREE"].map((plan) => {
                    const active = codexPlanFilter.includes(plan);
                    return (
                      <button
                        key={plan}
                        type="button"
                        onClick={() =>
                          setCodexPlanFilter((prev) =>
                            active ? prev.filter((p) => p !== plan) : [...prev, plan],
                          )
                        }
                        className="h-6 rounded-full px-2 font-mono text-[10px] font-medium cursor-pointer"
                        style={{
                          backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                          color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                          border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                        }}
                      >
                        {plan}
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>切号时自动重启对应客户端</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>开启后将优雅关闭并重新拉起桌面端，防止旧登录态回刷</div>
                </div>
                <MoteSwitch checked={restartOnSwitch} onChange={setRestartOnSwitch} ariaLabel="切号时自动重启对应客户端" />
              </div>

              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>隐私脱敏模式</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>隐藏卡片和列表中的完整邮箱与账号 UID</div>
                </div>
                <MoteSwitch checked={privacyMode} onChange={setPrivacyMode} ariaLabel="隐私脱敏模式" />
              </div>
            </div>

            <SmartRefreshSettingsCard value={agSmartRefresh} onChange={setAgSmartRefresh} />

            <div className="flex flex-col gap-2">
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>客户端可执行文件路径（留空自动探测）</div>
              {PathKeys.map((item) => {
                const matchedClient = item.key !== "antigravity_ide" ? clients.find((c) => c.platform === item.key) : undefined;
                const detectedExe =
                  matchedClient?.installKind === "msix"
                    ? `已自动识别 Store MSIX (${matchedClient.storeAppId || "WindowsApps"})`
                    : matchedClient?.clientExePath || "";
                const val = paths[item.key] ?? "";
                return (
                  <div key={item.key} className="flex items-center gap-1.5">
                    <span className="w-[116px] shrink-0 text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                      {item.label}
                    </span>
                    <MoteInput
                      value={val}
                      onChange={(e) => setPaths((prev) => ({ ...prev, [item.key]: e.target.value }))}
                      placeholder={detectedExe || `自动探测 ${item.label}`}
                    />
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<FolderOpen size={12} />}
                      onClick={() =>
                        void onPickClientExe(item.label).then((p) => {
                          if (p) setPaths((prev) => ({ ...prev, [item.key]: p }));
                        })
                      }
                    >
                      选择
                    </MoteButton>
                    {val && (
                      <MoteButton size="sm" variant="ghost" icon={<RotateCcw size={12} />} onClick={() => setPaths((prev) => ({ ...prev, [item.key]: "" }))} />
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        )}

        {tab === "linkage" && (
          <div className="flex flex-col gap-3.5">
            <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {PlatformMetaMap.antigravity.label} 三端同步（Desktop + IDE + CLI）
              </div>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>同步写入 IDE `state.vscdb`</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>使用 SQLite BEGIN IMMEDIATE 排他事务原子更新 Antigravity IDE</div>
                </div>
                <MoteSwitch checked={agSyncIde} onChange={setAgSyncIde} ariaLabel="同步写入 Antigravity IDE" />
              </div>
              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>同步写入 agy CLI 会话文件</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>若已初始化 ~/.gemini/antigravity-cli，切号时同步刷新令牌</div>
                </div>
                <MoteSwitch checked={agSyncCli} onChange={setAgSyncCli} ariaLabel="同步写入 agy CLI" />
              </div>
              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>仅使用官方 agy CLI 查额（严格模式）</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>默认采用保守混合策略：优先 agy CLI、后台永不回退 HTTP、遇 VALIDATION_REQUIRED 立即熔断；开启后连手动单刷也禁止回退 HTTP</div>
                </div>
                <MoteSwitch checked={agStrictCli} onChange={setAgStrictCli} ariaLabel="仅使用官方 agy CLI 查额" />
              </div>
            </div>

            <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {PlatformMetaMap.codex.label} WSL 同步与切号指定重启
              </div>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>切号同步写入 WSL 配置目录</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>例如 \\wsl$\Ubuntu\home\user\.codex</div>
                </div>
                <MoteSwitch checked={codexSyncWsl} onChange={setCodexSyncWsl} ariaLabel="同步 WSL Codex 配置目录" />
              </div>
              <div className="flex items-center gap-1.5">
                <MoteInput value={codexWslDir} onChange={(e) => setCodexWslDir(e.target.value)} placeholder="\\wsl$\Ubuntu\home\yourname\.codex" />
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<FolderOpen size={12} />}
                  onClick={() => void onPickDirectory("选择 WSL .codex 配置目录").then((p) => p && setCodexWslDir(p))}
                >
                  目录
                </MoteButton>
              </div>

              <div className="flex items-center justify-between gap-3 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>切号后重启指定应用</div>
                  <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>可指定 VS Code / Cursor / Codex Desktop 的 .exe 路径</div>
                </div>
                <MoteSwitch checked={codexRestartApp} onChange={setCodexRestartApp} ariaLabel="切号后重启指定应用" />
              </div>
              <div className="flex items-center gap-1.5">
                <MoteInput value={codexAppPath} onChange={(e) => setCodexAppPath(e.target.value)} placeholder="指定切号重启的应用可执行文件路径" />
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<FolderOpen size={12} />}
                  onClick={() => void onPickClientExe("Codex 联动应用").then((p) => p && setCodexAppPath(p))}
                >
                  选择
                </MoteButton>
              </div>
            </div>
          </div>
        )}

        {tab === "checkin" && (
          <div className="flex flex-col gap-3">
            <div className="flex items-center gap-1.5">
              {(
                [
                  { id: "workbuddy", label: "WorkBuddy" },
                  { id: "trae", label: "Trae CN" },
                  { id: "qoder", label: "Qoder CN" },
                ] as readonly { id: CheckinPlatformId; label: string }[]
              ).map((p) => (
                <button
                  key={p.id}
                  type="button"
                  data-testid={`settings-checkin-tab-${p.id}`}
                  onClick={() => setCheckinPlatform(p.id)}
                  className="h-7 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors"
                  style={{
                    backgroundColor: checkinPlatform === p.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    color: checkinPlatform === p.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    border: checkinPlatform === p.id ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  {p.label}
                </button>
              ))}
            </div>

            {(() => {
              const isWB = checkinPlatform === "workbuddy";
              const isTrae = checkinPlatform === "trae";
              const enabled = isWB ? wbAutoEnabled : isTrae ? traeAutoEnabled : qoderAutoEnabled;
              const setEnabled = isWB ? setWbAutoEnabled : isTrae ? setTraeAutoEnabled : setQoderAutoEnabled;
              const start = isWB ? wbStart : isTrae ? traeStart : qoderStart;
              const setStart = isWB ? setWbStart : isTrae ? setTraeStart : setQoderStart;
              const end = isWB ? wbEnd : isTrae ? traeEnd : qoderEnd;
              const setEnd = isWB ? setWbEnd : isTrae ? setTraeEnd : setQoderEnd;
              const label = isWB ? "WorkBuddy" : isTrae ? "Trae CN" : "Qoder CN";
              return (
                <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
                  <div className="flex items-center justify-between gap-3">
                    <div>
                      <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {label} 每日错峰自动签到
                      </div>
                      <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        在时间窗口内为每个账号随机分配独立分钟执行签到，避免集中请求
                      </div>
                    </div>
                    <MoteSwitch checked={enabled} onChange={setEnabled} ariaLabel={`开启 ${label} 错峰自动签到`} />
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2 text-xs">
                      <span style={{ color: "var(--mote-text-secondary)" }}>窗口：</span>
                      <div className="w-[96px]">
                        <MoteInput type="time" value={start} onChange={(e) => setStart(e.target.value)} />
                      </div>
                      <span style={{ color: "var(--mote-text-tertiary)" }}>至</span>
                      <div className="w-[96px]">
                        <MoteInput type="time" value={end} onChange={(e) => setEnd(e.target.value)} />
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <MoteButton
                        size="sm"
                        variant="secondary"
                        icon={<CalendarCheck2 size={12} />}
                        onClick={() =>
                          void (isWB
                            ? onCheckinAllWorkBuddy()
                            : onCheckinAllPlatform
                              ? onCheckinAllPlatform(checkinPlatform)
                              : Promise.resolve()
                          ).then(() => reloadLogs(checkinPlatform))
                        }
                      >
                        立即全签
                      </MoteButton>
                      {checkinLogs.length > 0 && (
                        <MoteButton
                          size="sm"
                          variant="ghost"
                          icon={<Trash2 size={12} />}
                          onClick={() => void onClearCheckinLogs(checkinPlatform).then(() => reloadLogs(checkinPlatform))}
                        >
                          清空日志
                        </MoteButton>
                      )}
                    </div>
                  </div>
                </div>
              );
            })()}

            <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              近 30 天签到执行记录 ({checkinLogs.length})
            </div>
            <div className="flex max-h-[210px] flex-col gap-1.5 overflow-y-auto pr-1">
              {checkinLogs.length === 0 ? (
                <div className="py-8 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  暂无签到日志
                </div>
              ) : (
                checkinLogs.map((log, idx) => (
                  <div
                    key={`${log.timestamp}-${idx}`}
                    className="flex flex-col gap-1 rounded-[10px] px-3 py-2 text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5">
                        <span className="font-mono font-semibold">{log.date}</span>
                        <MoteBadge tone={log.trigger === "auto" ? "accent" : "neutral"}>{log.trigger === "auto" ? "自动" : "手动"}</MoteBadge>
                      </div>
                      <span className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                        新签 {log.successCount} · 已签 {log.alreadyCheckedCount} · 失败 {log.failedCount}
                      </span>
                    </div>
                    <div className="text-[10px] font-mono" style={{ color: "var(--mote-text-tertiary)" }}>
                      执行于 {formatShortDateTime(log.timestamp)} · 共 {log.totalAccounts} 个账号
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
