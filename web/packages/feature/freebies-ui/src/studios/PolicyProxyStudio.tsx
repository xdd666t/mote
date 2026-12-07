import React, { useEffect, useState } from "react";
import { Activity, Plus, Save, Trash2 } from "lucide-react";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteDialogFrame,
  MoteInput,
  MoteSelect,
  MoteSwitch,
} from "@mote/core-design-system";
import { FreebiesStoreContext } from "../store/freebiesStore";
import { formatShortTime, type PolicyConfig, type ProxyView } from "../types";

export const PolicyProxyStudio: React.FC = () => {
  const snapshot = FreebiesStoreContext.useSelector((s) => s.snapshot);
  const busyProxyIds = FreebiesStoreContext.useSelector((s) => s.busyProxyIds);
  const updatePolicy = FreebiesStoreContext.useSelector((s) => s.updatePolicy);
  const upsertProxy = FreebiesStoreContext.useSelector((s) => s.upsertProxy);
  const deleteProxy = FreebiesStoreContext.useSelector((s) => s.deleteProxy);
  const testProxy = FreebiesStoreContext.useSelector((s) => s.testProxy);

  const [policy, setPolicy] = useState<PolicyConfig | null>(snapshot?.policy ?? null);
  const [proxyDialogOpen, setProxyDialogOpen] = useState(false);
  const [editingProxy, setEditingProxy] = useState<ProxyView | null>(null);
  const [pName, setPName] = useState("");
  const [pScheme, setPScheme] = useState<"http" | "https" | "socks5" | "socks5h">("http");
  const [pHost, setPHost] = useState("127.0.0.1");
  const [pPort, setPPort] = useState("7890");
  const [pUser, setPUser] = useState("");
  const [pPass, setPPass] = useState("");

  useEffect(() => {
    if (snapshot?.policy) {
      setPolicy(snapshot.policy);
    }
  }, [snapshot?.policy]);

  const openCreateProxy = () => {
    setEditingProxy(null);
    setPName("");
    setPScheme("http");
    setPHost("127.0.0.1");
    setPPort("7890");
    setPUser("");
    setPPass("");
    setProxyDialogOpen(true);
  };

  const handleSaveProxy = async () => {
    const ok = await upsertProxy({
      id: editingProxy?.id,
      name: pName.trim(),
      scheme: pScheme,
      host: pHost.trim(),
      port: Number(pPort) || 0,
      username: pUser.trim(),
      password: pPass || undefined,
      enabled: true,
    });
    if (ok) setProxyDialogOpen(false);
  };

  return (
    <div className="flex flex-col gap-3.5 p-4" data-testid="freebies-policy-studio">
      {/* 风控与错峰调度策略 */}
      {policy && (
        <MoteCard className="p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-[14px] font-semibold">全局反风控与错峰调度护栏</h3>
              <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                按每日时间窗为每个账号生成独立随机分钟，叠加账号间延迟抖动与连续鉴权失败熔断，关窗后在 Go 后台低占用常驻运行
              </p>
            </div>
            <MoteButton
              size="sm"
              variant="primary"
              icon={<Save size={13} />}
              onClick={() => void updatePolicy(policy)}
            >
              保存策略
            </MoteButton>
          </div>

          <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 text-xs">
            <div
              className="flex items-center justify-between rounded-[11px] px-3 py-2.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div>
                <div className="font-medium">开启后台定时自动签到</div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  关闭主窗口后依旧低占用定时执行
                </div>
              </div>
              <MoteSwitch
                checked={policy.autoCheckinEnabled}
                ariaLabel="开启后台定时自动签到"
                onChange={(v) => setPolicy({ ...policy, autoCheckinEnabled: v })}
              />
            </div>

            <div
              className="flex items-center justify-between rounded-[11px] px-3 py-2.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div>
                <div className="font-medium">巡检时默认显示隔离窗</div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  遇人机挑战无论此项均强制弹窗交人工
                </div>
              </div>
              <MoteSwitch
                checked={policy.showWebViewOnRun}
                ariaLabel="巡检时默认显示隔离窗"
                onChange={(v) => setPolicy({ ...policy, showWebViewOnRun: v })}
              />
            </div>

            <div
              className="flex items-center justify-between gap-2 rounded-[11px] px-3 py-2.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div>
                <div className="font-medium">连续鉴权失败熔断阈值</div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  达到次数立即暂停防风控封号
                </div>
              </div>
              <MoteInput
                type="number"
                min={1}
                max={10}
                value={policy.circuitThreshold}
                onChange={(e) =>
                  setPolicy({ ...policy, circuitThreshold: Number(e.target.value) || 3 })
                }
                className="h-8 w-16 text-center font-mono"
              />
            </div>

            <div>
              <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                每日错峰时间窗（起止 CST）
              </label>
              <div className="flex items-center gap-2">
                <MoteInput
                  type="time"
                  value={policy.windowStart}
                  onChange={(e) => setPolicy({ ...policy, windowStart: e.target.value })}
                />
                <span style={{ color: "var(--mote-text-tertiary)" }}>至</span>
                <MoteInput
                  type="time"
                  value={policy.windowEnd}
                  onChange={(e) => setPolicy({ ...policy, windowEnd: e.target.value })}
                />
              </div>
            </div>

            <div>
              <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                多账号间随机抖动延迟（秒）
              </label>
              <div className="flex items-center gap-2">
                <MoteInput
                  type="number"
                  min={1}
                  max={60}
                  value={policy.minJitterSec}
                  onChange={(e) =>
                    setPolicy({ ...policy, minJitterSec: Number(e.target.value) || 3 })
                  }
                />
                <span style={{ color: "var(--mote-text-tertiary)" }}>~</span>
                <MoteInput
                  type="number"
                  min={2}
                  max={180}
                  value={policy.maxJitterSec}
                  onChange={(e) =>
                    setPolicy({ ...policy, maxJitterSec: Number(e.target.value) || 10 })
                  }
                />
              </div>
            </div>

            <div>
              <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                情报源自动同步周期（小时）
              </label>
              <MoteInput
                type="number"
                min={1}
                max={72}
                value={policy.autoRefreshFeedHours}
                onChange={(e) =>
                  setPolicy({ ...policy, autoRefreshFeedHours: Number(e.target.value) || 6 })
                }
              />
            </div>
          </div>
        </MoteCard>
      )}

      {/* 账号级独立代理池 */}
      <MoteCard className="p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-[14px] font-semibold">独立代理池（支持账号与 Key 独立绑定）</h3>
            <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
              支持 HTTP / HTTPS / SOCKS5 / SOCKS5H（远端 DNS），代理认证密码同样走 Windows DPAPI 加密落盘
            </p>
          </div>
          <MoteButton size="sm" variant="primary" icon={<Plus size={13} />} onClick={openCreateProxy}>
            新增代理节点
          </MoteButton>
        </div>

        {(snapshot?.proxies?.length ?? 0) === 0 ? (
          <div
            className="mt-3 rounded-[10px] py-6 text-center text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
          >
            尚未配置独立代理节点，当前所有账号默认跟随系统代理或直连
          </div>
        ) : (
          <div className="mt-3 flex flex-col gap-2">
            {(snapshot?.proxies ?? []).map((p) => {
              const busy = Boolean(busyProxyIds[p.id]);
              return (
                <div
                  key={p.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2.5 text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold">{p.name}</span>
                      <MoteBadge tone="neutral">{(p.scheme || "http").toUpperCase()}</MoteBadge>
                      <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                        {p.host}:{p.port}
                      </span>
                      {p.hasPassword && <MoteBadge tone="accent">已加密鉴权</MoteBadge>}
                      {(p.lastLatencyMs ?? 0) > 0 && !p.lastError && (
                        <MoteBadge tone="success">{p.lastLatencyMs}ms</MoteBadge>
                      )}
                      {p.lastError && <MoteBadge tone="danger">{p.lastError}</MoteBadge>}
                    </div>
                    <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      上次测速：{formatShortTime(p.lastTestAt)}
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      disabled={busy}
                      icon={<Activity size={12} />}
                      onClick={() => void testProxy(p.id)}
                    >
                      {busy ? "测速中..." : "测速"}
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      style={{ color: "var(--mote-danger)" }}
                      onClick={() => void deleteProxy(p.id)}
                    >
                      <Trash2 size={13} />
                    </MoteButton>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </MoteCard>

      <MoteDialogFrame
        open={proxyDialogOpen}
        onClose={() => setProxyDialogOpen(false)}
        title="新增独立代理节点"
        size="sm"
        footer={
          <>
            <MoteButton size="sm" variant="secondary" onClick={() => setProxyDialogOpen(false)}>
              取消
            </MoteButton>
            <MoteButton size="sm" variant="primary" disabled={!pName.trim() || !pHost.trim()} onClick={() => void handleSaveProxy()}>
              保存代理
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-2.5 text-xs">
          <MoteInput value={pName} onChange={(e) => setPName(e.target.value)} placeholder="代理名称（如 本地 Clash / 日本住宅节点）" />
          <div className="grid grid-cols-3 gap-2">
            <MoteSelect
              value={pScheme}
              onValueChange={(v) => setPScheme(v as "http" | "https" | "socks5" | "socks5h")}
              options={[
                { value: "http", label: "HTTP" },
                { value: "https", label: "HTTPS" },
                { value: "socks5", label: "SOCKS5" },
                { value: "socks5h", label: "SOCKS5H" },
              ]}
            />
            <MoteInput value={pHost} onChange={(e) => setPHost(e.target.value)} placeholder="127.0.0.1" />
            <MoteInput type="number" value={pPort} onChange={(e) => setPPort(e.target.value)} placeholder="7890" />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <MoteInput value={pUser} onChange={(e) => setPUser(e.target.value)} placeholder="可选用户名" />
            <MoteInput type="password" value={pPass} onChange={(e) => setPPass(e.target.value)} placeholder="可选密码（DPAPI 加密）" />
          </div>
        </div>
      </MoteDialogFrame>
    </div>
  );
};
