import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { kiroAIPlugin, kiroFeatureManifest } from "../index";
import { KiroDetailBody } from "../KiroDetailBody";

afterEach(cleanup);

describe("@mote/feature-kiro-ui", () => {
  it("exports autonomous manifest, plugin, and Credits Ledger usage tab", () => {
    expect(kiroFeatureManifest.id).toBe("kiro");
    expect(kiroAIPlugin.id).toBe("kiro");
    expect(typeof kiroAIPlugin.renderUsageExtraTabs).toBe("function");
    const extraTabs = kiroAIPlugin.renderUsageExtraTabs?.({
      platform: "kiro",
      dashboard: null,
      accountKey: "all",
      currency: "USD",
      fxRate: 1,
    });
    expect(extraTabs?.length).toBe(1);
    expect(extraTabs?.[0]?.id).toBe("credits");
    expect(extraTabs?.[0]?.replacesStandardViews).toBe(true);
    expect(typeof kiroAIPlugin.renderImportAuthExtras).toBe("function");
  });

  it("renders multi-item resource breakdowns in KiroDetailBody", () => {
    render(
      <KiroDetailBody
        ctx={{
          account: {
            id: "kiro-1",
            platform: "kiro",
            identity: "kiro@example.com",
            priority: 1,
            requiresReauth: false,
            hasCredentials: true,
            payload: { loginProvider: "Google", authMethod: "social" },
            quota: {
              planName: "Kiro Pro",
              creditsTotal: 1500,
              creditsUsed: 300,
              creditsRemaining: 1200,
              remainingPercent: 80,
              hasCredits: true,
              breakdowns: [
                { key: "CREDIT", displayName: "Credits", used: 200, total: 1000, remaining: 800, percentage: 80 },
                { key: "VIBE", displayName: "Vibe Credits", used: 100, total: 500, remaining: 400, percentage: 80 },
              ],
              updatedAt: 1,
            },
            projection: {} as never,
            createdAt: 1,
            lastUsedAt: 1,
            lastRefreshedAt: 1,
          } as never,
          section: "all",
          privacyMode: false,
          nowMs: Date.now(),
        }}
      />,
    );
    expect(screen.getByText("资源分项明细 (2)")).toBeTruthy();
    expect(screen.getByText("Vibe Credits")).toBeTruthy();
  });
});
