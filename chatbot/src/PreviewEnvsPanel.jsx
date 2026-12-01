import React, { useCallback, useEffect, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { api, sessionPath } from "./api.js";
import "./preview-envs-panel.css";

// Compose preview environments of a conversation. Mirrors the run and
// requirement cards of the management pages (web/app/preview-envs.js): status,
// commit, branch, URL, the preview account password for project readers,
// open through a one-time ticket, destroy.

export const PREVIEW_ENV_STATUS = {
  deploying: ["部署中", "info"],
  ready: ["可访问", "success"],
  failed: ["部署失败", "error"],
  destroying: ["销毁中", "warn"],
  destroyed: ["已销毁", "muted"],
};
const POLL_MS = 5000;
// Deploys stuck past the server's takeover window (deploy timeout + margin).
const DEPLOY_STALE_MS = 40 * 60 * 1000;

export function previewEnvDestroyLabel(env, now = Date.now()) {
  if (env.status === "ready" || env.status === "failed") return "销毁";
  if (env.status === "destroying" && env.lastError) return "重试销毁";
  if (env.status === "deploying" && now - Date.parse(env.updatedAt || "") > DEPLOY_STALE_MS) return "销毁";
  return "";
}

export const previewEnvsBusy = (items = []) =>
  items.some((env) => env.status === "deploying" || env.status === "destroying");

function PreviewEnvCard({ env, adminUser, onChanged, readOnly }) {
  const [confirming, setConfirming] = useState(false);
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [label, tone] = PREVIEW_ENV_STATUS[env.status] || [env.status || "未知", "muted"];
  const live = env.status !== "destroyed" && env.status !== "destroying";
  const destroyLabel = readOnly ? "" : previewEnvDestroyLabel(env);
  // The tab opens before the ticket request so popup blockers keep it.
  const open = async () => {
    setWorking(true);
    setError("");
    const tab = window.open("", "_blank");
    if (tab) tab.opener = null;
    try {
      const res = await api(`/api/preview-envs/${encodeURIComponent(env.id)}/ticket`, { method: "POST", body: "{}" });
      if (tab) tab.location.href = res.url;
      else window.open(res.url, "_blank", "noopener");
    } catch (reason) {
      tab?.close();
      setError(`打开预览失败：${reason.message}`);
    } finally {
      setWorking(false);
    }
  };
  const destroy = async () => {
    setWorking(true);
    setError("");
    try {
      await api(`/api/preview-envs/${encodeURIComponent(env.id)}`, { method: "DELETE" });
    } catch (reason) {
      setError(reason.message);
    } finally {
      setWorking(false);
      setConfirming(false);
      onChanged();
    }
  };
  return (
    <article className="preview-env-card" data-preview-env={env.id}>
      <header>
        <b>{env.repositoryId || "—"}</b>
        <span className="preview-env-badge" data-tone={tone}>
          {label}
        </span>
      </header>
      <dl>
        <dt>提交</dt>
        <dd>{env.sha ? <code title={env.sha}>{env.sha.slice(0, 8)}</code> : "—"}</dd>
        <dt>分支</dt>
        <dd>{env.branch || "—"}</dd>
        <dt>URL</dt>
        <dd>{env.url && live ? <code title={env.url}>{env.url}</code> : "—"}</dd>
        <dt>管理员账号</dt>
        <dd>
          {env.adminPassword ? (
            <>
              <code>{adminUser}</code> / <code>{env.adminPassword}</code>
              <button
                type="button"
                className="preview-env-link"
                aria-label="复制管理员密码"
                onClick={() => navigator.clipboard?.writeText(env.adminPassword)}
              >
                复制
              </button>
            </>
          ) : (
            <span className="muted">仅项目成员可见</span>
          )}
        </dd>
      </dl>
      {env.lastError ? <p className="preview-env-error">{env.lastError}</p> : null}
      {error ? (
        <p className="preview-env-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="preview-env-actions">
        {env.status === "ready" && env.adminPassword ? (
          <button type="button" className="preview-env-primary" disabled={working} onClick={open}>
            打开预览
          </button>
        ) : null}
        {destroyLabel ? (
          confirming ? (
            <>
              <button type="button" className="preview-env-danger" disabled={working} onClick={destroy}>
                确认销毁
              </button>
              <button type="button" className="preview-env-link" onClick={() => setConfirming(false)}>
                取消
              </button>
            </>
          ) : (
            <button type="button" className="preview-env-link" onClick={() => setConfirming(true)}>
              {destroyLabel}
            </button>
          )
        ) : null}
      </div>
    </article>
  );
}

export default function PreviewEnvsPanel({ sessionId, workspaceRunId = "", readOnly = false }) {
  const [list, setList] = useState(null);
  const [deploying, setDeploying] = useState(false);
  const [notice, setNotice] = useState(null);
  // Pushed branches to choose from when the workspace does not settle it.
  const [choices, setChoices] = useState(null);
  const alive = useRef(true);
  const load = useCallback(async () => {
    if (!sessionId) return;
    try {
      const data = await api(`${sessionPath(sessionId)}/preview-envs`);
      if (alive.current) setList(data);
    } catch (reason) {
      if (alive.current) setList({ error: reason.message });
    }
  }, [sessionId]);
  useEffect(() => {
    alive.current = true;
    setList(null);
    setNotice(null);
    setChoices(null);
    load();
    return () => {
      alive.current = false;
    };
  }, [load]);
  const busy = previewEnvsBusy(list?.items);
  useEffect(() => {
    if (!busy) return undefined;
    const timer = setInterval(load, POLL_MS);
    return () => clearInterval(timer);
  }, [busy, load]);
  const deploy = async (branch = "") => {
    setDeploying(true);
    setNotice(null);
    setChoices(null);
    try {
      const res = await api(`${sessionPath(sessionId)}/preview-envs`, { method: "POST", body: JSON.stringify(branch ? { branch } : {}) });
      const extra = [...(res.skipped || []), ...(res.errors || [])];
      setNotice({ tone: "ok", text: `已开始部署 ${res.items?.length || 0} 个预览环境，通常需要 2–7 分钟。${extra.length ? extra.join("；") : ""}` });
    } catch (reason) {
      if (reason.data?.code === "branch_choice" && reason.data.choices?.length) {
        setChoices(reason.data.choices);
      } else {
        setNotice({ tone: "error", text: reason.message });
      }
    } finally {
      setDeploying(false);
      load();
    }
  };
  const choiceBranches = [...new Set((choices || []).flatMap((c) => c.branches || []))];
  const items = list?.items || [];
  const disabledReason = !workspaceRunId
    ? "本次会话还没有工作区"
    : list && list.enabled === false
      ? list.reason || "本实例未启用 Compose 预览环境"
      : "";
  return (
    <div className="preview-envs-panel">
      <div className="preview-envs-toolbar">
        {readOnly ? null : (
          <button
            type="button"
            className="preview-env-primary"
            disabled={deploying || !!disabledReason}
            title={disabledReason || "提交并推送工作区的工作分支后，部署为可访问的预览环境"}
            onClick={() => deploy()}
          >
            <HarnessIcon name="globe" size={14} />
            <span>{deploying ? "正在发布…" : "发布预览"}</span>
          </button>
        )}
        <button type="button" className="preview-env-link" aria-label="刷新预览环境" onClick={load}>
          <HarnessIcon name="refresh" size={14} />
        </button>
      </div>
      {choiceBranches.length ? (
        <div className="preview-envs-choice" role="group" aria-label="选择要发布的分支">
          <p className="preview-envs-notice">
            {(choices || []).map((c) => c.name).join("、")} 有多个已推送分支，请选择要发布的分支：
          </p>
          <div className="preview-env-actions">
            {choiceBranches.map((branch) => (
              <button key={branch} type="button" className="preview-env-link" disabled={deploying} onClick={() => deploy(branch)}>
                <code>{branch}</code>
              </button>
            ))}
            <button type="button" className="preview-env-link" onClick={() => setChoices(null)}>
              取消
            </button>
          </div>
        </div>
      ) : null}
      {notice ? (
        <p className={`preview-envs-notice is-${notice.tone}`} role={notice.tone === "error" ? "alert" : "status"}>
          {notice.text}
        </p>
      ) : null}
      {!list ? (
        <p className="preview-envs-empty">正在读取预览环境…</p>
      ) : list.error ? (
        <p className="preview-envs-empty" role="alert">
          预览环境加载失败：{list.error}
        </p>
      ) : !items.length ? (
        <p className="preview-envs-empty">
          {disabledReason ||
            "还没有预览环境。让助手提交并推送工作分支后点「发布预览」，含 .loopforge/preview/compose.yaml 的仓库会在这里出现一个环境。"}
        </p>
      ) : (
        <div className="preview-env-list">
          {items.map((env) => (
            <PreviewEnvCard key={env.id} env={env} adminUser={list.adminUser || "preview"} onChanged={load} readOnly={readOnly} />
          ))}
        </div>
      )}
    </div>
  );
}
