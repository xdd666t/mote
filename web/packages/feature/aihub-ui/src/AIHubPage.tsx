import React, { useEffect, useMemo, useState } from "react";
import {
  DndContext,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { SortableContext, arrayMove, rectSortingStrategy } from "@dnd-kit/sortable";
import {
  Activity,
  Camera,
  Check,
  Edit3,
  FileCode2,
  History,
  LayoutGrid,
  List,
  Play,
  Plus,
  RefreshCw,
  Server,
  Sparkles,
  Trash2,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteConfirmDialog,
  MoteFilterPills,
  MoteIconButton,
  MoteProgressBar,
  MoteSearchInput,
  MoteSegmentedTabs,
  MoteSelect,
  MoteToolbar,
  showMoteToast,
} from "@mote/core-design-system";
import { AccountEditorDialog } from "./AccountEditorDialog";
import { AccountQuotaCard } from "./AccountQuotaCard";
import type { AIFilterScope } from "./AIHubState";
import { AIHubViewModel } from "./AIHubViewModel";
import { GlobalRulesAndConfigPanel } from "./GlobalRulesAndConfigPanel";
import { getProviderBrand, planBadgeTone, quotaTone } from "./providerMeta";
import { SecondaryDrawers } from "./SecondaryDrawers";
import { SwitchDiffDialog, type SwitchDiffData } from "./SwitchDiffDialog";
import { UsageTelemetryPanel } from "./UsageTelemetryPanel";

const ScopeDefs: readonly { readonly id: AIFilterScope; readonly label: string }[] = [
  { id: "all", label: "全部" },
  { id: "claude", label: "Claude" },
  { id: "codex", label: "Codex" },
  { id: "gemini", label: "Gemini" },
  { id: "antigravity", label: "Antigravity" },
  { id: "opencode", label: "OpenCode" },
  { id: "api", label: "API 余额" },
];

type ViewMode = "grid" | "list";
type SortMode = "manual" | "quota_desc" | "balance_desc";

export const AIHubPage: React.FC = () => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);

  const [nowMs, setNowMs] = useState(() => Date.now());
  const [hubTab, setHubTab] = useState<"accounts" | "telemetry" | "rules">("accounts");
  const [switchDiff, setSwitchDiff] = useState<SwitchDiffData | null>(null);
  const [searchQuery, setSearchQuery] = useState("");
  const [viewMode, setViewMode] = useState<ViewMode>("grid");
  const [sortMode, setSortMode] = useState<SortMode>("manual");

  const requestSwitchWithDiff = async (accountId: string) => {
    try {
      const res = (await env.backend.call("aihub.previewSwitchDiff", { id: accountId })) as unknown as Omit<
        SwitchDiffData,
        "accountId"
      >;
      setSwitchDiff({ accountId, ...res });
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "预览配置变更失败");
    }
  };

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);

  const snap = state.snapshot;
  const accounts = snap?.accounts ?? [];
  const cliTargets = snap?.cliTargets ?? [];
  const summary = snap?.summary;

  const activeAccountIds = useMemo(() => {
    const set = new Set<string>();
    for (const t of cliTargets) {
      if (t.activeAccountId) set.add(t.activeAccountId);
    }
    return set;
  }, [cliTargets]);

  const scopeItems = useMemo(() => {
    const counts = new Map<string, number>();
    for (const a of accounts) {
      counts.set(a.target, (counts.get(a.target) ?? 0) + 1);
    }
    return ScopeDefs.map((s) => ({
      id: s.id,
      label: s.label,
      count: s.id === "all" ? accounts.length : (counts.get(s.id) ?? 0),
      testId: `ai-scope-${s.id}`,
    }));
  }, [accounts]);

  const visibleAccounts = useMemo(() => {
    const kw = searchQuery.trim().toLowerCase();
    const filtered = accounts.filter((a) => {
      if (state.filterScope !== "all" && a.target !== state.filterScope) return false;
      if (!kw) return true;
      return (
        a.name.toLowerCase().includes(kw) ||
        a.model.toLowerCase().includes(kw) ||
        a.planLabel.toLowerCase().includes(kw) ||
        a.provider.toLowerCase().includes(kw)
      );
    });
    if (sortMode === "quota_desc") {
      return [...filtered].sort((a, b) => b.quota5hPct - a.quota5hPct);
    }
    if (sortMode === "balance_desc") {
      return [...filtered].sort((a, b) => b.balanceAmount - a.balanceAmount);
    }
    return filtered;
  }, [accounts, state.filterScope, searchQuery, sortMode]);

  const focusedCLI = useMemo(() => {
    if (state.filterScope === "all" || state.filterScope === "api" || state.filterScope === "antigravity") {
      return null;
    }
    return cliTargets.find((t) => t.target === state.filterScope) ?? null;
  }, [cliTargets, state.filterScope]);

  const detectedCLIs = useMemo(() => cliTargets.filter((t) => t.configExists), [cliTargets]);

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = accounts.findIndex((a) => a.id === active.id);
    const newIdx = accounts.findIndex((a) => a.id === over.id);
    if (oldIdx < 0 || newIdx < 0) return;
    const reordered = arrayMove([...accounts], oldIdx, newIdx).map((a) => a.id);
    void vm.reorderAccounts(reordered);
  };

  const canDragSort = viewMode === "grid" && sortMode === "manual" && !searchQuery.trim();

  return (
    <div className="flex h-full w-full flex-col overflow-hidden">
      <div
        className="flex shrink-0 flex-wrap items-center justify-between gap-2 px-4 py-2"
        style={{ backgroundColor: "var(--mote-surface)", borderBottom: "1px solid var(--mote-border)" }}
      >
        <MoteSegmentedTabs
          variant="subtle"
          value={hubTab}
          onChange={setHubTab}
          items={[
            { id: "accounts", label: "账号与无损切号", icon: <Sparkles size={12} />, testId: "aihub-tab-accounts" },
            { id: "telemetry", label: "真实用量遥测 (5h/7d/30d)", icon: <Activity size={12} />, testId: "aihub-tab-telemetry" },
            { id: "rules", label: "全局指令 & 原始配置", icon: <FileCode2 size={12} />, testId: "aihub-tab-rules" },
          ]}
        />
        <div className="flex items-center gap-1.5">
          <MoteIconButton
            title="统一 MCP Servers 管理与探活"
            aria-label="MCP 管理"
            badge={snap?.mcpServers?.length ?? 0}
            onClick={() => state.setSecondaryDrawer("mcp")}
          >
            <Server size={14} />
          </MoteIconButton>
          <MoteIconButton
            title="配置自动备份与回滚快照"
            aria-label="快照回滚"
            badge={snap?.snapshots?.length ?? 0}
            onClick={() => state.setSecondaryDrawer("snapshots")}
          >
            <History size={14} />
          </MoteIconButton>
        </div>
      </div>

      {hubTab === "telemetry" ? (
        <div className="min-h-0 flex-1 overflow-y-auto">
          <UsageTelemetryPanel />
        </div>
      ) : hubTab === "rules" ? (
        <div className="min-h-0 flex-1 overflow-hidden">
          <GlobalRulesAndConfigPanel />
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-3.5 overflow-y-auto p-4">
      {/* 第 1 行：极净单行浮动工具栏（零巨型 Hero，高密度直达操作） */}
      <MoteToolbar>
        <div className="flex flex-wrap items-center gap-2">
          <MoteSearchInput
            value={searchQuery}
            onChange={setSearchQuery}
            placeholder="搜索账号、模型或套餐..."
            className="w-[210px]"
          />

          {/* 网格 / 列表视图切换 */}
          <div
            className="inline-flex h-8 items-center gap-0.5 rounded-[10px] p-0.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <button
              type="button"
              title="卡片网格视图"
              aria-label="卡片网格视图"
              onClick={() => setViewMode("grid")}
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px] cursor-pointer transition-all"
              style={{
                backgroundColor: viewMode === "grid" ? "var(--mote-accent)" : "transparent",
                color: viewMode === "grid" ? "var(--mote-on-accent)" : "var(--mote-text-tertiary)",
              }}
            >
              <LayoutGrid size={14} />
            </button>
            <button
              type="button"
              title="紧凑列表视图"
              aria-label="紧凑列表视图"
              onClick={() => setViewMode("list")}
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px] cursor-pointer transition-all"
              style={{
                backgroundColor: viewMode === "list" ? "var(--mote-accent)" : "transparent",
                color: viewMode === "list" ? "var(--mote-on-accent)" : "var(--mote-text-tertiary)",
              }}
            >
              <List size={14} />
            </button>
          </div>

          <MoteSelect
            compact
            aria-label="排序方式"
            value={sortMode}
            onChange={(e) => setSortMode(e.target.value as SortMode)}
          >
            <option value="manual">自定义拖拽排序</option>
            <option value="quota_desc">按 5h 余量降序</option>
            <option value="balance_desc">按余额降序</option>
          </MoteSelect>
        </div>

        {/* 右侧：浓缩微指标 + 主蓝 `+` 钮 + 规整单线图标组 */}
        <div className="flex items-center gap-1.5 shrink-0">
          {summary && summary.totalAccounts > 0 && (
            <div
              className="mr-1 hidden items-center gap-2 rounded-full px-3 h-8 text-xs lg:inline-flex"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
            >
              <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                5h {Math.round(summary.avgWindow5hPct)}%
              </span>
              {(summary.totalBalanceUsd > 0 || summary.totalBalanceCny > 0) && (
                <>
                  <span style={{ color: "var(--mote-border-strong)" }}>·</span>
                  <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                    {summary.totalBalanceUsd > 0 ? `$${summary.totalBalanceUsd.toFixed(2)}` : ""}
                    {summary.totalBalanceUsd > 0 && summary.totalBalanceCny > 0 ? " / " : ""}
                    {summary.totalBalanceCny > 0 ? `¥${summary.totalBalanceCny.toFixed(2)}` : ""}
                  </span>
                </>
              )}
            </div>
          )}

          <MoteIconButton
            variant="primary"
            title="添加 AI 账号"
            aria-label="添加账号"
            data-testid="add-account-btn"
            onClick={() => state.openCreateAccount()}
          >
            <Plus size={16} strokeWidth={2.3} />
          </MoteIconButton>

          <MoteIconButton
            title="刷新全部实时额度"
            aria-label="刷新额度"
            onClick={() => void vm.probeAll()}
          >
            <RefreshCw size={14} className={state.probingIds.size > 0 ? "animate-spin" : ""} />
          </MoteIconButton>

          {(focusedCLI?.configExists || detectedCLIs.length > 0) && (
            <MoteIconButton
              title={
                focusedCLI?.configExists
                  ? `捕获本机 ${focusedCLI.displayName} 配置`
                  : `捕获本机 ${detectedCLIs[0]?.displayName ?? "CLI"} 配置`
              }
              aria-label="捕获本机配置"
              onClick={() => {
                const target = focusedCLI?.configExists ? focusedCLI.target : detectedCLIs[0]?.target;
                if (target) void vm.captureCurrentCLI(target);
              }}
            >
              <Camera size={14} />
            </MoteIconButton>
          )}

          <MoteIconButton
            title="统一 MCP Servers 管理"
            aria-label="MCP 管理"
            badge={snap?.mcpServers?.length ?? 0}
            onClick={() => state.setSecondaryDrawer("mcp")}
          >
            <Server size={14} />
          </MoteIconButton>

          <MoteIconButton
            title="配置自动备份与回滚快照"
            aria-label="快照回滚"
            badge={snap?.snapshots?.length ?? 0}
            onClick={() => state.setSecondaryDrawer("snapshots")}
          >
            <History size={14} />
          </MoteIconButton>
        </div>
      </MoteToolbar>

      {/* 第 2 行：极瘦分组胶囊筛选条（带实时计数微标，单行贴合） */}
      <div
        className="flex flex-wrap items-center justify-between gap-2.5 rounded-[14px] px-3 py-1.5"
        style={{
          backgroundColor: "var(--mote-surface)",
          border: "1px solid var(--mote-border)",
          boxShadow: "var(--mote-shadow-card)",
        }}
      >
        <MoteFilterPills
          items={scopeItems}
          value={state.filterScope}
          onChange={(id) => vm.selectScope(id)}
        />

        {focusedCLI ? (
          <div className="flex items-center gap-2 text-xs">
            <span
              className="hidden max-w-[240px] truncate font-mono text-[11px] xl:inline"
              title={focusedCLI.configPath}
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              {focusedCLI.configPath}
            </span>
            {focusedCLI.configExists ? (
              <MoteButton
                size="sm"
                variant="soft"
                icon={<Camera size={12} />}
                onClick={() => void vm.captureCurrentCLI(focusedCLI.target)}
              >
                捕获当前磁盘配置
              </MoteButton>
            ) : (
              <MoteBadge tone="neutral">本机未探测到配置</MoteBadge>
            )}
          </div>
        ) : (
          <div className="hidden items-center gap-1.5 text-[11px] xl:flex" style={{ color: "var(--mote-text-tertiary)" }}>
            {cliTargets.map((cli) => (
              <button
                key={cli.target}
                type="button"
                title={cli.configExists ? `点击筛选 ${cli.displayName}` : `${cli.displayName} 尚未检测到配置文件`}
                onClick={() => vm.selectScope(cli.target)}
                className="inline-flex h-6 items-center gap-1 rounded-full px-2 font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: cli.configExists ? "var(--mote-text-secondary)" : "var(--mote-text-tertiary)" }}
              >
                <span
                  className="h-1.5 w-1.5 rounded-full"
                  style={{ backgroundColor: cli.configExists ? "var(--mote-success)" : "var(--mote-border-strong)" }}
                />
                <span>{cli.displayName.split(" ")[0]}</span>
              </button>
            ))}
          </div>
        )}
      </div>

      {/* 主体：三列精致卡片网格 / 紧凑数据列表 */}
      {visibleAccounts.length === 0 ? (
        <div
          className="flex flex-col items-center justify-center gap-3.5 rounded-[16px] py-16 text-center"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px dashed var(--mote-border-strong)",
          }}
        >
          <div
            className="flex h-11 w-11 items-center justify-center rounded-[14px]"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            <Sparkles size={20} />
          </div>
          <div>
            <div className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {accounts.length === 0 ? "添加你的首个 AI 账号档案" : "无匹配账号"}
            </div>
            <p className="mt-1 max-w-[400px] text-xs leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
              追踪 5h / 7 天窗口余量与 API 余额，一键秒切本机 CLI 配置文件并自动留存快照。
            </p>
          </div>
          <div className="flex flex-wrap items-center justify-center gap-2">
            <MoteButton variant="primary" size="sm" icon={<Plus size={14} />} onClick={() => state.openCreateAccount()}>
              添加账号
            </MoteButton>
            {detectedCLIs.map((cli) => (
              <MoteButton
                key={cli.target}
                variant="secondary"
                size="sm"
                icon={<Camera size={13} />}
                onClick={() => void vm.captureCurrentCLI(cli.target)}
              >
                捕获 {cli.displayName.split(" ")[0]}
              </MoteButton>
            ))}
          </div>
        </div>
      ) : viewMode === "grid" ? (
        <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
          <SortableContext items={visibleAccounts.map((a) => a.id)} strategy={rectSortingStrategy}>
            <div
              className="grid gap-3.5"
              style={{ gridTemplateColumns: "repeat(auto-fill, minmax(312px, 1fr))" }}
            >
              {visibleAccounts.map((acc) => (
                <AccountQuotaCard
                  key={acc.id}
                  account={acc}
                  isActive={activeAccountIds.has(acc.id)}
                  isProbing={state.probingIds.has(acc.id)}
                  isActivating={state.activatingId === acc.id}
                  sortable={canDragSort}
                  nowMs={nowMs}
                  onActivate={() => void requestSwitchWithDiff(acc.id)}
                  onProbe={() => void vm.probeAccount(acc.id)}
                  onEdit={() => state.openEditAccount(acc)}
                  onDelete={() => state.setDeletingAccountId(acc.id)}
                />
              ))}
            </div>
          </SortableContext>
        </DndContext>
      ) : (
        <div
          className="overflow-hidden rounded-[16px]"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            boxShadow: "var(--mote-shadow-card)",
          }}
        >
          <table className="w-full text-left text-xs">
            <thead>
              <tr
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  borderBottom: "1px solid var(--mote-border)",
                  color: "var(--mote-text-tertiary)",
                }}
              >
                <th className="px-4 py-2.5 font-medium">账号</th>
                <th className="px-3 py-2.5 font-medium">目标 / 套餐</th>
                <th className="px-3 py-2.5 font-medium">5h 窗口 / 余额</th>
                <th className="px-3 py-2.5 font-medium">7天周期</th>
                <th className="px-4 py-2.5 text-right font-medium">操作</th>
              </tr>
            </thead>
            <tbody>
              {visibleAccounts.map((acc) => {
                const brand = getProviderBrand(acc.provider);
                const active = activeAccountIds.has(acc.id);
                const curSymbol = acc.balanceCurrency === "CNY" ? "¥" : "$";
                const canSwitch = ["claude", "codex", "gemini", "opencode"].includes(acc.target);
                return (
                  <tr
                    key={acc.id}
                    className="transition-colors hover:bg-[var(--mote-surface-subtle)]"
                    style={{ borderBottom: "1px solid var(--mote-border)" }}
                  >
                    <td className="px-4 py-2.5">
                      <div className="flex items-center gap-2">
                        <span
                          className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px] font-mono text-[10px] font-bold"
                          style={{ backgroundColor: brand.softBg, color: brand.color }}
                        >
                          {brand.shortCode}
                        </span>
                        <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                          {acc.name}
                        </span>
                        {active && (
                          <span
                            className="inline-flex h-4 items-center rounded-full px-1.5 text-[10px] font-bold"
                            style={{ backgroundColor: "var(--mote-success)", color: "#fff" }}
                          >
                            当前
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="px-3 py-2.5">
                      <div className="flex items-center gap-1.5">
                        <span className="font-mono text-[11px] uppercase" style={{ color: "var(--mote-text-secondary)" }}>
                          {acc.target}
                        </span>
                        {acc.planLabel && <MoteBadge tone={planBadgeTone(acc.planLabel)}>{acc.planLabel}</MoteBadge>}
                      </div>
                    </td>
                    <td className="px-3 py-2.5">
                      {acc.quotaMode === "balance" ? (
                        <span className="font-mono text-[13px] font-bold tabular-nums">
                          {curSymbol}
                          {acc.balanceAmount.toFixed(2)}
                        </span>
                      ) : (
                        <div className="flex w-32 items-center gap-2">
                          <MoteProgressBar percent={acc.quota5hPct} tone={quotaTone(acc.quota5hPct)} height={4} />
                          <span className="w-9 text-right font-mono font-semibold tabular-nums">
                            {Math.round(acc.quota5hPct)}%
                          </span>
                        </div>
                      )}
                    </td>
                    <td className="px-3 py-2.5">
                      {acc.quotaMode === "balance" ? (
                        <span style={{ color: "var(--mote-text-tertiary)" }}>--</span>
                      ) : (
                        <div className="flex w-32 items-center gap-2">
                          <MoteProgressBar percent={acc.quotaWeeklyPct} tone={quotaTone(acc.quotaWeeklyPct)} height={4} />
                          <span className="w-9 text-right font-mono font-semibold tabular-nums">
                            {Math.round(acc.quotaWeeklyPct)}%
                          </span>
                        </div>
                      )}
                    </td>
                    <td className="px-4 py-2.5">
                      <div className="flex items-center justify-end gap-1">
                        {active ? (
                          <span
                            className="mr-1 inline-flex items-center gap-1 text-[11px] font-semibold"
                            style={{ color: "var(--mote-success)" }}
                          >
                            <Check size={12} /> 生效
                          </span>
                        ) : canSwitch ? (
                          <MoteIconButton
                            size="sm"
                            active
                            title="预览 Diff 并切换生效"
                            onClick={() => void requestSwitchWithDiff(acc.id)}
                          >
                            <Play size={12} />
                          </MoteIconButton>
                        ) : null}
                        <MoteIconButton size="sm" title="刷新探测" onClick={() => void vm.probeAccount(acc.id)}>
                          <RefreshCw size={12} className={state.probingIds.has(acc.id) ? "animate-spin" : ""} />
                        </MoteIconButton>
                        <MoteIconButton size="sm" title="编辑" onClick={() => state.openEditAccount(acc)}>
                          <Edit3 size={12} />
                        </MoteIconButton>
                        <MoteIconButton size="sm" variant="danger" title="移除" onClick={() => state.setDeletingAccountId(acc.id)}>
                          <Trash2 size={12} />
                        </MoteIconButton>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

        </div>
      )}

      <SwitchDiffDialog
        diff={switchDiff}
        busy={state.activatingId !== null}
        onClose={() => setSwitchDiff(null)}
        onConfirm={(id) => {
          void vm.activateAccount(id).then(() => setSwitchDiff(null));
        }}
      />

      <AccountEditorDialog
        open={state.accountModalOpen}
        initial={state.editingAccount}
        onClose={() => state.closeAccountModal()}
        onSubmit={(form) => void vm.saveAccount(form)}
      />

      <SecondaryDrawers
        kind={state.secondaryDrawer}
        mcpServers={snap?.mcpServers ?? []}
        snapshots={snap?.snapshots ?? []}
        onClose={() => state.setSecondaryDrawer("none")}
        onSaveMCP={(s) => void vm.upsertMCP(s)}
        onDeleteMCP={(id) => void vm.deleteMCP(id)}
        onSyncMCP={(t) => void vm.syncMCP(t)}
        onRestoreSnapshot={(id) => void vm.restoreSnapshot(id)}
      />

      <MoteConfirmDialog
        open={state.deletingAccountId !== null}
        title="移除该 AI 账号档案"
        description="仅从 Mote 移除档案与加密副本，不会删除磁盘上当前正在使用的配置文件。"
        confirmLabel="确认移除"
        danger
        onCancel={() => state.setDeletingAccountId(null)}
        onConfirm={() => void vm.confirmDeleteAccount()}
      />
    </div>
  );
};
