import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import {
  CodexAccountCard,
  CodexApiKeyImportTab,
  CodexAutoGuardSection,
  CodexDetailSections,
  CodexSettingsSection,
} from "./CodexAccountCard";
import { CodexIcon } from "./CodexIcon";
import type { CodexPayload, CodexQuota, CodexSettings } from "./types";

export const codexAIPlugin: AIPlatformClientPlugin<CodexPayload, CodexQuota, CodexSettings> = {
  id: "codex",
  displayName: "Codex",
  shortName: "Codex",
  route: "codex",
  brandColorLight: "#109470",
  brandColorDark: "#34D399",
  order: 10,
  defaultPinned: true,
  renderIcon: (props) => <CodexIcon {...props} />,
  renderAccountCard: (ctx) => <CodexAccountCard ctx={ctx} />,
  renderDetailSections: (acc) => <CodexDetailSections account={acc} />,
  renderImportTab: (ctx) => <CodexApiKeyImportTab ctx={ctx} />,
  renderAutoGuardSection: (ctx) => <CodexAutoGuardSection ctx={ctx} />,
  renderSettingsSection: (ctx) => <CodexSettingsSection ctx={ctx} />,
};
