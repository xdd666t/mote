import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const ZedPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="zed" />
  </AIStoreBoundary>
);
