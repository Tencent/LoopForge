import React, { useEffect, useState } from "react";
import { api } from "./api.js";
import { loopRunStatusLabel, openLoopRun } from "./runs.js";
import "./run-alerts.css";

export default function RunCompletionNotices({ sessionId }) {
  const [reports, setReports] = useState([]);
  useEffect(() => {
    let active = true;
    let timer;
    const refresh = async () => {
      try {
        const rows = await api(`/api/assistant/sessions/${encodeURIComponent(sessionId)}/run-completions`);
        if (active) setReports(Array.isArray(rows) ? rows : []);
      } catch (error) {
        if (active && [401, 403, 404].includes(error.status)) setReports([]);
      }
      if (active) timer = setTimeout(refresh, 5000);
    };
    void refresh();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [sessionId]);

  return (
    <div aria-live="polite" className={reports.length ? "run-alerts" : undefined}>
      {reports.map((report) => (
        <article className="run-alert is-settled" key={`${report.runId}:${report.sequence}`}>
          <div className="run-alert-title-row">
            <strong>{report.workflowName || "LOOP"} · {loopRunStatusLabel(report)}</strong>
            {report.runAvailable ? (
              <button type="button" className="run-completion-link" onClick={() => openLoopRun(report.runId)}>
                查看运行
              </button>
            ) : null}
          </div>
          <div className="run-alert-meta">主 Agent · {new Date(report.finishedAt).toLocaleString()}</div>
          <div className="run-alert-reason">
            完成 {report.completed}/{report.total} 个节点
            {report.skipped ? `，已跳过 ${report.skipped} 个` : ""}
            {report.failedNodes?.length ? `，失败节点：${report.failedNodes.join("、")}` : ""}
          </div>
          {report.result ? <div className="run-completion-result">{report.result}</div> : null}
        </article>
      ))}
    </div>
  );
}
