import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { KiroIcon } from "./KiroIcon";
const LazyKiroPage = React.lazy(() => import("./KiroPage").then((m) => ({ default: m.KiroPage })));

export const KIRO_ROUTE_ID = "kiro";

export const kiroFeatureManifest: FeatureManifest = {
  id: KIRO_ROUTE_ID,
  order: 22,
  defaultPinned: false,
  route: {
    id: KIRO_ROUTE_ID,
    label: "Kiro",
    shortLabel: "Kiro",
    description: "AWS Social / IdC 登录、Prompt Credits 余额刷新与专属 Credits 扣减账本",
    phaseStatus: "live",
    keywords: ["kiro", "aws", "idc", "credits", "amazon"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <KiroIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyKiroPage /></Suspense>,
};
