import { describe, expect, it } from "vitest";
import { traeAIPlugin, traeFeatureManifest } from "../index";

describe("@mote/feature-trae-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(traeFeatureManifest.id).toBe("trae");
    expect(traeAIPlugin.id).toBe("trae");
    expect(typeof traeAIPlugin.renderAccountCard).toBe("function");
    expect(typeof traeAIPlugin.renderImportLocalExtras).toBe("function");
    expect(typeof traeAIPlugin.renderToolbarAfterFilterExtra).toBe("function");
    expect(typeof traeAIPlugin.renderDetailBody).toBe("function");
  });
});
