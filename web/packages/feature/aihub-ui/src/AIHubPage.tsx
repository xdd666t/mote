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
  Camera,
  History,
  Plus,
  RefreshCw,
  Server,
  Sparkles,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import { MoteBadge, MoteButton, MoteConfirmDialog } from "@mote/core-design-system";
import { AccountEditorDialog } from "./AccountEditorDialog";
import { AccountQuotaCard } from "./AccountQuotaCard";
import type { AIFilterScope } from "./AIHubState";
import { AIHubViewModel } from "./AIHubViewModel";
import { SecondaryDrawers } from "./SecondaryDrawers";

const ScopeFilters: readonly { readonly id: AIFilterScope; readonly label: string }[] = [
  { id: "all", label: "全部账号" },
  { id: "claude", label: "Claude Code" },
  { id: "codex", label: "Codex CLI" },
  { id: "gemini", label: "Gemini CLI" },
  { id: "antigravity", label: "Antigravity" },
  { id: "opencode", label: "OpenCode" },
  { id: "api", label: "API 余额" },
];

export const AIHubPage: React.FC = () => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);
  const [nowMs, setNowMs] = useState(() => Date.now());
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

  const visibleAccounts = useMemo(() => {
    if (state.filterScope === "all") return accounts;
    return accounts.filter((a) => a.target === state.filterScope);
  }, [accounts, state.filterScope]);

  const focusedCLI = useMemo(() => {
    if (state.filterScope === "all" || state.filterScope === "api" || state.filterScope === "antigravity") {
      return null;
    }
    return cliTargets.find((t) => t.target === state.filterScope) ?? null;
  }, [cliTargets, state.filterScope]);

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = accounts.findIndex((a) => a.id === active.id);
    const newIdx = accounts.findIndex((a) => a.id === over.id);
    if (oldIdx < 0 || newIdx < 0) return;
    const reordered = arrayMove([...accounts], oldIdx, newIdx).map((a) => a.id);
    void vm.reorderAccounts(reordered);
  };

  return (
    <div className="mx-auto flex w-full max-w-[1180px] flex-col gap-5 p-6">
      {/* 极简旗舰级全景额度顶带（零反代噪音） */}
      <div
        className="flex flex-wrap items-center justify-between gap-4 rounded-[16px] px-6 py-5"
        style={{
          background:
            "linear-gradient(135deg, var(--mote-surface) 0%, var(--mote-surface) 62%, var(--mote-accent-soft) 100%)",
          border: "1px solid var(--mote-border)",
        }}
      >
        <div className="flex flex-wrap items-center gap-6">
          <div>
            <div className="text-[11px] font-medium uppercase tracking-wider" style={{ color: "var(--mote-text-tertiary)" }}>
              综合 5H 窗口水位
            </div>
            <div className="mt-1 flex items-baseline gap-2">
              <span className="font-mono text-[30px] font-bold leading-none tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {summary && summary.totalAccounts > 0 ? `${Math.round(summary.avgWindow5hPct)}%` : "--"}
              </span>
              <span className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                {summary?.totalAccounts ?? 0} 档案
              </span>
            </div>
          </div>

          <div className="hidden h-10 w-px sm:block" style={{ backgroundColor: "var(--mote-border)" }} />

          <div>
            <div className="text-[11px] font-medium uppercase tracking-wider" style={{ color: "var(--mote-text-tertiary)" }}>
              实时追踪余额
            </div>
            <div className="mt-1 flex items-baseline gap-2.5 font-mono text-[20px] font-bold leading-none tabular-nums">
              <span style={{ color: "var(--mote-text-primary)" }}>
                ${(summary?.totalBalanceUsd ?? 0).toFixed(2)}
              </span>
              {(summary?.totalBalanceCny ?? 0) > 0 && (
                <span className="text-[15px]" style={{ color: "var(--mote-text-secondary)" }}>
                  ¥{(summary?.totalBalanceCny ?? 0).toFixed(2)}
                </span>
              )}
            </div>
          </div>

          <div className="hidden h-10 w-px md:block" style={{ backgroundColor: "var(--mote-border)" }} />

          <div className="hidden md:block">
            <div className="text-[11px] font-medium uppercase tracking-wider" style={{ color: "var(--mote-text-tertiary)" }}>
              本机已探测工具
            </div>
            <div className="mt-1.5 flex items-center gap-1.5">
              {cliTargets.map((t) => (
                <button
                  key={t.target}
                  type="button"
                  onClick={() => vm.selectScope(t.target)}
                  className="inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-opacity hover:opacity-85"
                  style={{
                    backgroundColor: t.configExists ? "var(--mote-success-soft)" : "var(--mote-app-bg)",
                    color: t.configExists ? "var(--mote-success)" : "var(--mote-text-tertiary)",
                  }}
                >
                  <span
                    className="h-1.5 w-1.5 rounded-full"
                    style={{ backgroundColor: t.configExists ? "var(--mote-success)" : "var(--mote-border-strong)" }}
                  />
                  {t.displayName.split(" ")[0]}
                </button>
              ))}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <MoteButton
            size="sm"
            variant="ghost"
            icon={<Server size={14} />}
            onClick={() => state.setSecondaryDrawer("mcp")}
          >
            MCP ({snap?.mcpServers?.length ?? 0})
          </MoteButton>
          <MoteButton
            size="sm"
            variant="ghost"
            icon={<History size={14} />}
            onClick={() => state.setSecondaryDrawer("snapshots")}
          >
            快照 ({snap?.snapshots?.length ?? 0})
          </MoteButton>
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<RefreshCw size={13} className={state.probingIds.size > 0 ? "animate-spin" : ""} />}
            onClick={() => void vm.probeAll()}
          >
            刷新额度
          </MoteButton>
          <MoteButton
            size="sm"
            variant="primary"
            icon={<Plus size={14} />}
            onClick={() => state.openCreateAccount()}
            data-testid="add-account-btn"
          >
            添加账号
          </MoteButton>
        </div>
      </div>

      {/* 工具筛选胶囊轨 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="inline-flex flex-wrap items-center gap-1 rounded-[10px] p-1"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          {ScopeFilters.map((item) => {
            const active = state.filterScope === item.id;
            return (
              <button
                key={item.id}
                type="button"
                data-testid={`ai-scope-${item.id}`}
                onClick={() => vm.selectScope(item.id)}
                className="h-7 rounded-[7px] px-3 text-xs font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? "var(--mote-accent)" : "transparent",
                  color: active ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
                }}
              >
                {item.label}
              </button>
            );
          })}
        </div>

        <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          拖拽卡片自定义展示顺序 · 切换直写本机配置并自动留存快照
        </span>
      </div>

      {/* 选中具体 CLI 时的本机磁盘实时状态细带 + 一键捕获 */}
      {focusedCLI && (
        <div
          className="flex flex-wrap items-center justify-between gap-3 rounded-[12px] px-4 py-3 text-xs"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex min-w-0 flex-wrap items-center gap-2.5">
            <MoteBadge tone={focusedCLI.configExists ? "success" : "neutral"} dot>
              {focusedCLI.configExists ? "本机已配置" : "尚未初始化"}
            </MoteBadge>
            <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {focusedCLI.configPath}
            </span>
            {focusedCLI.currentModel && (
              <MoteBadge tone="accent">当前模型: {focusedCLI.currentModel}</MoteBadge>
            )}
            <span style={{ color: "var(--mote-text-secondary)" }}>MCP: {focusedCLI.mcpCount}</span>
          </div>
          {focusedCLI.configExists && (
            <MoteButton
              size="sm"
              variant="secondary"
              icon={<Camera size={13} />}
              onClick={() => void vm.captureCurrentCLI(focusedCLI.target)}
            >
              捕获当前磁盘配置为新档案
            </MoteButton>
          )}
        </div>
      )}

      {/* 核心视觉：高颜值双环额度与一键切换卡片墙 */}
      {visibleAccounts.length === 0 ? (
        <div
          className="flex flex-col items-center justify-center gap-3.5 rounded-[16px] py-16 text-center"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px dashed var(--mote-border-strong)",
          }}
        >
          <div
            className="flex h-12 w-12 items-center justify-center rounded-2xl"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            <Sparkles size={22} />
          </div>
          <div>
            <div className="text-[15px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {state.filterScope === "all" ? "建立你的本地 AI 额度与切号墙" : `暂无 ${state.filterScope} 账号档案`}
            </div>
            <p className="mt-1 max-w-[440px] text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              支持一键捕获本机已登录的 Codex / Claude / Gemini 配置，或登记多套账号与 OpenRouter / DeepSeek 密钥，直观掌握 5h/周余量并一键秒切。
            </p>
          </div>
          <div className="flex items-center gap-2">
            <MoteButton variant="primary" icon={<Plus size={14} />} onClick={() => state.openCreateAccount()}>
              添加第一个账号
            </MoteButton>
            {cliTargets.some((t) => t.configExists) && (
              <MoteButton
                variant="secondary"
                icon={<Camera size={14} />}
                onClick={() => {
                  const first = cliTargets.find((t) => t.configExists);
                  if (first) void vm.captureCurrentCLI(first.target);
                }}
              >
                一键捕获本机已探测配置
              </MoteButton>
            )}
          </div>
        </div>
      ) : (
        <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
          <SortableContext items={visibleAccounts.map((a) => a.id)} strategy={rectSortingStrategy}>
            <div
              className="grid gap-4"
              style={{ gridTemplateColumns: "repeat(auto-fill, minmax(330px, 1fr))" }}
            >
              {visibleAccounts.map((acc) => (
                <AccountQuotaCard
                  key={acc.id}
                  account={acc}
                  isActive={activeAccountIds.has(acc.id)}
                  isProbing={state.probingIds.has(acc.id)}
                  isActivating={state.activatingId === acc.id}
                  nowMs={nowMs}
                  onActivate={() => void vm.activateAccount(acc.id)}
                  onProbe={() => void vm.probeAccount(acc.id)}
                  onEdit={() => state.openEditAccount(acc)}
                  onDelete={() => state.setDeletingAccountId(acc.id)}
                />
              ))}
            </div>
          </SortableContext>
        </DndContext>
      )}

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
        description="仅从 Mote 看板移除档案与本机加密副本，不会删除您磁盘上当前正在使用的配置文件。"
        confirmLabel="确认移除"
        danger
        onCancel={() => state.setDeletingAccountId(null)}
        onConfirm={() => void vm.confirmDeleteAccount()}
      />
    </div>
  );
};
