import { describe, expect, it } from "vitest";
import { zcodeAIPlugin, zcodeFeatureManifest } from "../index";

describe("feature/zcode-ui", () => {
  it("declares unpinned toolbox manifest and dual-provider AI plugin", () => {
    expect(zcodeFeatureManifest.id).toBe("zcode");
    expect(zcodeFeatureManifest.defaultPinned).toBe(false);
    expect(zcodeFeatureManifest.route.visibleInToolbox).toBe(true);
    expect(zcodeAIPlugin.id).toBe("zcode");
    expect(zcodeAIPlugin.defaultPinned).toBe(false);
    expect(zcodeAIPlugin.order).toBe(105);
  });
});
