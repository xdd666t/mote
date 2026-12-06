import { describe, expect, it } from "vitest";
import { codexAIPlugin, codexFeatureManifest } from "../index";

describe("@mote/feature-codex-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(codexFeatureManifest.id).toBe("codex");
    expect(codexAIPlugin.id).toBe("codex");
    expect(typeof codexAIPlugin.renderAccountCard).toBe("function");
    expect(typeof codexAIPlugin.renderImportTab).toBe("function");
    expect(typeof codexAIPlugin.renderAutoGuardSection).toBe("function");
  });
});
