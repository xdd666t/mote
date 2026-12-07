import { describe, expect, it } from "vitest";
import { copilotAIPlugin, copilotFeatureManifest } from "../index";

describe("@mote/feature-copilot-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(copilotFeatureManifest.id).toBe("copilot");
    expect(copilotFeatureManifest.defaultPinned).toBe(false);
    expect(copilotAIPlugin.id).toBe("copilot");
    expect(typeof copilotAIPlugin.renderAccountCard).toBe("function");
    expect(typeof copilotAIPlugin.renderDetailBody).toBe("function");
    expect(typeof copilotAIPlugin.renderOverviewActiveBody).toBe("function");
    expect(typeof copilotAIPlugin.renderTaskbarFloatingBody).toBe("function");
  });
});
