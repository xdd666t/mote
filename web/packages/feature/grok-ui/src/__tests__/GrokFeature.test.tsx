import { describe, expect, it } from "vitest";
import { grokAIPlugin, grokFeatureManifest } from "../index";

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
});
