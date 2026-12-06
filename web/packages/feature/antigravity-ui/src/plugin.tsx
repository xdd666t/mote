import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import {
  AntigravityAccountCard,
  AntigravityAutoGuardSection,
  AntigravityDetailSections,
  AntigravitySettingsSection,
} from "./AntigravityAccountCard";
import { AntigravityIcon } from "./AntigravityIcon";
import type { AntigravityPayload, AntigravityQuota, AntigravitySettings } from "./types";

export const antigravityAIPlugin: AIPlatformClientPlugin<
  AntigravityPayload,
  AntigravityQuota,
  AntigravitySettings
> = {
  id: "antigravity",
  displayName: "Antigravity",
  shortName: "Antigravity",
  route: "antigravity",
  brandColorLight: "#4F46E5",
  brandColorDark: "#818CF8",
  order: 20,
  defaultPinned: true,
  renderIcon: (props) => <AntigravityIcon {...props} />,
  renderAccountCard: (ctx) => <AntigravityAccountCard ctx={ctx} />,
  renderDetailSections: (acc) => <AntigravityDetailSections account={acc} />,
  renderAutoGuardSection: (ctx) => <AntigravityAutoGuardSection ctx={ctx} />,
  renderSettingsSection: (ctx) => <AntigravitySettingsSection ctx={ctx} />,
};
