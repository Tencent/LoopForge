import { useCallback, useEffect, useRef, useState } from "react";
import { api, elapsedSeconds, formatElapsed, formatFileSize } from "./api.js";
import HarnessIcon from "./HarnessIcon";
import { uiText } from "./display-copy.js";

const installPath = "/api/assistant/cli-install";
const installNoticeSuffix = " 已安装，请重新发送。";
const installNoticeSuffixEn = " installed. Send your message again.";
const statusMessages = {
  checking: ["正在检查安装状态…", "Checking installation status…"],
  submitting: ["正在提交安装…", "Starting installation…"],
  recovering: ["正在确认安装状态…", "Confirming installation status…"],
};

// Keep the sentence in sync with assistantCLIMissingError. The engine id in
// the parentheses is what the install request sends; it is not a package name.
const missingCLI =
  /^(.+)（([a-z0-9-]+)）没有安装在当前服务器上。安装后即可在对话里使用。/;

export function cliInstallHint(text) {
  const value = String(text || "").trim();
  const match = missingCLI.exec(value) || /^(.+) \(([a-z0-9-]+)\) is not installed on this server\. Install it to use it in this conversation\./.exec(value);
  if (!match) return null;
  return { label: match[1], engine: match[2] };
}

export function cliInstallNotice(label) {
  return label + installNoticeSuffix;
}

export function isCLIInstallNotice(text) {
  const value = String(text || "");
  return value.endsWith(installNoticeSuffix) || value.endsWith(installNoticeSuffixEn);
}

export function displayCLIInstallNotice(text, { firstUse = false } = {}) {
  if (!String(text || "").endsWith(installNoticeSuffix)) return text;
  const label = text.slice(0, -installNoticeSuffix.length);
  if (firstUse) return uiText(`${label} 已就绪，可以发送消息了。`, `${label} is ready. You can send your message now.`);
  return uiText(text, `${label} is installed. Send your message again.`);
}

function installMemory(engine) {
  return `loopforge.cli-install.${engine}`;
}

function rememberedInstall(engine) {
  try {
    return sessionStorage.getItem(installMemory(engine)) === "installing";
  } catch {
    return false;
  }
}

function rememberInstall(engine, installing) {
  try {
    if (installing) sessionStorage.setItem(installMemory(engine), "installing");
    else sessionStorage.removeItem(installMemory(engine));
  } catch {
    // A private window can reject storage. The server status still restores it.
  }
}

// A finished install replaces the missing-CLI sentence and the generic
// generation failure that the same turn may have kept.
export function cliFailureSettles(text, engine, sameEngine) {
  const value = String(text || "").trim();
  const missing = cliInstallHint(value);
  if (missing) return missing.engine === engine;
  return (
    sameEngine &&
    (value === "AI 助手生成失败，请稍后重试" ||
      value === "AI 助手生成失败，具体原因见诊断信息")
  );
}

async function requestCLIInstall(engine, signal, start = false) {
  const requestSignal = AbortSignal.any([signal, AbortSignal.timeout(10000)]);
  const result = start
    ? await api(installPath, {
        method: "POST",
        body: JSON.stringify({ engine }),
        headers: { Prefer: "respond-async" },
        signal: requestSignal,
      })
    : await api(`${installPath}?engine=${encodeURIComponent(engine)}`, {
        signal: requestSignal,
        cache: "no-store",
      });
  if (result?.installed === true) return { status: "installed" };
  if (["missing", "installing", "installed", "failed"].includes(result?.status))
    return result;
  throw new Error(uiText("无法读取安装状态", "Could not read the installation status."));
}

function installRequestRejected(error) {
  return error.status >= 400 && error.status < 500 && error.status !== 408;
}

const nextStatusCheck = () => new Promise((resolve) => setTimeout(resolve, 1000));

async function followCLIInstall(engine, start, signal, update) {
  let pending = start || rememberedInstall(engine);
  let result;
  let lastProgress;
  let submitError;
  if (start) {
    try {
      result = await requestCLIInstall(engine, signal, true);
    } catch (error) {
      if (signal.aborted) return;
      if (installRequestRejected(error)) {
        rememberInstall(engine, false);
        update({ status: "failed", error: error.message });
        return;
      }
      submitError = error.message;
      update({ status: "recovering" });
    }
  }

  let misses = 0;
  let connectionErrors = 0;
  while (!signal.aborted) {
    try {
      result ??= await requestCLIInstall(engine, signal);
      if (signal.aborted) return;
      connectionErrors = 0;
    } catch (error) {
      if (signal.aborted) return;
      connectionErrors += 1;
      const rejected = installRequestRejected(error);
      if (!pending || rejected || connectionErrors >= 3) {
        update({
          status: "unavailable",
          error: rejected ? error.message : uiText("暂时无法查询安装状态。", "The installation status is temporarily unavailable."),
        });
        return;
      }
      update({ ...(lastProgress || { status: "recovering" }), syncing: true });
      await nextStatusCheck();
      continue;
    }

    if (result.status === "installing") {
      pending = true;
      rememberInstall(engine, true);
      lastProgress = result;
      misses = 0;
      update(result);
    } else if (result.status === "missing" && pending && ++misses < 3) {
      update({ ...(lastProgress || { status: "recovering" }), syncing: true });
    } else {
      rememberInstall(engine, false);
      update(result.status === "missing" && pending
        ? { status: "failed", error: submitError || uiText("服务器未找到安装任务，请重试。", "The server could not find the installation job. Try again.") }
        : result);
      return;
    }
    result = null;
    await nextStatusCheck();
  }
}

export function CLIInstallAction({ text, executor, onResult }) {
  const hint = executor || cliInstallHint(text);
  if (!hint) return null;
  return <CLIInstallControl key={hint.engine} {...hint} onResult={onResult} />;
}

function CLIInstallControl({ engine, label, onResult }) {
  const onResultRef = useRef(onResult);
  onResultRef.current = onResult;
  const operation = useRef(null);
  const [view, setView] = useState(() =>
    ({ status: rememberedInstall(engine) ? "recovering" : "checking" }),
  );

  const follow = useCallback((start = false) => {
    operation.current?.abort();
    const controller = new AbortController();
    operation.current = controller;
    const status = start ? "submitting" : rememberedInstall(engine) ? "recovering" : "checking";
    if (start) rememberInstall(engine, true);
    setView({ status });
    void followCLIInstall(engine, start, controller.signal, (next) => {
      setView(next);
      if (next.status === "installed") onResultRef.current?.(cliInstallNotice(label), engine);
    });
  }, [engine, label]);

  useEffect(() => {
    follow();
    return () => operation.current?.abort();
  }, [follow]);

  const { status } = view;
  const failed = status === "failed";
  const unavailable = status === "unavailable";
  const needsDirectory = failed && /没有配置 CLI 安装目录|No CLI installation directory is configured/i.test(view.error || "");
  const needsNpm = failed && /服务器上没有 npm|server needs npm/i.test(view.error || "");
  const setupIssue = needsDirectory || needsNpm;
  const failureMessage = needsDirectory
    ? uiText("请管理员配置安装目录 AGENTFLOW_RUNTIME_CLI_DIR 并重启服务，再点重新检查。", "Ask your administrator to set AGENTFLOW_RUNTIME_CLI_DIR and restart the server, then check again.")
    : needsNpm
      ? uiText("服务器缺少 npm。请管理员安装 Node.js 和 npm，再点重新检查。", "Ask your administrator to install Node.js and npm on the server, then check again.")
      : view.error;
  return (
    <div className="credential-action cli-install-action" data-install-status={status}>
      {status === "installing" || (failed && view.phase && !setupIssue) ? (
        <CLIInstallProgress label={label} view={view} />
      ) : null}
      {statusMessages[status] ? (
        <span className="cli-install-status" role="status">
          <HarnessIcon name="spinner" size={14} motion="busy" />
          {uiText(...statusMessages[status])}
        </span>
      ) : null}
      {status === "installed" ? (
        <span className="cli-install-status" role="status">{displayCLIInstallNotice(cliInstallNotice(label))}</span>
      ) : null}
      {failed || unavailable ? (
        <small className="cli-install-error" role="alert">
          {failureMessage || uiText("安装失败。", "Installation failed.")}
        </small>
      ) : null}
      {status === "missing" || failed || unavailable ? (
        <button type="button" onClick={() => follow(!unavailable && !setupIssue)}>
          <HarnessIcon name={unavailable || setupIssue ? "refresh" : "download"} size={13} />
          {unavailable || setupIssue
            ? uiText("重新检查", "Check again")
            : failed ? uiText("重试安装", "Retry installation") : uiText(`安装 ${label}`, `Install ${label}`)}
        </button>
      ) : null}
      {status === "installing" ? (
        view.syncing ? <small role="status">{uiText("正在重新同步安装状态…", "Refreshing installation status…")}</small>
          : <small>{uiText("安装在服务器上继续，关闭页面也不会中断。", "Installation continues on the server after you close this page.")}</small>
      ) : null}
    </div>
  );
}

function phaseDescription(phase, label) {
  switch (phase) {
    case "waiting": return [0, uiText("正在等待安装…", "Waiting to install…")];
    case "preparing": return [0, uiText("正在准备安装…", "Preparing to install…")];
    case "downloading": return [1, uiText("正在下载安装脚本…", "Downloading the installation script…")];
    case "verifying": return [2, uiText(`正在验证 ${label}…`, `Verifying ${label}…`)];
    default: return [1, uiText(`正在下载和安装 ${label}…`, `Downloading and installing ${label}…`)];
  }
}

function CLIInstallProgress({ label, view }) {
  const installStages = uiText(["准备", "下载与安装", "验证"], ["Preparation", "Download and installation", "Verification"]);
  const failed = view.status === "failed";
  const [step, description] = phaseDescription(view.phase, label);
  const [now, setNow] = useState(() => new Date().toISOString());
  useEffect(() => {
    if (failed || !view.startedAt) return;
    const timer = setInterval(() => setNow(new Date().toISOString()), 1000);
    return () => clearInterval(timer);
  }, [failed, view.startedAt]);
  const elapsed = elapsedSeconds(view.startedAt, failed ? view.updatedAt : now);
  const duration = elapsed !== null ? formatElapsed(elapsed) : "";
  const total = view.totalBytes || 0;
  const downloaded = view.downloadedBytes || 0;
  const size = total
    ? `${formatFileSize(downloaded)} / ${formatFileSize(total)}`
    : downloaded ? uiText(`已下载 ${formatFileSize(downloaded)}`, `Downloaded ${formatFileSize(downloaded)}`) : "";
  return (
    <div className="cli-install-progress">
      <div className="cli-install-progress-heading">
        <strong role="status">{failed ? uiText(`${installStages[step]}失败`, `${installStages[step]} failed`) : description}</strong>
        {duration ? <small>{uiText(`已用时 ${duration}`, `Elapsed time: ${duration}`)}</small> : null}
      </div>
      <ol className="cli-install-stages" aria-label={uiText("安装阶段", "Installation stages")}>
        {installStages.map((name, index) => (
          <li key={name} data-state={index < step ? "done" : index === step ? (failed ? "failed" : "active") : "pending"}
            aria-current={index === step ? "step" : undefined}>
            <span className="cli-install-step" aria-hidden="true">
              {index < step ? <HarnessIcon name="check" size={11} interactive={false} /> : null}
            </span>
            {name}
          </li>
        ))}
      </ol>
      {!failed ? (
        <>
          {size ? <small className="cli-install-size">{size}</small> : null}
          <div className="cli-install-meter" role="progressbar"
            aria-label={total ? uiText("安装脚本下载进度", "Installation script download progress") : description}
            aria-valuemin={total ? 0 : undefined}
            aria-valuemax={total || undefined}
            aria-valuenow={total ? downloaded : undefined}
            aria-valuetext={size || undefined}
            data-measured={total > 0}>
            <span style={total ? { width: `${Math.min(1, downloaded / total) * 100}%` } : undefined} />
          </div>
        </>
      ) : null}
    </div>
  );
}
