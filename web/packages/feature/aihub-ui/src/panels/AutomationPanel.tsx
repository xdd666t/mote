import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  AlarmClock,
  BellRing,
  CalendarCheck2,
  Edit3,
  History,
  Loader2,
  Play,
  Plus,
  Save,
  ShieldAlert,
  Trash2,
} from "lucide-react";
import {
  DefaultAutoGuardSettings,
  type AIHubSettings,
  type AIPlatformId,
  type AccountGroup,
  type AntigravityAccountRecord,
  type AutoGuardSettings,
  type CodexAccountRecord,
  type WakeupHistoryEntry,
  type WakeupTask,
} from "@mote/domain";
import {
  MoteBadge,
  MoteButton,
  MoteConfirmDialog,
  MoteDialogFrame,
  MoteIconButton,
  MoteInput,
  MoteSwitch,
} from "@mote/core-design-system";
import type { SettingsUpdatePatch, WakeupTaskForm } from "../AIHubViewModel";
import { PlatformMetaMap, formatShortDateTime, maskIdentity } from "../platformMeta";

export interface AutomationPanelProps {
  readonly platform: AIPlatformId;
  readonly settings: AIHubSettings;
  readonly groups: readonly AccountGroup[];
  readonly codexAccounts: readonly CodexAccountRecord[];
  readonly antigravityAccounts: readonly AntigravityAccountRecord[];
  readonly wakeupTasks: readonly WakeupTask[];
  readonly privacyMode: boolean;
  readonly busyWakeupId: string | null;
  readonly onSaveSettings: (patch: SettingsUpdatePatch) => Promise<void>;
  readonly onUpsertWakeupTask: (form: WakeupTaskForm) => Promise<WakeupTask | null>;
  readonly onDeleteWakeupTask: (id: string) => Promise<boolean>;
  readonly onRunWakeupTaskNow: (id: string) => Promise<WakeupHistoryEntry | null>;
  readonly onListWakeupHistory: (platform: AIPlatformId) => Promise<readonly WakeupHistoryEntry[]>;
  readonly onOpenSettings: () => void;
}

export const AutomationPanel: React.FC<AutomationPanelProps> = ({
  platform,
  settings,
  groups,
  codexAccounts,
  antigravityAccounts,
  wakeupTasks,
  privacyMode,
  busyWakeupId,
  onSaveSettings,
  onUpsertWakeupTask,
  onDeleteWakeupTask,
  onRunWakeupTaskNow,
  onListWakeupHistory,
  onOpenSettings,
}) => {
  const initialGuard = settings.autoGuard ?? DefaultAutoGuardSettings;
  const [guard, setGuard] = useState<AutoGuardSettings>(initialGuard);
  const [savingGuard, setSavingGuard] = useState(false);
  const [savedIndicator, setSavedIndicator] = useState<"idle" | "saving" | "saved">("idle");
  const dirtyRef = useRef(false);
  const debounceTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const latestGuardRef = useRef<AutoGuardSettings>(initialGuard);

  const [history, setHistory] = useState<readonly WakeupHistoryEntry[]>([]);
  const [showHistory, setShowHistory] = useState(false);

  const [taskDialogOpen, setTaskDialogOpen] = useState(false);
  const [editingTaskId, setEditingTaskId] = useState<string | undefined>(undefined);
  const [taskName, setTaskName] = useState("");
  const [taskMode, setTaskMode] = useState<"schedule" | "on_reset">("schedule");
  const [taskTimes, setTaskTimes] = useState("08:00, 13:30");
  const [taskEnabled, setTaskEnabled] = useState(false);
  const [taskAccountIds, setTaskAccountIds] = useState<string[]>([]);
  const [savingTask, setSavingTask] = useState(false);

  const [pendingRiskAction, setPendingRiskAction] = useState<(() => Promise<void>) | null>(null);

  useEffect(() => {
    if (!dirtyRef.current && settings.autoGuard) {
      setGuard(settings.autoGuard);
      latestGuardRef.current = settings.autoGuard;
    }
  }, [settings.autoGuard]);

  useEffect(() => {
    return () => {
      if (debounceTimerRef.current) {
        clearTimeout(debounceTimerRef.current);
      }
    };
  }, []);

  const persistGuard = async (next: AutoGuardSettings) => {
    latestGuardRef.current = next;
    dirtyRef.current = true;
    setSavingGuard(true);
    setSavedIndicator("saving");
    try {
      await onSaveSettings({ autoGuard: next });
      dirtyRef.current = false;
      setSavedIndicator("saved");
    } finally {
      setSavingGuard(false);
    }
  };

  // 开关/范围变更立即持久化到 SQLite，防止切换页签或 SSE 推送冲掉配置
  const updateGuardImmediate = (updater: (prev: AutoGuardSettings) => AutoGuardSettings) => {
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    const next = updater(latestGuardRef.current);
    setGuard(next);
    void persistGuard(next);
  };

  // 数值阈值变更先更新草稿并 450ms 防抖自动落盘
  const updateGuardDebounced = (updater: (prev: AutoGuardSettings) => AutoGuardSettings) => {
    const next = updater(latestGuardRef.current);
    latestGuardRef.current = next;
    dirtyRef.current = true;
    setGuard(next);
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
    }
    debounceTimerRef.current = setTimeout(() => {
      debounceTimerRef.current = null;
      void persistGuard(latestGuardRef.current);
    }, 450);
  };

  const reloadHistory = async () => {
    if (platform === "workbuddy") return;
    setHistory(await onListWakeupHistory(platform));
  };

  useEffect(() => {
    if (showHistory) {
      void reloadHistory();
    }
  }, [showHistory, platform]);

  const meta = PlatformMetaMap[platform];
  const scopedGroups = useMemo(() => groups.filter((g) => g.platform === platform), [groups, platform]);
  const scopedTasks = useMemo(() => wakeupTasks.filter((t) => t.platform === platform), [wakeupTasks, platform]);

  const wakeupAccountOptions = useMemo(() => {
    if (platform === "codex") {
      return codexAccounts
        .filter((a) => a.authMode !== "apikey")
        .map((a) => ({ id: a.id, label: maskIdentity(a.displayName || a.email, privacyMode) }));
    }
    if (platform === "antigravity") {
      return antigravityAccounts.map((a) => ({
        id: a.id,
        label: maskIdentity(a.email || a.displayName || a.id, privacyMode),
      }));
    }
    return [];
  }, [platform, codexAccounts, antigravityAccounts, privacyMode]);

  const handleSaveGuard = async () => {
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    await persistGuard(latestGuardRef.current);
  };

  const runWithRiskConfirmation = (action: () => Promise<void>) => {
    if (settings.wakeupRiskAccepted) {
      void action();
      return;
    }
    setPendingRiskAction(() => action);
  };

  const openCreateTask = () => {
    setEditingTaskId(undefined);
    setTaskName(`${meta.label} 定时唤醒`);
    setTaskMode("schedule");
    setTaskTimes("08:00, 13:30");
    setTaskEnabled(false);
    setTaskAccountIds([]);
    setTaskDialogOpen(true);
  };

  const openEditTask = (t: WakeupTask) => {
    setEditingTaskId(t.id);
    setTaskName(t.name);
    setTaskMode(t.mode === "on_reset" ? "on_reset" : "schedule");
    setTaskTimes((t.times ?? []).join(", "));
    setTaskEnabled(t.enabled);
    setTaskAccountIds([...(t.accountIds ?? [])]);
    setTaskDialogOpen(true);
  };

  const submitTask = async () => {
    if (!taskName.trim()) return;
    const parsedTimes = taskTimes
      .split(/[,，\s]+/)
      .map((s) => s.trim())
      .filter((s) => /^\d{1,2}:\d{2}$/.test(s));

    const execute = async () => {
      setSavingTask(true);
      try {
        const saved = await onUpsertWakeupTask({
          id: editingTaskId,
          platform,
          name: taskName.trim(),
          enabled: taskEnabled,
          mode: taskMode,
          times: taskMode === "schedule" ? parsedTimes : [],
          accountIds: taskAccountIds,
        });
        if (saved) setTaskDialogOpen(false);
      } finally {
        setSavingTask(false);
      }
    };

    if (taskEnabled) {
      runWithRiskConfirmation(execute);
    } else {
      await execute();
    }
  };

  return (
    <div className="flex flex-col gap-3.5" data-testid={`automation-panel-${platform}`}>
      {/* 第一块：低额预警与自动切号守护 */}
      <section
        className="flex flex-col gap-3 rounded-[14px] p-4"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <BellRing size={15} style={{ color: meta.accent }} />
            <div>
              <h3 className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {meta.label} 低额预警与自动切号守护
              </h3>
              <p className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                每次配额刷新后自动评估当前生效账号余量，内置 10 分钟预警冷却与 3 分钟防抖切号保护。
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            {savedIndicator === "saved" && !savingGuard && (
              <span className="text-[11px] font-medium" style={{ color: "var(--mote-success)" }}>
                已自动保存
              </span>
            )}
            <MoteButton
              size="sm"
              variant="primary"
              disabled={savingGuard}
              data-testid="guard-save-btn"
              icon={savingGuard ? <Loader2 size={12} className="animate-spin" /> : <Save size={12} />}
              onClick={() => void handleSaveGuard()}
            >
              保存守护策略
            </MoteButton>
          </div>
        </div>

        {platform === "codex" && (
          <div className="grid gap-3 md:grid-cols-2">
            <SettingCard>
              <ToggleRow
                title="开启低额桌面预警通知"
                desc="默认关闭；开启后 5h 或 7d 窗口跌破阈值时弹出 Windows 系统通知"
                checked={guard.codex.alertEnabled}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, codex: { ...g.codex, alertEnabled: v } }))}
              />
              <ToggleRow
                title="低额时自动切换最优备用号"
                desc="默认关闭；开启后自动从候选池挑选余量最高且健康的 Codex 账号接管"
                checked={guard.codex.autoSwitchEnabled}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, codex: { ...g.codex, autoSwitchEnabled: v } }))}
              />
              <ToggleRow
                title="自动切号时安全重启 Codex"
                desc="先结束进程树再经 MSIX/EXE 重新拉起，防止旧会话异常"
                checked={guard.codex.restartOnAutoSwitch}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, codex: { ...g.codex, restartOnAutoSwitch: v } }))}
              />
            </SettingCard>

            <SettingCard>
              <NumberField
                label="5h 主窗口触发阈值 (%)"
                value={guard.codex.primaryThreshold}
                min={1}
                max={90}
                onChange={(v) => updateGuardDebounced((g) => ({ ...g, codex: { ...g.codex, primaryThreshold: v } }))}
              />
              <NumberField
                label="7d 周窗口触发阈值 (%)"
                value={guard.codex.secondaryThreshold}
                min={1}
                max={90}
                onChange={(v) => updateGuardDebounced((g) => ({ ...g, codex: { ...g.codex, secondaryThreshold: v } }))}
              />
              <ScopeSelector
                scopeMode={guard.codex.scopeMode}
                groupId={guard.codex.candidateGroupId ?? ""}
                groups={scopedGroups}
                onChange={(scopeMode, candidateGroupId) =>
                  updateGuardImmediate((g) => ({ ...g, codex: { ...g.codex, scopeMode, candidateGroupId } }))
                }
              />
            </SettingCard>
          </div>
        )}

        {platform === "antigravity" && (
          <div className="grid gap-3 md:grid-cols-2">
            <SettingCard>
              <ToggleRow
                title="开启低额桌面预警通知"
                desc="默认关闭；开启后监测 Claude / Gemini 模型族与 5h / Weekly 窗口"
                checked={guard.antigravity.alertEnabled}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, alertEnabled: v } }))}
              />
              <ToggleRow
                title="低额时自动切换最优备用号"
                desc="默认关闭；开启后自动写入 Desktop / IDE / CLI 三端并记录切前快照"
                checked={guard.antigravity.autoSwitchEnabled}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, autoSwitchEnabled: v } }))}
              />
              <ToggleRow
                title="监测 Claude 模型族"
                desc="默认关闭；低于下方阈值时触发预警或自动切换"
                checked={guard.antigravity.claudeEnabled}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, claudeEnabled: v } }))}
              />
              <ToggleRow
                title="监测 Gemini 模型族"
                desc="默认关闭；低于下方阈值时触发预警或自动切换"
                checked={guard.antigravity.geminiEnabled}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, geminiEnabled: v } }))}
              />
              <ToggleRow
                title="自动切号时重启 Antigravity"
                desc="关闭旧客户端进程并重新拉起以立即生效"
                checked={guard.antigravity.restartOnAutoSwitch}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, restartOnAutoSwitch: v } }))}
              />
            </SettingCard>

            <SettingCard>
              <div className="grid grid-cols-2 gap-2.5">
                <NumberField
                  label="Claude 阈值 (%)"
                  value={guard.antigravity.claudeThreshold}
                  min={1}
                  max={90}
                  onChange={(v) => updateGuardDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, claudeThreshold: v } }))}
                />
                <NumberField
                  label="Gemini 阈值 (%)"
                  value={guard.antigravity.geminiThreshold}
                  min={1}
                  max={90}
                  onChange={(v) => updateGuardDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, geminiThreshold: v } }))}
                />
                <NumberField
                  label="5h 窗口阈值 (%)"
                  value={guard.antigravity.fiveHourThreshold}
                  min={1}
                  max={90}
                  onChange={(v) => updateGuardDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, fiveHourThreshold: v } }))}
                />
                <NumberField
                  label="Weekly 阈值 (%)"
                  value={guard.antigravity.weeklyThreshold}
                  min={1}
                  max={90}
                  onChange={(v) => updateGuardDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, weeklyThreshold: v } }))}
                />
              </div>
              <ScopeSelector
                scopeMode={guard.antigravity.scopeMode}
                groupId={guard.antigravity.candidateGroupId ?? ""}
                groups={scopedGroups}
                onChange={(scopeMode, candidateGroupId) =>
                  updateGuardImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, scopeMode, candidateGroupId } }))
                }
              />
            </SettingCard>
          </div>
        )}

        {platform === "workbuddy" && (
          <div className="grid gap-3 md:grid-cols-2">
            <SettingCard>
              <ToggleRow
                title="开启 WorkBuddy 低积分与临期提醒"
                desc="默认关闭；开启后当剩余积分低于阈值或 24 小时内有积分过期时推送通知"
                checked={guard.workbuddy.alertEnabled}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, workbuddy: { ...g.workbuddy, alertEnabled: v } }))}
              />
              <ToggleRow
                title="24 小时临期积分预警"
                desc="及时提醒优先消耗即将过期的奖励包积分"
                checked={guard.workbuddy.expiring24hAlert}
                onChange={(v) => updateGuardImmediate((g) => ({ ...g, workbuddy: { ...g.workbuddy, expiring24hAlert: v } }))}
              />
            </SettingCard>

            <SettingCard>
              <NumberField
                label="低积分预警阈值（积分）"
                value={guard.workbuddy.minCreditsThreshold}
                min={0}
                max={10000}
                onChange={(v) => updateGuardDebounced((g) => ({ ...g, workbuddy: { ...g.workbuddy, minCreditsThreshold: v } }))}
              />
              <div className="flex items-center justify-between gap-2 pt-2 text-xs" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <span className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
                  <CalendarCheck2 size={13} />
                  错峰自动签到：{settings.workbuddyAutoCheckin.enabled ? `${settings.workbuddyAutoCheckin.startTime} - ${settings.workbuddyAutoCheckin.endTime}` : "未开启"}
                </span>
                <MoteButton size="sm" variant="secondary" onClick={onOpenSettings}>
                  配置签到窗口
                </MoteButton>
              </div>
            </SettingCard>
          </div>
        )}
      </section>

      {/* 第二块：定时 / 重置后唤醒任务（Codex / Antigravity） */}
      {platform !== "workbuddy" && (
        <section
          className="flex flex-col gap-3 rounded-[14px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <AlarmClock size={15} style={{ color: meta.accent }} />
              <div>
                <div className="flex items-center gap-2">
                  <h3 className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                    {meta.label} 定时与重置后唤醒任务
                  </h3>
                  {!settings.wakeupRiskAccepted && <MoteBadge tone="warning">首次启用需确认</MoteBadge>}
                </div>
                <p className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  按每日时间点或在配额重置点到达后自动执行轻量巡检与窗口预热，提前启动下一轮 5h 计费周期。
                </p>
              </div>
            </div>
            <div className="flex items-center gap-1.5">
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<History size={12} />}
                onClick={() => setShowHistory((v) => !v)}
              >
                {showHistory ? "收起记录" : "执行记录"}
              </MoteButton>
              <MoteButton
                size="sm"
                variant="primary"
                icon={<Plus size={12} />}
                data-testid="wakeup-create-btn"
                onClick={openCreateTask}
              >
                新建唤醒任务
              </MoteButton>
            </div>
          </div>

          {scopedTasks.length === 0 ? (
            <div
              className="rounded-[11px] px-4 py-6 text-center text-xs"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
            >
              暂无 {meta.label} 唤醒任务。点击右上角「新建唤醒任务」配置每日定时或重置后触发。
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {scopedTasks.map((t) => {
                const busy = busyWakeupId === t.id;
                return (
                  <div
                    key={t.id}
                    className="flex flex-wrap items-center justify-between gap-2 rounded-[11px] px-3 py-2.5 text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                          {t.name}
                        </span>
                        <MoteBadge tone={t.mode === "on_reset" ? "purple" : "accent"}>
                          {t.mode === "on_reset" ? "重置后触发" : `定时 ${(t.times ?? []).join(" / ") || "--"}`}
                        </MoteBadge>
                        <MoteBadge tone="neutral">
                          {t.accountIds && t.accountIds.length > 0 ? `${t.accountIds.length} 个账号` : "全部账号"}
                        </MoteBadge>
                        {t.lastStatus && (
                          <MoteBadge tone={t.lastStatus === "ok" ? "success" : t.lastStatus === "partial" ? "warning" : "danger"}>
                            {t.lastStatus === "ok" ? "上次成功" : t.lastStatus === "partial" ? "部分成功" : "上次失败"}
                          </MoteBadge>
                        )}
                      </div>
                      {t.lastSummary && (
                        <div className="mt-1 truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                          {formatShortDateTime(t.lastRunAt)} · {t.lastSummary}
                        </div>
                      )}
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5">
                      <MoteSwitch
                        checked={t.enabled}
                        ariaLabel={`启用 ${t.name}`}
                        onChange={(nextEnabled) => {
                          const exec = async () => {
                            await onUpsertWakeupTask({
                              id: t.id,
                              platform: t.platform,
                              name: t.name,
                              enabled: nextEnabled,
                              mode: t.mode,
                              times: t.times,
                              accountIds: t.accountIds,
                              model: t.model,
                            });
                          };
                          if (nextEnabled) runWithRiskConfirmation(exec);
                          else void exec();
                        }}
                      />
                      <MoteButton
                        size="sm"
                        variant="secondary"
                        disabled={busy}
                        icon={busy ? <Loader2 size={11} className="animate-spin" /> : <Play size={11} />}
                        onClick={() =>
                          void onRunWakeupTaskNow(t.id).then(() => {
                            if (showHistory) void reloadHistory();
                          })
                        }
                      >
                        立即执行
                      </MoteButton>
                      <MoteIconButton size="sm" title="编辑任务" aria-label="编辑任务" onClick={() => openEditTask(t)}>
                        <Edit3 size={12} />
                      </MoteIconButton>
                      <MoteIconButton
                        size="sm"
                        variant="danger"
                        title="删除任务"
                        aria-label="删除任务"
                        disabled={busy}
                        onClick={() => void onDeleteWakeupTask(t.id)}
                      >
                        <Trash2 size={12} />
                      </MoteIconButton>
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          {showHistory && (
            <div className="flex flex-col gap-1.5 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
              <div className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
                最近唤醒历史 ({history.length}/50)
              </div>
              {history.length === 0 ? (
                <div className="py-4 text-center text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  暂无执行记录
                </div>
              ) : (
                <div className="flex max-h-[200px] flex-col gap-1 overflow-y-auto pr-1">
                  {history.map((h) => (
                    <div
                      key={h.id}
                      className="flex items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 text-[11px]"
                      style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                    >
                      <div className="min-w-0 truncate">
                        <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                          {h.taskName}
                        </span>
                        <span className="ml-2" style={{ color: "var(--mote-text-secondary)" }}>
                          {h.summary}
                        </span>
                      </div>
                      <span className="shrink-0 font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                        {formatShortDateTime(h.executedAt)} ({h.durationMs}ms)
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </section>
      )}

      {/* 新建 / 编辑唤醒任务弹窗 */}
      <MoteDialogFrame
        open={taskDialogOpen}
        onClose={() => setTaskDialogOpen(false)}
        title={editingTaskId ? "编辑唤醒任务" : "新建唤醒任务"}
        subtitle="按计划时间或窗口重置到达后触发后台轻量配额探针"
        size="sm"
        fixedHeight="450px"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => setTaskDialogOpen(false)}>
              取消
            </MoteButton>
            <MoteButton variant="primary" disabled={savingTask || !taskName.trim()} onClick={() => void submitTask()}>
              {savingTask ? "保存中..." : "保存任务"}
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-3 text-xs">
          <label className="flex flex-col gap-1">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>任务名称</span>
            <MoteInput value={taskName} onChange={(e) => setTaskName(e.target.value)} placeholder="如：早间 08:00 预热" />
          </label>

          <div className="flex flex-col gap-1">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>触发模式</span>
            <div className="flex items-center gap-2">
              {(
                [
                  { id: "schedule", label: "每日定时 (HH:MM)" },
                  { id: "on_reset", label: "窗口重置后自动触发" },
                ] as const
              ).map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setTaskMode(opt.id)}
                  className="h-8 flex-1 rounded-[8px] text-xs font-medium cursor-pointer"
                  style={{
                    backgroundColor: taskMode === opt.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    color: taskMode === opt.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    border: taskMode === opt.id ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          {taskMode === "schedule" && (
            <label className="flex flex-col gap-1">
              <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                触发时间点（逗号分隔 24 小时制 HH:MM）
              </span>
              <MoteInput value={taskTimes} onChange={(e) => setTaskTimes(e.target.value)} placeholder="07:30, 13:00, 18:30" />
            </label>
          )}

          <div className="flex flex-col gap-1">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              作用账号（留空表示该平台全部可用账号）
            </span>
            <div
              className="flex max-h-[120px] flex-col gap-1 overflow-y-auto rounded-[9px] p-2"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              {wakeupAccountOptions.length === 0 ? (
                <span style={{ color: "var(--mote-text-tertiary)" }}>暂无可选账号</span>
              ) : (
                wakeupAccountOptions.map((o) => {
                  const checked = taskAccountIds.includes(o.id);
                  return (
                    <label key={o.id} className="flex cursor-pointer items-center gap-2 py-0.5">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() =>
                          setTaskAccountIds((prev) =>
                            checked ? prev.filter((id) => id !== o.id) : [...prev, o.id],
                          )
                        }
                        className="h-3.5 w-3.5 accent-[var(--mote-accent)]"
                      />
                      <span className="truncate">{o.label}</span>
                    </label>
                  );
                })
              )}
            </div>
          </div>

          <div className="flex items-center justify-between pt-1">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>保存后立即启用</span>
            <MoteSwitch checked={taskEnabled} onChange={setTaskEnabled} ariaLabel="保存后立即启用" />
          </div>
        </div>
      </MoteDialogFrame>

      {/* 首次启用定时唤醒风险确认弹窗 */}
      <MoteConfirmDialog
        open={Boolean(pendingRiskAction)}
        title="启用后台唤醒任务说明"
        description="定时或重置后唤醒功能会在后台自动向平台配额接口发起轻量轮询与状态刷新。请合理控制触发频率，避免高频请求触发上游风控。确认启用后本次选择将被记住。"
        confirmLabel="已知晓风险并启用"
        onCancel={() => setPendingRiskAction(null)}
        onConfirm={() => {
          const act = pendingRiskAction;
          setPendingRiskAction(null);
          if (act) {
            void onSaveSettings({ wakeupRiskAccepted: true }).then(() => act());
          }
        }}
      />
    </div>
  );
};

const SettingCard: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => (
  <div
    className="flex flex-col gap-2.5 rounded-[11px] p-3"
    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
  >
    {children}
  </div>
);

const ToggleRow: React.FC<{
  readonly title: string;
  readonly desc: string;
  readonly checked: boolean;
  readonly onChange: (v: boolean) => void;
}> = ({ title, desc, checked, onChange }) => (
  <div className="flex items-center justify-between gap-3">
    <div className="min-w-0">
      <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
        {title}
      </div>
      <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {desc}
      </div>
    </div>
    <MoteSwitch checked={checked} onChange={onChange} ariaLabel={title} />
  </div>
);

const NumberField: React.FC<{
  readonly label: string;
  readonly value: number;
  readonly min: number;
  readonly max: number;
  readonly onChange: (v: number) => void;
}> = ({ label, value, min, max, onChange }) => (
  <label className="flex flex-col gap-1 text-xs">
    <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      {label}
    </span>
    <MoteInput
      type="number"
      min={min}
      max={max}
      value={String(value)}
      onChange={(e) => {
        const parsed = Number(e.target.value);
        if (Number.isFinite(parsed)) {
          onChange(Math.max(min, Math.min(max, parsed)));
        }
      }}
    />
  </label>
);

const ScopeSelector: React.FC<{
  readonly scopeMode: "all" | "group" | "selected";
  readonly groupId: string;
  readonly groups: readonly AccountGroup[];
  readonly onChange: (mode: "all" | "group", groupId: string) => void;
}> = ({ scopeMode, groupId, groups, onChange }) => (
  <div className="flex flex-col gap-1.5 text-xs">
    <span className="inline-flex items-center gap-1 font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      <ShieldAlert size={12} />
      自动切换候选范围
    </span>
    <div className="flex items-center gap-1.5">
      <select
        value={scopeMode === "group" ? "group" : "all"}
        onChange={(e) => onChange(e.target.value === "group" ? "group" : "all", groupId)}
        className="h-8 flex-1 rounded-[8px] px-2 text-xs outline-none"
        style={{
          backgroundColor: "var(--mote-surface)",
          color: "var(--mote-text-primary)",
          border: "1px solid var(--mote-border)",
        }}
      >
        <option value="all">全部可用健康账号</option>
        <option value="group" disabled={groups.length === 0}>
          仅限指定分组
        </option>
      </select>
      {scopeMode === "group" && groups.length > 0 && (
        <select
          value={groupId}
          onChange={(e) => onChange("group", e.target.value)}
          className="h-8 flex-1 rounded-[8px] px-2 text-xs outline-none"
          style={{
            backgroundColor: "var(--mote-surface)",
            color: "var(--mote-text-primary)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <option value="">选择分组...</option>
          {groups.map((g) => (
            <option key={g.id} value={g.id}>
              {g.name}
            </option>
          ))}
        </select>
      )}
    </div>
  </div>
);
