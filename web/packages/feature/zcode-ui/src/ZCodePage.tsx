import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const ZCodePage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="zcode" />
  </AIStoreBoundary>
);
