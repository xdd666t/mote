import { beforeEach, describe, expect, it } from "vitest";
import {
  analyzeDroppedFiles,
  clearFeatureManifests,
  getFileTrayTargets,
  registerFeatureManifests,
} from "../index";

const DummyIcon = () => null;

describe("FeatureManifest registry & analyzeDroppedFiles", () => {
  beforeEach(() => {
    clearFeatureManifests();
    registerFeatureManifests([
      {
        id: "demo-img",
        order: 1,
        route: {
          id: "demo-img",
          label: "图片工坊",
          shortLabel: "图片",
          description: "图片处理",
          phaseStatus: "live",
          keywords: ["img"],
          pinEligible: true,
          fixedSelectable: false,
          visibleInToolbox: true,
        },
        icon: DummyIcon,
        renderPage: () => null,
        matchDroppedFiles: (_names, counts) =>
          counts.image > 0
            ? [
                {
                  id: "demo-img-compress",
                  title: `压图 (${counts.image})`,
                  subtitle: "压缩",
                  targetRoute: "demo-img",
                  badge: "图片",
                },
              ]
            : [],
        matchFileTrayTargets: (_files, kinds) =>
          kinds.has("image") ? [{ route: "demo-img", label: "送往图片" }] : [],
      },
      {
        id: "demo-doc",
        order: 2,
        route: {
          id: "demo-doc",
          label: "文档工坊",
          shortLabel: "文档",
          description: "PDF",
          phaseStatus: "live",
          keywords: ["pdf"],
          pinEligible: true,
          fixedSelectable: false,
          visibleInToolbox: true,
        },
        icon: DummyIcon,
        renderPage: () => null,
        matchDroppedFiles: (_names, counts) =>
          counts.doc > 0
            ? [
                {
                  id: "demo-doc-pdf",
                  title: `处理文档 (${counts.doc})`,
                  subtitle: "PDF",
                  targetRoute: "demo-doc",
                  badge: "文档",
                },
              ]
            : [],
      },
    ]);
  });

  it("aggregates drop suggestions and summary dynamically from registered manifests", () => {
    const res = analyzeDroppedFiles(["avatar.png", "receipt.jpg", "contract-scan.pdf"]);

    expect(res.total).toBe(3);
    expect(res.summary).toContain("2 张图片");
    expect(res.summary).toContain("1 份文档");
    expect(res.suggestions.map((s) => s.targetRoute)).toEqual(["demo-img", "demo-doc"]);
  });

  it("aggregates file tray relay targets from registered manifests", () => {
    const targets = getFileTrayTargets([
      {
        token: "t1",
        path: "C:/a.png",
        name: "a.png",
        ext: "png",
        sizeBytes: 100,
        mimeType: "image/png",
        streamUrl: "",
        addedAt: 1,
      },
    ]);
    expect(targets).toEqual([{ route: "demo-img", label: "送往图片" }]);
  });
});
