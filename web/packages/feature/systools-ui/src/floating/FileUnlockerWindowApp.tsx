import React, { useEffect, useState } from "react";
import { Unlock, X } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { FileUnlockerCore } from "../studios/FileUnlockerCore";

const DragRegionStyle = { WebkitAppRegion: "drag" } as React.CSSProperties;
const NoDragStyle = { WebkitAppRegion: "no-drag" } as React.CSSProperties;

function readInitialTargetFromURL(): string {
  if (typeof window === "undefined") return "";
  return new URLSearchParams(window.location.search).get("target")?.trim() ?? "";
}

export const FileUnlockerWindowApp: React.FC = () => {
  const env = useAppEnvironment();
  const [targetPath, setTargetPath] = useState<string>(() => readInitialTargetFromURL());

  useEffect(() => {
    const unsub = env.backend.subscribe("systools.unlockerTarget", (payload) => {
      if (payload?.targetPath) {
        setTargetPath(payload.targetPath);
      }
    });
    return () => unsub();
  }, [env]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      if (document.querySelector('[role="dialog"]')) return;
      void env.backend.call("systools.closeUnlockerWindow", {}).catch(() => {});
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [env]);

  return (
    <div
      data-testid="systools-unlocker-window"
      className="flex h-screen w-screen flex-col overflow-hidden"
      style={{
        backgroundColor: "var(--mote-bg)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border)",
      }}
    >
      {/* 自定义冷通透无边框标题栏 */}
      <header
        className="flex h-10 shrink-0 items-center justify-between px-3.5 select-none"
        style={{
          ...DragRegionStyle,
          backgroundColor: "var(--mote-surface)",
          borderBottom: "1px solid var(--mote-border)",
        }}
      >
        <div className="flex items-center gap-2 text-xs font-semibold">
          <span
            className="flex h-6 w-6 items-center justify-center rounded-[7px]"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            <Unlock size={13} />
          </span>
          <span>Mote 文件解除占用</span>
        </div>

        <button
          type="button"
          style={NoDragStyle}
          title="关闭窗口 (Esc)"
          onClick={() => void env.backend.call("systools.closeUnlockerWindow", {}).catch(() => {})}
          className="flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-danger-soft)] hover:text-[var(--mote-danger)]"
        >
          <X size={14} />
        </button>
      </header>

      <FileUnlockerCore
        targetPath={targetPath}
        onTargetPathChange={setTargetPath}
        compact
        autoScanOnMount
      />
    </div>
  );
};
