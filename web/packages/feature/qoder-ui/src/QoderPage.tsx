import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const QoderPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="qoder" />
  </AIStoreBoundary>
);
