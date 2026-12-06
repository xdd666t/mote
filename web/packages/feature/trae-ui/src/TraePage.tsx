import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const TraePage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="trae" />
  </AIStoreBoundary>
);
