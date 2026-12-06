import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import {
  WorkBuddyAccountCard,
  WorkBuddyAutoGuardSection,
  WorkBuddyDetailSections,
  WorkBuddySettingsSection,
} from "./WorkBuddyAccountCard";
import { WorkBuddyIcon } from "./WorkBuddyIcon";
import type { WorkBuddyPayload, WorkBuddyQuota, WorkBuddySettings } from "./types";

export const workbuddyAIPlugin: AIPlatformClientPlugin<WorkBuddyPayload, WorkBuddyQuota, WorkBuddySettings> = {
  id: "workbuddy",
  displayName: "WorkBuddy",
  shortName: "WorkBuddy",
  route: "workbuddy",
  brandColorLight: "#D97706",
  brandColorDark: "#FBBF24",
  order: 30,
  defaultPinned: true,
  renderIcon: (props) => <WorkBuddyIcon {...props} />,
  renderAccountCard: (ctx) => <WorkBuddyAccountCard ctx={ctx} />,
  renderDetailSections: (acc) => <WorkBuddyDetailSections account={acc} />,
  renderAutoGuardSection: (ctx) => <WorkBuddyAutoGuardSection ctx={ctx} />,
  renderSettingsSection: (ctx) => <WorkBuddySettingsSection ctx={ctx} />,
};
