import React from "react";
import { describe, expect, it, beforeEach } from "vitest";
import {
  clearAIPlatformPlugins,
  filterAccountProjections,
  formatCompactTokens,
  formatCurrencyAmount,
  getAllAIPlatformPlugins,
  getAIPlatformPlugin,
  parsePinnedPlatforms,
  registerAIPlatformPlugin,
  serializePinnedPlatforms,
  DefaultAccountTabFilterState,
  type AccountProjection,
  type PlatformDescriptor,
} from "../index";

describe("@mote/ai-sdk", () => {
  beforeEach(() => {
    clearAIPlatformPlugins();
  });

  it("registers and sorts platform plugins deterministically by order", () => {
    registerAIPlatformPlugin({
      id: "beta",
      displayName: "Beta",
      shortName: "BT",
      route: "beta",
      brandColorLight: "#000",
      brandColorDark: "#fff",
      order: 20,
      renderIcon: () => React.createElement("span", null, "B"),
      renderAccountCard: () => null,
    });
    registerAIPlatformPlugin({
      id: "alpha",
      displayName: "Alpha",
      shortName: "AL",
      route: "alpha",
      brandColorLight: "#111",
      brandColorDark: "#eee",
      order: 10,
      renderIcon: () => React.createElement("span", null, "A"),
      renderAccountCard: () => null,
    });

    const all = getAllAIPlatformPlugins();
    expect(all.map((p) => p.id)).toEqual(["alpha", "beta"]);
    expect(getAIPlatformPlugin("ALPHA")?.displayName).toBe("Alpha");
  });

  it("filters generic AccountProjection by partition, tier, health, checkin, and query", () => {
    const items: AccountProjection[] = [
      {
        id: "1",
        platform: "demo",
        title: "Alice",
        planLabel: "PRO",
        tierKey: "PRO",
        partitionKey: "cn",
        health: "healthy",
        score: 90,
        primaryMetric: "90%",
        searchHaystack: "alice@demo.cn pro",
        canRefresh: true,
        canSwitch: true,
        canCheckin: true,
        checkedInToday: true,
        eligibleForAuto: true,
      },
      {
        id: "2",
        platform: "demo",
        title: "Bob",
        planLabel: "FREE",
        tierKey: "FREE",
        partitionKey: "global",
        health: "low",
        score: 10,
        primaryMetric: "10%",
        searchHaystack: "bob@demo.com free",
        canRefresh: true,
        canSwitch: true,
        canCheckin: false,
        eligibleForAuto: true,
      },
    ];

    expect(
      filterAccountProjections(items, {
        ...DefaultAccountTabFilterState,
        partitionKey: "cn",
        tierFilters: ["PRO"],
        checkinFilter: "checked",
      }).map((x) => x.id),
    ).toEqual(["1"]);

    expect(
      filterAccountProjections(items, {
        ...DefaultAccountTabFilterState,
        healthFilters: ["low"],
        query: "bob",
      }).map((x) => x.id),
    ).toEqual(["2"]);
  });

  it("parses and serializes pinned platforms generically from catalog", () => {
    const catalog: PlatformDescriptor[] = [
      {
        id: "p1",
        displayName: "P1",
        shortName: "P1",
        microCode: "P1",
        brandColorLight: "#000",
        brandColorDark: "#fff",
        glyphKind: "p1",
        subtitle: "",
        order: 10,
        defaultPinned: true,
        supportsOAuth: true,
        supportsCheckin: false,
        supportsUsage: false,
        supportsLive: false,
        supportsMulti: false,
        supportsWakeup: false,
      },
      {
        id: "p2",
        displayName: "P2",
        shortName: "P2",
        microCode: "P2",
        brandColorLight: "#000",
        brandColorDark: "#fff",
        glyphKind: "p2",
        subtitle: "",
        order: 20,
        defaultPinned: false,
        supportsOAuth: false,
        supportsCheckin: false,
        supportsUsage: false,
        supportsLive: false,
        supportsMulti: false,
        supportsWakeup: false,
      },
    ];
    expect(parsePinnedPlatforms("", catalog)).toEqual(["p1"]);
    expect(parsePinnedPlatforms(serializePinnedPlatforms([]), catalog)).toEqual([]);
    expect(parsePinnedPlatforms("p2,unknown,p1", catalog)).toEqual(["p2", "p1"]);
  });

  it("formats compact tokens and currency amounts", () => {
    expect(formatCompactTokens(1_520_000)).toBe("1.52M");
    expect(formatCurrencyAmount(10, "CNY", 7.2)).toBe("¥72.00");
  });
});
