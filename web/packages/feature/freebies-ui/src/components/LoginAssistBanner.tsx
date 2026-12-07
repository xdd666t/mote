import React, { useEffect, useRef, useState } from "react";
import { CheckCircle2, ExternalLink, Loader2, X } from "lucide-react";
import { MoteButton, MoteCard } from "@mote/core-design-system";
import { FreebiesStoreContext } from "../store/freebiesStore";

export const LoginAssistBanner: React.FC = () => {
  const activeAssist = FreebiesStoreContext.useSelector((s) => s.activeLoginAssist);
  const pollLoginCapture = FreebiesStoreContext.useSelector((s) => s.pollLoginCapture);
  const openLoginCapture = FreebiesStoreContext.useSelector((s) => s.openLoginCapture);
  const dismissLoginAssist = FreebiesStoreContext.useSelector((s) => s.dismissLoginAssist);

  const [confirming, setConfirming] = useState(false);
  const pollingRef = useRef(false);

  useEffect(() => {
    if (!activeAssist) return;
    let cancelled = false;
    const timer = window.setInterval(() => {
      if (cancelled || pollingRef.current) return;
      pollingRef.current = true;
      void pollLoginCapture(activeAssist.accountId, false).finally(() => {
        pollingRef.current = false;
      });
    }, 1800);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [activeAssist?.accountId, pollLoginCapture]);

  if (!activeAssist) return null;

  const handleConfirmNow = async () => {
    setConfirming(true);
    try {
      await pollLoginCapture(activeAssist.accountId, true);
    } finally {
      setConfirming(false);
    }
  };

  return (
    <MoteCard
      data-testid="freebies-login-assist-banner"
      className="p-3.5"
      style={{
        backgroundColor: "var(--mote-accent-soft)",
        borderColor: "var(--mote-accent)",
      }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-1 items-start gap-2.5">
          <Loader2
            size={15}
            className="mt-0.5 shrink-0 animate-spin"
            style={{ color: "var(--mote-accent)" }}
          />
          <div className="min-w-0 flex-1">
            <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              只需一步：登录「{activeAssist.siteName}」({activeAssist.accountLabel})
            </div>
            <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              {activeAssist.guideText}
            </div>
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-1.5">
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<ExternalLink size={12} />}
            onClick={() => void openLoginCapture(activeAssist.accountId)}
          >
            置顶登录窗
          </MoteButton>
          <MoteButton
            size="sm"
            variant="primary"
            disabled={confirming}
            icon={<CheckCircle2 size={12} />}
            onClick={() => void handleConfirmNow()}
          >
            {confirming ? "正在接管..." : "我已登录，立即接管"}
          </MoteButton>
          <MoteButton
            size="sm"
            variant="ghost"
            className="px-1.5"
            aria-label="取消本次登录引导"
            onClick={() => void dismissLoginAssist(true)}
          >
            <X size={13} />
          </MoteButton>
        </div>
      </div>
    </MoteCard>
  );
};
