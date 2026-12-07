import { beforeEach, describe, expect, it } from "vitest";
import {
  analyzeDroppedFiles,
  clearFeatureManifests,
  getDefaultPinnedRouteIds,
  getRegisteredExtraView,
  getRegisteredRoutes,
  registerFeatureManifests,
  unregisterFeatureManifests,
} from "@mote/core-navigation";
import { buildBoundlessFeatureManifest } from "@mote/feature-boundless-ui";
import { DESKTOP_FEATURE_MANIFESTS } from "../featureRegistry";

describe("Desktop FeatureRegistry integration", () => {
  beforeEach(() => {
    clearFeatureManifests();
    registerFeatureManifests(DESKTOP_FEATURE_MANIFESTS);
  });

  it("registers split AI sidebar tabs, systools, settings, and extra views (taskbar-popover, platform-usage, file-unlocker)", () => {
    expect(getDefaultPinnedRouteIds()).toEqual([
      "ai-overview",
      "codex",
      "antigravity",
      "workbuddy",
      "systools",
      "freebies",
    ]);
    expect(getRegisteredRoutes().map((r) => r.id)).toEqual([
      "ai-overview",
      "codex",
      "antigravity",
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
      "systools",
      "freebies",
      "toolbox",
      "settings",
    ]);
    expect(getRegisteredExtraView("taskbar-popover")).not.toBeNull();
    expect(getRegisteredExtraView("platform-usage")).not.toBeNull();
    expect(getRegisteredExtraView("file-unlocker")).not.toBeNull();
  });

  it("dynamically mounts and cleanly unmounts Boundless extensions with drop rules", () => {
    const docManifest = buildBoundlessFeatureManifest(
      {
        id: "doc",
        label: "文档与 Office 处理",
        shortLabel: "Office",
        description: "PDF 与 Office 离线处理",
        iconKey: "file-text",
        order: 20,
        defaultPinned: false,
        requiresNativeBackend: false,
        keywords: ["pdf", "docx"],
        entryPath: "/?workshop=doc",
        dropRules: [
          {
            id: "doc-drop",
            matchKinds: ["doc"],
            titleTemplate: "送往文档处理处理 {count} 份文档",
            subtitle: "Word / PDF / Excel",
            subTab: "auto-doc",
            badge: "文档",
          },
        ],
      },
      { nativeBackend: true, renderPage: () => null },
    );

    const sysgeekManifest = buildBoundlessFeatureManifest(
      {
        id: "sysgeek",
        label: "系统与极客",
        shortLabel: "系统极客",
        description: "开发编解码与极客工具",
        iconKey: "terminal",
        order: 40,
        defaultPinned: false,
        requiresNativeBackend: false,
        keywords: ["jwt", "json"],
        entryPath: "/?workshop=sysgeek",
      },
      { nativeBackend: true, renderPage: () => null },
    );

    registerFeatureManifests([docManifest, sysgeekManifest]);

    expect(getRegisteredRoutes().map((r) => r.id)).toContain("doc");
    expect(getRegisteredRoutes().map((r) => r.id)).toContain("sysgeek");

    const dropped = analyzeDroppedFiles(["contract-scan.pdf"]);
    expect(dropped.suggestions.some((s) => s.targetRoute === "doc")).toBe(true);

    unregisterFeatureManifests(["doc", "sysgeek"], { purgePinned: true });

    expect(getRegisteredRoutes().map((r) => r.id)).toEqual([
      "ai-overview",
      "codex",
      "antigravity",
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
      "systools",
      "freebies",
      "toolbox",
      "settings",
    ]);
  });
});
