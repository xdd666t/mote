import React, { useState } from "react";
import * as Tooltip from "@radix-ui/react-tooltip";
import { MainRouteIds } from "@mote/core-navigation";
import { RouteGlyph } from "./NavIcons";
import { ShellTestTags } from "./ShellContracts";
import { formatShellVersion, ShellFooterPixelSpec } from "./ShellSpecs";

export interface ShellFooterProps {
  readonly version: string;
  readonly settingsSelected: boolean;
  readonly compactSidebar: boolean;
  readonly iconOnly?: boolean;
  readonly onSelectSettings: () => void;
}

export const ShellFooter: React.FC<ShellFooterProps> = ({
  version,
  settingsSelected,
  compactSidebar,
  iconOnly = false,
  onSelectSettings,
}) => {
  const [settingsHovered, setSettingsHovered] = useState(false);
  const paddingLeft = iconOnly
    ? 0
    : compactSidebar
      ? ShellFooterPixelSpec.compactPaddingStart
      : ShellFooterPixelSpec.paddingStart;
  const paddingRight = iconOnly ? 0 : ShellFooterPixelSpec.paddingEnd;
  const buttonSize = iconOnly
    ? ShellFooterPixelSpec.railSettingsButtonSize
    : ShellFooterPixelSpec.settingsButtonSize;
  const buttonRadius = iconOnly
    ? ShellFooterPixelSpec.railSettingsButtonRadius
    : ShellFooterPixelSpec.settingsButtonRadius;
  const iconSize = iconOnly
    ? ShellFooterPixelSpec.railSettingsIconSize
    : ShellFooterPixelSpec.settingsIconSize;
  const versionText = formatShellVersion(version);

  const settingsBg = settingsSelected
    ? "var(--mote-accent)"
    : settingsHovered
      ? "var(--mote-sidebar-item-hover)"
      : "transparent";

  const settingsColor = settingsSelected
    ? "var(--mote-on-accent)"
    : settingsHovered
      ? "var(--mote-text-primary)"
      : "var(--mote-text-secondary)";

  const settingsBtn = (
    <button
      type="button"
      data-testid={ShellTestTags.settingsButton}
      aria-label="设置"
      aria-pressed={settingsSelected}
      title={iconOnly ? undefined : "设置"}
      onMouseEnter={() => setSettingsHovered(true)}
      onMouseLeave={() => setSettingsHovered(false)}
      onClick={onSelectSettings}
      className="mote-focus-ring"
      style={{
        width: `${buttonSize}px`,
        height: `${buttonSize}px`,
        borderRadius: `${buttonRadius}px`,
        border: settingsSelected ? "1px solid transparent" : "1px solid var(--mote-border)",
        backgroundColor: settingsBg,
        color: settingsColor,
        display: "inline-flex",
        alignItems: "center",
        justifyContent: "center",
        cursor: "pointer",
        padding: 0,
        boxSizing: "border-box",
        flexShrink: 0,
        transition: "background-color 140ms ease, color 140ms ease, border-color 140ms ease",
      }}
    >
      <RouteGlyph
        routeId={MainRouteIds.settings}
        size={iconSize}
        strokeWidth={1.75}
      />
    </button>
  );

  return (
    <div
      data-testid={ShellTestTags.footer}
      style={{
        padding: `${ShellFooterPixelSpec.paddingTop}px ${paddingRight}px ${ShellFooterPixelSpec.paddingBottom}px ${paddingLeft}px`,
        display: "flex",
        alignItems: "center",
        justifyContent: iconOnly ? "center" : "space-between",
        gap: "8px",
        boxSizing: "border-box",
        flexShrink: 0,
      }}
    >
      {!iconOnly && (
        <span
          className="font-mono"
          style={{
            flex: 1,
            minWidth: 0,
            fontSize: "12px",
            lineHeight: "16px",
            fontWeight: 600,
            color: "var(--mote-text-tertiary)",
            whiteSpace: "nowrap",
            overflow: "hidden",
            textOverflow: "ellipsis",
          }}
        >
          {versionText}
        </span>
      )}

      {iconOnly ? (
        <Tooltip.Root delayDuration={200}>
          <Tooltip.Trigger asChild>{settingsBtn}</Tooltip.Trigger>
          <Tooltip.Portal>
            <Tooltip.Content
              side="right"
              sideOffset={10}
              className="mote-animate-fade z-[970] rounded-[8px] px-2.5 py-1.5 text-xs font-medium"
              style={{
                backgroundColor: "var(--mote-text-primary)",
                color: "var(--mote-surface)",
                boxShadow: "var(--mote-shadow-float)",
              }}
            >
              {`设置 · ${versionText}`}
            </Tooltip.Content>
          </Tooltip.Portal>
        </Tooltip.Root>
      ) : (
        settingsBtn
      )}
    </div>
  );
};
