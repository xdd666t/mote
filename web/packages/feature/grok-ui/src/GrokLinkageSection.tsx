import React from "react";
import { MoteSwitch } from "@mote/core-design-system";
import type { PlatformSettingsRenderContext } from "@mote/ai-sdk";
import type { GrokSettings } from "./types";

export const GrokLinkageSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<GrokSettings>;
}> = ({ ctx }) => {
  const s = ctx.settings;
  return (
    <div
      className="flex flex-col gap-2.5 rounded-[12px] p-3.5"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        Grok CLI 外部工具联动
      </div>
      <div className="flex items-center justify-between gap-3">
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            切号同步写入 OpenCode (xai)
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            同步官方 xAI OIDC / API Key 至 OpenCode auth.json（第三方自定义端点自动跳过）
          </div>
        </div>
        <MoteSwitch
          checked={Boolean(s.syncOpenCodeOnSwitch)}
          onChange={(v) => ctx.onChange({ ...s, syncOpenCodeOnSwitch: v })}
          ariaLabel="切号同步写入 OpenCode xai"
        />
      </div>
    </div>
  );
};
