import { describe, expect, it } from "vitest";
import { codebuddyAIPlugin, codebuddyFeatureManifest } from "../index";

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
});
