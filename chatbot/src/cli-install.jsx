import { chatT, chatServerErrorText } from "./locale.js";
import { useCallback, useEffect, useRef, useState } from "react";
import { api, elapsedSeconds, formatElapsed, formatFileSize } from "./api.js";
import HarnessIcon from "./HarnessIcon";

const installPath = "/api/assistant/cli-install";
const installNoticeSuffix = " 已安装，请重新发送。";
const statusMessages = () => ({
  checking: chatT("正在检查安装状态…", "Đang kiểm tra trạng thái cài đặt…", "Checking installation status…"),
  submitting: chatT("正在提交安装…", "Đang gửi yêu cầu cài đặt…", "Submitting installation…"),
  recovering: chatT("正在确认安装状态…", "Đang xác nhận trạng thái cài đặt…", "Recovering installation status…"),
});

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

export function cliInstallDisplayNotice(text) {
  if (!isCLIInstallNotice(text)) return text;
  const label = String(text).slice(0, -installNoticeSuffix.length);
  return chatT(text, `Đã cài ${label}, vui lòng gửi lại.`, `Installed ${label}; please send again.`);
}

export function isCLIInstallNotice(text) {
  return String(text || "").endsWith(installNoticeSuffix);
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
  throw new Error("无法读取安装状态");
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
        update({ status: "unavailable", error: rejected ? error.message : "暂时无法查询安装状态。" });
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
        ? { status: "failed", error: submitError || "服务器未找到安装任务，请重试。" }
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
  return (
    <div className="credential-action cli-install-action">
      {status === "installing" || (failed && view.phase) ? (
        <CLIInstallProgress label={label} view={view} />
      ) : null}
      {statusMessages()[status] ? (
        <span className="cli-install-status" role="status">
          <HarnessIcon name="spinner" size={14} motion="busy" />
          {statusMessages()[status]}
        </span>
      ) : null}
      {status === "installed" ? (
        <span className="cli-install-status" role="status">{cliInstallDisplayNotice(cliInstallNotice(label))}</span>
      ) : null}
      {failed || unavailable ? (
        <small className="cli-install-error" role="alert">
          {view.error ? chatServerErrorText(view.error) : chatT("安装失败。", "Cài đặt thất bại.", "Installation failed.")}
        </small>
      ) : null}
      {status === "missing" || failed || unavailable ? (
        <button type="button" onClick={() => follow(!unavailable)}>
          <HarnessIcon name={unavailable ? "refresh" : "download"} size={13} />
          {unavailable ? chatT("重新检查", "Kiểm tra lại", "Check again") : failed ? chatT("重试安装", "Thử cài lại", "Retry installation") : chatT(`安装 ${label}`, `Cài ${label}`, `Install ${label}`)}
        </button>
      ) : null}
      {status === "installing" ? (
        view.syncing ? <small role="status">{chatT("正在重新同步安装状态…", "Đang đồng bộ lại trạng thái cài đặt…", "Resyncing installation status…")}</small>
          : <small>{chatT("安装在服务器上继续，关闭页面也不会中断。", "Cài đặt tiếp tục trên máy chủ; đóng trang không làm gián đoạn.", "Installation continues on the server even if you close this page.")}</small>
      ) : null}
    </div>
  );
}

const installStages = () => [chatT("准备", "Chuẩn bị", "Prepare"), chatT("下载与安装", "Tải và cài đặt", "Download and install"), chatT("验证", "Xác minh", "Verify")];

function phaseDescription(phase, label) {
  switch (phase) {
    case "waiting": return [0, chatT("正在等待安装…", "Đang chờ cài đặt…", "Waiting for installation…")];
    case "preparing": return [0, chatT("正在准备安装…", "Đang chuẩn bị cài đặt…", "Preparing installation…")];
    case "downloading": return [1, chatT("正在下载安装脚本…", "Đang tải script cài đặt…", "Downloading installer…")];
    case "verifying": return [2, chatT(`正在验证 ${label}…`, `Đang xác minh ${label}…`, `Verifying ${label}…`)];
    default: return [1, chatT(`正在下载和安装 ${label}…`, `Đang tải và cài ${label}…`, `Downloading and installing ${label}…`)];
  }
}

function CLIInstallProgress({ label, view }) {
  const failed = view.status === "failed";
  const [step, description] = phaseDescription(view.phase, label);
  const [now, setNow] = useState(() => new Date().toISOString());
  useEffect(() => {
    if (failed || !view.startedAt) return;
    const timer = setInterval(() => setNow(new Date().toISOString()), 1000);
    return () => clearInterval(timer);
  }, [failed, view.startedAt]);
  const elapsed = elapsedSeconds(view.startedAt, failed ? view.updatedAt : now);
  const total = view.totalBytes || 0;
  const downloaded = view.downloadedBytes || 0;
  const size = total
    ? `${formatFileSize(downloaded)} / ${formatFileSize(total)}`
    : downloaded ? chatT(`已下载 ${formatFileSize(downloaded)}`, `Đã tải ${formatFileSize(downloaded)}`, `Downloaded ${formatFileSize(downloaded)}`) : "";
  return (
    <div className="cli-install-progress">
      <div className="cli-install-progress-heading">
        <strong role="status">{failed ? chatT(`${installStages()[step]}失败`, `${installStages()[step]} thất bại`, `${installStages()[step]} failed`) : description}</strong>
        {elapsed !== null ? <small>{chatT("已用时", "Thời gian đã qua", "Elapsed")} {formatElapsed(elapsed)}</small> : null}
      </div>
      <ol className="cli-install-stages" aria-label={chatT("安装阶段", "Giai đoạn cài đặt", "Installation stages")}>
        {installStages().map((name, index) => (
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
            aria-label={total ? chatT("安装脚本下载进度", "Tiến độ tải script cài đặt", "Installer download progress") : description}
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
