import React, { useEffect, useState } from "react";
import { MoteButton, MoteDialogFrame, MoteInput, MoteSelect, showMoteToast } from "@mote/core-design-system";
import {
  useAIStore,
  type PlatformSnapshot,
  type ProxyBindingConfig,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";

export interface AccountMetaDialogProps {
  readonly open: boolean;
  readonly snapshot?: PlatformSnapshot;
  readonly account?: PublicAccountEnvelope;
  readonly onClose: () => void;
}

export const AccountMetaDialog: React.FC<AccountMetaDialogProps> = ({
  open,
  snapshot,
  account,
  onClose,
}) => {
  const updateAccountMeta = useAIStore((s) => s.updateAccountMeta);
  const setAccountProxy = useAIStore((s) => s.setAccountProxy);
  const setAccountFingerprint = useAIStore((s) => s.setAccountFingerprint);

  const [groupId, setGroupId] = useState("");
  const [tagsText, setTagsText] = useState("");
  const [notes, setNotes] = useState("");
  const [proxyMode, setProxyMode] = useState<NonNullable<ProxyBindingConfig["mode"]>>("inherit");
  const [proxyProfileId, setProxyProfileId] = useState("");
  const [fingerprintId, setFingerprintId] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open || !account || !snapshot) return;
    setGroupId(account.groupId ?? "");
    setTagsText((account.tags ?? []).join(", "));
    setNotes(account.notes ?? "");
    const px = snapshot.accountProxies[account.id];
    setProxyMode(px?.mode ?? "inherit");
    setProxyProfileId(px?.profileId ?? "");
    setFingerprintId(snapshot.accountFingerprints[account.id] ?? "");
  }, [open, account, snapshot]);

  if (!account || !snapshot) return null;

  const handleSave = async () => {
    setSaving(true);
    try {
      const tags = tagsText
        .split(/[,，\s]+/)
        .map((s) => s.trim())
        .filter(Boolean);
      await updateAccountMeta(account.platform, account.id, { groupId, tags, notes });
      await setAccountProxy(account.platform, account.id, {
        mode: proxyMode,
        profileId: proxyMode === "profile" ? proxyProfileId : undefined,
      });
      await setAccountFingerprint(account.platform, account.id, fingerprintId);
      showMoteToast("账号属性与隔离绑定已保存");
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="编辑账号属性与隔离绑定"
      subtitle={account.projection.title}
      size="md"
      testId="ai-account-meta-dialog"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton variant="primary" disabled={saving} onClick={() => void handleSave()}>
            {saving ? "保存中..." : "保存"}
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3.5 text-xs">
        <div className="flex flex-col gap-1.5">
          <label className="font-medium">所属分组</label>
          <MoteSelect
            value={groupId}
            options={[
              { value: "", label: "未分组" },
              ...snapshot.groups.map((g) => ({ value: g.id, label: g.name })),
            ]}
            onValueChange={setGroupId}
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="font-medium">标签（逗号或空格分隔）</label>
          <MoteInput
            value={tagsText}
            onChange={(e) => setTagsText(e.target.value)}
            placeholder="例如：主力, 团队, 备用"
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="font-medium">备注</label>
          <textarea
            rows={3}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="记录购买来源、到期提醒或用途..."
            className="w-full rounded-[10px] p-2.5 text-xs outline-none"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px solid var(--mote-border)",
              color: "var(--mote-text-primary)",
            }}
          />
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label className="font-medium">代理模式</label>
            <MoteSelect
              value={proxyMode}
              options={[
                { value: "inherit", label: "继承平台 / 系统" },
                { value: "direct", label: "强制直连" },
                { value: "profile", label: "指定代理档案" },
              ]}
              onValueChange={(v) => setProxyMode(v as NonNullable<ProxyBindingConfig["mode"]>)}
            />
          </div>
          {proxyMode === "profile" && (
            <div className="flex flex-col gap-1.5">
              <label className="font-medium">代理档案</label>
              <MoteSelect
                value={proxyProfileId}
                options={[
                  { value: "", label: "请选择代理..." },
                  ...snapshot.proxyProfiles.map((p) => ({
                    value: p.id,
                    label: `${p.name} (${p.displayEndpoint})`,
                  })),
                ]}
                onValueChange={setProxyProfileId}
              />
            </div>
          )}
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="font-medium">绑定设备指纹档案</label>
          <MoteSelect
            value={fingerprintId}
            options={[
              { value: "", label: "不固定设备指纹" },
              ...snapshot.fingerprintProfiles.map((f) => ({ value: f.id, label: f.name })),
            ]}
            onValueChange={setFingerprintId}
          />
        </div>
      </div>
    </MoteDialogFrame>
  );
};
