import React from "react";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { AntigravityCliFloatingCard } from "../AntigravityCliFloatingCard";
import { useAgyCliController } from "../useAgyCliInstaller";
import { useForegroundActiveRefresh } from "../useForegroundActiveRefresh";
import { AIHubSettingsDialog } from "../dialogs/AIHubSettingsDialog";
import { QuotaRefreshStrategyDialog } from "../dialogs/QuotaRefreshStrategyDialog";
import { ImportWizardDialog } from "../dialogs/ImportWizardDialog";
import { AntigravityAccountCard } from "../cards/AntigravityAccountCard";
import { CodexAccountCard } from "../cards/CodexAccountCard";
import {
  DefaultAutoGuardSettings,
  type AIHubSettings,
  type AgyCLIInstallStatus,
  type AntigravityAccountRecord,
  type CodexAccountRecord,
} from "../types";

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.useRealTimers();
});

function createMockEnv(initialStatus: AgyCLIInstallStatus) {
  let currentStatus: AgyCLIInstallStatus = { ...initialStatus };
  const listeners = new Map<string, Set<(payload: unknown) => void>>();

  const callSpy = vi.fn(async (method: string) => {
    switch (method) {
      case "aihub.agyCliStatus":
        return { ...currentStatus };
      case "aihub.installAgyCli":
        currentStatus = {
          ...currentStatus,
          jobId: "job-1",
          phase: "downloading",
          targetVersion: "1.6.5",
          receivedBytes: 120 * 1024 * 1024,
          totalBytes: 268 * 1024 * 1024,
        };
        return { ...currentStatus };
      case "aihub.cancelAgyCliInstall":
        currentStatus = { ...currentStatus, phase: "cancelled" };
        return { ...currentStatus };
      default:
        return {};
    }
  });

  const env = {
    backend: {
      call: callSpy,
      subscribe: vi.fn((event: string, cb: (payload: unknown) => void) => {
        const set = listeners.get(event) ?? new Set();
        set.add(cb);
        listeners.set(event, set);
        return () => set.delete(cb);
      }),
    },
    traceManager: {
      get: vi.fn(() => undefined),
      set: vi.fn(),
      subscribe: vi.fn(() => () => {}),
    },
    platform: "windows",
  } as unknown as AppEnvironment;

  const setStatus = (next: AgyCLIInstallStatus) => {
    currentStatus = { ...next };
  };
  const emit = (event: string, payload: unknown) => {
    listeners.get(event)?.forEach((cb) => cb(payload));
  };

  return { env, callSpy, setStatus, emit };
}

const missingStatus: AgyCLIInstallStatus = {
  supported: true,
  minimumVersion: "1.5.22",
  ready: false,
  state: "missing",
  usesConfiguredPath: false,
  installCommand: "irm https://antigravity.google/cli/install.ps1 | iex",
  guideUrl: "https://antigravity.google/download#antigravity-cli",
  phase: "idle",
  receivedBytes: 0,
};

describe("AIHub anti-ban hardening & agy CLI floating card", () => {
  it("shows bottom-right agy CLI floating card only on Antigravity view when missing, and transitions install -> ready", async () => {
    const { env, callSpy, setStatus, emit } = createMockEnv(missingStatus);
    const onRefreshAfterInstall = vi.fn(async () => {});

    const { rerender } = render(
      <AppEnvironmentProvider value={env}>
        <AntigravityCliFloatingCard
          visible={false}
          onPickManualPath={vi.fn(async () => null)}
          onSaveManualPath={vi.fn(async () => {})}
          onCopyText={vi.fn(async () => {})}
          onRefreshAfterInstall={onRefreshAfterInstall}
        />
      </AppEnvironmentProvider>,
    );
    expect(screen.queryByTestId("agy-cli-install-floating")).toBeNull();

    // 切换到 Antigravity 视图，弹出安装卡片
    rerender(
      <AppEnvironmentProvider value={env}>
        <AntigravityCliFloatingCard
          visible={true}
          onPickManualPath={vi.fn(async () => null)}
          onSaveManualPath={vi.fn(async () => {})}
          onCopyText={vi.fn(async () => {})}
          onRefreshAfterInstall={onRefreshAfterInstall}
        />
      </AppEnvironmentProvider>,
    );

    const card = await screen.findByTestId("agy-cli-install-floating");
    expect(card.textContent).toContain("未检测到官方 Antigravity CLI (agy)");

    // 点击一键安装，展示下载进度与取消按钮
    fireEvent.click(within(card).getByTestId("agy-cli-install-btn"));
    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith("aihub.installAgyCli", {});
      expect(within(card).getByTestId("agy-cli-cancel-btn")).toBeTruthy();
    });
    expect(card.textContent).toContain("120.0 MB / 268.0 MB");

    // 模拟后端完成安装并推送 progress 事件
    setStatus({
      ...missingStatus,
      ready: true,
      state: "ready",
      phase: "installed",
      installedVersion: "1.6.5",
      resolvedPath: "C:\\Users\\demo\\AppData\\Local\\agy\\bin\\agy.exe",
    });
    await act(async () => {
      emit("aihub.progress", {
        jobId: "job-1",
        kind: "install_agy_cli",
        status: "completed",
        completed: 1,
        total: 1,
      });
    });

    await waitFor(() => {
      expect(card.textContent).toContain("v1.6.5");
      expect(card.textContent).toContain("已安装就绪");
    });

    fireEvent.click(within(card).getByText("立即刷新额度"));
    expect(onRefreshAfterInstall).toHaveBeenCalledTimes(1);
  });

  it("renders failed fallback actions (retry, copy official command, manual pick) and supports session dismiss", async () => {
    const failedStatus: AgyCLIInstallStatus = {
      ...missingStatus,
      phase: "failed",
      error: "ANTIGRAVITY_CLI_DOWNLOAD_FAILED",
      errorDetail: "网络代理连接超时",
    };
    const { env } = createMockEnv(failedStatus);
    const onCopyText = vi.fn(async () => {});
    const onPickManualPath = vi.fn(async () => "C:\\tools\\agy.exe");
    const onSaveManualPath = vi.fn(async () => {});

    render(
      <AppEnvironmentProvider value={env}>
        <AntigravityCliFloatingCard
          visible={true}
          onPickManualPath={onPickManualPath}
          onSaveManualPath={onSaveManualPath}
          onCopyText={onCopyText}
        />
      </AppEnvironmentProvider>,
    );

    const card = await screen.findByTestId("agy-cli-install-floating");
    expect(card.textContent).toContain("网络代理连接超时");
    expect(within(card).getByTestId("agy-cli-install-btn").textContent).toContain("重试安装");

    fireEvent.click(within(card).getByText("复制命令"));
    expect(onCopyText).toHaveBeenCalledWith(missingStatus.installCommand, "官方安装命令");

    fireEvent.click(within(card).getByText("手动指定"));
    await waitFor(() => {
      expect(onSaveManualPath).toHaveBeenCalledWith("C:\\tools\\agy.exe");
    });

    fireEvent.click(within(card).getByTestId("agy-cli-floating-dismiss"));
    expect(screen.queryByTestId("agy-cli-install-floating")).toBeNull();
  });

  it("triggers useForegroundActiveRefresh only after background -> foreground transition with debounce", () => {
    vi.useFakeTimers();
    const onForeground = vi.fn();

    const Harness: React.FC = () => {
      useForegroundActiveRefresh(onForeground);
      return <div data-testid="fg-harness" />;
    };
    render(<Harness />);

    // 未经历后台态时直接 focus 不应触发
    fireEvent(window, new Event("focus"));
    expect(onForeground).not.toHaveBeenCalled();

    // 切到后台再切回前台 -> 触发一次
    fireEvent(window, new Event("blur"));
    fireEvent(window, new Event("focus"));
    expect(onForeground).toHaveBeenCalledTimes(1);

    // 15s 防抖窗口内再次切回 -> 忽略
    vi.advanceTimersByTime(5_000);
    fireEvent(window, new Event("blur"));
    fireEvent(window, new Event("focus"));
    expect(onForeground).toHaveBeenCalledTimes(1);

    // 超过 15s 后再次从后台切回前台 -> 再次触发
    vi.advanceTimersByTime(16_000);
    fireEvent(window, new Event("blur"));
    fireEvent(window, new Event("focus"));
    expect(onForeground).toHaveBeenCalledTimes(2);
  });

  it("exposes conservative refresh cadence options in QuotaRefreshStrategyDialog and agy CLI path in AIHubSettingsDialog", async () => {
    const onSave = vi.fn(async () => {});
    const safeSettings: AIHubSettings = {
      activeRefreshMinutes: 0,
      autoRefreshMinutes: 30,
      restartOnSwitch: true,
      privacyMode: false,
      codexSyncWsl: false,
      codexRestartAppOnSwitch: false,
      antigravitySyncIde: true,
      antigravitySyncCli: true,
      antigravityStrictCliMode: false,
      workbuddyAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
      autoBackup: { enabled: false, intervalHours: 24, retentionDays: 15, maxCount: 20, format: "vault" },
      autoGuard: DefaultAutoGuardSettings,
    };

    render(
      <AIHubSettingsDialog
        open={true}
        settings={safeSettings}
        clients={[]}
        onClose={vi.fn()}
        onSave={vi.fn(async () => {})}
        onPickClientExe={vi.fn(async () => null)}
        onPickDirectory={vi.fn(async () => null)}
        onCheckinAllWorkBuddy={vi.fn(async () => {})}
        onListCheckinLogs={vi.fn(async () => [])}
        onClearCheckinLogs={vi.fn(async () => true)}
      />,
    );
    expect(screen.getByText("Antigravity CLI (agy)")).toBeTruthy();

    render(
      <QuotaRefreshStrategyDialog
        open={true}
        settings={safeSettings}
        onClose={vi.fn()}
        onSave={onSave}
      />,
    );

    const activeGroup = screen.getByRole("radiogroup", { name: "活跃账号高频刷新间隔" });
    expect(within(activeGroup).queryByText("2m")).toBeNull();
    expect(within(activeGroup).queryByText("5m")).toBeNull();
    expect(within(activeGroup).getByText("关闭").getAttribute("aria-checked")).toBe("true");
    expect(within(activeGroup).getByText("15m")).toBeTruthy();

    const autoGroup = screen.getByRole("radiogroup", { name: "后台定时自动刷新间隔" });
    expect(within(autoGroup).queryByText("15m")).toBeNull();
    expect(within(autoGroup).getByText("30m").getAttribute("aria-checked")).toBe("true");

    fireEvent.click(screen.getByTestId("qrs-mode-custom"));
    fireEvent.click(within(activeGroup).getByText("15m"));
    fireEvent.click(screen.getByTestId("qrs-save-btn"));
    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ activeRefreshMinutes: 15, autoRefreshMinutes: 30 }));
    });
  });

  it("displays Antigravity scopeWarning and disables switch on revoked/restricted Codex cards", () => {
    const agWithScopeWarn: AntigravityAccountRecord = {
      id: "ag-warn",
      email: "warn@gmail.com",
      isGcpTos: false,
      tags: [],
      requiresReauth: false,
      scopeWarning: "当前 OAuth 授权缺少 aicode 权限，请重新授权",
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };

    render(
      <AntigravityAccountCard
        account={agWithScopeWarn}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(screen.getByText(/缺少 aicode 权限/)).toBeTruthy();

    const revokedCodex: CodexAccountRecord = {
      id: "cx-revoked",
      email: "revoked@openai.com",
      authMode: "oauth",
      planType: "plus",
      tags: [],
      requiresReauth: true,
      tokenRevoked: true,
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };

    render(
      <CodexAccountCard
        account={revokedCodex}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const cxCard = screen.getByTestId("codex-card-cx-revoked");
    expect(cxCard.textContent).toContain("已撤销");
    const switchBtn = within(cxCard).getByRole("button", { name: /切号/ });
    expect((switchBtn as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows install/installing/upgrade/refresh instead of reauth when agy CLI is missing or outdated", async () => {
    const cliMissingAccount: AntigravityAccountRecord = {
      id: "ag-cli-missing",
      email: "xdd666a@outlook.com",
      isGcpTos: false,
      pendingOAuth: false,
      disabled: false,
      requiresReauth: false,
      errorReason: "ANTIGRAVITY_QUOTA_CLI_REQUIRED",
      quotaError: "后台巡检仅允许官方 agy CLI 查额：未检测到本机 agy CLI，已跳过 HTTP 回退以防风控",
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };

    const onInstall = vi.fn();
    const onRefresh = vi.fn();
    const onReauth = vi.fn();
    const { rerender } = render(
      <AntigravityAccountCard
        account={cliMissingAccount}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        agyCliInstalling={false}
        agyCliReady={false}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onInstallAgyCli={onInstall}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const card = screen.getByTestId("ag-card-ag-cli-missing");
    expect(within(card).queryByText("重新授权")).toBeNull();
    const installBtn = within(card).getByTestId("ag-install-cli-ag-cli-missing");
    expect(installBtn.textContent).toContain("安装");
    fireEvent.click(installBtn);
    expect(onInstall).toHaveBeenCalledTimes(1);
    expect(onReauth).not.toHaveBeenCalled();

    // 安装中状态展示"安装中..."
    rerender(
      <AntigravityAccountCard
        account={cliMissingAccount}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        agyCliInstalling={true}
        agyCliReady={false}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onInstallAgyCli={onInstall}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(within(card).getByTestId("ag-install-cli-ag-cli-missing").textContent).toContain("安装中...");

    // 已安装就绪但卡片尚存旧提示时改为"刷新"
    rerender(
      <AntigravityAccountCard
        account={cliMissingAccount}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        agyCliInstalling={false}
        agyCliReady={true}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onInstallAgyCli={onInstall}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    const refreshBtn = within(card).getByTestId("ag-cli-refresh-ag-cli-missing");
    expect(refreshBtn.textContent).toContain("刷新");
    fireEvent.click(refreshBtn);
    expect(onRefresh).toHaveBeenCalledTimes(1);

    // 版本过旧时展示"升级"而非"重新授权"
    rerender(
      <AntigravityAccountCard
        account={{
          ...cliMissingAccount,
          errorReason: "ANTIGRAVITY_QUOTA_CLI_OUTDATED",
          quotaError: "本机 agy CLI 版本过低（需 >= 1.5.22），请升级后再查额",
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        agyCliInstalling={false}
        agyCliReady={false}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onInstallAgyCli={onInstall}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(within(card).queryByText("重新授权")).toBeNull();
    expect(within(card).getByTestId("ag-install-cli-ag-cli-missing").textContent).toContain("升级");

    // 限流等非授权类错误同样不误显示"重新授权"
    rerender(
      <AntigravityAccountCard
        account={{
          ...cliMissingAccount,
          errorReason: "RATE_LIMITED",
          quotaError: "Google Cloud Code 限流 (HTTP 429)，已进入指数退避冷却",
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={vi.fn()}
        onSwitch={onRefresh}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onInstallAgyCli={onInstall}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(within(card).queryByText("重新授权")).toBeNull();
    expect(within(card).queryByTestId("ag-install-cli-ag-cli-missing")).toBeNull();
  });

  it("reveals dismissed floating installer card and starts agy CLI install when clicking install on account card", async () => {
    const { env, callSpy } = createMockEnv(missingStatus);
    const cliMissingAccount: AntigravityAccountRecord = {
      id: "ag-link",
      email: "link@gmail.com",
      isGcpTos: false,
      pendingOAuth: false,
      disabled: false,
      requiresReauth: false,
      errorReason: "ANTIGRAVITY_QUOTA_CLI_REQUIRED",
      quotaError: "后台巡检仅允许官方 agy CLI 查额：未检测到本机 agy CLI，已跳过 HTTP 回退以防风控",
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };

    const Harness: React.FC = () => {
      const ctrl = useAgyCliController(env, { enabled: true });
      return (
        <div>
          <AntigravityAccountCard
            account={cliMissingAccount}
            isActive={false}
            selected={false}
            isRefreshing={false}
            isSwitching={false}
            privacyMode={false}
            sortable={false}
            nowMs={Date.now()}
            agyCliInstalling={ctrl.busy}
            agyCliReady={ctrl.ready}
            onToggleSelect={vi.fn()}
            onCopyIdentity={vi.fn()}
            onOpenDetail={vi.fn()}
            onOpenModels={vi.fn()}
            onOpenValidation={vi.fn()}
            onSwitch={vi.fn()}
            onRefresh={vi.fn()}
            onReauth={vi.fn()}
            onInstallAgyCli={() => void ctrl.installOrReveal()}
            onEdit={vi.fn()}
            onDelete={vi.fn()}
          />
          <AntigravityCliFloatingCard
            visible={true}
            controller={ctrl}
            onPickManualPath={vi.fn(async () => null)}
            onSaveManualPath={vi.fn(async () => {})}
            onCopyText={vi.fn(async () => {})}
          />
        </div>
      );
    };

    render(
      <AppEnvironmentProvider value={env}>
        <Harness />
      </AppEnvironmentProvider>,
    );

    const floating = await screen.findByTestId("agy-cli-install-floating");
    fireEvent.click(within(floating).getByTestId("agy-cli-floating-dismiss"));
    expect(screen.queryByTestId("agy-cli-install-floating")).toBeNull();

    // 从账号卡点击"安装"，重新唤起悬浮卡并触发后端安装
    fireEvent.click(screen.getByTestId("ag-install-cli-ag-link"));
    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith("aihub.installAgyCli", {});
      expect(screen.getByTestId("agy-cli-install-floating")).toBeTruthy();
      expect(screen.getByTestId("ag-install-cli-ag-link").textContent).toContain("安装中...");
    });
  });

  it("does not mislead VALIDATION_REQUIRED into reauth loop and shows OAuth completion warning with verify actions", () => {
    const onRefresh = vi.fn();
    const onReauth = vi.fn();
    const onOpenValidation = vi.fn();
    const onCopyValidation = vi.fn();

    const validationNoUrl: AntigravityAccountRecord = {
      id: "ag-val-no-url",
      email: "hds666g@gmail.com",
      isGcpTos: false,
      pendingOAuth: false,
      disabled: false,
      requiresReauth: true,
      errorReason: "VALIDATION_REQUIRED",
      quotaError: "Verify your account to continue.",
      quota: {
        subscriptionTier: "FREE",
        isGcpTos: false,
        isForbidden: true,
        stale: true,
        buckets: [],
        models: [],
        updatedAt: 1,
      },
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };

    const { rerender } = render(
      <AntigravityAccountCard
        account={validationNoUrl}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={onOpenValidation}
        onCopyValidation={onCopyValidation}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const card = screen.getByTestId("ag-card-ag-val-no-url");
    expect(within(card).queryByText("重新授权")).toBeNull();
    expect(card.textContent).toContain("重复 OAuth 授权无法解除");
    const refreshAction = within(card).getByTestId("ag-cli-refresh-ag-val-no-url");
    expect(refreshAction.textContent).toContain("验证后刷新");
    fireEvent.click(refreshAction);
    expect(onRefresh).toHaveBeenCalledTimes(1);
    expect(onReauth).not.toHaveBeenCalled();

    // 带 validationUrl 时只显示"去验证 / 复制链接"，不误显示"重新授权"
    rerender(
      <AntigravityAccountCard
        account={{
          ...validationNoUrl,
          validationUrl: "https://accounts.google.com/signin/continue?authuser=hds666g%40gmail.com",
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={onOpenValidation}
        onCopyValidation={onCopyValidation}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(within(card).queryByText("重新授权")).toBeNull();
    expect(within(card).getByText("去验证")).toBeTruthy();
    expect(within(card).getByTestId("ag-copy-validation-ag-val-no-url")).toBeTruthy();

    // 真正的令牌失效 (INVALID_GRANT) 仍保留"重新授权"
    rerender(
      <AntigravityAccountCard
        account={{
          ...validationNoUrl,
          errorReason: "INVALID_GRANT",
          quotaError: "Google 授权已失效 (invalid_grant)，请重新授权",
          disabled: true,
          quota: { ...validationNoUrl.quota!, isForbidden: false },
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={Date.now()}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onOpenValidation={onOpenValidation}
        onCopyValidation={onCopyValidation}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={onReauth}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(within(card).getByTestId("ag-reauth-ag-val-no-url").textContent).toBe("重新授权");

    // ImportWizardDialog 在 OAuth 完成后携带 warning + validationUrl 时应明确警示并提供去验证入口
    const onOpenExternal = vi.fn();
    const onCopyText = vi.fn();
    render(
      <ImportWizardDialog
        open={true}
        initialPlatform="antigravity"
        initialTab="oauth"
        clients={[]}
        oauthSession={{
          platform: "antigravity",
          mode: "browser",
          loginId: "ag_oauth_1",
          authUrl: "https://accounts.google.com/o/oauth2/v2/auth?state=used",
          status: "completed",
          warning: "OAuth 令牌已同步，但该账号仍受 Google Cloud Code 核验限制 (VALIDATION_REQUIRED)。",
          validationUrl: "https://accounts.google.com/signin/continue?authuser=hds666g%40gmail.com",
          expiresAt: Date.now() + 60_000,
        }}
        importingPlatform={null}
        onClose={vi.fn()}
        onPickImportFiles={vi.fn(async () => [])}
        onPreviewImport={vi.fn(async () => ({} as never))}
        onCommitImport={vi.fn(async () => ({} as never))}
        onImportLocal={vi.fn(async () => true)}
        onImportTokens={vi.fn(async () => true)}
        onStartOAuth={vi.fn(async () => null)}
        onSubmitOAuthCallback={vi.fn(async () => true)}
        onCancelOAuth={vi.fn(async () => {})}
        onSaveCodexApiKey={vi.fn(async () => true)}
        onOpenExternal={onOpenExternal}
        onCopyText={onCopyText}
      />,
    );
    expect(screen.getByText("授权已同步，但账号当前受限")).toBeTruthy();
    expect(screen.queryByText("授权成功，账号已同步")).toBeNull();
    expect(screen.queryByText("重开链接")).toBeNull();
    const warningBox = screen.getByTestId("oauth-completed-warning");
    expect(warningBox.textContent).toContain("VALIDATION_REQUIRED");
    fireEvent.click(within(warningBox).getByRole("button", { name: /去验证/ }));
    expect(onOpenExternal).toHaveBeenCalledWith("https://accounts.google.com/signin/continue?authuser=hds666g%40gmail.com");
    fireEvent.click(within(warningBox).getByRole("button", { name: /复制验证链接/ }));
    expect(onCopyText).toHaveBeenCalledWith(
      "https://accounts.google.com/signin/continue?authuser=hds666g%40gmail.com",
      "验证链接（可粘贴到其他浏览器打开）",
    );
  });
});
