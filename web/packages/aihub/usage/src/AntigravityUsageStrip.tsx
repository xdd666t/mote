import React from "react";
import type { AGAccountUsageSummary } from "@mote/aihub-core";
import { PlatformUsageStrip } from "./PlatformUsageStrip";

export interface AntigravityUsageStripProps {
  readonly accountId: string;
  readonly tier: string;
  readonly summary?: AGAccountUsageSummary;
  readonly currency?: string;
  readonly fxRate?: number;
  readonly onOpenUsage?: () => void;
}

export const AntigravityUsageStrip: React.FC<AntigravityUsageStripProps> = ({
  accountId,
  tier,
  summary,
  currency = "USD",
  fxRate = 1,
  onOpenUsage,
}) => (
  <PlatformUsageStrip
    platform="antigravity"
    accountId={accountId}
    tier={tier}
    summary={summary}
    currency={currency}
    fxRate={fxRate}
    testId={`ag-usage-strip-${accountId}`}
    onOpenUsage={onOpenUsage}
  />
);
