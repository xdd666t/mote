import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { codebuddyAIPlugin, codebuddyFeatureManifest } from "../index";
import { CodeBuddyDetailBody } from "../CodeBuddyDetailBody";

afterEach(cleanup);

describe("@mote/feature-codebuddy-ui", () => {
  it("exports autonomous dual-partition manifest and AI platform plugin", () => {
    expect(codebuddyFeatureManifest.id).toBe("codebuddy");
    expect(codebuddyFeatureManifest.defaultPinned).toBe(false);
    expect(codebuddyAIPlugin.id).toBe("codebuddy");
    expect(codebuddyAIPlugin.instanceVariantOptions?.length).toBe(3);
    expect(typeof codebuddyAIPlugin.renderAccountCard).toBe("function");
    expect(typeof codebuddyAIPlugin.renderToolbarAfterFilterExtra).toBe("function");
    expect(typeof codebuddyAIPlugin.renderPlatformToolbarExtra).toBe("function");
  });

  it("renders v5.9 credit groups, expiring24h, and dosage warning in CodeBuddyDetailBody", () => {
    render(
      <CodeBuddyDetailBody
        ctx={{
          account: {
            id: "cb-1",
            platform: "codebuddy",
            partitionKey: "codebuddy_cn",
            identity: "cb@example.com",
            priority: 1,
            requiresReauth: false,
            hasCredentials: true,
            payload: { partition: "codebuddy_cn", email: "cb@example.com" },
            quota: {
              plan: "PRO",
              totalCredits: 500,
              usedCredits: 100,
              remainingCredits: 400,
              remainingPercent: 80,
              hasUsage: true,
              paymentType: "prepaid",
              dosageNormal: false,
              dosageMessage: "月度额度已触发限速提醒",
              expiring24h: 35,
              groups: [
                { key: "paid", label: "付费资源包", total: 400, used: 50, remaining: 350, percentage: 88 },
                { key: "free", label: "赠送积分", total: 100, used: 50, remaining: 50, percentage: 50 },
              ],
              updatedAt: 1,
            },
            projection: { planLabel: "PRO" } as never,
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
    expect(screen.getByText("积分分组明细")).toBeTruthy();
    expect(screen.getByText("付费资源包")).toBeTruthy();
    expect(screen.getByText(/月度额度已触发限速提醒/)).toBeTruthy();
    expect(screen.getByText(/24h 内临期：35/)).toBeTruthy();
  });
});
