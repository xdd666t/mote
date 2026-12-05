import { beforeEach, describe, expect, it } from "vitest";
import {
  classifyFileExt,
  clearSmartSniffRules,
  registerSmartSniffRules,
  sniffSmartText,
} from "../index";

describe("smartSniff and classifyFileExt", () => {
  beforeEach(() => {
    clearSmartSniffRules();
  });

  it("classifies common desktop extensions accurately", () => {
    expect(classifyFileExt("photo.avif")).toBe("image");
    expect(classifyFileExt("contract.pdf")).toBe("pdf");
    expect(classifyFileExt("report.xlsx")).toBe("office");
    expect(classifyFileExt("demo.mkv")).toBe("video");
    expect(classifyFileExt("meeting.flac")).toBe("audio");
    expect(classifyFileExt("backup.7z")).toBe("archive");
  });

  it("evaluates registered pluggable sniff rules sorted by confidence and honors fallbackOnly", () => {
    registerSmartSniffRules([
      {
        id: "demo-low",
        match: (text) =>
          text.includes("hello")
            ? {
                id: "demo-low",
                kind: "text",
                label: "低置信命中",
                confidence: 60,
                preview: text,
                targetRoute: "demo-a",
              }
            : null,
      },
      {
        id: "demo-high",
        match: (text) =>
          text.startsWith("hello:")
            ? {
                id: "demo-high",
                kind: "custom",
                label: "高置信命中",
                confidence: 95,
                preview: text,
                targetRoute: "demo-b",
              }
            : null,
      },
      {
        id: "demo-fallback",
        fallbackOnly: true,
        match: (text) => ({
          id: "demo-fallback",
          kind: "fallback",
          label: "兜底规则",
          confidence: 50,
          preview: text,
          targetRoute: "demo-c",
        }),
      },
    ]);

    const hits = sniffSmartText("hello:world");
    expect(hits.map((h) => h.id)).toEqual(["demo-high", "demo-low"]);
    expect(hits[0]?.targetRoute).toBe("demo-b");

    const fallbackHits = sniffSmartText("unmatched-content");
    expect(fallbackHits.map((h) => h.id)).toEqual(["demo-fallback"]);
  });
});
