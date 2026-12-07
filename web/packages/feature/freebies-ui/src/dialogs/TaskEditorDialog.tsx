import React, { useEffect, useState } from "react";
import {
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  MoteSelect,
  MoteSwitch,
} from "@mote/core-design-system";
import { FreebiesStoreContext } from "../store/freebiesStore";
import type {
  CheckinTask,
  OfferCategory,
  OfferItem,
  ProtocolTemplate,
  TaskMode,
} from "../types";

export interface TaskEditorDialogProps {
  readonly open: boolean;
  readonly editingTask: CheckinTask | null;
  readonly seedOffer: OfferItem | null;
  readonly onClose: () => void;
}

const EMPTY_TEMPLATES: readonly ProtocolTemplate[] = [];

export const TaskEditorDialog: React.FC<TaskEditorDialogProps> = ({
  open,
  editingTask,
  seedOffer,
  onClose,
}) => {
  const templates = FreebiesStoreContext.useSelector(
    (s) => s.snapshot?.templates ?? EMPTY_TEMPLATES,
  );
  const upsertTask = FreebiesStoreContext.useSelector((s) => s.upsertTask);

  const [name, setName] = useState("");
  const [siteUrl, setSiteUrl] = useState("");
  const [category, setCategory] = useState<OfferCategory>("daily");
  const [mode, setMode] = useState<TaskMode>("http");
  const [templateId, setTemplateId] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [resetHour, setResetHour] = useState("0");

  // HTTP 模式字段
  const [httpMethod, setHttpMethod] = useState("POST");
  const [httpUrl, setHttpUrl] = useState("");
  const [httpBody, setHttpBody] = useState("{}");
  const [balanceUrl, setBalanceUrl] = useState("");
  const [balancePath, setBalancePath] = useState("data.quota");
  const [balanceDivisor, setBalanceDivisor] = useState("500000");
  const [balanceUnit, setBalanceUnit] = useState("$");
  const [successPath, setSuccessPath] = useState("success");
  const [successExpected, setSuccessExpected] = useState("true");
  const [successKeywords, setSuccessKeywords] = useState("签到成功, success");
  const [alreadyKeywords, setAlreadyKeywords] = useState("已签到, already");
  const [rewardPath, setRewardPath] = useState("message");

  // WebView2 模式字段
  const [loginUrl, setLoginUrl] = useState("");
  const [checkinUrl, setCheckinUrl] = useState("");
  const [wvVisible, setWvVisible] = useState(false);
  const [wvWaitMs, setWvWaitMs] = useState("3000");
  const [clickSelector, setClickSelector] = useState("");
  const [wvSuccessKws, setWvSuccessKws] = useState("");
  const [wvAlreadyKws, setWvAlreadyKws] = useState("今日已签到, 已领取");
  const [wvRewardRegex, setWvRewardRegex] = useState("");

  const applyTemplate = (tpl: ProtocolTemplate) => {
    setTemplateId(tpl.id);
    setMode(tpl.mode);
    setCategory(tpl.category);
    setResetHour(String(tpl.resetHour));
    if (!name.trim()) setName(tpl.name);
    if (tpl.siteUrl) setSiteUrl(tpl.siteUrl);
    if (tpl.httpConfig) {
      setHttpMethod(tpl.httpConfig.method || "POST");
      setHttpUrl(tpl.httpConfig.url || "");
      setHttpBody(tpl.httpConfig.body || "{}");
      setBalanceUrl(tpl.httpConfig.balanceUrl || "");
      setBalancePath(tpl.httpConfig.balanceJsonPath || "data.quota");
      setBalanceDivisor(String(tpl.httpConfig.balanceDivisor ?? 500000));
      setBalanceUnit(tpl.httpConfig.balanceUnit || "$");
      setSuccessPath(tpl.httpConfig.successJsonPath || "");
      setSuccessExpected(tpl.httpConfig.successExpected || "true");
      setSuccessKeywords((tpl.httpConfig.successKeywords ?? []).join(", "));
      setAlreadyKeywords((tpl.httpConfig.alreadyKeywords ?? []).join(", "));
      setRewardPath(tpl.httpConfig.rewardJsonPath || "");
    }
    if (tpl.webViewConfig) {
      setLoginUrl(tpl.webViewConfig.loginUrl || "");
      setCheckinUrl(tpl.webViewConfig.checkinUrl || "");
      setWvVisible(Boolean(tpl.webViewConfig.visible));
      setWvWaitMs(String(tpl.webViewConfig.waitMs || 3000));
      setClickSelector(tpl.webViewConfig.clickSelector || "");
      setWvSuccessKws((tpl.webViewConfig.successKeywords ?? []).join(", "));
      setWvAlreadyKws((tpl.webViewConfig.alreadyKeywords ?? []).join(", "));
      setWvRewardRegex(tpl.webViewConfig.rewardRegex || "");
    }
  };

  useEffect(() => {
    if (!open) return;
    if (editingTask) {
      setName(editingTask.name);
      setSiteUrl(editingTask.siteUrl);
      setCategory(editingTask.category);
      setMode(editingTask.mode);
      setTemplateId(editingTask.templateId || "");
      setEnabled(editingTask.enabled);
      setResetHour(String(editingTask.resetHour));
      const hc = editingTask.httpConfig;
      setHttpMethod(hc?.method || "POST");
      setHttpUrl(hc?.url || "");
      setHttpBody(hc?.body || "{}");
      setBalanceUrl(hc?.balanceUrl || "");
      setBalancePath(hc?.balanceJsonPath || "data.quota");
      setBalanceDivisor(String(hc?.balanceDivisor ?? 0));
      setBalanceUnit(hc?.balanceUnit || "");
      setSuccessPath(hc?.successJsonPath || "");
      setSuccessExpected(hc?.successExpected || "true");
      setSuccessKeywords((hc?.successKeywords ?? []).join(", "));
      setAlreadyKeywords((hc?.alreadyKeywords ?? []).join(", "));
      setRewardPath(hc?.rewardJsonPath || "");
      const wc = editingTask.webViewConfig;
      setLoginUrl(wc?.loginUrl || editingTask.siteUrl);
      setCheckinUrl(wc?.checkinUrl || editingTask.siteUrl);
      setWvVisible(Boolean(wc?.visible));
      setWvWaitMs(String(wc?.waitMs || 3000));
      setClickSelector(wc?.clickSelector || "");
      setWvSuccessKws((wc?.successKeywords ?? []).join(", "));
      setWvAlreadyKws((wc?.alreadyKeywords ?? []).join(", "));
      setWvRewardRegex(wc?.rewardRegex || "");
      return;
    }
    if (seedOffer) {
      setName(seedOffer.title);
      setSiteUrl(seedOffer.claimUrl);
      setCategory(seedOffer.category === "other" ? "daily" : seedOffer.category);
      setMode("webview");
      setTemplateId("");
      setEnabled(true);
      setResetHour("0");
      setLoginUrl(seedOffer.claimUrl);
      setCheckinUrl(seedOffer.claimUrl);
      setWvVisible(true);
      setWvWaitMs("3000");
      setClickSelector("");
      setWvSuccessKws("");
      setWvAlreadyKws("今日已签到, 已领取");
      setWvRewardRegex("");
      return;
    }
    // 新建默认加载 NewAPI 标准模板
    setName("");
    setSiteUrl("");
    setEnabled(true);
    if (templates[0]) {
      applyTemplate(templates[0]);
      setName("");
    }
  }, [open, editingTask, seedOffer]);

  const splitCSV = (raw: string) =>
    raw
      .split(/[,，]/)
      .map((s) => s.trim())
      .filter(Boolean);

  const handleSubmit = async () => {
    const saved = await upsertTask({
      id: editingTask?.id,
      name: name.trim(),
      siteUrl: siteUrl.trim(),
      category,
      mode,
      templateId,
      linkedOfferId: editingTask?.linkedOfferId || seedOffer?.id || "",
      enabled,
      resetHour: Number(resetHour) || 0,
      httpConfig:
        mode === "http"
          ? {
              method: httpMethod,
              url: httpUrl.trim(),
              contentType: "application/json",
              headers: {
                Accept: "application/json",
                ...(templateId === "tpl_newapi_standard" ? { "New-Api-User": "{{userId}}" } : {}),
                ...(editingTask?.httpConfig?.headers ?? {}),
              },
              body: httpBody,
              balanceUrl: balanceUrl.trim(),
              balanceMethod: "GET",
              balanceJsonPath: balancePath.trim(),
              balanceDivisor: Number(balanceDivisor) || 0,
              balanceUnit: balanceUnit.trim(),
              successJsonPath: successPath.trim(),
              successExpected: successExpected.trim(),
              successKeywords: splitCSV(successKeywords),
              alreadyKeywords: splitCSV(alreadyKeywords),
              rewardJsonPath: rewardPath.trim(),
              timeoutSec: 20,
            }
          : undefined,
      webViewConfig:
        mode === "webview"
          ? {
              loginUrl: loginUrl.trim() || siteUrl.trim(),
              checkinUrl: checkinUrl.trim() || siteUrl.trim(),
              visible: wvVisible,
              waitMs: Number(wvWaitMs) || 3000,
              clickSelector: clickSelector.trim(),
              successKeywords: splitCSV(wvSuccessKws),
              alreadyKeywords: splitCSV(wvAlreadyKws),
              rewardRegex: wvRewardRegex.trim(),
              timeoutSec: 35,
            }
          : undefined,
    });
    if (saved) onClose();
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={editingTask ? "编辑自动签到任务" : "新建自动签到任务"}
      subtitle="配置站点协议模板与重置时间；敏感 Cookie/Token 在账号层独立 DPAPI 加密，不混入模板"
      size="lg"
      footer={
        <>
          <MoteButton size="sm" variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton
            size="sm"
            variant="primary"
            disabled={!name.trim() || (mode === "http" ? !httpUrl.trim() : !checkinUrl.trim() && !siteUrl.trim())}
            onClick={() => void handleSubmit()}
          >
            保存任务
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-xs">
        {!editingTask && templates.length > 0 && (
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
              快速套用模板：
            </span>
            {templates.map((tpl) => (
              <button
                key={tpl.id}
                type="button"
                onClick={() => applyTemplate(tpl)}
                className="cursor-pointer rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors"
                style={{
                  backgroundColor:
                    templateId === tpl.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                  color: templateId === tpl.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                }}
              >
                {tpl.name}
              </button>
            ))}
          </div>
        )}

        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              任务名称
            </label>
            <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="如 公益站 A / 魔搭每日登录" />
          </div>
          <div>
            <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              站点首页 URL
            </label>
            <MoteInput value={siteUrl} onChange={(e) => setSiteUrl(e.target.value)} placeholder="https://example.com" />
          </div>
        </div>

        <div className="grid grid-cols-3 gap-2.5">
          <div>
            <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              执行引擎
            </label>
            <MoteSelect
              value={mode}
              onValueChange={(v) => setMode(v as TaskMode)}
              options={[
                { value: "http", label: "纯 Go HTTP 协议" },
                { value: "webview", label: "隔离 WebView2 巡检" },
              ]}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              重置周期
            </label>
            <MoteSelect
              value={category}
              onValueChange={(v) => setCategory(v as OfferCategory)}
              options={[
                { value: "daily", label: "每日" },
                { value: "weekly", label: "每周" },
                { value: "monthly", label: "每月" },
              ]}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              每日重置小时 (CST)
            </label>
            <MoteSelect
              value={resetHour}
              onValueChange={setResetHour}
              options={[
                { value: "0", label: "00:00（常规）" },
                { value: "5", label: "05:00（如海绵音乐）" },
                { value: "8", label: "08:00（如 Cloudflare）" },
                { value: "10", label: "10:00（如 Qoder CN）" },
              ]}
            />
          </div>
        </div>

        {mode === "http" ? (
          <div className="flex flex-col gap-2.5 rounded-[12px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
            <div className="text-[11px] font-semibold">HTTP 签到接口与断言</div>
            <div className="grid grid-cols-4 gap-2">
              <MoteSelect
                value={httpMethod}
                onValueChange={setHttpMethod}
                options={[
                  { value: "POST", label: "POST" },
                  { value: "GET", label: "GET" },
                  { value: "PUT", label: "PUT" },
                ]}
              />
              <div className="col-span-3">
                <MoteInput value={httpUrl} onChange={(e) => setHttpUrl(e.target.value)} placeholder="签到接口 URL（支持 {{userId}} 占位符）" />
              </div>
            </div>
            <MoteInput value={httpBody} onChange={(e) => setHttpBody(e.target.value)} placeholder="请求体 JSON（GET 时忽略）" />
            <div className="grid grid-cols-2 gap-2">
              <MoteInput value={successPath} onChange={(e) => setSuccessPath(e.target.value)} placeholder="成功 JSONPath（如 success）" />
              <MoteInput value={successExpected} onChange={(e) => setSuccessExpected(e.target.value)} placeholder="期望值（如 true 或 0）" />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <MoteInput value={successKeywords} onChange={(e) => setSuccessKeywords(e.target.value)} placeholder="成功关键词（逗号分隔）" />
              <MoteInput value={alreadyKeywords} onChange={(e) => setAlreadyKeywords(e.target.value)} placeholder="今日已签关键词（逗号分隔）" />
            </div>
            <div className="grid grid-cols-3 gap-2">
              <div className="col-span-2">
                <MoteInput value={balanceUrl} onChange={(e) => setBalanceUrl(e.target.value)} placeholder="可选查余额 URL（如 /api/user/self）" />
              </div>
              <MoteInput value={balancePath} onChange={(e) => setBalancePath(e.target.value)} placeholder="余额 JSONPath" />
            </div>
            <div className="grid grid-cols-3 gap-2">
              <MoteInput value={balanceDivisor} onChange={(e) => setBalanceDivisor(e.target.value)} placeholder="换算除数（如 500000）" />
              <MoteInput value={balanceUnit} onChange={(e) => setBalanceUnit(e.target.value)} placeholder="单位（$ 或 积分）" />
              <MoteInput value={rewardPath} onChange={(e) => setRewardPath(e.target.value)} placeholder="奖励文本 JSONPath" />
            </div>
          </div>
        ) : (
          <div className="flex flex-col gap-2.5 rounded-[12px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
            <div className="flex items-center justify-between">
              <span className="text-[11px] font-semibold">隔离 WebView2 受控巡检参数</span>
              <div className="flex items-center gap-2">
                <span className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                  巡检时显示窗口
                </span>
                <MoteSwitch checked={wvVisible} onChange={setWvVisible} ariaLabel="巡检时显示窗口" />
              </div>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <MoteInput value={loginUrl} onChange={(e) => setLoginUrl(e.target.value)} placeholder="登录页 URL（捕获登录用）" />
              <MoteInput value={checkinUrl} onChange={(e) => setCheckinUrl(e.target.value)} placeholder="每日签到/个人中心 URL" />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <MoteInput value={clickSelector} onChange={(e) => setClickSelector(e.target.value)} placeholder="可选：签到按钮 CSS 选择器（留空即仅访问页面）" />
              <MoteInput value={wvWaitMs} onChange={(e) => setWvWaitMs(e.target.value)} placeholder="页面稳定等待毫秒（默认 3000）" />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <MoteInput value={wvSuccessKws} onChange={(e) => setWvSuccessKws(e.target.value)} placeholder="可选成功文案关键词（留空则未跳转登录即视为成功）" />
              <MoteInput value={wvAlreadyKws} onChange={(e) => setWvAlreadyKws(e.target.value)} placeholder="已签到关键词" />
            </div>
            <MoteInput value={wvRewardRegex} onChange={(e) => setWvRewardRegex(e.target.value)} placeholder="可选奖励提取正则（如 \\+(\\d+\\s*积分)）" />
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
