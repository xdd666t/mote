import React, { useEffect, useMemo, useState } from "react";
import {
  Edit3,
  Eraser,
  Globe,
  MoreHorizontal,
  Play,
  Plus,
  RotateCcw,
  Terminal,
  Trash2,
  UserPlus,
  X,
} from "lucide-react";
import { useTraceState } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteDropdownMenu,
  MoteDropdownMenuContent,
  MoteDropdownMenuItem,
  MoteDropdownMenuSeparator,
  MoteDropdownMenuTrigger,
  MoteInput,
  MoteSwitch,
  MoteToolbar,
} from "@mote/core-design-system";
import { AccountEditorDialog } from "../dialogs/AccountEditorDialog";
import { CurlImportDialog } from "../dialogs/CurlImportDialog";
import { TaskEditorDialog } from "../dialogs/TaskEditorDialog";
import { FreebiesTraceKeys } from "../generated/traceKeys";
import { FreebiesStoreContext } from "../store/freebiesStore";
import {
  formatShortTime,
  statusMeta,
  type AccountView,
  type CheckinTask,
  type OfferItem,
} from "../types";

export interface TasksStudioProps {
  readonly initialOffer: OfferItem | null;
  readonly onConsumeInitialOffer: () => void;
}

export const TasksStudio: React.FC<TasksStudioProps> = ({
  initialOffer,
  onConsumeInitialOffer,
}) => {
  const snapshot = FreebiesStoreContext.useSelector((s) => s.snapshot);
  const runningBatch = FreebiesStoreContext.useSelector((s) => s.runningBatch);
  const busyAccountIds = FreebiesStoreContext.useSelector((s) => s.busyAccountIds);
  const upsertTask = FreebiesStoreContext.useSelector((s) => s.upsertTask);
  const deleteTask = FreebiesStoreContext.useSelector((s) => s.deleteTask);
  const runTaskCheckin = FreebiesStoreContext.useSelector((s) => s.runTaskCheckin);
  const runAccountCheckin = FreebiesStoreContext.useSelector((s) => s.runAccountCheckin);
  const deleteAccount = FreebiesStoreContext.useSelector((s) => s.deleteAccount);
  const resetAccountCircuit = FreebiesStoreContext.useSelector((s) => s.resetAccountCircuit);
  const clearAccountSessionData = FreebiesStoreContext.useSelector((s) => s.clearAccountSessionData);

  const [query, setQuery] = useTraceState<string>(FreebiesTraceKeys.freebiesTasksQuery, (v) => v);
  const [taskDialogOpen, setTaskDialogOpen] = useState(false);
  const [editingTask, setEditingTask] = useState<CheckinTask | null>(null);
  const [seedOffer, setSeedOffer] = useState<OfferItem | null>(null);
  const [curlDialogOpen, setCurlDialogOpen] = useState(false);
  const [accountDialogState, setAccountDialogState] = useState<{
    task: CheckinTask;
    account: AccountView | null;
    autoOpenCapture?: boolean;
  } | null>(null);

  useEffect(() => {
    if (!initialOffer) return;
    setEditingTask(null);
    setSeedOffer(initialOffer);
    setTaskDialogOpen(true);
    onConsumeInitialOffer();
  }, [initialOffer, onConsumeInitialOffer]);

  const proxyNameMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const p of snapshot?.proxies ?? []) m.set(p.id, p.name);
    return m;
  }, [snapshot?.proxies]);

  const accountsByTask = useMemo(() => {
    const m = new Map<string, AccountView[]>();
    for (const a of snapshot?.accounts ?? []) {
      const list = m.get(a.taskId) ?? [];
      list.push(a);
      m.set(a.taskId, list);
    }
    return m;
  }, [snapshot?.accounts]);

  const filteredTasks = useMemo(() => {
    const q = query.trim().toLowerCase();
    const all = snapshot?.tasks ?? [];
    if (!q) return all;
    return all.filter((t) => {
      const accText = (accountsByTask.get(t.id) ?? []).map((a) => `${a.label} ${a.identity ?? ""}`).join(" ");
      return `${t.name} ${t.siteUrl} ${t.mode} ${accText}`.toLowerCase().includes(q);
    });
  }, [snapshot?.tasks, accountsByTask, query]);

  return (
    <div className="flex flex-col gap-3.5 p-4" data-testid="freebies-tasks-studio">
      <MoteToolbar>
        <div className="relative min-w-[200px] max-w-[340px] flex-1">
          <MoteInput
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索签到任务、域名或账号备注..."
            className="h-8 pr-7 text-xs"
          />
          {query && (
            <button
              type="button"
              onClick={() => setQuery("")}
              className="absolute right-2 top-1/2 -translate-y-1/2 cursor-pointer"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <X size={13} />
            </button>
          )}
        </div>
        <div className="flex items-center gap-1.5">
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<Terminal size={13} />}
            onClick={() => setCurlDialogOpen(true)}
          >
            粘贴 cURL 导入
          </MoteButton>
          <MoteButton
            size="sm"
            variant="primary"
            icon={<Plus size={13} />}
            onClick={() => {
              setEditingTask(null);
              setSeedOffer(null);
              setTaskDialogOpen(true);
            }}
          >
            新建签到任务
          </MoteButton>
        </div>
      </MoteToolbar>

      {filteredTasks.length === 0 ? (
        <MoteCard className="flex flex-col items-center justify-center gap-3 py-14 text-center">
          <div className="text-sm font-medium">暂无自动化签到任务</div>
          <p className="max-w-lg text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            支持两种安全模式：纯 Go HTTP 协议签到（可直接粘贴浏览器 cURL 或套用 NewAPI/OneAPI 模板）与独立隔离 WebView2 登录巡检（每号独立分区防串号，遇人机验证暂停交人工）。
          </p>
          <div className="flex items-center gap-2">
            <MoteButton size="sm" variant="secondary" icon={<Terminal size={13} />} onClick={() => setCurlDialogOpen(true)}>
              粘贴 cURL 一键导入
            </MoteButton>
            <MoteButton
              size="sm"
              variant="primary"
              icon={<Plus size={13} />}
              onClick={() => {
                setEditingTask(null);
                setSeedOffer(null);
                setTaskDialogOpen(true);
              }}
            >
              从内置模板创建
            </MoteButton>
          </div>
        </MoteCard>
      ) : (
        <div className="flex flex-col gap-3">
          {filteredTasks.map((task) => {
            const accs = accountsByTask.get(task.id) ?? [];
            return (
              <MoteCard key={task.id} className="p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-[14px] font-semibold">{task.name}</span>
                      <MoteBadge tone={task.mode === "webview" ? "purple" : "accent"}>
                        {task.mode === "webview" ? "隔离 WebView2 巡检" : "纯 Go HTTP 协议"}
                      </MoteBadge>
                      <MoteBadge tone="neutral">
                        每日 {String(task.resetHour).padStart(2, "0")}:00 重置
                      </MoteBadge>
                      <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {accs.length} 个账号
                      </span>
                    </div>
                    {task.siteUrl && (
                      <div className="mt-0.5 truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {task.siteUrl}
                      </div>
                    )}
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5">
                    <MoteSwitch
                      checked={task.enabled}
                      ariaLabel={`启用任务 ${task.name}`}
                      onChange={(enabled) => void upsertTask({ ...task, enabled })}
                    />
                    <MoteButton
                      size="sm"
                      variant="soft"
                      disabled={runningBatch || accs.length === 0}
                      icon={<Play size={12} />}
                      onClick={() => void runTaskCheckin(task.id)}
                    >
                      全跑
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<UserPlus size={12} />}
                      onClick={() => setAccountDialogState({ task, account: null })}
                    >
                      加账号
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      className="px-2"
                      onClick={() => {
                        setEditingTask(task);
                        setSeedOffer(null);
                        setTaskDialogOpen(true);
                      }}
                    >
                      <Edit3 size={13} />
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      className="px-2"
                      style={{ color: "var(--mote-danger)" }}
                      onClick={() => void deleteTask(task.id)}
                    >
                      <Trash2 size={13} />
                    </MoteButton>
                  </div>
                </div>

                {accs.length === 0 ? (
                  <div
                    className="mt-3 rounded-[10px] py-4 text-center text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
                  >
                    暂未添加账号，点击右上角「加账号」即可配置独立加密凭据或使用隔离 WebView2 一键登录捕获
                  </div>
                ) : (
                  <div className="mt-3 flex flex-col gap-2">
                    {accs.map((acc) => {
                      const sm = statusMeta(acc.status);
                      const busy = Boolean(busyAccountIds[acc.id]);
                      const proxyLabel =
                        acc.proxyId === "direct"
                          ? "直连"
                          : acc.proxyId
                            ? proxyNameMap.get(acc.proxyId) || "指定代理"
                            : "系统代理";
                      return (
                        <div
                          key={acc.id}
                          className="flex flex-wrap items-center justify-between gap-2 rounded-[11px] px-3 py-2.5 text-xs"
                          style={{
                            backgroundColor: "var(--mote-surface-subtle)",
                            border: "1px solid var(--mote-border)",
                          }}
                        >
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="font-semibold">{acc.label}</span>
                              {acc.identity && (
                                <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                                  ({acc.identity})
                                </span>
                              )}
                              <MoteBadge tone={sm.tone} dot>
                                {sm.label}
                              </MoteBadge>
                              {acc.streakDays > 0 && <MoteBadge tone="neutral">连签 {acc.streakDays} 天</MoteBadge>}
                              {acc.lastRewardText && <MoteBadge tone="accent">{acc.lastRewardText}</MoteBadge>}
                              {acc.lastBalanceText && (
                                <span className="font-mono text-[11px] font-medium" style={{ color: "var(--mote-success)" }}>
                                  余额 {acc.lastBalanceText}
                                </span>
                              )}
                            </div>
                            <div className="mt-1 flex flex-wrap items-center gap-2.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                              <span>{acc.credentialSummary}</span>
                              <span>· 代理：{proxyLabel}</span>
                              <span>· 下次错峰：{formatShortTime(acc.nextRunAt)}</span>
                              {acc.lastMessage && (
                                <span className="max-w-[320px] truncate">· {acc.lastMessage}</span>
                              )}
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-1.5">
                            <MoteButton
                              size="sm"
                              variant="secondary"
                              disabled={busy}
                              icon={<Globe size={12} />}
                              onClick={() =>
                                setAccountDialogState({ task, account: acc, autoOpenCapture: true })
                              }
                            >
                              隔离登录捕获
                            </MoteButton>
                            <MoteButton
                              size="sm"
                              variant="soft"
                              disabled={busy}
                              icon={<Play size={12} />}
                              onClick={() => void runAccountCheckin(acc.id)}
                            >
                              {busy ? "执行中" : "测试"}
                            </MoteButton>
                            <MoteDropdownMenu>
                              <MoteDropdownMenuTrigger asChild>
                                <MoteButton size="sm" variant="ghost" className="px-1.5" aria-label="账号更多操作">
                                  <MoreHorizontal size={14} />
                                </MoteButton>
                              </MoteDropdownMenuTrigger>
                              <MoteDropdownMenuContent align="end">
                                <MoteDropdownMenuItem
                                  onSelect={() => setAccountDialogState({ task, account: acc })}
                                >
                                  <span className="inline-flex items-center gap-1.5">
                                    <Edit3 size={12} /> 编辑凭据与代理
                                  </span>
                                </MoteDropdownMenuItem>
                                {acc.circuitOpen && (
                                  <MoteDropdownMenuItem onSelect={() => void resetAccountCircuit(acc.id)}>
                                    <span className="inline-flex items-center gap-1.5">
                                      <RotateCcw size={12} /> 重置熔断状态
                                    </span>
                                  </MoteDropdownMenuItem>
                                )}
                                <MoteDropdownMenuItem onSelect={() => void clearAccountSessionData(acc.id)}>
                                  <span className="inline-flex items-center gap-1.5">
                                    <Eraser size={12} /> 清理隔离 WebView2 缓存
                                  </span>
                                </MoteDropdownMenuItem>
                                <MoteDropdownMenuSeparator />
                                <MoteDropdownMenuItem
                                  danger
                                  onSelect={() => void deleteAccount(acc.id, true)}
                                >
                                  <span className="inline-flex items-center gap-1.5">
                                    <Trash2 size={12} /> 删除账号并清空缓存
                                  </span>
                                </MoteDropdownMenuItem>
                              </MoteDropdownMenuContent>
                            </MoteDropdownMenu>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </MoteCard>
            );
          })}
        </div>
      )}

      <TaskEditorDialog
        open={taskDialogOpen}
        editingTask={editingTask}
        seedOffer={seedOffer}
        onClose={() => setTaskDialogOpen(false)}
      />

      <CurlImportDialog
        open={curlDialogOpen}
        onClose={() => setCurlDialogOpen(false)}
      />

      {accountDialogState && (
        <AccountEditorDialog
          open
          task={accountDialogState.task}
          editingAccount={accountDialogState.account}
          autoOpenCapture={accountDialogState.autoOpenCapture}
          onClose={() => setAccountDialogState(null)}
        />
      )}
    </div>
  );
};
