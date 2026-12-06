import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const KiroPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="kiro" />
  </AIStoreBoundary>
);
