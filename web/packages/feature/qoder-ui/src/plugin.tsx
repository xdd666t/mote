import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import { QoderAccountCard, QoderSettingsSection, QoderTokenImportTab } from "./QoderAccountCard";
import { QoderIcon } from "./QoderIcon";
import type { QoderPayload, QoderQuota, QoderSettings } from "./types";

export const qoderAIPlugin: AIPlatformClientPlugin<QoderPayload, QoderQuota, QoderSettings> = {
  id: "qoder",
  displayName: "Qoder",
  shortName: "Qoder",
  route: "qoder",
  brandColorLight: "#2563EB",
  brandColorDark: "#60A5FA",
  order: 50,
  defaultPinned: false,
  renderIcon: (props) => <QoderIcon {...props} />,
  renderAccountCard: (ctx) => <QoderAccountCard ctx={ctx} />,
  renderImportTab: (ctx) => <QoderTokenImportTab ctx={ctx} />,
  renderSettingsSection: (ctx) => <QoderSettingsSection ctx={ctx} />,
};
