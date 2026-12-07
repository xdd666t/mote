import { describe, expect, it } from "vitest";
import { geminidesktopAIPlugin, geminidesktopFeatureManifest } from "../index";

describe("feature/geminidesktop-ui", () => {
  it("declares unpinned toolbox manifest and Gemini Desktop AI plugin", () => {
    expect(geminidesktopFeatureManifest.id).toBe("geminidesktop");
    expect(geminidesktopFeatureManifest.defaultPinned).toBe(false);
    expect(geminidesktopFeatureManifest.route.visibleInToolbox).toBe(true);
    expect(geminidesktopAIPlugin.id).toBe("geminidesktop");
    expect(geminidesktopAIPlugin.order).toBe(120);
  });
});
