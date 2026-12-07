import { describe, expect, it } from "vitest";
import { windsurfAIPlugin, windsurfFeatureManifest } from "../index";

describe("@mote/feature-windsurf-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(windsurfFeatureManifest.id).toBe("windsurf");
    expect(windsurfFeatureManifest.defaultPinned).toBe(false);
    expect(windsurfAIPlugin.id).toBe("windsurf");
    expect(typeof windsurfAIPlugin.renderAccountCard).toBe("function");
    expect(typeof windsurfAIPlugin.renderDetailBody).toBe("function");
    expect(typeof windsurfAIPlugin.renderImportAuthExtras).toBe("function");
  });
});
