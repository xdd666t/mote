import React, { useEffect, useMemo, useRef, useState } from "react";
import { Tags } from "lucide-react";
import type {
  AIPlatformId,
  AccountGroup,
  AccountTag,
  DeviceFingerprintProfile,
  ProxyBindingConfig,
  ProxyProfileView,
} from "../types";
import { MoteButton, MoteDialogFrame, MoteInput } from "@mote/core-design-system";
import type { MetaEditTarget } from "../AIHubState";
import type { CodexAPIKeyForm } from "../AIHubViewModel";
import { TagSelector } from "../TagSelector";

export const AccountMetaDialog: React.FC<{
  readonly target: MetaEditTarget | null;
  readonly groups: readonly AccountGroup[];
  readonly tags?: readonly AccountTag[];
  readonly fallbackTagsByPlatform?: Readonly<Record<AIPlatformId, readonly string[]>>;
  readonly proxyProfiles?: readonly ProxyProfileView[];
  readonly fingerprintProfiles?: readonly DeviceFingerprintProfile[];
  readonly accountProxy?: ProxyBindingConfig;
  readonly accountFingerprintId?: string;
  readonly onClose: () => void;
  readonly onSaveMeta: (notes: string, tags: string[], groupId: string) => Promise<boolean>;
  readonly onSaveCodexApiKey: (form: CodexAPIKeyForm) => Promise<boolean>;
  readonly onSaveAccountProxy?: (platform: AIPlatformId, accountId: string, proxy: ProxyBindingConfig) => Promise<boolean>;
  readonly onSaveAccountFingerprint?: (platform: AIPlatformId, accountId: string, fingerprintId: string) => Promise<boolean>;
  readonly onCreateTag?: (platform: AIPlatformId, name: string) => Promise<string | null>;
  readonly onOpenTagManager?: () => void;
}> = ({
  target,
  groups,
  tags = [],
  fallbackTagsByPlatform,
  proxyProfiles = [],
  fingerprintProfiles = [],
  accountProxy,
  accountFingerprintId = "",
  onClose,
  onSaveMeta,
  onSaveCodexApiKey,
  onSaveAccountProxy,
  onSaveAccountFingerprint,
  onCreateTag,
  onOpenTagManager,
}) => {
  const [notes, setNotes] = useState("");
  const [selectedTags, setSelectedTags] = useState<string[]>([]);
  const [groupId, setGroupId] = useState("");
  const [proxySelect, setProxySelect] = useState("inherit");
  const [fingerprintSelect, setFingerprintSelect] = useState("");
  const [name, setName] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [model, setModel] = useState("");
  const [saving, setSaving] = useState(false);
  const prevScopedTagsRef = useRef<readonly AccountTag[]>([]);

  const isCodexApiKey = Boolean(target?.codexApiKeyRecord && target.codexApiKeyRecord.authMode === "apikey");
  const scopedGroups = target ? groups.filter((g) => g.platform === target.platform) : [];
  const scopedRegisteredTags = useMemo(
    () =>
      target
        ? tags
            .filter((t) => t.platform === target.platform)
            .slice()
            .sort((a, b) => a.order - b.order || a.createdAt - b.createdAt)
        : [],
    [target, tags],
  );
  const availableTags = useMemo(() => {
    if (!target) return [];
    const registered = scopedRegisteredTags.map((t) => t.name);
    const fallback = fallbackTagsByPlatform?.[target.platform] ?? [];
    const out: string[] = [];
    const seen = new Set<string>();
    for (const t of [...registered, ...fallback]) {
      const lower = t.toLowerCase();
      if (seen.has(lower)) continue;
      seen.add(lower);
      out.push(t);
    }
    return out;
  }, [target, scopedRegisteredTags, fallbackTagsByPlatform]);

  useEffect(() => {
    if (!target) return;
    setNotes(target.notes);
    setSelectedTags([...target.tags]);
    setGroupId(target.groupId);
    if (accountProxy?.mode === "direct") {
      setProxySelect("direct");
    } else if (accountProxy?.mode === "profile" && accountProxy.profileId) {
      setProxySelect(`profile:${accountProxy.profileId}`);
    } else {
      setProxySelect("inherit");
    }
    setFingerprintSelect(accountFingerprintId || "");
    prevScopedTagsRef.current = scopedRegisteredTags;
    if (target.codexApiKeyRecord) {
      setName(target.codexApiKeyRecord.displayName || target.codexApiKeyRecord.email);
      setApiKey("");
      setBaseUrl(target.codexApiKeyRecord.apiBaseUrl || "");
      setModel(target.codexApiKeyRecord.apiModel || "");
    }
  }, [target]);

  useEffect(() => {
    if (!target) return;
    const prev = prevScopedTagsRef.current;
    prevScopedTagsRef.current = scopedRegisteredTags;
    if (prev.length === 0) return;
    const nextById = new Map(scopedRegisteredTags.map((t) => [t.id, t.name]));
    const renamed = new Map<string, string>();
    const deleted = new Set<string>();
    for (const oldTag of prev) {
      const nextName = nextById.get(oldTag.id);
      if (!nextName) {
        deleted.add(oldTag.name.toLowerCase());
      } else if (nextName !== oldTag.name) {
        renamed.set(oldTag.name.toLowerCase(), nextName);
      }
    }
    if (renamed.size === 0 && deleted.size === 0) return;
    setSelectedTags((cur) => {
      const out: string[] = [];
      const seen = new Set<string>();
      for (const item of cur) {
        const lower = item.toLowerCase();
        if (deleted.has(lower)) continue;
        const mapped = renamed.get(lower) ?? item;
        const mk = mapped.toLowerCase();
        if (!seen.has(mk)) {
          seen.add(mk);
          out.push(mapped);
        }
      }
      return out;
    });
  }, [target, scopedRegisteredTags]);

  const handleSubmit = async () => {
    if (!target) return;
    setSaving(true);
    try {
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
        ok = await onSaveMeta(notes.trim(), selectedTags, groupId);
      }
      if (ok && onSaveAccountProxy) {
        const nextProxy: ProxyBindingConfig =
          proxySelect === "direct"
            ? { mode: "direct" }
            : proxySelect.startsWith("profile:")
              ? { mode: "profile", profileId: proxySelect.slice("profile:".length) }
              : { mode: "inherit" };
        ok = await onSaveAccountProxy(target.platform, target.id, nextProxy);
      }
      if (ok && onSaveAccountFingerprint) {
        ok = await onSaveAccountFingerprint(target.platform, target.id, fingerprintSelect);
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
      fixedHeight={isCodexApiKey ? "590px" : onSaveAccountProxy ? "530px" : "430px"}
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
          <div className="mb-1.5 flex items-center justify-between gap-2">
            <label className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              自定义标签（直接点选或新建）
            </label>
            {onOpenTagManager && (
              <button
                type="button"
                data-testid="meta-open-tag-manager"
                onClick={onOpenTagManager}
                className="inline-flex items-center gap-1 text-[11px] font-medium cursor-pointer hover:underline"
                style={{ color: "var(--mote-accent)" }}
              >
                <Tags size={11} />
                管理标签
              </button>
            )}
          </div>
          <TagSelector
            availableTags={availableTags}
            selectedTags={selectedTags}
            onChangeSelected={setSelectedTags}
            onCreateTag={
              target && onCreateTag
                ? (tagName) => onCreateTag(target.platform, tagName)
                : undefined
            }
            disabled={saving}
            testIdPrefix="meta-tag-selector"
          />
        </div>
        {(onSaveAccountProxy || onSaveAccountFingerprint) && (
          <div
            className="flex flex-col gap-2 rounded-[10px] p-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <div className="text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              同源代理与粘性设备指纹（后台刷新 / 查额 / 多开默认）
            </div>
            {onSaveAccountProxy && (
              <div>
                <label className="mb-1 block text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>账号绑定代理</label>
                <select
                  aria-label="账号绑定代理"
                  value={proxySelect}
                  onChange={(e) => setProxySelect(e.target.value)}
                  className="mote-focus-ring h-7 w-full rounded-[7px] px-2 text-[11px] outline-none"
                  style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
                >
                  <option value="inherit">跟随平台默认 / 系统代理</option>
                  <option value="direct">强制直连</option>
                  {proxyProfiles.map((p) => (
                    <option key={p.id} value={`profile:${p.id}`}>
                      {p.name} ({p.displayEndpoint})
                    </option>
                  ))}
                </select>
              </div>
            )}
            {onSaveAccountFingerprint && (
              <div>
                <label className="mb-1 block text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>账号绑定设备指纹</label>
                <select
                  aria-label="账号绑定设备指纹"
                  value={fingerprintSelect}
                  onChange={(e) => setFingerprintSelect(e.target.value)}
                  className="mote-focus-ring h-7 w-full rounded-[7px] px-2 text-[11px] outline-none"
                  style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
                >
                  <option value="">默认（按多开实例各自自动隔离）</option>
                  {fingerprintProfiles.map((fp) => (
                    <option key={fp.id} value={fp.id}>
                      {fp.name} ({fp.machineId.slice(0, 8)}…)
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
