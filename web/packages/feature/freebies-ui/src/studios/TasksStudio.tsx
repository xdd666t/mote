import React, { useEffect, useMemo, useState } from "react";
import {
  CheckCircle2,
  Edit3,
  Eraser,
  Globe,
  Loader2,
  MoreHorizontal,
  Play,
  RotateCcw,
  SlidersHorizontal,
  Sparkles,
  Trash2,
  UserPlus,
} from "lucide-react";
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
import { LoginAssistBanner } from "../components/LoginAssistBanner";
import { AccountEditorDialog } from "../dialogs/AccountEditorDialog";
import { TaskEditorDialog } from "../dialogs/TaskEditorDialog";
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

const CAT_LABEL: Record<string, string> = {
  daily: "每日自动",
  weekly: "每周自动",
  monthly: "每月自动",
};

export const TasksStudio: React.FC<TasksStudioProps> = ({
  initialOffer,
  onConsumeInitialOffer,
}) => {
  const snapshot = FreebiesStoreContext.useSelector((s) => s.snapshot);
  const runningBatch = FreebiesStoreContext.useSelector((s) => s.runningBatch);
  const settingUpSite = FreebiesStoreContext.useSelector((s) => s.settingUpSite);
  const busyAccountIds = FreebiesStoreContext.useSelector((s) => s.busyAccountIds);
  const upsertTask = FreebiesStoreContext.useSelector((s) => s.upsertTask);
  const deleteTask = FreebiesStoreContext.useSelector((s) => s.deleteTask);
  const smartSetupSite = FreebiesStoreContext.useSelector((s) => s.smartSetupSite);
  const quickAddAccount = FreebiesStoreContext.useSelector((s) => s.quickAddAccount);
  const startAccountLoginAssist = FreebiesStoreContext.useSelector((s) => s.startAccountLoginAssist);
  const openLoginCapture = FreebiesStoreContext.useSelector((s) => s.openLoginCapture);
  const confirmHumanAction = FreebiesStoreContext.useSelector((s) => s.confirmHumanAction);
  const runTaskCheckin = FreebiesStoreContext.useSelector((s) => s.runTaskCheckin);
  const runAccountCheckin = FreebiesStoreContext.useSelector((s) => s.runAccountCheckin);
  const deleteAccount = FreebiesStoreContext.useSelector((s) => s.deleteAccount);
  const resetAccountCircuit = FreebiesStoreContext.useSelector((s) => s.resetAccountCircuit);
  const clearAccountSessionData = FreebiesStoreContext.useSelector((s) => s.clearAccountSessionData);

  const [quickInput, setQuickInput] = useState("");
  const [showRecommended, setShowRecommended] = useState(false);
  const [taskDialogOpen, setTaskDialogOpen] = useState(false);
  const [editingTask, setEditingTask] = useState<CheckinTask | null>(null);
  const [accountDialogState, setAccountDialogState] = useState<{
    task: CheckinTask;
    account: AccountView | null;
    autoOpenCapture?: boolean;
  } | null>(null);

  // 从「全网羊毛雷达」点「一键托管」进来时，直接自动探测并托管，绝不弹多字段表单
  useEffect(() => {
    if (!initialOffer) return;
    onConsumeInitialOffer();
    void smartSetupSite({ offerId: initialOffer.id, input: initialOffer.claimUrl });
  }, [initialOffer, onConsumeInitialOffer, smartSetupSite]);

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

  const tasks = snapshot?.tasks ?? [];
  const recommendedSites = useMemo(
    () => (snapshot?.recommendedSites ?? []).filter((s) => !s.configured),
    [snapshot?.recommendedSites],
  );

  const handleQuickSubmit = async () => {
    const val = quickInput.trim();
    if (!val || settingUpSite) return;
    const res = await smartSetupSite({ input: val });
    if (res) {
      setQuickInput("");
    }
  };

  return (
    <div className="flex flex-col gap-3.5 p-4" data-testid="freebies-tasks-studio">
      {/* 零表单一行极速托管栏 */}
      <MoteToolbar>
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <MoteInput
            data-testid="freebies-quick-setup-input"
            value={quickInput}
            onChange={(e) => setQuickInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void handleQuickSubmit();
              }
            }}
            placeholder="粘贴签到网址（公益站、魔搭等）或 cURL，回车自动识别并托管..."
            className="h-8 flex-1 text-xs"
          />
          <MoteButton
            data-testid="freebies-quick-setup-submit"
            size="sm"
            variant="primary"
            disabled={settingUpSite || !quickInput.trim()}
            icon={
              settingUpSite ? (
                <Loader2 size={13} className="animate-spin" />
              ) : (
                <Sparkles size={13} />
              )
            }
            onClick={() => void handleQuickSubmit()}
          >
            {settingUpSite ? "自动识别中..." : "一键托管"}
          </MoteButton>
        </div>

        <MoteDropdownMenu>
          <MoteDropdownMenuTrigger asChild>
            <MoteButton size="sm" variant="secondary" aria-label="更多操作">
              <MoreHorizontal size={14} />
            </MoteButton>
          </MoteDropdownMenuTrigger>
          <MoteDropdownMenuContent align="end">
            {tasks.length > 0 && recommendedSites.length > 0 && (
              <MoteDropdownMenuItem onSelect={() => setShowRecommended((v) => !v)}>
                <span>{showRecommended ? "收起热门一键开启" : `查看热门可托管站点 (${recommendedSites.length})`}</span>
              </MoteDropdownMenuItem>
            )}
            <MoteDropdownMenuItem
              onSelect={() => {
                setEditingTask(null);
                setTaskDialogOpen(true);
              }}
            >
              <span className="inline-flex items-center gap-1.5">
                <SlidersHorizontal size={12} /> 高级手动配置任务
              </span>
            </MoteDropdownMenuItem>
          </MoteDropdownMenuContent>
        </MoteDropdownMenu>
      </MoteToolbar>

      {/* 仅在需要人工登录时出现的一步引导条（平时 0px 隐藏） */}
      <LoginAssistBanner />

      {/* 热门站点一键开启网格（空态直接展示，已有任务时按需展开） */}
      {(tasks.length === 0 || showRecommended) && recommendedSites.length > 0 && (
        <div className="flex flex-col gap-2">
          <div className="flex items-center justify-between px-0.5">
            <span className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {tasks.length === 0 ? "热门每日签到 · 点一下直接开启" : "更多热门可托管站点"}
            </span>
            <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              无需填表，仅首次登录一次即全自动托管
            </span>
          </div>
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "repeat(auto-fill, minmax(236px, 1fr))",
              gap: "10px",
            }}
          >
            {recommendedSites.slice(0, 8).map((site) => (
              <MoteCard
                key={site.id}
                className="flex items-center justify-between gap-2.5 p-3"
              >
                <div className="min-w-0 flex-1">
                  <div className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                    {site.name}
                  </div>
                  <div className="mt-0.5 truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {site.valueText || site.siteUrl}
                  </div>
                </div>
                <MoteButton
                  size="sm"
                  variant="soft"
                  disabled={settingUpSite}
                  onClick={() =>
                    void smartSetupSite({
                      input: site.siteUrl,
                      offerId: site.offerId,
                    })
                  }
                >
                  一键开启
                </MoteButton>
              </MoteCard>
            ))}
          </div>
        </div>
      )}

      {/* 空态兜底（无推荐站点时极简提示） */}
      {tasks.length === 0 && recommendedSites.length === 0 ? (
        <MoteCard className="flex flex-col items-center justify-center gap-2 py-12 text-center">
          <div className="text-sm font-medium">粘贴任意站点网址即可全自动托管</div>
          <p className="max-w-md text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            把公益站或每日领积分网站的地址粘到上方输入框按回车，Mote 会自动识别协议与配置；仅需登录一次，之后每天后台错峰静默自动签到。
          </p>
        </MoteCard>
      ) : null}

      {/* 已托管任务列表 */}
      {tasks.length > 0 && (
        <div className="flex flex-col gap-3">
          {tasks.map((task) => {
            const accs = accountsByTask.get(task.id) ?? [];
            return (
              <MoteCard key={task.id} className="p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-[14px] font-semibold">{task.name}</span>
                      <MoteBadge tone="neutral">
                        {CAT_LABEL[task.category] || "每日自动"} · {String(task.resetHour).padStart(2, "0")}:00 重置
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
                      立即签到
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      disabled={settingUpSite}
                      icon={<UserPlus size={12} />}
                      onClick={() => void quickAddAccount(task.id)}
                    >
                      加小号
                    </MoteButton>
                    <MoteDropdownMenu>
                      <MoteDropdownMenuTrigger asChild>
                        <MoteButton size="sm" variant="ghost" className="px-1.5" aria-label="任务更多操作">
                          <MoreHorizontal size={14} />
                        </MoteButton>
                      </MoteDropdownMenuTrigger>
                      <MoteDropdownMenuContent align="end">
                        <MoteDropdownMenuItem
                          onSelect={() => {
                            setEditingTask(task);
                            setTaskDialogOpen(true);
                          }}
                        >
                          <span className="inline-flex items-center gap-1.5">
                            <SlidersHorizontal size={12} /> 高级规则微调
                          </span>
                        </MoteDropdownMenuItem>
                        <MoteDropdownMenuSeparator />
                        <MoteDropdownMenuItem danger onSelect={() => void deleteTask(task.id)}>
                          <span className="inline-flex items-center gap-1.5">
                            <Trash2 size={12} /> 删除任务
                          </span>
                        </MoteDropdownMenuItem>
                      </MoteDropdownMenuContent>
                    </MoteDropdownMenu>
                  </div>
                </div>

                {accs.length === 0 ? (
                  <div
                    className="mt-3 flex items-center justify-between rounded-[10px] px-3 py-2.5 text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
                  >
                    <span>尚未绑定账号，点右侧按钮直接登录托管</span>
                    <MoteButton
                      size="sm"
                      variant="primary"
                      disabled={settingUpSite}
                      icon={<Globe size={12} />}
                      onClick={() => void quickAddAccount(task.id)}
                    >
                      去登录绑定
                    </MoteButton>
                  </div>
                ) : (
                  <div className="mt-3 flex flex-col gap-2">
                    {accs.map((acc) => {
                      const sm = statusMeta(acc.status);
                      const busy = Boolean(busyAccountIds[acc.id]);
                      const needsLogin =
                        !acc.hasCredentials ||
                        acc.status === "auth_expired" ||
                        acc.circuitOpen;
                      const needsHuman = acc.status === "needs_human";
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
                              <MoteBadge tone={!acc.hasCredentials ? "warning" : sm.tone} dot>
                                {!acc.hasCredentials ? "待首次登录" : sm.label}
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
                              <span>下次自动：{formatShortTime(acc.nextRunAt)}</span>
                              {acc.proxyId && <span>· 代理：{proxyLabel}</span>}
                              {acc.lastMessage && (
                                <span className="max-w-[360px] truncate">· {acc.lastMessage}</span>
                              )}
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-1.5">
                            {needsHuman ? (
                              <>
                                <MoteButton
                                  size="sm"
                                  variant="secondary"
                                  disabled={busy}
                                  icon={<Globe size={12} />}
                                  onClick={() => void openLoginCapture(acc.id)}
                                >
                                  继续验证
                                </MoteButton>
                                <MoteButton
                                  size="sm"
                                  variant="primary"
                                  disabled={busy}
                                  icon={<CheckCircle2 size={12} />}
                                  onClick={() => void confirmHumanAction(acc.id)}
                                >
                                  我已完成
                                </MoteButton>
                              </>
                            ) : needsLogin ? (
                              <MoteButton
                                size="sm"
                                variant="primary"
                                disabled={busy}
                                icon={<Globe size={12} />}
                                onClick={() => void startAccountLoginAssist(task, acc.id, acc.label)}
                              >
                                {!acc.hasCredentials ? "去登录" : "重新登录"}
                              </MoteButton>
                            ) : (
                              <MoteButton
                                size="sm"
                                variant="soft"
                                disabled={busy}
                                icon={<Play size={12} />}
                                onClick={() => void runAccountCheckin(acc.id)}
                              >
                                {busy ? "执行中" : "立即签"}
                              </MoteButton>
                            )}

                            <MoteDropdownMenu>
                              <MoteDropdownMenuTrigger asChild>
                                <MoteButton size="sm" variant="ghost" className="px-1.5" aria-label="账号更多操作">
                                  <MoreHorizontal size={14} />
                                </MoteButton>
                              </MoteDropdownMenuTrigger>
                              <MoteDropdownMenuContent align="end">
                                <MoteDropdownMenuItem
                                  onSelect={() => void startAccountLoginAssist(task, acc.id, acc.label)}
                                >
                                  <span className="inline-flex items-center gap-1.5">
                                    <Globe size={12} /> 窗口重新登录
                                  </span>
                                </MoteDropdownMenuItem>
                                <MoteDropdownMenuItem
                                  onSelect={() => setAccountDialogState({ task, account: acc })}
                                >
                                  <span className="inline-flex items-center gap-1.5">
                                    <Edit3 size={12} /> 手动编辑凭据与代理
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
                                    <Eraser size={12} /> 清理隔离缓存
                                  </span>
                                </MoteDropdownMenuItem>
                                <MoteDropdownMenuSeparator />
                                <MoteDropdownMenuItem
                                  danger
                                  onSelect={() => void deleteAccount(acc.id, true)}
                                >
                                  <span className="inline-flex items-center gap-1.5">
                                    <Trash2 size={12} /> 删除账号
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

      {/* 高级专家微调弹窗（仅从 ··· 菜单进入，日常托管 0 弹出） */}
      <TaskEditorDialog
        open={taskDialogOpen}
        editingTask={editingTask}
        seedOffer={null}
        onClose={() => setTaskDialogOpen(false)}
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
