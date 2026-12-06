import { describe, expect, it } from "vitest";
import { kiroAIPlugin, kiroFeatureManifest } from "../index";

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
});
