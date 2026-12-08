import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { WorkBuddyIcon } from "./WorkBuddyIcon";
const LazyWorkBuddyPage = React.lazy(() => import("./WorkBuddyPage").then((m) => ({ default: m.WorkBuddyPage })));

export const WORKBUDDY_ROUTE_ID = "workbuddy";

export const workbuddyFeatureManifest: FeatureManifest = {
  id: WORKBUDDY_ROUTE_ID,
  order: 16,
  defaultPinned: true,
  route: {
    id: WORKBUDDY_ROUTE_ID,
    label: "WorkBuddy",
    shortLabel: "WorkBuddy",
    description: "国内版个人/企业积分包到期预警、5.6+ 加密回写校验与每日自动签到",
    phaseStatus: "live",
    keywords: ["workbuddy", "wb", "积分", "签到", "tencent", "国内版"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <WorkBuddyIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyWorkBuddyPage /></Suspense>,
};
