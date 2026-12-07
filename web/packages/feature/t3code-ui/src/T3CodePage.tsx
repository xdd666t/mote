import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const T3CodePage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="t3code" />
  </AIStoreBoundary>
);
