import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { codexAIPlugin, codexFeatureManifest } from "../index";
import { CodexRefreshStrategyExtra } from "../CodexRefreshStrategyExtra";

afterEach(() => {
  cleanup();
});

describe("@mote/feature-codex-ui", () => {
  it("exports autonomous manifest and aligned AI platform plugin metadata", () => {
    expect(codexFeatureManifest.id).toBe("codex");
    expect(codexAIPlugin.id).toBe("codex");
    expect(typeof codexAIPlugin.renderAccountCard).toBe("function");
    expect(typeof codexAIPlugin.renderImportTab).toBe("function");
    expect(typeof codexAIPlugin.renderAutoGuardSection).toBe("function");
    expect(typeof codexAIPlugin.renderRefreshStrategyExtra).toBe("function");
    expect(codexAIPlugin.tierFilterOptions?.map((o) => o.value)).toEqual([
      "PRO",
      "ENTERPRISE",
      "FREE",
      "API_KEY",
    ]);
    expect(codexAIPlugin.launchWriteOnlyDesc?.({ syncWsl: true })).toContain("WSL");
    expect(codexAIPlugin.launchWriteOnlyDesc?.({ syncWsl: false })).not.toContain("WSL");
  });

  it("renders Codex plan filter pills and smart refresh thresholds with 90s floor clamp", () => {
    const onChange = vi.fn();
    render(<CodexRefreshStrategyExtra settings={{}} onChange={onChange} />);

    fireEvent.click(screen.getByTestId("qrs-plan-PRO"));
    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({ refreshPlanFilter: ["PRO"] }),
    );

    expect(screen.getByTestId("codex-smart-refresh-card")).toBeTruthy();
    fireEvent.change(screen.getByTestId("qrs-codex-cooldown"), { target: { value: "30" } });
    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        smartRefresh: expect.objectContaining({ minCooldownSeconds: 90 }),
      }),
    );
  });
});
