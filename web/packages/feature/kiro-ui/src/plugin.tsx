import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import { KiroAccountCard, KiroOAuthWizardExtras, KiroTokenImportTab } from "./KiroAccountCard";
import { KiroCreditsLedgerTab } from "./KiroCreditsLedgerTab";
import { KiroIcon } from "./KiroIcon";
import type { KiroPayload, KiroQuota, KiroSettings } from "./types";

export const kiroAIPlugin: AIPlatformClientPlugin<KiroPayload, KiroQuota, KiroSettings> = {
  id: "kiro",
  displayName: "Kiro",
  shortName: "Kiro",
  route: "kiro",
  brandColorLight: "#9333EA",
  brandColorDark: "#C084FC",
  order: 60,
  defaultPinned: false,
  renderIcon: (props) => <KiroIcon {...props} />,
  renderAccountCard: (ctx) => <KiroAccountCard ctx={ctx} />,
  renderImportTab: (ctx) => <KiroTokenImportTab ctx={ctx} />,
  renderImportWizardExtras: (ctx) => <KiroOAuthWizardExtras ctx={ctx} />,
  renderUsageExtraTabs: (ctx) => [
    {
      id: "credits-ledger",
      label: "Credits 扣减账本",
      render: () => <KiroCreditsLedgerTab ctx={ctx} />,
    },
  ],
};
