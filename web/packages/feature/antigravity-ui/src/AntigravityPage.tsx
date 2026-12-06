import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";
import { AgyCliProvider } from "./useAgyCliInstaller";

export const AntigravityPage: React.FC = () => (
  <AIStoreBoundary>
    <AgyCliProvider>
      <StandardPlatformWorkbench platform="antigravity" />
    </AgyCliProvider>
  </AIStoreBoundary>
);
