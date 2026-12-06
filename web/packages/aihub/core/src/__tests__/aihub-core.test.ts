import { describe, expect, it } from "vitest";
import {
  DefaultAIHubSettings,
  PlatformList,
  PlatformMetaMap,
  detectAntigravityCliIssue,
  formatUsageTokens,
} from "../index";

describe("@mote/aihub-core exports & contracts", () => {
  it("exposes all 7 platforms with complete metadata and defaults", () => {
    expect(PlatformList).toEqual([
      "codex",
      "antigravity",
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
    ]);
    for (const id of PlatformList) {
      expect(PlatformMetaMap[id]?.label).toBeTruthy();
    }
    expect(DefaultAIHubSettings.autoRefreshMinutes).toBeGreaterThanOrEqual(0);
    expect(formatUsageTokens(1500)).toBeTruthy();
  });

  it("classifies Antigravity CLI errors cleanly without UI dependencies", () => {
    const issue = detectAntigravityCliIssue({
      errorReason: "ANTIGRAVITY_QUOTA_CLI_REQUIRED",
    });
    expect(issue).toBe("missing");
  });
});
