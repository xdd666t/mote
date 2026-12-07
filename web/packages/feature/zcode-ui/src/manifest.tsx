import type { FeatureManifest } from "@mote/core-navigation";
import { ZCodeIcon } from "./ZCodeIcon";
import { ZCodePage } from "./ZCodePage";

export const ZCODE_ROUTE_ID = "zcode";

export const zcodeFeatureManifest: FeatureManifest = {
  id: ZCODE_ROUTE_ID,
  order: 30,
  defaultPinned: false,
  route: {
    id: ZCODE_ROUTE_ID,
    label: "ZCode",
    shortLabel: "ZCode",
    description: "智谱 ZCode (BigModel 国内 / Z.ai 国际) AES-256-GCM 凭据加密、OAuth 与 API Key 双模切号及隔离多开",
    phaseStatus: "live",
    keywords: ["zcode", "z.ai", "zai", "bigmodel", "zhipu", "glm", "智谱"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <ZCodeIcon size={size} />,
  renderPage: () => <ZCodePage />,
};
