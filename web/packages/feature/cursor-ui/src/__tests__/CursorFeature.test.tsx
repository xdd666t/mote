import { describe, expect, it } from "vitest";
import { cursorAIPlugin, cursorFeatureManifest } from "../index";

describe("@mote/feature-cursor-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(cursorFeatureManifest.id).toBe("cursor");
    expect(cursorAIPlugin.id).toBe("cursor");
    expect(typeof cursorAIPlugin.renderAccountCard).toBe("function");
    expect(typeof cursorAIPlugin.renderDetailBody).toBe("function");
    expect(typeof cursorAIPlugin.renderOverviewActiveBody).toBe("function");
    expect(typeof cursorAIPlugin.renderTaskbarFloatingBody).toBe("function");
  });
});
