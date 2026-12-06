import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AccountMetaDialog } from "../dialogs/AccountMetaDialog";
import { InstancesPanel } from "@mote/aihub-instances";
import type {
  DeviceFingerprintProfile,
  ManagedInstance,
  ProxyProfileView,
} from "@mote/aihub-core";

afterEach(() => {
  cleanup();
});

const sampleProxy: ProxyProfileView = {
  id: "px_us_1",
  name: "US 静态家宽",
  scheme: "socks5h",
  host: "198.51.100.10",
  port: 1080,
  username: "alice",
  hasPassword: true,
  displayEndpoint: "socks5h://alice:***@198.51.100.10:1080",
  expectedCountry: "US",
  lastProbe: {
    reachable: true,
    latencyMs: 68,
    exitIp: "198.51.100.10",
    countryCode: "US",
    countryMatched: true,
    checkedAt: 1700000000000,
  },
  createdAt: 1,
  updatedAt: 1,
};

const sampleFP: DeviceFingerprintProfile = {
  id: "fp_1",
  name: "主力美区工作机",
  platformHint: "antigravity",
  source: "generated",
  machineId: "a".repeat(64),
  macMachineId: "b".repeat(64),
  devDeviceId: "11111111-2222-4333-8444-555555555555",
  sqmId: "{11111111-2222-4333-8444-555555555555}",
  serviceMachineId: "22222222-3333-4444-8555-666666666666",
  cliMachineId: "33333333-4444-4555-8666-777777777777",
  createdAt: 1,
  updatedAt: 1,
};

const sampleInstance: ManagedInstance = {
  id: "inst_ag_1",
  platform: "antigravity",
  name: "Antigravity 隔离号 #1",
  profileDir: "C:\\Mote\\aihub_instances\\antigravity\\inst_ag_1",
  bindAccountId: "ag_1",
  launchMode: "app",
  targetVariant: "ide",
  extensionsMode: "isolated",
  fingerprintMode: "bound_profile",
  fingerprintId: sampleFP.id,
  fingerprintLabel: sampleFP.name,
  fingerprintShort: "aaaaaaaa",
  proxy: {
    mode: "profile",
    profileId: sampleProxy.id,
    expectedCountry: "US",
    failClosed: true,
    webRtcLeakGuard: true,
    strictDnsGuard: true,
  },
  effectiveProxyLabel: sampleProxy.name,
  lastExitIp: "198.51.100.10",
  lastExitCountry: "US",
  running: true,
  lastPid: 4242,
  isolationWarnings: ["与实例「测试副本」共享同一设备指纹"],
  createdAt: 1,
};

describe("AIHub multi-instance hardening UI", () => {
  it("renders 4-dimension isolation status, warnings, focus/clone actions and Qoder bootstrap", async () => {
    const onFocus = vi.fn(async () => true);
    const onClone = vi.fn(async () => sampleInstance);
    const onBootstrapQoder = vi.fn(async () => true);

    render(
      <InstancesPanel
        platform="antigravity"
        instances={[sampleInstance]}
        proxyProfiles={[sampleProxy]}
        fingerprintProfiles={[sampleFP]}
        codexAccounts={[]}
        antigravityAccounts={[
          {
            id: "ag_1",
            email: "main@gmail.com",
            isGcpTos: false,
            pendingOAuth: false,
            disabled: false,
            requiresReauth: false,
            priority: 0,
            createdAt: 1,
            lastUsedAt: 1,
            lastRefreshedAt: 1,
          },
        ]}
        workBuddyAccounts={[]}
        privacyMode={false}
        busyInstanceId={null}
        batchBusy={false}
        onUpsertInstance={vi.fn(async () => sampleInstance)}
        onDeleteInstance={vi.fn(async () => true)}
        onStartInstance={vi.fn(async () => true)}
        onStopInstance={vi.fn(async () => true)}
        onStopAll={vi.fn(async () => {})}
        onFocusInstanceWindow={onFocus}
        onCloneInstance={onClone}
        onOpenDir={vi.fn()}
        onPickDirectory={vi.fn(async () => null)}
      />,
    );

    const card = screen.getByTestId("instance-card-inst_ag_1");
    expect(card.textContent).toContain("Antigravity 隔离号 #1");
    expect(card.textContent).toContain("PID 4242");
    expect(card.textContent).toContain("IDE");
    expect(card.textContent).toContain("主力美区工作机");
    expect(card.textContent).toContain("US 静态家宽 [US]");
    expect(card.textContent).toContain("Fail-Closed");
    expect(card.textContent).toContain("独立扩展");
    expect(card.textContent).toContain("共享同一设备指纹");

    fireEvent.click(screen.getByRole("button", { name: "聚焦" }));
    await waitFor(() => expect(onFocus).toHaveBeenCalledWith("inst_ag_1"));

    fireEvent.click(screen.getByLabelText("克隆实例 Antigravity 隔离号 #1"));
    await waitFor(() => expect(onClone).toHaveBeenCalledWith("inst_ag_1"));

    cleanup();

    // Qoder 未就绪实例显示「一键初始化」
    const qoderInst: ManagedInstance = {
      id: "inst_qd_1",
      platform: "qoder",
      name: "Qoder 新实例",
      profileDir: "C:\\Mote\\aihub_instances\\qoder\\inst_qd_1",
      launchMode: "app",
      localStateReady: false,
      running: false,
      createdAt: 1,
    };
    render(
      <InstancesPanel
        platform="qoder"
        instances={[qoderInst]}
        codexAccounts={[]}
        antigravityAccounts={[]}
        workBuddyAccounts={[]}
        privacyMode={false}
        busyInstanceId={null}
        batchBusy={false}
        onUpsertInstance={vi.fn(async () => qoderInst)}
        onDeleteInstance={vi.fn(async () => true)}
        onStartInstance={vi.fn(async () => true)}
        onStopInstance={vi.fn(async () => true)}
        onStopAll={vi.fn(async () => {})}
        onBootstrapQoderInstance={onBootstrapQoder}
        onOpenDir={vi.fn()}
        onPickDirectory={vi.fn(async () => null)}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "一键初始化" }));
    await waitFor(() => expect(onBootstrapQoder).toHaveBeenCalledWith("inst_qd_1"));
  });

  it("opens 3-tab InstanceEditorDialog, tests proxy exit IP and submits full isolation payload", async () => {
    const onUpsertInstance = vi.fn(async () => sampleInstance);
    const onProbeProxyBinding = vi.fn(async () => ({
      reachable: true,
      latencyMs: 42,
      exitIp: "198.51.100.10",
      countryCode: "US",
      countryMatched: true,
      checkedAt: Date.now(),
    }));

    render(
      <InstancesPanel
        platform="trae"
        instances={[]}
        proxyProfiles={[sampleProxy]}
        fingerprintProfiles={[sampleFP]}
        codexAccounts={[]}
        antigravityAccounts={[]}
        workBuddyAccounts={[]}
        privacyMode={false}
        busyInstanceId={null}
        batchBusy={false}
        onUpsertInstance={onUpsertInstance}
        onDeleteInstance={vi.fn(async () => true)}
        onStartInstance={vi.fn(async () => true)}
        onStopInstance={vi.fn(async () => true)}
        onStopAll={vi.fn(async () => {})}
        onProbeProxyBinding={onProbeProxyBinding}
        onOpenDir={vi.fn()}
        onPickDirectory={vi.fn(async () => null)}
      />,
    );

    fireEvent.click(screen.getByTestId("instance-create-btn"));
    // 切换至设备指纹 Tab
    fireEvent.click(screen.getByTestId("inst-tab-fp"));
    fireEvent.change(screen.getByLabelText("设备指纹策略"), { target: { value: "bound_profile" } });
    fireEvent.change(screen.getByLabelText("选择指纹档案"), { target: { value: sampleFP.id } });

    // 切换至代理与防泄露 Tab
    fireEvent.click(screen.getByTestId("inst-tab-proxy"));
    fireEvent.change(screen.getByLabelText("代理路由策略"), { target: { value: "profile" } });
    fireEvent.change(screen.getByLabelText("代理池节点"), { target: { value: sampleProxy.id } });
    fireEvent.click(screen.getByRole("switch", { name: "Fail-Closed 门禁" }));
    fireEvent.click(screen.getByRole("switch", { name: "严格远端 DNS" }));

    fireEvent.click(screen.getByTestId("instance-probe-proxy-btn"));
    await waitFor(() => expect(onProbeProxyBinding).toHaveBeenCalledTimes(1));

    fireEvent.click(screen.getByTestId("instance-editor-save-btn"));
    await waitFor(() => {
      expect(onUpsertInstance).toHaveBeenCalledWith(
        expect.objectContaining({
          platform: "trae",
          fingerprintMode: "bound_profile",
          fingerprintId: sampleFP.id,
          proxy: expect.objectContaining({
            mode: "profile",
            profileId: sampleProxy.id,
            failClosed: true,
            strictDnsGuard: true,
            webRtcLeakGuard: true,
          }),
        }),
      );
    });
  });

  it("manages encrypted ProxyPoolDialog and FingerprintVaultDialog from InstancesPanel", async () => {
    const onUpsertProxy = vi.fn(async () => sampleProxy);
    const onGenerateFP = vi.fn(async () => sampleFP);

    render(
      <InstancesPanel
        platform="cursor"
        instances={[]}
        proxyProfiles={[sampleProxy]}
        fingerprintProfiles={[sampleFP]}
        codexAccounts={[]}
        antigravityAccounts={[]}
        workBuddyAccounts={[]}
        privacyMode={false}
        busyInstanceId={null}
        batchBusy={false}
        onUpsertInstance={vi.fn(async () => sampleInstance)}
        onDeleteInstance={vi.fn(async () => true)}
        onStartInstance={vi.fn(async () => true)}
        onStopInstance={vi.fn(async () => true)}
        onStopAll={vi.fn(async () => {})}
        onUpsertProxyProfile={onUpsertProxy}
        onGenerateFingerprintProfile={onGenerateFP}
        onOpenDir={vi.fn()}
        onPickDirectory={vi.fn(async () => null)}
      />,
    );

    fireEvent.click(screen.getByTestId("instance-open-proxy-pool-btn"));
    expect(screen.getByTestId("proxy-profile-item-px_us_1").textContent).toContain("US 静态家宽");
    fireEvent.change(screen.getByPlaceholderText("如：US 静态家宽 #1"), { target: { value: "JP 住宅 IP" } });
    fireEvent.change(screen.getByPlaceholderText("socks5h://user:pass@1.2.3.4:1080"), {
      target: { value: "socks5h://u:p@203.0.113.9:1080" },
    });
    fireEvent.click(screen.getByTestId("proxy-save-btn"));
    await waitFor(() =>
      expect(onUpsertProxy).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "JP 住宅 IP",
          rawUrl: "socks5h://u:p@203.0.113.9:1080",
          scheme: "socks5h",
          host: "203.0.113.9",
          port: 1080,
        }),
      ),
    );

    fireEvent.click(screen.getByRole("button", { name: "完成" }));

    fireEvent.click(screen.getByTestId("instance-open-fp-vault-btn"));
    expect(screen.getByTestId("fingerprint-item-fp_1").textContent).toContain("主力美区工作机");
    fireEvent.click(screen.getByTestId("fingerprint-generate-btn"));
    await waitFor(() => expect(onGenerateFP).toHaveBeenCalled());
  });

  it("AccountMetaDialog saves per-account proxy and sticky fingerprint bindings", async () => {
    const onSaveMeta = vi.fn(async () => true);
    const onSaveProxy = vi.fn(async () => true);
    const onSaveFP = vi.fn(async () => true);

    render(
      <AccountMetaDialog
        target={{ platform: "codex", id: "cx_1", label: "cx@openai.com", notes: "", tags: [], groupId: "" }}
        groups={[]}
        proxyProfiles={[sampleProxy]}
        fingerprintProfiles={[sampleFP]}
        onClose={vi.fn()}
        onSaveMeta={onSaveMeta}
        onSaveCodexApiKey={vi.fn(async () => true)}
        onSaveAccountProxy={onSaveProxy}
        onSaveAccountFingerprint={onSaveFP}
      />,
    );

    fireEvent.change(screen.getByLabelText("账号绑定代理"), { target: { value: `profile:${sampleProxy.id}` } });
    fireEvent.change(screen.getByLabelText("账号绑定设备指纹"), { target: { value: sampleFP.id } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));

    await waitFor(() => {
      expect(onSaveMeta).toHaveBeenCalled();
      expect(onSaveProxy).toHaveBeenCalledWith("codex", "cx_1", { mode: "profile", profileId: sampleProxy.id });
      expect(onSaveFP).toHaveBeenCalledWith("codex", "cx_1", sampleFP.id);
    });
  });
});
