import { describe, expect, it } from "vitest";
import { t3codeAIPlugin, t3codeFeatureManifest } from "../index";

describe("feature/t3code-ui", () => {
  it("declares unpinned toolbox manifest and T3 Code AI plugin", () => {
    expect(t3codeFeatureManifest.id).toBe("t3code");
    expect(t3codeFeatureManifest.defaultPinned).toBe(false);
    expect(t3codeFeatureManifest.route.visibleInToolbox).toBe(true);
    expect(t3codeAIPlugin.id).toBe("t3code");
    expect(t3codeAIPlugin.order).toBe(115);
  });
});
