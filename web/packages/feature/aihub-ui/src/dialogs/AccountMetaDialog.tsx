import React, { useEffect, useState } from "react";
import type { AccountGroup } from "@mote/domain";
import { MoteButton, MoteDialogFrame, MoteInput } from "@mote/core-design-system";
import type { MetaEditTarget } from "../AIHubState";
import type { CodexAPIKeyForm } from "../AIHubViewModel";

export const AccountMetaDialog: React.FC<{
  readonly target: MetaEditTarget | null;
  readonly groups: readonly AccountGroup[];
  readonly onClose: () => void;
  readonly onSaveMeta: (notes: string, tags: string[], groupId: string) => Promise<boolean>;
  readonly onSaveCodexApiKey: (form: CodexAPIKeyForm) => Promise<boolean>;
}> = ({ target, groups, onClose, onSaveMeta, onSaveCodexApiKey }) => {
  const [notes, setNotes] = useState("");
  const [tagsText, setTagsText] = useState("");
  const [groupId, setGroupId] = useState("");
  const [name, setName] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [model, setModel] = useState("");
  const [saving, setSaving] = useState(false);

  const isCodexApiKey = Boolean(target?.codexApiKeyRecord && target.codexApiKeyRecord.authMode === "apikey");
  const scopedGroups = target ? groups.filter((g) => g.platform === target.platform) : [];

  useEffect(() => {
    if (!target) return;
    setNotes(target.notes);
    setTagsText(target.tags.join(", "));
    setGroupId(target.groupId);
    if (target.codexApiKeyRecord) {
      setName(target.codexApiKeyRecord.displayName || target.codexApiKeyRecord.email);
      setApiKey("");
      setBaseUrl(target.codexApiKeyRecord.apiBaseUrl || "");
      setModel(target.codexApiKeyRecord.apiModel || "");
    }
  }, [target]);

  const handleSubmit = async () => {
    if (!target) return;
    setSaving(true);
    try {
      const tags = tagsText
        .split(/[,，\n]/)
        .map((s) => s.trim())
        .filter(Boolean);
      let ok = true;
      if (isCodexApiKey) {
        ok = await onSaveCodexApiKey({
          id: target.id,
          name: name.trim(),
          apiKey: apiKey.trim(),
          baseUrl: baseUrl.trim(),
          model: model.trim(),
          notes: notes.trim(),
        });
      }
      if (ok) {
        ok = await onSaveMeta(notes.trim(), tags, groupId);
      }
      if (ok) onClose();
    } finally {
      setSaving(false);
    }
  };

  return (
    <MoteDialogFrame
      open={Boolean(target)}
      onClose={onClose}
      title={isCodexApiKey ? "编辑 Codex API Key" : "编辑账号备注、标签与分组"}
      subtitle={target?.label}
      size="sm"
      fixedHeight={isCodexApiKey ? "500px" : "360px"}
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>取消</MoteButton>
          <MoteButton variant="primary" disabled={saving} onClick={() => void handleSubmit()}>
            保存
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {isCodexApiKey && (
          <>
            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>名称</label>
              <MoteInput value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>新 API Key（留空保持不变）</label>
              <MoteInput type="password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder="留空则沿用原加密密钥" />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>Base URL</label>
                <MoteInput value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://api.openai.com/v1" />
              </div>
              <div>
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>默认模型</label>
                <MoteInput value={model} onChange={(e) => setModel(e.target.value)} placeholder="gpt-5-codex" />
              </div>
            </div>
          </>
        )}
        <div>
          <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>所属分组</label>
          <select
            value={groupId}
            onChange={(e) => setGroupId(e.target.value)}
            className="mote-focus-ring h-8 w-full rounded-[8px] px-2.5 text-xs outline-none"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-primary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <option value="">未分组</option>
            {scopedGroups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>备注</label>
          <MoteInput value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="如：主力工作号 / 备用号" />
        </div>
        <div>
          <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>标签（逗号分隔）</label>
          <MoteInput value={tagsText} onChange={(e) => setTagsText(e.target.value)} placeholder="如：主力, 团队, 自动签到" />
        </div>
      </div>
    </MoteDialogFrame>
  );
};
