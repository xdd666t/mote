import { describe, expect, it } from "vitest";
import {
  AccountLaunchDialog,
  FingerprintVaultDialog,
  InstanceEditorDialog,
  InstancesPanel,
  ProxyPoolDialog,
} from "../index";

describe("@mote/aihub-instances public exports", () => {
  it("exports all instance, proxy, fingerprint, and launch components", () => {
    expect(InstancesPanel).toBeTypeOf("function");
    expect(InstanceEditorDialog).toBeTypeOf("function");
    expect(ProxyPoolDialog).toBeTypeOf("function");
    expect(FingerprintVaultDialog).toBeTypeOf("function");
    expect(AccountLaunchDialog).toBeTypeOf("function");
  });
});
