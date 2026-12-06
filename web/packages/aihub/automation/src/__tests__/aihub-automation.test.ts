import { describe, expect, it } from "vitest";
import {
  AutomationPanel,
  PlatformAutoGuardSection,
  QuotaRefreshModeBadges,
  QuotaRefreshStrategyDialog,
  SmartRefreshSettingsCard,
} from "../index";

describe("@mote/aihub-automation public exports", () => {
  it("exports automation panel, auto-guard, and refresh strategy modules", () => {
    expect(AutomationPanel).toBeTypeOf("function");
    expect(PlatformAutoGuardSection).toBeTypeOf("function");
    expect(QuotaRefreshStrategyDialog).toBeTypeOf("function");
    expect(SmartRefreshSettingsCard).toBeTypeOf("function");
    expect(QuotaRefreshModeBadges.hybrid).toBeTruthy();
  });
});
