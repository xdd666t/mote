import { describe, expect, it } from "vitest";
import { zedAIPlugin, zedFeatureManifest } from "../index";

describe("@mote/feature-zed-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(zedFeatureManifest.id).toBe("zed");
    expect(zedFeatureManifest.defaultPinned).toBe(false);
    expect(zedAIPlugin.id).toBe("zed");
    expect(typeof zedAIPlugin.renderAccountCard).toBe("function");
    expect(typeof zedAIPlugin.renderDetailBody).toBe("function");
    expect(typeof zedAIPlugin.renderOverviewActiveBody).toBe("function");
    expect(typeof zedAIPlugin.renderTaskbarFloatingBody).toBe("function");
  });
});
