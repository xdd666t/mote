import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { TraeIcon } from "./TraeIcon";
const LazyTraePage = React.lazy(() => import("./TraePage").then((m) => ({ default: m.TraePage })));

export const TRAE_ROUTE_ID = "trae";

export const traeFeatureManifest: FeatureManifest = {
  id: TRAE_ROUTE_ID,
  order: 18,
  defaultPinned: false,
  route: {
    id: TRAE_ROUTE_ID,
    label: "Trae",
    shortLabel: "Trae",
    description: "国内 / 国际 / SOLO 四变体配额看板、区域筛选、云端账单归档与 CN 每日签到",
    phaseStatus: "live",
    keywords: ["trae", "solo", "bytedance", "国内", "国际", "签到"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <TraeIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyTraePage /></Suspense>,
};
