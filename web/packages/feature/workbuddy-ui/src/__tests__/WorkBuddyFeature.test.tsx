import { describe, expect, it } from "vitest";
import { workbuddyAIPlugin, workbuddyFeatureManifest } from "../index";

describe("@mote/feature-workbuddy-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(workbuddyFeatureManifest.id).toBe("workbuddy");
    expect(workbuddyAIPlugin.id).toBe("workbuddy");
    expect(typeof workbuddyAIPlugin.renderAccountCard).toBe("function");
    expect(typeof workbuddyAIPlugin.renderAutoGuardSection).toBe("function");
  });
});
