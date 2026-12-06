import { describe, expect, it } from "vitest";
import { qoderAIPlugin, qoderFeatureManifest } from "../index";

describe("@mote/feature-qoder-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(qoderFeatureManifest.id).toBe("qoder");
    expect(qoderAIPlugin.id).toBe("qoder");
    expect(typeof qoderAIPlugin.renderAccountCard).toBe("function");
    expect(typeof qoderAIPlugin.renderImportLocalExtras).toBe("function");
    expect(typeof qoderAIPlugin.renderToolbarAfterFilterExtra).toBe("function");
    expect(typeof qoderAIPlugin.renderDetailBody).toBe("function");
  });
});
