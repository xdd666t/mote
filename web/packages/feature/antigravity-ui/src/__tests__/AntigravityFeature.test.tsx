import React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAIHubSettings,
  type AIHubSnapshot,
  type AgyCLIInstallStatus,
  type AntigravityAccountRecord,
  type LiveQuotaWindowMeta,
} from "@mote/aihub-core";
import { ImportWizardDialog } from "@mote/aihub-transfer";
import { AccountDetailDialog } from "@mote/aihub-workbench";
import {
  AntigravityAccountCard,
  AntigravityCliFloatingCard,
  AntigravityPage,
  antigravityFeatureManifest,
  useAgyCliController,
} from "../index";

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.useRealTimers();
});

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

function createMockAgyEnv(initialStatus: AgyCLIInstallStatus) {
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
      get: vi.fn(() => ""),
      set: vi.fn(),
      setBatch: vi.fn(),
    },
  } as unknown as AppEnvironment;

  return {
    env,
    callSpy,
    setStatus: (next: AgyCLIInstallStatus) => {
      currentStatus = { ...next };
    },
    emit: (event: string, payload: unknown) => {
      listeners.get(event)?.forEach((cb) => cb(payload));
    },
  };
}

const agAccount: AntigravityAccountRecord = {
  id: "ag-1",
  email: "xdd666a@outlook.com",
  isGcpTos: false,
  tags: ["付费"],
  hasRefreshToken: true,
  quota: {
    subscriptionTier: "ULTRA LITE",
    isGcpTos: false,
    isForbidden: false,
    stale: false,
    buckets: [
      { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 92, exhausted: false },
    ],
    models: [
      { name: "claude-opus-4-5-thinking", displayName: "Claude Opus 4.5 (High)", percentage: 100 },
      { name: "gemini-3-flash", displayName: "Gemini 3 Flash", percentage: 100 },
    ],
    updatedAt: 1,
  },
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

describe("Antigravity sidebar feature, card, detail dialog & agy CLI hardening", () => {
  it("declares pinned sidebar manifest and renders AntigravityPage with left sub-tabs", async () => {
    expect(antigravityFeatureManifest.id).toBe("antigravity");
    expect(antigravityFeatureManifest.defaultPinned).toBe(true);
    expect(antigravityFeatureManifest.commandEntries?.length).toBeGreaterThanOrEqual(3);

    const snap: AIHubSnapshot = {
      summary: { totalAccounts: 1, codexCount: 0, antigravityCount: 1, workBuddyCount: 0, healthyAccounts: 1, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 0, workBuddyExpiring: 0, workBuddyCheckedIn: 0, detectedClients: 1 },
      settings: DefaultAIHubSettings,
      clients: [],
      groups: [],
      tags: [],
      activeAccountIds: { antigravity: "ag-1" },
      codexAccounts: [],
      antigravityAccounts: [agAccount],
      workBuddyAccounts: [],
    };
    const env = {
      backend: {
        call: vi.fn(async (m: string) => (m === "aihub.snapshot" ? snap : m === "aihub.agyCliStatus" ? { ...missingStatus, ready: true, state: "ready" } : {})),
        subscribe: vi.fn(() => () => {}),
      },
      traceManager: { get: vi.fn(() => ""), set: vi.fn(), setBatch: vi.fn() },
    } as unknown as AppEnvironment;

    render(
      <AppEnvironmentProvider value={env}>
        <AntigravityPage />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("ag-card-ag-1")).toBeTruthy();
    });
    expect(screen.getByTestId("aihub-toolbar-left").firstElementChild).toBe(
      screen.getByTestId("aihub-platform-subtabs"),
    );
  });

  it("renders AntigravityAccountCard layout, overflow actions, live projection tooltip, and auto-registered AccountDetailDialog", () => {
    const onOpenDetail = vi.fn();
    const onOpenModels = vi.fn();
    const onExport = vi.fn();
    const onRefresh = vi.fn();
    const onEdit = vi.fn();
    const onDelete = vi.fn();
    const onCopyValidation = vi.fn();
    const nowMs = Date.UTC(2026, 11, 6, 7, 0, 0);
    const liveMeta: LiveQuotaWindowMeta = {
      projected: true,
      anchorPercentage: 80,
      anchorFraction: 0.8,
      anchorAtMs: nowMs - 60_000,
      estimatedDropPct: 10,
      deltaCostUsd: 3,
      deltaRequests: 4,
      budgetUsd: 30,
      budgetSource: "calibrated",
      budgetConfidence: "high",
    };

    const { container, rerender } = render(
      <AntigravityAccountCard
        account={{
          ...agAccount,
          quota: {
            ...agAccount.quota!,
            buckets: [
              { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 70, resetAt: nowMs + 3_600_000, exhausted: false, live: liveMeta },
            ],
          },
        }}
        groupName="个人"
        isActive={true}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={nowMs}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={onOpenDetail}
        onOpenModels={onOpenModels}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onCopyValidation={onCopyValidation}
        onExport={onExport}
        onEdit={onEdit}
        onDelete={onDelete}
      />,
    );

    const card = screen.getByTestId("ag-card-ag-1");
    expect(within(card).queryByText("Claude Opus 4.5 (High)")).toBeNull();
    expect(within(card).getByText("5X ULTRA")).toBeTruthy();
    expect(within(card).getByText("70%")).toBeTruthy();
    expect(within(card).queryByText("~70%")).toBeNull();
    expect(container.querySelector('[title*="远端基准 80%"]')).not.toBeNull();

    const tags = within(card).getByTestId("account-card-tags");
    expect(within(tags).getByText("个人")).toBeTruthy();
    expect(within(tags).getByText("#付费")).toBeTruthy();

    fireEvent.click(within(card).getByTestId("ag-export-ag-1"));
    expect(onExport).toHaveBeenCalledTimes(1);
    fireEvent.click(within(card).getByTestId("ag-more-ag-1"));
    fireEvent.click(screen.getByTestId("ag-models-ag-1"));
    expect(onOpenModels).toHaveBeenCalledTimes(1);
    fireEvent.click(within(card).getByTestId("ag-more-ag-1"));
    fireEvent.click(screen.getByRole("menuitem", { name: "查看详情" }));
    expect(onOpenDetail).toHaveBeenCalledTimes(1);
    fireEvent.click(within(card).getByTestId("ag-more-ag-1"));
    fireEvent.click(screen.getByRole("menuitem", { name: "移入回收站" }));
    expect(onDelete).toHaveBeenCalledTimes(1);

    // scopeWarning when not in validation/reauth error state
    rerender(
      <AntigravityAccountCard
        account={{
          ...agAccount,
          requiresReauth: false,
          scopeWarning: "缺少 aicode 权限",
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={nowMs}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onCopyValidation={onCopyValidation}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(within(card).getByText(/缺少 aicode 权限/)).toBeTruthy();

    // Validation & copy link (never misleads VALIDATION_REQUIRED into reauth)
    rerender(
      <AntigravityAccountCard
        account={{
          ...agAccount,
          requiresReauth: true,
          errorReason: "VALIDATION_REQUIRED",
          validationUrl: "https://accounts.google.com/verify?authuser=1",
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={nowMs}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onCopyValidation={onCopyValidation}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(within(card).queryByText("重新授权")).toBeNull();
    fireEvent.click(within(card).getByTestId("ag-copy-validation-ag-1"));
    expect(onCopyValidation).toHaveBeenCalledWith("https://accounts.google.com/verify?authuser=1");

    cleanup();

    // Auto-registered AntigravityDetailBody inside AccountDetailDialog
    const { rerender: rerenderDetail } = render(
      <AccountDetailDialog
        detail={{ platform: "antigravity", record: agAccount }}
        section="models"
        privacyMode={false}
        nowMs={1000}
        onClose={vi.fn()}
        onCopyText={vi.fn()}
        onOpenExternal={vi.fn()}
        onOpenEdit={vi.fn()}
      />,
    );
    expect(screen.getByText("Antigravity 模型配额列表")).toBeTruthy();
    expect(screen.getByText("Claude Opus 4.5 (High)")).toBeTruthy();

    rerenderDetail(
      <AccountDetailDialog
        detail={{ platform: "antigravity", record: agAccount }}
        section="all"
        privacyMode={false}
        nowMs={1000}
        onClose={vi.fn()}
        onCopyText={vi.fn()}
        onOpenExternal={vi.fn()}
        onOpenEdit={vi.fn()}
      />,
    );
    expect(screen.getByText("Antigravity 全量模型与配额详情")).toBeTruthy();
    expect(screen.getByText("GCP Terms of Service")).toBeTruthy();
  });

  it("handles agy CLI missing/install/ready/failed states and OAuth completion validation warning", async () => {
    const { env, callSpy, setStatus, emit } = createMockAgyEnv(missingStatus);
    const onRefreshAfterInstall = vi.fn(async () => {});

    const cliAccount: AntigravityAccountRecord = {
      ...agAccount,
      id: "ag-cli",
      errorReason: "ANTIGRAVITY_QUOTA_CLI_REQUIRED",
      quotaError: "未检测到本机 agy CLI",
    };

    const Harness: React.FC = () => {
      const ctrl = useAgyCliController(env, { enabled: true });
      return (
        <div>
          <AntigravityAccountCard
            account={cliAccount}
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
            onRefreshAfterInstall={onRefreshAfterInstall}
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

    // Clicking install on card reveals floating card & starts installation
    fireEvent.click(screen.getByTestId("ag-install-cli-ag-cli"));
    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith("aihub.installAgyCli", {});
      expect(screen.getByTestId("agy-cli-install-floating")).toBeTruthy();
    });

    setStatus({
      ...missingStatus,
      ready: true,
      state: "ready",
      phase: "installed",
      installedVersion: "1.6.5",
      resolvedPath: "C:\\agy\\agy.exe",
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
      expect(screen.getByTestId("agy-cli-install-floating").textContent).toContain("v1.6.5");
    });

    const onOpenExternal = vi.fn();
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
          authUrl: "https://accounts.google.com/o/oauth2/v2/auth",
          status: "completed",
          warning: "VALIDATION_REQUIRED",
          validationUrl: "https://accounts.google.com/signin/continue?authuser=1",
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
        onCopyText={vi.fn()}
      />,
    );
    const warningBox = screen.getByTestId("oauth-completed-warning");
    fireEvent.click(within(warningBox).getByRole("button", { name: /去验证/ }));
    expect(onOpenExternal).toHaveBeenCalledWith("https://accounts.google.com/signin/continue?authuser=1");
  });
});
