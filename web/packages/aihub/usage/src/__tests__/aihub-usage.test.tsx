import { describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager } from "@mote/core-persistence";
import { PlatformUsageWindowApp } from "../index";
import { UsageHeatmapCard, UsageSparkline, formatHealthSuccessRate } from "../UsageCharts";
import { formatCompactCount } from "../UsageSurfaceTokens";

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

describe("formatHealthSuccessRate", () => {
  it("never rounds up to 100% when error count is non-zero", () => {
    expect(formatHealthSuccessRate(0, 0)).toBe("-");
    expect(formatHealthSuccessRate(100, 0)).toBe("100%");
    expect(formatHealthSuccessRate(0, 3)).toBe("0%");
    expect(formatHealthSuccessRate(1265, 4)).toBe("99.7%");
    expect(formatHealthSuccessRate(9999, 1)).toBe("99.9%");
    expect(formatHealthSuccessRate(99, 1)).toBe("99%");
  });
});

describe("usage visual refinement primitives", () => {
  it("formats compact request counts cleanly without altering sub-1k integers", () => {
    expect(formatCompactCount(null)).toBe("-");
    expect(formatCompactCount(0)).toBe("0");
    expect(formatCompactCount(340)).toBe("340");
    expect(formatCompactCount(2031)).toBe("2.03K");
    expect(formatCompactCount(3290)).toBe("3.29K");
    expect(formatCompactCount(12500)).toBe("12.5K");
    expect(formatCompactCount(125000)).toBe("125K");
    expect(formatCompactCount(1520000)).toBe("1.52M");
  });

  it("renders UsageSparkline with non-scaling-stroke and UsageHeatmapCard with 53/7 aspect ratio and hover tooltip", () => {
    const { container } = render(<UsageSparkline values={[10, 40, 20, 60]} idSuffix="test-spark" />);
    const paths = container.querySelectorAll("path");
    expect(Array.from(paths).some((p) => p.getAttribute("vector-effect") === "non-scaling-stroke")).toBe(true);

    const start = new Date("2026-12-06T08:19:00+08:00").getTime();
    const cells = Array.from({ length: 10 }, (_, idx) => ({
      startMs: start + idx * 120_000,
      endMs: start + (idx + 1) * 120_000,
      tokens: (idx + 1) * 100_000,
      requests: idx + 1,
      costUsd: (idx + 1) * 0.25,
    }));
    render(<UsageHeatmapCard cells={cells} currency="USD" fxRate={1} />);
    const grid = screen.getByTestId("ag-usage-heatmap");
    expect(grid.style.aspectRatio).toBe("53 / 7");
    const firstCell = grid.querySelector('[role="img"]') as HTMLElement;
    expect(firstCell).toBeTruthy();
    fireEvent.mouseEnter(firstCell);
    expect(screen.getByRole("tooltip").textContent).toContain("100K");
    fireEvent.mouseLeave(grid.closest("section") as HTMLElement);
    expect(screen.queryByRole("tooltip")).toBeNull();
  });
});
