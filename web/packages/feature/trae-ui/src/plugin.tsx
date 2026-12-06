import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import { TraeAccountCard, TraeSettingsSection, TraeTokenImportTab } from "./TraeAccountCard";
import { TraeIcon } from "./TraeIcon";
import type { TraePayload, TraeQuota, TraeSettings } from "./types";

export const traeAIPlugin: AIPlatformClientPlugin<TraePayload, TraeQuota, TraeSettings> = {
  id: "trae",
  displayName: "Trae",
  shortName: "Trae",
  route: "trae",
  brandColorLight: "#059669",
  brandColorDark: "#34D399",
  order: 40,
  defaultPinned: false,
  renderIcon: (props) => <TraeIcon {...props} />,
  renderAccountCard: (ctx) => <TraeAccountCard ctx={ctx} />,
  renderImportTab: (ctx) => <TraeTokenImportTab ctx={ctx} />,
  renderSettingsSection: (ctx) => <TraeSettingsSection ctx={ctx} />,
};
