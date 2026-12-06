import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, createMoteQueryClient, type AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteOverlayProvider, MoteThemeProvider, moteToast } from "@mote/core-design-system";
import { clearSmartSniffRules, sniffSmartText } from "@mote/core-foundation";
import {
  analyzeDroppedFiles,
  clearFeatureManifests,
  getFileTrayTargets,
  getRegisteredCommandEntries,
  getRegisteredRoutes,
  NavigationProvider,
  subscribePurgedFeatureRoutes,
  type NavigationContextValue,
} from "@mote/core-navigation";
import {
  BoundlessToolboxSection,
  BoundlessWorkshopHost,
  clearBoundlessRegisteredRoutes,
  parseBoundlessStatusSnapshot,
  syncBoundlessSnapshotToRegistry,
  type BoundlessStatusSnapshot,
} from "../index";

const SAMPLE_SNAPSHOT: BoundlessStatusSnapshot = parseBoundlessStatusSnapshot({
  installed: true,
  running: true,
  mode: "local-dir",
  sourcePath: "D:/Develop/GitHub/boundless/dist/pack",
  endpointUrl: "http://127.0.0.1:18280",
  sessionToken: "secret-token-xyz",
  version: "0.1.0",
  nativeBackend: true,
  enabledWorkshops: ["vision", "doc", "media", "sysgeek", "engines"],
  managedDir: "C:/mote/boundless",
  manifest: {
    protocolVersion: "1.0",
    moduleId: "boundless",
    moduleName: "无界工坊 (Boundless)",
    version: "0.1.0",
    capabilities: { nativeBackend: true, fileStream: true, engineHub: true },
    runtimeEntryUrl: "/",
    workshops: [
      {
        id: "vision",
        label: "视觉工坊",
        shortLabel: "视觉",
        description: "图片处理与 OCR",
        iconKey: "image",
        order: 10,
        defaultPinned: false,
        requiresNativeBackend: false,
        keywords: ["image", "ocr"],
        entryPath: "/?workshop=vision",
        dropRules: [
          {
            id: "vision-img",
            matchKinds: ["image"],
            titleTemplate: "送往视觉工坊处理 {count} 张图片",
            subtitle: "压缩转换去底",
            badge: "视觉",
          },
        ],
        smartSniffPresets: ["path-image"],
      },
      {
        id: "doc",
        label: "文档与 Office 工坊",
        shortLabel: "Office",
        description: "PDF 与 Office 深度处理",
        iconKey: "file-text",
        order: 20,
        defaultPinned: false,
        requiresNativeBackend: false,
        keywords: ["pdf", "docx"],
        entryPath: "/?workshop=doc",
        commandEntries: [
          {
            id: "doc-word",
            label: "Word 深度工坊",
            description: "处理 docx",
            category: "文档工坊",
            keywords: ["word", "docx"],
            targetRoute: "doc",
            subTab: "word-studio",
          },
        ],
        fileTrayRules: [
          { matchKinds: ["pdf", "office"], subTab: "auto-doc", label: "文档与 Office 工坊" },
        ],
        smartSniffPresets: ["path-doc"],
      },
      {
        id: "sysgeek",
        label: "系统与极客",
        shortLabel: "系统极客",
        description: "开发编解码与文件工具",
        iconKey: "terminal",
        order: 40,
        defaultPinned: false,
        requiresNativeBackend: false,
        keywords: ["jwt", "json"],
        entryPath: "/?workshop=sysgeek",
        smartSniffPresets: ["jwt", "json", "timestamp", "cron"],
      },
    ],
  },
});

describe("Boundless Host Fusion Bridge", () => {
  beforeEach(() => {
    clearBoundlessRegisteredRoutes(false);
    clearSmartSniffRules();
    clearFeatureManifests();
  });

  it("dynamically registers workshops, commands, drop/tray matchers, and purges cleanly on uninstall", () => {
    const purged: string[] = [];
    const unsubPurge = subscribePurgedFeatureRoutes((ids) => {
      purged.push(...ids);
    });

    syncBoundlessSnapshotToRegistry(SAMPLE_SNAPSHOT);

    const routes = getRegisteredRoutes();
    expect(routes.map((r) => r.id)).toContain("vision");
    expect(routes.map((r) => r.id)).toContain("doc");
    expect(routes.map((r) => r.id)).toContain("sysgeek");
    expect(routes.find((r) => r.id === "doc")?.sourceBadge).toBe("无界");
    expect(getRegisteredCommandEntries().some((c) => c.id === "doc-word")).toBe(true);

    const dropped = analyzeDroppedFiles(["photo.png"]);
    expect(dropped.suggestions.some((s) => s.targetRoute === "vision")).toBe(true);

    const tray = getFileTrayTargets([
      {
        token: "t1",
        path: "D:/a.docx",
        name: "a.docx",
        ext: "docx",
        sizeBytes: 100,
        mimeType: "application/octet-stream",
        streamUrl: "",
        addedAt: 1,
      },
    ]);
    expect(tray.some((t) => t.route === "doc" && t.subTab === "word-studio")).toBe(true);

    const jwt = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJib3VuZGxlc3MifQ.sig";
    expect(sniffSmartText(jwt)[0]?.targetRoute).toBe("sysgeek");

    // 模拟用户彻底卸载无界模块
    syncBoundlessSnapshotToRegistry(
      parseBoundlessStatusSnapshot({
        installed: false,
        running: false,
        mode: "uninstalled",
      }),
    );

    expect(getRegisteredRoutes().map((r) => r.id)).not.toContain("vision");
    expect(getRegisteredRoutes().map((r) => r.id)).not.toContain("doc");
    expect(purged).toEqual(expect.arrayContaining(["vision", "doc", "sysgeek"]));
    expect(sniffSmartText(jwt)).toEqual([]);

    unsubPurge();
  });

  it("completes Boundless Protocol v1 postMessage handshake without leaking token in URL", async () => {
    const mockPostMessage = vi.fn();
    const fakeIframeWindow = { postMessage: mockPostMessage } as unknown as Window;

    const env = {
      backend: {
        call: vi.fn(async () => ({})),
        subscribe: vi.fn(() => () => {}),
        resolveStreamUrl: (f: { streamUrl: string }) => f.streamUrl,
      },
      traceManager: { get: () => "", set: () => {} },
      queryClient: createMoteQueryClient(),
    } as unknown as AppEnvironment;

    const nav: NavigationContextValue = {
      activeRoute: "vision",
      navigate: vi.fn(),
      highlightEngineId: null,
      clearHighlightEngine: vi.fn(),
      openJobDrawer: vi.fn(),
      openCommandPalette: vi.fn(),
      openFileTray: vi.fn(),
      fileTray: [],
      addToFileTray: vi.fn(),
      removeFromFileTray: vi.fn(),
      clearFileTray: vi.fn(),
      pendingRelay: null,
      relayToWorkshop: vi.fn(),
      consumeRelay: vi.fn(() => null),
    };

    const ws = SAMPLE_SNAPSHOT.manifest!.workshops[0]!;
    render(
      <AppEnvironmentProvider value={env}>
        <MoteThemeProvider>
          <MoteOverlayProvider>
            <NavigationProvider value={nav}>
              <BoundlessWorkshopHost
                workshop={ws}
                endpointUrl="http://127.0.0.1:18280"
                sessionToken="secret-token-xyz"
                nativeBackend
              />
            </NavigationProvider>
          </MoteOverlayProvider>
        </MoteThemeProvider>
      </AppEnvironmentProvider>,
    );

    const iframe = screen.getByTitle("视觉工坊") as HTMLIFrameElement;
    expect(iframe.src).toContain("http://127.0.0.1:18280/");
    expect(iframe.src).toContain("workshop=vision");
    expect(iframe.src).toContain("embedded=1");
    expect(iframe.src).not.toContain("secret-token-xyz");

    const parsedUrl = new URL(iframe.src);
    const channel = parsedUrl.searchParams.get("channel")!;
    expect(channel).toBeTruthy();

    Object.defineProperty(iframe, "contentWindow", {
      value: fakeIframeWindow,
      configurable: true,
    });

    window.dispatchEvent(
      new MessageEvent("message", {
        origin: "http://127.0.0.1:18280",
        source: fakeIframeWindow,
        data: { type: "boundless:ready", channel, workshopId: "vision" },
      }),
    );

    await waitFor(() => {
      expect(mockPostMessage).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "boundless:init",
          protocolVersion: "1.0",
          channel,
          sessionToken: "secret-token-xyz",
          nativeBackend: true,
          active: true,
        }),
        "http://127.0.0.1:18280",
      );
    });
  });

  it("never renders lastError inline inside BoundlessToolboxSection and surfaces errors via toast only", async () => {
    const errorToastSpy = vi.spyOn(moteToast, "error").mockImplementation(() => "t1");
    const env = {
      backend: {
        call: vi.fn(async (method: string) => {
          if (method === "boundless.status") {
            return {
              installed: false,
              running: false,
              mode: "uninstalled",
              lastError: "旧的错误文本不应直接显示在卡片内",
            };
          }
          if (method === "boundless.install") {
            throw new Error("未找到远程安装包");
          }
          return {};
        }),
        subscribe: vi.fn(() => () => {}),
        resolveStreamUrl: (f: { streamUrl: string }) => f.streamUrl,
      },
      traceManager: { get: () => "", set: () => {} },
      queryClient: createMoteQueryClient(),
    } as unknown as AppEnvironment;

    render(
      <AppEnvironmentProvider value={env}>
        <MoteThemeProvider>
          <MoteOverlayProvider>
            <BoundlessToolboxSection />
          </MoteOverlayProvider>
        </MoteThemeProvider>
      </AppEnvironmentProvider>,
    );

    const section = await screen.findByTestId("boundless-toolbox-section");
    await waitFor(() => {
      expect(env.backend.call).toHaveBeenCalledWith("boundless.status", {});
    });
    expect(section.textContent).not.toContain("旧的错误文本不应直接显示在卡片内");

    fireEvent.click(screen.getByTestId("boundless-install-btn"));
    await waitFor(() => {
      expect(errorToastSpy).toHaveBeenCalledWith(
        "操作失败：未找到远程安装包",
        expect.objectContaining({ tone: "error" }),
      );
    });
    expect(section.textContent).not.toContain("未找到远程安装包");
    errorToastSpy.mockRestore();
  });

  it("purges legacy Boundless pinned routes on fresh install while preserving explicit later pins", () => {
    const purgedBatches: Array<readonly string[]> = [];
    const unsubPurge = subscribePurgedFeatureRoutes((ids) => {
      purgedBatches.push(ids);
    });
    const ackSpy = vi.fn();

    const firstInstallSnap = parseBoundlessStatusSnapshot({
      ...SAMPLE_SNAPSHOT,
      installId: "inst-001",
      needsInitialPinReset: true,
    });

    syncBoundlessSnapshotToRegistry(firstInstallSnap, ackSpy);
    expect(purgedBatches.length).toBe(1);
    expect(purgedBatches[0]).toEqual(
      expect.arrayContaining(["vision", "doc", "media", "sysgeek", "engines"]),
    );
    expect(ackSpy).toHaveBeenCalledTimes(1);
    expect(ackSpy).toHaveBeenCalledWith("inst-001");
    expect(getRegisteredRoutes().map((r) => r.id)).toContain("vision");

    // 已完成初次重置确认后的重启加载：不再触发 purgePinned，保留用户后来手动固定的工坊
    purgedBatches.length = 0;
    const subsequentBootSnap = parseBoundlessStatusSnapshot({
      ...SAMPLE_SNAPSHOT,
      installId: "inst-001",
      needsInitialPinReset: false,
    });
    syncBoundlessSnapshotToRegistry(subsequentBootSnap, ackSpy);
    expect(purgedBatches).toEqual([]);
    expect(ackSpy).toHaveBeenCalledTimes(1);

    unsubPurge();
  });

  it("shows update pill, opens upgrade dialog, handles active-job force confirm, and renders download progress", async () => {
    let upgradeAttempt = 0;
    const listeners: Array<(payload: unknown) => void> = [];
    const callMock = vi.fn(async (method: string, params?: Record<string, unknown>) => {
      if (method === "boundless.status") {
        return {
          ...SAMPLE_SNAPSHOT,
          mode: "managed",
          update: {
            phase: "available",
            currentVersion: "0.1.0",
            latestVersion: "0.2.0",
            hasUpdate: true,
            canDirectUpgrade: true,
            updateSource: "github",
            releaseNotes: "支持事务升级与失败自动回滚",
            assetSizeBytes: 24 * 1024 * 1024,
          },
        };
      }
      if (method === "boundless.upgrade") {
        upgradeAttempt += 1;
        if (!params?.force) {
          throw new Error("BOUNDLESS_ACTIVE_JOBS: 无界工坊当前有正在运行的后台任务");
        }
        return {
          ...SAMPLE_SNAPSHOT,
          mode: "managed",
          version: "0.2.0",
          update: {
            phase: "idle",
            currentVersion: "0.2.0",
            latestVersion: "0.2.0",
            hasUpdate: false,
            canDirectUpgrade: true,
          },
        };
      }
      return {};
    });

    const env = {
      backend: {
        call: callMock,
        subscribe: vi.fn((_topic: string, cb: (payload: unknown) => void) => {
          listeners.push(cb);
          return () => {};
        }),
        resolveStreamUrl: (f: { streamUrl: string }) => f.streamUrl,
      },
      traceManager: { get: () => "", set: () => {} },
      queryClient: createMoteQueryClient(),
    } as unknown as AppEnvironment;

    render(
      <AppEnvironmentProvider value={env}>
        <MoteThemeProvider>
          <MoteOverlayProvider>
            <BoundlessToolboxSection />
          </MoteOverlayProvider>
        </MoteThemeProvider>
      </AppEnvironmentProvider>,
    );

    const upgradeBtn = await screen.findByTestId("boundless-upgrade-btn");
    expect(upgradeBtn.textContent).toContain("v0.2.0");

    fireEvent.click(upgradeBtn);
    const dialog = await screen.findByTestId("boundless-upgrade-dialog");
    expect(dialog.textContent).toContain("支持事务升级与失败自动回滚");

    // 首次点击触发活跃任务拦截，弹出二次强制确认框
    fireEvent.click(screen.getByTestId("boundless-confirm-upgrade-btn"));
    const forceBtn = await screen.findByText("强制升级");
    expect(upgradeAttempt).toBe(1);

    // 确认强制升级，透传 force: true 并完成升级
    fireEvent.click(forceBtn);
    await waitFor(() => {
      expect(callMock).toHaveBeenCalledWith(
        "boundless.upgrade",
        expect.objectContaining({ force: true }),
      );
    });

    // 模拟广播下载进度：顶部条展示实时进度条且绝不内联渲染错误
    for (const cb of listeners) {
      cb({
        ...SAMPLE_SNAPSHOT,
        mode: "managed",
        update: {
          phase: "downloading",
          progressPercent: 45,
          downloadedBytes: 10 * 1024 * 1024,
          totalBytes: 22 * 1024 * 1024,
          error: "不应内联展示的错误",
        },
      });
    }
    const bar = await screen.findByTestId("boundless-progress-bar");
    expect(bar).toBeTruthy();
    expect(bar.className).toContain("absolute");
    expect(bar.className).toContain("pointer-events-none");
    expect(screen.getByTestId("boundless-toolbox-section").textContent).toContain("45%");
    expect(screen.getByTestId("boundless-toolbox-section").textContent).not.toContain("不应内联展示的错误");
  });
});
