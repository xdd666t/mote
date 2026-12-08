import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { QoderIcon } from "./QoderIcon";
const LazyQoderPage = React.lazy(() => import("./QoderPage").then((m) => ({ default: m.QoderPage })));

export const QODER_ROUTE_ID = "qoder";

export const qoderFeatureManifest: FeatureManifest = {
  id: QODER_ROUTE_ID,
  order: 20,
  defaultPinned: false,
  route: {
    id: QODER_ROUTE_ID,
    label: "Qoder",
    shortLabel: "Qoder",
    description: "国内 / 国际严格渠道隔离配额、CN 活动签到与多开实例一键初始化",
    phaseStatus: "live",
    keywords: ["qoder", "alibaba", "国内", "国际", "签到"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <QoderIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyQoderPage /></Suspense>,
};
