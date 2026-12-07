import React, { useEffect, useMemo, useState } from "react";
import { Download, Globe } from "lucide-react";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  MoteSelect,
  MoteSwitch,
} from "@mote/core-design-system";
import { FreebiesStoreContext } from "../store/freebiesStore";
import type { AccountView, CheckinTask, ProxyView } from "../types";

const EMPTY_PROXIES: readonly ProxyView[] = [];

export interface AccountEditorDialogProps {
  readonly open: boolean;
  readonly task: CheckinTask;
  readonly editingAccount: AccountView | null;
  readonly autoOpenCapture?: boolean;
  readonly onClose: () => void;
}

export const AccountEditorDialog: React.FC<AccountEditorDialogProps> = ({
  open,
  task,
  editingAccount,
  autoOpenCapture = false,
  onClose,
}) => {
  const proxies = FreebiesStoreContext.useSelector((s) => s.snapshot?.proxies ?? EMPTY_PROXIES);
  const upsertAccount = FreebiesStoreContext.useSelector((s) => s.upsertAccount);
  const openLoginCapture = FreebiesStoreContext.useSelector((s) => s.openLoginCapture);
  const captureAccountSession = FreebiesStoreContext.useSelector((s) => s.captureAccountSession);

  const [label, setLabel] = useState(editingAccount?.label || "");
  const [identity, setIdentity] = useState(editingAccount?.identity || "");
  const [enabled, setEnabled] = useState(editingAccount?.enabled ?? true);
  const [proxyId, setProxyId] = useState(editingAccount?.proxyId || "");
  const [cookie, setCookie] = useState("");
  const [authorization, setAuthorization] = useState("");
  const [userId, setUserId] = useState("");
  const [captureUrl, setCaptureUrl] = useState(
    task.webViewConfig?.loginUrl || task.siteUrl || task.httpConfig?.url || "",
  );
  const [windowOpened, setWindowOpened] = useState(false);

  useEffect(() => {
    if (open && autoOpenCapture && editingAccount && captureUrl) {
      void openLoginCapture(editingAccount.id, captureUrl).then((ok) => {
        if (ok) setWindowOpened(true);
      });
    }
  }, [open, autoOpenCapture, editingAccount?.id]);

  const proxyOptions = useMemo(
    () => [
      { value: "", label: "跟随系统代理" },
      { value: "direct", label: "强制直连" },
      ...proxies.map((p) => ({
        value: p.id,
        label: `${p.name} (${p.scheme}://${p.host}:${p.port})`,
      })),
    ],
    [proxies],
  );

  const handleSave = async () => {
    const hasManualCred =
      cookie.trim() !== "" || authorization.trim() !== "" || userId.trim() !== "";
    const ok = await upsertAccount({
      id: editingAccount?.id,
      taskId: task.id,
      label: label.trim(),
      identity: identity.trim(),
      enabled,
      proxyId,
      credentials: hasManualCred
        ? {
            cookie: cookie.trim() || undefined,
            authorization: authorization.trim() || undefined,
            userId: userId.trim() || undefined,
          }
        : undefined,
    });
    if (ok) onClose();
  };

  const handleOpenWindow = async () => {
    if (!editingAccount) return;
    const ok = await openLoginCapture(editingAccount.id, captureUrl);
    if (ok) setWindowOpened(true);
  };

  const handleCaptureNow = async () => {
    if (!editingAccount) return;
    const ok = await captureAccountSession(editingAccount.id, {
      targetUrl: task.siteUrl || captureUrl,
      closeAfter: true,
    });
    if (ok) onClose();
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={editingAccount ? `管理账号 · ${editingAccount.label}` : `为「${task.name}」新增账号`}
      subtitle="同站点多账号物理隔离：独立 WebView2 Session 分区 + 独立代理 + DPAPI 加密凭据"
      size="md"
      footer={
        <>
          <MoteButton size="sm" variant="secondary" onClick={onClose}>
            关闭
          </MoteButton>
          <MoteButton size="sm" variant="primary" disabled={!label.trim()} onClick={() => void handleSave()}>
            保存配置
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-xs">
        <div className="grid grid-cols-2 gap-2">
          <MoteInput value={label} onChange={(e) => setLabel(e.target.value)} placeholder="账号备注（如 主号 / 备用号 A）" />
          <MoteInput value={identity} onChange={(e) => setIdentity(e.target.value)} placeholder="可选标识（邮箱 / 用户名）" />
        </div>

        <div className="flex items-center justify-between gap-2">
          <div className="flex-1">
            <MoteSelect value={proxyId} onValueChange={setProxyId} options={proxyOptions} />
          </div>
          <div className="flex items-center gap-2">
            <span className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              参与自动调度
            </span>
            <MoteSwitch checked={enabled} onChange={setEnabled} ariaLabel="参与自动调度" />
          </div>
        </div>

        {/* 隔离 WebView2 一键登录捕获区（仅已保存账号直接可用） */}
        <div
          className="flex flex-col gap-2 rounded-[11px] p-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between">
            <span className="font-semibold">方式一：独立隔离 WebView2 登录捕获（推荐）</span>
            {editingAccount && (
              <MoteBadge tone={editingAccount.hasCredentials ? "success" : "neutral"}>
                {editingAccount.credentialSummary}
              </MoteBadge>
            )}
          </div>
          <p className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
            在受控沙盒窗口（Untrusted）中正常扫码/输验证码登录，再一键安全提取含 HttpOnly 的完整 Cookie 与 localStorage Token。
          </p>
          {editingAccount ? (
            <>
              <MoteInput
                value={captureUrl}
                onChange={(e) => setCaptureUrl(e.target.value)}
                placeholder="登录页 URL https://..."
              />
              <div className="flex flex-wrap items-center gap-2">
                <MoteButton size="sm" variant="secondary" icon={<Globe size={12} />} onClick={() => void handleOpenWindow()}>
                  {windowOpened ? "重新前置隔离窗口" : "1. 打开隔离登录窗口"}
                </MoteButton>
                <MoteButton size="sm" variant="primary" icon={<Download size={12} />} onClick={() => void handleCaptureNow()}>
                  2. 捕获当前会话并加密
                </MoteButton>
              </div>
            </>
          ) : (
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              请先保存创建该账号，随后即可点击「隔离登录捕获」拉起该账号专属隔离会话窗口。
            </div>
          )}
        </div>

        {/* 手动凭据覆写区 */}
        <div className="flex flex-col gap-2 rounded-[11px] p-3" style={{ border: "1px solid var(--mote-border)" }}>
          <span className="font-semibold">方式二：手动填写凭据（留空保持既有密文不变）</span>
          <MoteInput
            type="password"
            value={cookie}
            onChange={(e) => setCookie(e.target.value)}
            placeholder="Cookie 字符串（如 session=...）"
          />
          <div className="grid grid-cols-2 gap-2">
            <MoteInput
              type="password"
              value={authorization}
              onChange={(e) => setAuthorization(e.target.value)}
              placeholder="Authorization（如 Bearer ...）"
            />
            <MoteInput
              value={userId}
              onChange={(e) => setUserId(e.target.value)}
              placeholder="UserID（如 New-Api-User 数字 ID）"
            />
          </div>
        </div>
      </div>
    </MoteDialogFrame>
  );
};
