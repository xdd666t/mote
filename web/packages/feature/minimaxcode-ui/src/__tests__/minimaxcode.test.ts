import { describe, expect, it } from "vitest";
import { minimaxcodeAIPlugin, minimaxcodeFeatureManifest } from "../index";

describe("feature/minimaxcode-ui", () => {
  it("declares unpinned toolbox manifest and dual-region checkin AI plugin", () => {
    expect(minimaxcodeFeatureManifest.id).toBe("minimaxcode");
    expect(minimaxcodeFeatureManifest.defaultPinned).toBe(false);
    expect(minimaxcodeFeatureManifest.route.visibleInToolbox).toBe(true);
    expect(minimaxcodeAIPlugin.id).toBe("minimaxcode");
    expect(minimaxcodeAIPlugin.defaultPinned).toBe(false);
    expect(minimaxcodeAIPlugin.order).toBe(110);
  });
});
