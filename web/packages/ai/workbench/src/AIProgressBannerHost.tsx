import React from "react";
import { useAIStore } from "@mote/ai-sdk";
import { ProgressBanner } from "./components/ProgressBanner";

export const AIProgressBannerHost: React.FC = () => {
  const progress = useAIStore((s) => s.progress);
  const checkinProgress = useAIStore((s) => s.checkinProgress);
  const clearCheckinProgress = useAIStore((s) => s.clearCheckinProgress);
  const privacyMode = useAIStore((s) => s.overview?.globalSettings.privacyMode ?? false);
  const clearProgress = useAIStore((s) => s.clearProgress);
  const cancelTask = useAIStore((s) => s.cancelTask);

  return (
    <div className="pointer-events-none fixed bottom-4 right-4 z-40 flex flex-col items-end gap-2">
      {/* 签到浮层固定在刷新浮层上方：两条通道独立，互不挤占 */}
      <ProgressBanner progress={checkinProgress} privacyMode={privacyMode} onDismiss={clearCheckinProgress} />
      <ProgressBanner
        progress={progress}
        privacyMode={privacyMode}
        onDismiss={clearProgress}
        onCancel={(taskId) => void cancelTask(taskId).catch(() => {})}
      />
    </div>
  );
};
