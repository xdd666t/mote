import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { CopilotIcon } from "./CopilotIcon";
const LazyCopilotPage = React.lazy(() => import("./CopilotPage").then((m) => ({ default: m.CopilotPage })));

export const COPILOT_ROUTE_ID = "copilot";

export const copilotFeatureManifest: FeatureManifest = {
  id: COPILOT_ROUTE_ID,
  order: 25,
  defaultPinned: false,
  route: {
    id: COPILOT_ROUTE_ID,
    label: "GitHub Copilot",
    shortLabel: "Copilot",
    description: "GitHub Copilot 设备码授权、高级模型/Chat/补全配额与 VS Code 加密切号多开",
    phaseStatus: "live",
    keywords: ["copilot", "github", "vscode", "ghcp", "补全"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <CopilotIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyCopilotPage /></Suspense>,
};
