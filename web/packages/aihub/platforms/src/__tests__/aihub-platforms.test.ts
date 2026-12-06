import { describe, expect, it } from "vitest";
import { PlatformList } from "@mote/aihub-core";
import {
  AccountGridSection,
  CursorDetailBody,
  KiroDetailBody,
  PLATFORM_UI_REGISTRY,
  QoderDetailBody,
  TraeDetailBody,
} from "../index";

describe("@mote/aihub-platforms registry", () => {
  it("registers all 7 autonomous platform UI plugins cleanly", () => {
    expect(Object.keys(PLATFORM_UI_REGISTRY).sort()).toEqual([...PlatformList].sort());
    for (const id of PlatformList) {
      const plugin = PLATFORM_UI_REGISTRY[id];
      expect(plugin.id).toBe(id);
      expect(plugin.CardComponent).toBeTruthy();
    }
    expect(AccountGridSection).toBeTypeOf("function");
    expect(TraeDetailBody).toBeTypeOf("function");
    expect(QoderDetailBody).toBeTypeOf("function");
    expect(KiroDetailBody).toBeTypeOf("function");
    expect(CursorDetailBody).toBeTypeOf("function");
  });
});
