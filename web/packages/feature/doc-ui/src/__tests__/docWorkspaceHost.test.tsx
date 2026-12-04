import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, NavigationProvider, type NavigationContextValue } from "@mote/core-navigation";
import { DocPage } from "../DocPage";

function createMockEnv(): AppEnvironment {
  const trace = new Map<string, string>();
  const backend = {
    call: vi.fn(async (method: string) => {
      if (method === "doc.availability") {
        return {
          pdfcpuBuiltin: true,
          paddleOcrReady: true,
          pandocReady: true,
          typstReady: false,
          libreOfficeReady: true,
        };
      }
      return {};
    }),
    isUsingNativeIPC: () => false,
    resolveStreamUrl: (ref: { token: string }) => `/api/local-file/${ref.token}`,
    registerLocalFiles: vi.fn(async () => []),
    stageFile: vi.fn(async () => ({
      token: "tok-1",
      path: "/tmp/file.pdf",
      name: "file.pdf",
      ext: "pdf",
      sizeBytes: 12,
      streamUrl: "/api/local-file/tok-1",
    })),
  };
  const traceManager = {
    get: (k: string) => trace.get(k) ?? "",
    set: (k: string, v: string) => {
      trace.set(k, v);
    },
  };
  return {
    backend: backend as unknown as AppEnvironment["backend"],
    traceManager: traceManager as unknown as AppEnvironment["traceManager"],
  };
}

function createMockNav(): NavigationContextValue {
  return {
    activeRoute: MainRouteIds.doc,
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
}

describe("DocPage immersive 15-workshop host", () => {
  it("renders immersive canvas with local drop-zone ownership, tool switcher, catalog drawer, and 3-slot LRU keep-alive", async () => {
    window.localStorage?.clear?.();
    const env = createMockEnv();
    const nav = createMockNav();

    const { container } = render(
      <AppEnvironmentProvider value={env}>
        <NavigationProvider value={nav}>
          <DocPage />
        </NavigationProvider>
      </AppEnvironmentProvider>,
    );

    const host = screen.getByTestId("doc-workspace-host");
    expect(host.getAttribute("data-mote-local-drop-zone")).toBe("true");
    expect(screen.getByText("PDF 页面工坊")).toBeTruthy();

    // 打开 15 工坊全景目录抽屉，确认原生引擎与全部办公工坊悉数可见
    fireEvent.click(screen.getByTestId("doc-catalog-trigger"));
    expect(await screen.findByTestId("doc-catalog-drawer")).toBeTruthy();
    expect(screen.getByTestId("doc-catalog-card-pdf-watermark-stamp")).toBeTruthy();
    expect(screen.getByTestId("doc-catalog-card-doc-ocr")).toBeTruthy();
    expect(screen.getByTestId("doc-catalog-card-doc-engine-convert")).toBeTruthy();

    // 切至第 2 个工坊：PaddleOCR 离线识字
    fireEvent.click(screen.getByTestId("doc-catalog-card-doc-ocr"));
    await waitFor(() => {
      expect(screen.getByTestId("doc-tool-switcher-trigger").textContent).toContain("PaddleOCR 离线识字");
    });

    // 通过顶栏速切器依次切到 Word 工坊 -> 合同差异比对（验证 LRU 3 槽自动淘汰最早的 pdf-pages）
    fireEvent.click(screen.getByTestId("doc-tool-switcher-trigger"));
    fireEvent.click(await screen.findByTestId("doc-switcher-item-word-studio"));
    await waitFor(() => {
      expect(screen.getByTestId("doc-tool-switcher-trigger").textContent).toContain("Word 文档工坊");
    });

    fireEvent.click(screen.getByTestId("doc-tool-switcher-trigger"));
    fireEvent.click(await screen.findByTestId("doc-switcher-item-doc-diff"));
    await waitFor(() => {
      expect(screen.getByTestId("doc-tool-switcher-trigger").textContent).toContain("合同与文档差异比对");
    });

    const slots = Array.from(container.querySelectorAll("[data-workspace-slot]")).map((el) =>
      el.getAttribute("data-workspace-slot"),
    );
    expect(slots).toEqual(["doc-ocr", "word-studio", "doc-diff"]);
  });
});
