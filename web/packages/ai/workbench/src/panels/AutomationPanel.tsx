import React, { useEffect, useState } from "react";
import { CalendarCheck2, Play, Plus, Trash2 } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteInput, MoteSelect, MoteSwitch, showMoteToast } from "@mote/core-design-system";
import type {
  CheckinLogRecord,
  PercentAutoSwitchConfig,
  PlatformSnapshot,
  WakeupTask,
} from "@mote/ai-sdk";

export interface AutomationPanelProps {
  readonly snapshot: PlatformSnapshot;
  readonly customAutoGuardSection?: React.ReactNode;
  readonly onSavePlatformSettings: (next: Record<string, unknown>) => Promise<void>;
  readonly onRunCheckinAll?: () => Promise<void>;
  readonly onReload: () => Promise<void>;
}

const DEFAULT_AUTO_SWITCH: PercentAutoSwitchConfig = {
  alertEnabled: false,
  autoSwitchEnabled: false,
  threshold: 15,
  scopeMode: "all",
  restartOnAutoSwitch: true,
};

export const AutomationPanel: React.FC<AutomationPanelProps> = ({
  snapshot,
  customAutoGuardSection,
  onSavePlatformSettings,
  onRunCheckinAll,
  onReload,
}) => {
  const env = useAppEnvironment();
  const { descriptor } = snapshot;
  const rawSettings = (snapshot.platformSettings ?? {}) as Record<string, unknown>;
  const [autoSwitch, setAutoSwitch] = useState<PercentAutoSwitchConfig>(
    (rawSettings.autoSwitch as PercentAutoSwitchConfig | undefined) ?? DEFAULT_AUTO_SWITCH,
  );
  const [saving, setSaving] = useState(false);
  const [checkinLogs, setCheckinLogs] = useState<readonly CheckinLogRecord[]>([]);
  const [newTaskName, setNewTaskName] = useState("");
  const [newTaskTime, setNewTaskTime] = useState("09:00");

  useEffect(() => {
    const cur = (snapshot.platformSettings as Record<string, unknown> | undefined)?.autoSwitch as
      | PercentAutoSwitchConfig
      | undefined;
    if (cur) setAutoSwitch(cur);
  }, [snapshot.platformSettings]);

  useEffect(() => {
    if (!descriptor.supportsCheckin) return;
    void env.backend
      .call("ai.listCheckinLogs", { platform: descriptor.id })
      .then((res) => setCheckinLogs((res as unknown as CheckinLogRecord[]) ?? []))
      .catch(() => {});
  }, [descriptor.id, descriptor.supportsCheckin, env.backend, snapshot.revision]);

  const handleSaveAutoSwitch = async () => {
    setSaving(true);
    try {
      await onSavePlatformSettings({ ...rawSettings, autoSwitch });
      showMoteToast("自动切号守护配置已保存");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  const handleCreateWakeup = async () => {
    if (!newTaskName.trim()) return;
    try {
      await env.backend.call("ai.upsertWakeupTask", {
        platform: descriptor.id,
        name: newTaskName.trim(),
        enabled: true,
        mode: "schedule",
        times: [newTaskTime || "09:00"],
      });
      setNewTaskName("");
      await onReload();
      showMoteToast("定时唤醒任务已创建");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "创建唤醒任务失败");
    }
  };

  const handleDeleteWakeup = async (task: WakeupTask) => {
    try {
      await env.backend.call("ai.deleteWakeupTask", { platform: descriptor.id, id: task.id });
      await onReload();
      showMoteToast("已删除唤醒任务");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除失败");
    }
  };

  return (
    <div className="flex flex-col gap-4" data-testid="ai-automation-panel">
      {/* 1. 低额自动切号守护（平台可经 renderAutoGuardSection 完全自定义，默认使用通用百分比守护） */}
      {customAutoGuardSection ? (
        customAutoGuardSection
      ) : (
        <section
          className="flex flex-col gap-3 rounded-[14px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold">低额告警与自动切号守护</h3>
              <p className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                当当前活跃 {descriptor.displayName} 账号剩余配额低于阈值时自动提醒或切换至最高分候选账号。
              </p>
            </div>
            <MoteButton size="sm" variant="primary" disabled={saving} onClick={() => void handleSaveAutoSwitch()}>
              {saving ? "保存中..." : "保存策略"}
            </MoteButton>
          </div>

          <div className="grid grid-cols-1 gap-3 text-xs sm:grid-cols-2">
            <label className="flex items-center justify-between rounded-[10px] px-3 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <span>启用低额提醒</span>
              <MoteSwitch checked={autoSwitch.alertEnabled} onChange={(v) => setAutoSwitch((s) => ({ ...s, alertEnabled: v }))} ariaLabel="启用低额提醒" />
            </label>
            <label className="flex items-center justify-between rounded-[10px] px-3 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <span>启用自动切换接棒账号</span>
              <MoteSwitch checked={autoSwitch.autoSwitchEnabled} onChange={(v) => setAutoSwitch((s) => ({ ...s, autoSwitchEnabled: v }))} ariaLabel="启用自动切换接棒账号" />
            </label>
            <div className="flex items-center justify-between gap-3 rounded-[10px] px-3 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <span>触发阈值 (%)</span>
              <div className="w-24">
                <MoteInput
                  type="number"
                  min={1}
                  max={95}
                  value={autoSwitch.threshold}
                  onChange={(e) => setAutoSwitch((s) => ({ ...s, threshold: Number(e.target.value) || 15 }))}
                />
              </div>
            </div>
            <div className="flex items-center justify-between gap-3 rounded-[10px] px-3 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <span>候选账号范围</span>
              <div className="w-36">
                <MoteSelect
                  value={autoSwitch.scopeMode}
                  options={[
                    { value: "all", label: "全部可用账号" },
                    { value: "group", label: "指定分组" },
                  ]}
                  onValueChange={(v) => setAutoSwitch((s) => ({ ...s, scopeMode: v as "all" | "group" }))}
                />
              </div>
            </div>
          </div>
        </section>
      )}

      {/* 2. 每日签到日志（仅当 supportsCheckin 为 true 时展示） */}
      {descriptor.supportsCheckin && (
        <section
          className="flex flex-col gap-3 rounded-[14px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold">每日签到与记录</h3>
              <p className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                今日已签 {snapshot.summary.checkedIn ?? 0} / {snapshot.summary.checkinCapable ?? 0} 个可签到账号。
              </p>
            </div>
            {onRunCheckinAll && (
              <MoteButton size="sm" variant="secondary" icon={<CalendarCheck2 size={13} />} onClick={() => void onRunCheckinAll()}>
                立即批量签到
              </MoteButton>
            )}
          </div>
          {checkinLogs.length === 0 ? (
            <div className="py-4 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              暂无签到执行日志
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {checkinLogs.slice(0, 8).map((log) => (
                <div
                  key={log.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                >
                  <span className="font-mono text-[11px]">{new Date(log.createdAt).toLocaleString()}</span>
                  <div className="flex items-center gap-1.5">
                    <MoteBadge tone="success">成功 {log.successCount}</MoteBadge>
                    <MoteBadge tone="neutral">已签 {log.alreadyCheckedCount}</MoteBadge>
                    {log.failedCount > 0 && <MoteBadge tone="danger">失败 {log.failedCount}</MoteBadge>}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {/* 3. 定时唤醒任务 */}
      {descriptor.supportsWakeup && (
        <section
          className="flex flex-col gap-3 rounded-[14px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <h3 className="text-sm font-semibold">定时唤醒任务 ({snapshot.wakeupTasks.length})</h3>
          <div className="flex flex-wrap items-center gap-2">
            <div className="min-w-[180px] flex-1">
              <MoteInput value={newTaskName} onChange={(e) => setNewTaskName(e.target.value)} placeholder="任务名称，如 每日早间预热" />
            </div>
            <div className="w-28">
              <MoteInput value={newTaskTime} onChange={(e) => setNewTaskTime(e.target.value)} placeholder="09:00" />
            </div>
            <MoteButton size="sm" variant="secondary" icon={<Plus size={12} />} onClick={() => void handleCreateWakeup()}>
              添加任务
            </MoteButton>
          </div>
          {snapshot.wakeupTasks.map((t) => (
            <div
              key={t.id}
              className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
              style={{ backgroundColor: "var(--mote-surface-subtle)" }}
            >
              <div>
                <div className="font-medium">{t.name}</div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {(t.times ?? []).join(", ") || t.mode} {t.lastSummary ? `· ${t.lastSummary}` : ""}
                </div>
              </div>
              <div className="flex items-center gap-1">
                <MoteButton
                  size="sm"
                  variant="ghost"
                  icon={<Play size={12} />}
                  onClick={() => void env.backend.call("ai.runWakeupTaskNow", { id: t.id }).then(() => showMoteToast("唤醒已执行"))}
                />
                <MoteButton size="sm" variant="ghost" icon={<Trash2 size={12} />} onClick={() => void handleDeleteWakeup(t)} />
              </div>
            </div>
          ))}
        </section>
      )}
    </div>
  );
};
