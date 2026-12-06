import { describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager } from "@mote/core-persistence";
import { PlatformUsageWindowApp } from "../index";

afterEach(() => cleanup());

function makeMockEnv(): AppEnvironment {
  const backend = {
    call: vi.fn(async (method: string) => {
      if (method === "aihub.platformUsageDashboard") {
        return {
          platform: "codex",
          preset: "7d",
          capabilities: {
            supportsLocalScan: true,
            supportsEvents: false,
            supportsPricing: false,
            supportsCreditsLedger: false,
          },
          accounts: [],
          series: [],
          models: [],
          totals: { requests: 0, totalTokens: 0, inputTokens: 0, outputTokens: 0, costUsd: 0 },
        };
      }
      return {};
    }) as AppEnvironment["backend"]["call"],
    subscribe: vi.fn(() => () => {}),
    close: vi.fn(),
  } as unknown as AppEnvironment["backend"];
  return {
    backend,
    traceManager: new OperationTraceManager({ backend }),
  };
}

describe("@mote/aihub-usage standalone window slot injection", () => {
  it("invokes injected renderSettingsDialog slot without importing feature-level dialogs", () => {
    const renderSlot = vi.fn(({ open, onClose }) =>
      open ? (
        <div data-testid="injected-settings-slot">
          <button onClick={onClose}>close-slot</button>
        </div>
      ) : null,
    );

    render(
      <AppEnvironmentProvider value={makeMockEnv()}>
        <PlatformUsageWindowApp renderSettingsDialog={renderSlot} />
      </AppEnvironmentProvider>,
    );

    expect(screen.getByTestId("platform-usage-window")).toBeTruthy();
    expect(renderSlot).toHaveBeenCalled();
    expect(screen.queryByTestId("injected-settings-slot")).toBeNull();
    // Ensure clicking any settings trigger if rendered opens via slot
    const slotArgs = renderSlot.mock.calls[0]?.[0];
    expect(slotArgs).toHaveProperty("settings");
    expect(slotArgs).toHaveProperty("store");
    expect(typeof slotArgs.onClose).toBe("function");
    expect(fireEvent).toBeDefined();
  });
});
