import React from "react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { AGUsageModalTab, AntigravitySmartRefreshSettings } from "./types";
import { PlatformUsageModal } from "./PlatformUsageModal";

export interface AntigravityUsageModalProps {
  readonly open: boolean;
  readonly env: AppEnvironment;
  readonly initialAccountEmail: string;
  readonly initialTab: AGUsageModalTab;
  readonly smartRefreshSettings: AntigravitySmartRefreshSettings;
  readonly privacyMode: boolean;
  readonly onClose: () => void;
  readonly onUpdateSmartRefresh: (next: AntigravitySmartRefreshSettings) => Promise<void>;
  readonly onOpenSettings: () => void;
  readonly onAfterManualScan: () => void;
}

export const AntigravityUsageModal: React.FC<AntigravityUsageModalProps> = ({
  initialAccountEmail,
  onAfterManualScan,
  ...rest
}) => (
  <PlatformUsageModal
    {...rest}
    platform="antigravity"
    initialAccountKey={initialAccountEmail}
    onAfterManualScan={() => onAfterManualScan()}
  />
);
