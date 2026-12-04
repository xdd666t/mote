import React from "react";
import { Copy, Cpu, Eye, EyeOff, Play, Square } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteConfirmDialog,
  MoteSwitch,
} from "@mote/core-design-system";
import { AccountEditorDialog } from "./AccountEditorDialog";
import { AccountPoolSection } from "./AccountPoolSection";
import type { AIHubTab } from "./AIHubState";
import { AIHubViewModel } from "./AIHubViewModel";
import { CLISwitcherSection } from "./CLISwitcherSection";
import { RequestLogsSection } from "./RequestLogsSection";

export const AIHubPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);

  const snap = state.snapshot;
  const proxy = snap?.proxyStatus;
  const cfg = snap?.config;
  const running = proxy?.running ?? false;

  return (
    <div className="mx-auto flex w-full max-w-[1160px] flex-col gap-4 p-6">
      {/* 顶部三合一本地代理控制横条 */}
      <MoteCard className="flex flex-col gap-3.5 p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 items-center gap-3">
            <MoteButton
              variant={running ? "danger" : "primary"}
              disabled={state.busyProxy}
              icon={running ? <Square size={13} /> : <Play size={13} />}
              onClick={() => void vm.toggleProxy()}
              data-testid="aihub-proxy-toggle"
            >
              {running ? "停止本地代理" : "启动本地代理"}
            </MoteButton>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-[15px] font-bold">本地统一 AI 故障转移网关</span>
                <MoteBadge tone={running ? "success" : "neutral"} dot>
                  {running ? "运行中" : "已待机"}
                </MoteBadge>
                <MoteBadge tone="accent">
                  {proxy?.activeEngineMode === "cliproxyapi" ? "CLIProxyAPI 内核" : "内置纯 Go 网关"}
                </MoteBadge>
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-3 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                <button
                  type="button"
                  onClick={() => vm.copyText(proxy?.endpointUrl ?? "http://127.0.0.1:8317", "本地端点")}
                  className="inline-flex items-center gap-1 font-mono cursor-pointer hover:text-[var(--mote-accent)]"
                >
                  {proxy?.endpointUrl ?? "http://127.0.0.1:8317"}
                  <Copy size={11} />
                </button>
                <span className="inline-flex items-center gap-1 font-mono">
                  Key:{" "}
                  {state.showLocalKey
                    ? cfg?.localApiKey ?? ""
                    : "mote-sk-••••••••"}
                  <button
                    type="button"
                    aria-label="显示或隐藏本地密钥"
                    onClick={() => state.toggleShowLocalKey()}
                    className="cursor-pointer hover:text-[var(--mote-accent)]"
                  >
                    {state.showLocalKey ? <EyeOff size={12} /> : <Eye size={12} />}
                  </button>
                  <button
                    type="button"
                    aria-label="复制本地密钥"
                    onClick={() => vm.copyText(cfg?.localApiKey ?? "", "本地访问密钥")}
                    className="cursor-pointer hover:text-[var(--mote-accent)]"
                  >
                    <Copy size={11} />
                  </button>
                </span>
              </div>
            </div>
          </div>

          {/* 策略与内核切换 */}
          {cfg && (
            <div className="flex flex-wrap items-center gap-2.5 text-xs">
              <select
                aria-label="网关内核模式"
                value={cfg.engineMode}
                onChange={(e) =>
                  void vm.updateConfig(
                    { engineMode: e.target.value as "builtin_gateway" | "cliproxyapi" },
                    "已切换网关内核（重启代理生效）",
                  )
                }
                className="mote-focus-ring h-8 rounded-[8px] px-2.5 text-xs"
                style={{
                  backgroundColor: "var(--mote-app-bg)",
                  color: "var(--mote-text-primary)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <option value="builtin_gateway">内核：内置纯 Go 网关 (开箱即用)</option>
                <option value="cliproxyapi">
                  内核：托管 CLIProxyAPI {proxy?.cliProxyInstalled ? "(已就绪)" : "(需安装)"}
                </option>
              </select>

              <select
                aria-label="多账号路由策略"
                value={cfg.routingStrategy}
                onChange={(e) =>
                  void vm.updateConfig(
                    { routingStrategy: e.target.value as "priority" | "round_robin" | "quota_drain" },
                    "已切换多账号调度策略",
                  )
                }
                className="mote-focus-ring h-8 rounded-[8px] px-2.5 text-xs"
                style={{
                  backgroundColor: "var(--mote-app-bg)",
                  color: "var(--mote-text-primary)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <option value="priority">策略：按拖拽优先级顺延</option>
                <option value="round_robin">策略：轮询均衡 (Round-Robin)</option>
                <option value="quota_drain">策略：高余量优先消耗</option>
              </select>

              <label className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
                <span>429 自动切号</span>
                <MoteSwitch
                  checked={cfg.failoverOn429}
                  ariaLabel="遇 429 自动故障转移"
                  onChange={(v) => void vm.updateConfig({ failoverOn429: v })}
                />
              </label>

              {!proxy?.cliProxyInstalled && (
                <MoteButton
                  size="sm"
                  variant="ghost"
                  icon={<Cpu size={13} />}
                  onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "cliproxyapi" })}
                >
                  安装 CLIProxyAPI
                </MoteButton>
              )}
            </div>
          )}
        </div>

        {proxy?.lastError && (
          <div
            className="rounded-[8px] px-3 py-2 text-xs"
            style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
          >
            {proxy.lastError}
          </div>
        )}
      </MoteCard>

      {/* 三视图分段切换 */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div
          className="inline-flex items-center gap-1 rounded-[10px] p-1"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
          }}
        >
          {(
            [
              { id: "quota", label: `额度与账号池 (${snap?.accounts?.length ?? 0})` },
              { id: "cli", label: "CLI 配置与 MCP 秒切" },
              { id: "logs", label: `请求监视器 (${snap?.requestLogs?.length ?? 0})` },
            ] as const
          ).map((tab) => {
            const active = state.activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                data-testid={`aihub-tab-${tab.id}`}
                onClick={() => vm.selectTab(tab.id as AIHubTab)}
                className="h-8 rounded-[7px] px-3.5 text-xs font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? "var(--mote-accent)" : "transparent",
                  color: active ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
                }}
              >
                {tab.label}
              </button>
            );
          })}
        </div>

        <div className="flex items-center gap-2 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          <span>就绪账号 {proxy?.readyAccountCount ?? 0}</span>
          <span>·</span>
          <span>冷却中 {proxy?.cooldownAccountCount ?? 0}</span>
          <span>·</span>
          <span>累计切号 {proxy?.totalFailovers ?? 0}</span>
        </div>
      </div>

      {/* 视图正文 */}
      {state.activeTab === "quota" && (
        <AccountPoolSection
          accounts={snap?.accounts ?? []}
          onAdd={() => state.openCreateAccount()}
          onEdit={(acc) => state.openEditAccount(acc)}
          onDelete={(id) => state.setDeletingAccountId(id)}
          onToggle={(id, enabled) => void vm.toggleAccountEnabled(id, enabled)}
          onResetCooldown={(id) => void vm.resetCooldown(id)}
          onReorder={(ids) => void vm.reorderAccounts(ids)}
        />
      )}

      {state.activeTab === "cli" && (
        <CLISwitcherSection
          selectedCLI={state.selectedCLI}
          cliTargets={snap?.cliTargets ?? []}
          profiles={snap?.profiles ?? []}
          mcpServers={snap?.mcpServers ?? []}
          snapshots={snap?.snapshots ?? []}
          onSelectCLI={(t) => vm.selectCLI(t)}
          onConnectMoteProxy={(t) => void vm.applyCLIProxy(t)}
          onSaveProfile={(p) => void vm.upsertCLIProfile(p)}
          onApplyProfile={(t, id) => void vm.applyCLIProfile(t, id)}
          onDeleteProfile={(id) => void vm.deleteCLIProfile(id)}
          onSaveMCP={(s) => void vm.upsertMCP(s)}
          onDeleteMCP={(id) => void vm.deleteMCP(id)}
          onSyncMCP={(t) => void vm.syncMCP(t)}
          onRestoreSnapshot={(id) => void vm.restoreSnapshot(id)}
        />
      )}

      {state.activeTab === "logs" && (
        <RequestLogsSection
          logs={snap?.requestLogs ?? []}
          onClear={() => void vm.clearLogs()}
        />
      )}

      {/* 账号编辑与删除确认弹层 */}
      <AccountEditorDialog
        open={state.accountModalOpen}
        initial={state.editingAccount}
        onClose={() => state.closeAccountModal()}
        onSubmit={(form) => void vm.saveAccount(form)}
      />

      <MoteConfirmDialog
        open={state.deletingAccountId !== null}
        title="移出额度池账号"
        description="移除后该账号及其本地加密密钥将立即从调度池删除，不会影响您上游服务商账户本身。"
        confirmLabel="确认移除"
        danger
        onCancel={() => state.setDeletingAccountId(null)}
        onConfirm={() => void vm.confirmDeleteAccount()}
      />
    </div>
  );
};
