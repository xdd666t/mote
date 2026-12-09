import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";
import { CodexDegradeHost } from "./degrade/CodexDegradeHost";

export const CodexPage: React.FC = () => (
  <AIStoreBoundary>
    <div className="relative h-full w-full overflow-hidden">
      <StandardPlatformWorkbench platform="codex" />
      <CodexDegradeHost />
    </div>
  </AIStoreBoundary>
);
