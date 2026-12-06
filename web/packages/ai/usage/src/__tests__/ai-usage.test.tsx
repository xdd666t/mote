import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { PlatformUsageStrip, buildPlatformUsageWindowURL } from "../index";

describe("@mote/ai-usage", () => {
  it("builds usage window URLs cleanly for arbitrary platforms", () => {
    expect(buildPlatformUsageWindowURL("alpha", "user@alpha.dev", "requests")).toBe(
      "/?view=platform-usage&platform=alpha&account=user%40alpha.dev&tab=requests",
    );
  });

  it("renders credits_ledger and usd_budget usage strips generically", () => {
    const { rerender } = render(
      <PlatformUsageStrip
        platform="alpha"
        accountId="a1"
        summary={{
          accountId: "a1",
          accountKey: "a1",
          email: "a@example.com",
          tier: "PRO",
          windowStatus: "active",
          windowStartMs: 0,
          requestCount: 0,
          successCount: 0,
          errorCount: 0,
          totalTokens: 0,
          inputTokens: 0,
          cacheReadTokens: 0,
          outputTokens: 0,
          costUsd: 0,
          cacheSavingsUsd: 0,
          predictedWeeklyUsd: 0,
          remainingWeeklyUsd: 0,
          predicted5hUsd: 0,
          predictionSource: "official",
          predictionConfidence: "high",
          metricMode: "credits_ledger",
          creditsUsed: 120,
          creditsTotal: 500,
          dailyBurnCredits: 25,
          estDaysLeft: 15,
        }}
      />,
    );
    expect(screen.getByTestId("alpha-usage-strip-a1").textContent).toContain("120 / 500 Cr");

    rerender(
      <PlatformUsageStrip
        platform="beta"
        accountId="b1"
        summary={{
          accountId: "b1",
          accountKey: "b1",
          email: "b@example.com",
          tier: "PRO",
          windowStatus: "active",
          windowStartMs: 0,
          requestCount: 12,
          successCount: 12,
          errorCount: 0,
          totalTokens: 125_000,
          inputTokens: 80_000,
          cacheReadTokens: 30_000,
          outputTokens: 15_000,
          cacheHitPercent: 75,
          costUsd: 4.5,
          cacheSavingsUsd: 1.2,
          predictedWeeklyUsd: 120,
          remainingWeeklyUsd: 115.5,
          predicted5hUsd: 20,
          predictionSource: "official",
          predictionConfidence: "high",
          metricMode: "usd_budget",
        }}
      />,
    );
    expect(screen.getByTestId("beta-usage-strip-b1").textContent).toContain("$4.50");
    expect(screen.getByTestId("beta-usage-strip-b1").textContent).toContain("75.0%");
  });
});
