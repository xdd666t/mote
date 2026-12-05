import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { FloatingCardApp } from "../floating/FloatingCardApp";

afterEach(() => {
  cleanup();
});

function createFloatingEnv(initialOpacity = 1.0) {
  let cardState = {
    visible: true,
    alwaysOnTop: true,
    opacity: initialOpacity,
    supported: true,
  };
  let effectiveOpacity = initialOpacity;

  const callSpy = vi.fn(async (method: string, params: Record<string, unknown> = {}) => {
    switch (method) {
      case "aihub.floatingCardStatus":
        return { ...cardState };
      case "aihub.setFloatingCardOptions": {
        if (typeof params.alwaysOnTop === "boolean") {
          cardState = { ...cardState, alwaysOnTop: params.alwaysOnTop };
        }
        if (typeof params.opacity === "number") {
          cardState = { ...cardState, opacity: params.opacity };
        }
        const hoverOpaque = Boolean(params.hoverOpaque);
        effectiveOpacity = hoverOpaque ? 1.0 : cardState.opacity;
        return { ...cardState };
      }
      case "aihub.snapshot":
        return {
          codexAccounts: [],
          antigravityAccounts: [],
          workBuddyAccounts: [],
          groups: [],
          instances: [],
          wakeupTasks: [],
          activeAccountIds: {},
          settings: {
            privacyMode: false,
            autoRefreshMinutes: 0,
            lowQuotaThreshold: 20,
            defaultPlatform: "codex",
          },
          summary: {
            totalAccounts: 0,
            codexCount: 0,
            antigravityCount: 0,
            workBuddyCount: 0,
            healthyAccounts: 0,
            lowQuotaAccounts: 0,
            needsReauthAccounts: 0,
            recycledCount: 0,
            workBuddyTotalLeft: 0,
            workBuddyExpiring: 0,
            workBuddyCheckedIn: 0,
            detectedClients: 0,
          },
          clients: {},
          refreshedAtMs: Date.now(),
        };
      default:
        return {};
    }
  });

  const env = {
    backend: {
      call: callSpy,
      subscribe: vi.fn(() => () => {}),
    },
    traceManager: {
      get: vi.fn(() => undefined),
      set: vi.fn(),
      subscribe: vi.fn(() => () => {}),
    },
  } as unknown as AppEnvironment;

  return {
    env,
    callSpy,
    getState: () => cardState,
    getEffectiveOpacity: () => effectiveOpacity,
  };
}

describe("FloatingCardApp opacity popover & hover-restore", () => {
  it("starts at 100% solid, lets user dial opacity with live preview, and restores 100% on hover once closed", async () => {
    const { env, callSpy, getState, getEffectiveOpacity } = createFloatingEnv(1.0);

    render(
      <AppEnvironmentProvider value={env}>
        <FloatingCardApp />
      </AppEnvironmentProvider>,
    );

    const card = screen.getByTestId("aihub-floating-card");
    const opacityBtn = await screen.findByRole("button", { name: /调节透明度（当前 100%）/ });
    expect(opacityBtn.getAttribute("aria-pressed")).toBe("false");

    // 鼠标在窗口内打开透明度调节浮层
    fireEvent.mouseEnter(card);
    fireEvent.click(opacityBtn);

    const popover = await screen.findByTestId("floating-opacity-popover");
    expect(popover).toBeTruthy();
    expect(opacityBtn.getAttribute("aria-pressed")).toBe("true");

    // 拖动滑块到 72%，打开浮层期间保持实时预览（hoverOpaque=false）
    const slider = screen.getByTestId("floating-opacity-slider") as HTMLInputElement;
    fireEvent.change(slider, { target: { value: "72" } });

    await waitFor(() => {
      expect(getState().opacity).toBe(0.72);
      expect(getEffectiveOpacity()).toBe(0.72);
    });

    // 关闭浮层后鼠标仍在窗口内 -> 立即恢复 100% 清晰度，且不覆盖配置的 72%
    fireEvent.keyDown(window, { key: "Escape" });
    await waitFor(() => {
      expect(screen.queryByTestId("floating-opacity-popover")).toBeNull();
      expect(getEffectiveOpacity()).toBe(1.0);
      expect(getState().opacity).toBe(0.72);
    });

    // 鼠标移出悬浮窗 -> 回到用户设定的 72%
    fireEvent.mouseLeave(card);
    await waitFor(() => {
      expect(getEffectiveOpacity()).toBe(0.72);
    });

    // 鼠标再次移入悬浮窗 -> 自动恢复 100%
    fireEvent.mouseEnter(card);
    await waitFor(() => {
      expect(getEffectiveOpacity()).toBe(1.0);
    });

    // 点击快捷档位 100% 恢复完全不透明
    fireEvent.click(screen.getByRole("button", { name: /调节透明度（当前 72%/ }));
    fireEvent.click(screen.getByRole("button", { name: "100%" }));
    await waitFor(() => {
      expect(getState().opacity).toBe(1.0);
      expect(getEffectiveOpacity()).toBe(1.0);
    });

    expect(callSpy).toHaveBeenCalledWith("aihub.setFloatingCardOptions", {
      opacity: 0.72,
      hoverOpaque: false,
    });
  });
});
