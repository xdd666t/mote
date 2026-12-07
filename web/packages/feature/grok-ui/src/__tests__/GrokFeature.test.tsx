import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { grokAIPlugin, grokFeatureManifest } from "../index";
import { GrokDetailBody } from "../GrokDetailBody";

afterEach(cleanup);

describe("@mote/feature-grok-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(grokFeatureManifest.id).toBe("grok");
    expect(grokFeatureManifest.defaultPinned).toBe(false);
    expect(grokAIPlugin.id).toBe("grok");
    expect(typeof grokAIPlugin.renderAccountCard).toBe("function");
    expect(typeof grokAIPlugin.renderDetailBody).toBe("function");
    expect(typeof grokAIPlugin.renderOverviewActiveBody).toBe("function");
    expect(typeof grokAIPlugin.renderTaskbarFloatingBody).toBe("function");
    expect(typeof grokAIPlugin.renderImportAuthExtras).toBe("function");
  });

  it("renders per-product quota breakdown in GrokDetailBody", () => {
    render(
      <GrokDetailBody
        ctx={{
          account: {
            id: "grok-1",
            platform: "grok",
            identity: "dev@x.ai",
            priority: 1,
            requiresReauth: false,
            hasCredentials: true,
            payload: { authMode: "oauth", email: "dev@x.ai" },
            quota: {
              plan: "SUPERGROK",
              remainingPercent: 75,
              hasUsage: true,
              products: [{ product: "grok-code", usagePercent: 30, used: 30, total: 100 }],
              updatedAt: 1,
            },
            projection: { planLabel: "SUPERGROK" } as never,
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
    expect(screen.getByText("产品额度明细")).toBeTruthy();
    expect(screen.getByText("grok-code")).toBeTruthy();
  });
});
