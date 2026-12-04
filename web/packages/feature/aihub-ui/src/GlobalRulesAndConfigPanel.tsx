import React, { useEffect, useState } from "react";
import { FileCode, FileText, Save } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";

interface GlobalRule {
  id: string;
  label: string;
  path: string;
  exists: boolean;
  content: string;
  updatedAt: number;
}

export const GlobalRulesAndConfigPanel: React.FC = () => {
  const env = useAppEnvironment();
  const [mode, setMode] = useState<"rules" | "raw">("rules");
  const [rules, setRules] = useState<GlobalRule[]>([]);
  const [activeRuleId, setActiveRuleId] = useState("claude");
  const [ruleDraft, setRuleDraft] = useState("");
  const [rawTarget, setRawTarget] = useState("claude");
  const [rawPath, setRawPath] = useState("");
  const [rawDraft, setRawDraft] = useState("");
  const [busy, setBusy] = useState(false);

  const loadRules = async () => {
    try {
      const res = (await env.backend.call("aihub.listGlobalRules", {})) as { rules: GlobalRule[] };
      const list = res.rules ?? [];
      setRules(list);
      const found = list.find((r) => r.id === activeRuleId) ?? list[0];
      if (found) {
        setActiveRuleId(found.id);
        setRuleDraft(found.content);
      }
    } catch {
      // ignore
    }
  };

  const loadRawConfig = async (target: string) => {
    try {
      const res = (await env.backend.call("aihub.readRawConfig", { target })) as {
        configPath?: string;
        content?: string;
      };
      setRawPath(res.configPath ?? "");
      setRawDraft(res.content ?? "");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "读取配置文件失败");
    }
  };

  useEffect(() => {
    void loadRules();
  }, []);

  useEffect(() => {
    if (mode === "raw") void loadRawConfig(rawTarget);
  }, [mode, rawTarget]);

  const activeRule = rules.find((r) => r.id === activeRuleId);

  const handleSaveRule = async () => {
    setBusy(true);
    try {
      const res = (await env.backend.call("aihub.saveGlobalRule", {
        ruleId: activeRuleId,
        content: ruleDraft,
      })) as { rules: GlobalRule[] };
      setRules(res.rules ?? []);
      showMoteToast(`已原子保存 ${activeRule?.label ?? activeRuleId}（原文件已自动快照）`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存失败");
    } finally {
      setBusy(false);
    }
  };

  const handleSaveRaw = async () => {
    setBusy(true);
    try {
      await env.backend.call("aihub.saveRawConfig", { target: rawTarget, content: rawDraft });
      showMoteToast(`已校验并原子保存 ${rawTarget} 配置文件`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存配置失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <MoteSegmentedTabs
          variant="subtle"
          value={mode}
          onChange={setMode}
          items={[
            { id: "rules", label: "全局 AI 指令 (CLAUDE.md / AGENTS.md / GEMINI.md)", icon: <FileText size={12} /> },
            { id: "raw", label: "本机 CLI 原始配置直编 (JSON / TOML)", icon: <FileCode size={12} /> },
          ]}
        />
      </div>

      {mode === "rules" ? (
        <div className="flex min-h-0 flex-1 flex-col gap-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1.5">
              {rules.map((r) => (
                <button
                  key={r.id}
                  type="button"
                  onClick={() => {
                    setActiveRuleId(r.id);
                    setRuleDraft(r.content);
                  }}
                  className="mote-focus-ring inline-flex h-8 items-center gap-1.5 rounded-[9px] px-3 text-xs font-medium cursor-pointer"
                  style={{
                    backgroundColor: activeRuleId === r.id ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                    color: activeRuleId === r.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    border: activeRuleId === r.id ? "1px solid var(--mote-accent-ring)" : "1px solid var(--mote-border)",
                  }}
                >
                  <span>{r.label}</span>
                  <MoteBadge tone={r.exists ? "success" : "neutral"}>{r.exists ? "已存在" : "新建"}</MoteBadge>
                </button>
              ))}
            </div>
            <MoteButton size="sm" variant="primary" icon={<Save size={12} />} disabled={busy} onClick={() => void handleSaveRule()}>
              保存全局规则
            </MoteButton>
          </div>

          {activeRule && (
            <div className="font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              路径：{activeRule.path}
            </div>
          )}

          <textarea
            value={ruleDraft}
            onChange={(e) => setRuleDraft(e.target.value)}
            placeholder="编写你的跨项目全局 AI 协作规范（保存前自动备份旧版本）..."
            className="min-h-[340px] flex-1 rounded-[12px] p-4 font-mono text-xs leading-6 outline-none"
            style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
          />
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <MoteSelect value={rawTarget} onChange={(e) => setRawTarget(e.target.value)}>
                <option value="claude">Claude Code (~/.claude/settings.json)</option>
                <option value="codex">Codex CLI (~/.codex/config.toml)</option>
                <option value="gemini">Gemini CLI (~/.gemini/settings.json)</option>
                <option value="opencode">OpenCode (opencode.json)</option>
              </MoteSelect>
              <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {rawPath}
              </span>
            </div>
            <MoteButton size="sm" variant="primary" icon={<Save size={12} />} disabled={busy} onClick={() => void handleSaveRaw()}>
              校验并原子保存
            </MoteButton>
          </div>
          <textarea
            value={rawDraft}
            onChange={(e) => setRawDraft(e.target.value)}
            className="min-h-[340px] flex-1 rounded-[12px] p-4 font-mono text-xs leading-6 outline-none"
            style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
          />
        </div>
      )}
    </div>
  );
};
