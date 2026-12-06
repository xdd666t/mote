import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteThemeProvider } from "@mote/core-design-system";
import { SettingsPage } from "../SettingsPage";

afterEach(() => {
  cleanup();
});

function createSettingsMockEnv() {
  const traceMap = new Map<string, string>();
  const listeners = new Set<() => void>();
  const callSpy = vi.fn(async (method: string) => {
    switch (method) {
      case "settings.snapshot":
        return {
          appVersion: "0.2.0",
          dataDir: "C:\\Users\\test\\AppData\\Local\\Mote",
          enginesDir: "C:\\Users\\test\\AppData\\Local\\Mote\\engines",
          backupsDir: "C:\\Users\\test\\AppData\\Local\\Mote\\backups",
          settings: {
            appearance: { themeMode: "light", accentColor: "#2563EB", fontSize: 14, uiScale: 100 },
            behavior: { closeToTray: true, openAtLogin: false, downloadMirrorPrefix: "" },
          },
        };
      case "updater.status":
        return { currentVersion: "0.2.0", phase: "Idle", updateEnabled: false };
      case "webdav.snapshot":
        return {
          config: {
            enabled: true,
            autoSync: false,
            url: "https://dav.jianguoyun.com/dav",
            username: "alice@example.com",
            remoteDir: "MoteBackups",
            retentionDays: 30,
            intervalHours: 24,
            hasPassword: true,
            hasSyncPassphrase: false,
          },
          operation: "idle",
          deviceName: "DEV-PC",
        };
      default:
        return {};
    }
  });

  const topicListeners = new Map<string, Set<(payload: unknown) => void>>();
  const env = {
    backend: {
      call: callSpy,
      subscribe: vi.fn((topic: string, handler: (payload: unknown) => void) => {
        if (!topicListeners.has(topic)) topicListeners.set(topic, new Set());
        topicListeners.get(topic)!.add(handler);
        return () => {
          topicListeners.get(topic)?.delete(handler);
        };
      }),
    },
    traceManager: {
      get: (key: string) => traceMap.get(key) ?? "",
      set: (key: string, value: string) => {
        traceMap.set(key, value);
        listeners.forEach((fn) => fn());
      },
      subscribe: (fn: () => void) => {
        listeners.add(fn);
        return () => {
          listeners.delete(fn);
        };
      },
    },
  } as unknown as AppEnvironment;

  const emitTopic = (topic: string, payload: unknown) => {
    topicListeners.get(topic)?.forEach((fn) => fn(payload));
  };

  return { env, callSpy, emitTopic };
}

describe("SettingsPage backup sub-tabs", () => {
  it("places WebDAV alone on the left tab and local backup sections on the right tab", async () => {
    const { env } = createSettingsMockEnv();

    render(
      <MoteThemeProvider>
        <AppEnvironmentProvider value={env}>
          <SettingsPage />
        </AppEnvironmentProvider>
      </MoteThemeProvider>,
    );

    fireEvent.click(screen.getByTestId("settings-tab-backup"));

    const webdavTab = await screen.findByTestId("backup-subtab-webdav");
    const localTab = screen.getByTestId("backup-subtab-local");

    // 左边 WebDAV 默认激活，单独展示 WebDAV 内容
    expect(webdavTab.getAttribute("aria-selected")).toBe("true");
    expect(localTab.getAttribute("aria-selected")).toBe("false");
    expect(await screen.findByText("WebDAV 云端加密同步")).toBeTruthy();
    expect(await screen.findByTestId("webdav-url-input")).toBeTruthy();
    expect(screen.queryByTestId("settings-local-backup-section")).toBeNull();
    expect(screen.queryByText("本地数据目录")).toBeNull();

    // 切到右边 Tab 展示本地数据目录、加密导出与导入恢复
    fireEvent.click(localTab);

    await waitFor(() => {
      expect(localTab.getAttribute("aria-selected")).toBe("true");
      expect(screen.queryByText("WebDAV 云端加密同步")).toBeNull();
      expect(screen.getByTestId("settings-local-backup-section")).toBeTruthy();
      expect(screen.getByText("本地数据目录")).toBeTruthy();
      expect(screen.getByText("加密备份与单文件离线 HTML 解密器")).toBeTruthy();
      expect(screen.getByText("导入与恢复备份（恢复前强制校验预览）")).toBeTruthy();
    });

    // 切回左边 WebDAV Tab
    fireEvent.click(webdavTab);
    await waitFor(() => {
      expect(screen.getByText("WebDAV 云端加密同步")).toBeTruthy();
      expect(screen.queryByTestId("settings-local-backup-section")).toBeNull();
    });
  });

  it("syncs appearance theme mode when settings.updated is broadcast externally", async () => {
    const { env, emitTopic } = createSettingsMockEnv();

    render(
      <MoteThemeProvider>
        <AppEnvironmentProvider value={env}>
          <SettingsPage />
        </AppEnvironmentProvider>
      </MoteThemeProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("theme-mode-light").style.border).toContain("var(--mote-accent-ring)");
    });

    emitTopic("settings.updated", {
      appVersion: "0.2.0",
      dataDir: "C:\\Users\\test\\AppData\\Local\\Mote",
      enginesDir: "C:\\Users\\test\\AppData\\Local\\Mote\\engines",
      backupsDir: "C:\\Users\\test\\AppData\\Local\\Mote\\backups",
      settings: {
        appearance: { themeMode: "dark", accentColor: "#2563EB", fontSize: 14, uiScale: 100 },
        behavior: { closeToTray: true, openAtLogin: false, downloadMirrorPrefix: "" },
      },
    });

    await waitFor(() => {
      expect(screen.getByTestId("theme-mode-dark").style.border).toContain("var(--mote-accent-ring)");
      expect(screen.getByTestId("theme-mode-light").style.border).not.toContain("var(--mote-accent-ring)");
    });
  });

  it("keeps encrypted backup password input open for retry when wrong password is entered", async () => {
    const { env, callSpy } = createSettingsMockEnv();
    callSpy.mockImplementation(async (method: string, params?: Record<string, unknown>) => {
      if (method === "settings.snapshot") {
        return {
          appVersion: "0.2.0",
          dataDir: "C:\\Mote",
          enginesDir: "C:\\Mote\\engines",
          backupsDir: "C:\\Mote\\backups",
          settings: {
            appearance: { themeMode: "light", accentColor: "#2563EB", fontSize: 14, uiScale: 100 },
            behavior: { closeToTray: true, openAtLogin: false, downloadMirrorPrefix: "" },
          },
        };
      }
      if (method === "updater.status") return { currentVersion: "0.2.0", phase: "Idle", updateEnabled: false };
      if (method === "settings.previewBackup") {
        if (!params?.passphrase) {
          return {
            path: "C:\\Mote\\backups\\sample.mote.enc.json",
            fileName: "sample.mote.enc.json",
            sizeBytes: 1024,
            encrypted: true,
            needsPassword: true,
            format: "mote-encrypted-backup-v1",
            hasSettings: false,
            accountCount: 0,
            mcpCount: 0,
          };
        }
        if (params.passphrase === "wrong") {
          throw new Error("主密码错误或密文已损坏，解密失败");
        }
        return {
          path: "C:\\Mote\\backups\\sample.mote.enc.json",
          fileName: "sample.mote.enc.json",
          sizeBytes: 1024,
          encrypted: true,
          needsPassword: false,
          format: "mote-encrypted-backup-v1",
          hasSettings: true,
          accountCount: 2,
          mcpCount: 0,
        };
      }
      return {};
    });

    render(
      <MoteThemeProvider>
        <AppEnvironmentProvider value={env}>
          <SettingsPage />
        </AppEnvironmentProvider>
      </MoteThemeProvider>,
    );

    fireEvent.click(screen.getByTestId("settings-tab-backup"));
    fireEvent.click(await screen.findByTestId("backup-subtab-local"));

    const pathInput = screen.getByPlaceholderText(/\.mote\.enc\.json/);
    fireEvent.change(pathInput, { target: { value: "C:\\Mote\\backups\\sample.mote.enc.json" } });
    fireEvent.click(screen.getByText("校验预览"));

    const pwdInput = await screen.findByPlaceholderText(/解密预览/);
    fireEvent.change(pwdInput, { target: { value: "wrong" } });
    fireEvent.click(screen.getByText("验证解密"));

    await waitFor(() => {
      expect(screen.getByText("主密码错误或密文已损坏，解密失败")).toBeTruthy();
      expect(screen.getByPlaceholderText(/解密预览/)).toBeTruthy();
    });

    fireEvent.change(screen.getByPlaceholderText(/解密预览/), { target: { value: "correct" } });
    fireEvent.click(screen.getByText("验证解密"));

    await waitFor(() => {
      expect(screen.getByText("已解密验证")).toBeTruthy();
    });
  });
});
