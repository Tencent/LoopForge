import { useEffect, useRef, useState } from "react";
import { useResource } from "./client";
import type { Activity, Host } from "./client";
import { Icon, LoadState } from "./kit";
import { useRoom } from "./squadClient";
import { owner, Status } from "./squadKit";
import type { Room, Save } from "./squadClient";
import { SquadCoordinator } from "./SquadCoordinator";
import { SquadDialog } from "./SquadDialog";
import type { Editor } from "./SquadDialog";

type Issue = Activity["recent"][number];
export function Squad({ host }: { host: Host }) {
  const { active, go, t, squad: id } = host;
  const project = host.projects.find((p) => p.id === active);
  const [term, find] = useState("");
  const [offset, page] = useState(0);
  const [query, commit] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => {
      commit(term.trim());
      page(0);
    }, 250);
    return () => clearTimeout(timer);
  }, [term]);
  const params = new URLSearchParams({
    view: "issues",
    id: id || "",
    q: id ? "" : query,
    offset: String(id ? 0 : offset),
  });
  const url =
    "/api/projects/" + encodeURIComponent(active) + "/overview?" + params;
  const { data, error, reload } = useResource(
    project ? url : "",
    (s) =>
      host.request(url, { silent: true, signal: s }) as Promise<{
        items: Issue[];
        more: boolean;
        canWrite: boolean;
      }>,
  );
  const issue = id && data?.items.find((x) => x.id === id);
  return (
    <div className="ws-wrap sq" data-i18n-skip="">
      <header className="ws-title">
        <div>
          <button
            aria-label={t("返回项目空间", "Back to project space")}
            onClick={() => go("overview")}
          >
            <Icon name="folder" />
            <span>{project?.name || t("项目空间", "Project space")}</span>
          </button>
          <Icon name="right" />
          <h1>{t("小队群聊", "Squad chat")}</h1>
        </div>
        {id ? (
          <button onClick={() => go("squad")}>
            {t("切换需求", "Switch issue")}
          </button>
        ) : (
          data?.canWrite && (
            <button onClick={() => go("newIssue")}>
              <Icon name="plus" />
              {t("新建需求", "New requirement")}
            </button>
          )
        )}
      </header>
      {!project ? (
        <p>{t("先从项目空间选择项目。", "Select a project to continue.")}</p>
      ) : !id ? (
        <section className="ws-box sq-picker">
          <header>
            <div>
              <h2>{t("围绕一个需求组队", "Choose an issue to work on")}</h2>
              <p className="ws-hint">
                {t(
                  "邀请同事和 AI 角色讨论，分配任务，确认结果后交给下一位。",
                  "Invite people and AI, assign tasks and approve work before handing it off.",
                )}
              </p>
            </div>
            <input
              aria-label={t("查找需求", "Find issue")}
              placeholder={t("搜索需求名称或编号", "Search title or #")}
              value={term}
              maxLength={100}
              onChange={(e) => find(e.target.value)}
            />
          </header>
          {!data ? (
            <LoadState t={t} error={error} retry={reload} />
          ) : data.items.length === 0 ? (
            <div className="ws-status">
              {query
                ? t("没有匹配的需求", "No matching issues")
                : t("项目里还没有需求。", "No issues yet.")}
              {query ? (
                <button onClick={() => find("")}>
                  {t("清除搜索", "Clear search")}
                </button>
              ) : (
                data.canWrite && (
                  <button className="ws-primary" onClick={() => go("newIssue")}>
                    {t("创建第一个需求", "Create the first issue")}
                  </button>
                )
              )}
            </div>
          ) : (
            data.items.map((x) => (
              <button
                className="ws-row"
                key={x.id}
                onClick={() => go("squad", x.id)}
              >
                <span>#{x.number}</span>
                <strong>{x.title}</strong>
                <span>{host.status(x.status)}</span>
                <Icon name="right" />
              </button>
            ))
          )}
          {data && (offset > 0 || data.more) && (
            <footer>
              <button disabled={!offset} onClick={() => page(offset - 20)}>
                {t("上一页", "Previous")}
              </button>
              <button disabled={!data.more} onClick={() => page(offset + 20)}>
                {t("下一页", "Next")}
              </button>
            </footer>
          )}
        </section>
      ) : !data ? (
        <LoadState t={t} error={error} retry={reload} />
      ) : issue ? (
        <Channel key={issue.id} host={host} issue={issue} />
      ) : (
        <p>
          {t(
            "该需求不在当前项目中，请切换需求。",
            "Choose an issue in this project.",
          )}
        </p>
      )}
    </div>
  );
}

function Channel({ host, issue }: { host: Host; issue: Issue }) {
  const { t, go } = host;
  const {
    data,
    error,
    notice,
    notify,
    save,
    busy,
    retry,
    older,
    loadingOlder,
  } = useRoom(host, issue.id);
  const [dialog, edit] = useState<Editor>();
  const [thread, focus] = useState("");
  const [mobile, tab] = useState(false);
  const log = useRef<HTMLDivElement>(null);
  const bottom = useRef(true);
  const last = data?.messages.at(-1)?.id;
  useEffect(() => {
    if (log.current && bottom.current)
      log.current.scrollTop = log.current.scrollHeight;
  }, [last, mobile]);
  if (!data) return <LoadState t={t} error={error} retry={retry} />;
  const {
    agents,
    people,
    userIds,
    agentIds,
    messages,
    tasks,
    actorId,
    canWrite,
  } = data;
  const joined = canWrite && userIds.includes(actorId);
  const roster = [
    ...people.filter((x) => userIds.includes(x.id)),
    ...agents.filter((x) => agentIds.includes(x.id)),
  ];
  const byId = new Map(tasks.map((task) => [task.id, task]));
  const done = tasks.filter((x) => x.status === "done").length;
  const open = (e: Editor) => {
    notify("");
    edit(e);
  };
  const openTask = (taskId: string) => open({ kind: "detail", taskId });
  const join = (
    <button className="ws-primary" onClick={() => open({ kind: "team" })}>
      <Icon name="people" />
      {roster.length
        ? t("加入小队", "Join squad")
        : t("组建小队", "Create squad")}
    </button>
  );
  return (
    <>
      <div className="sq-head">
        <button onClick={() => go("issues", issue.id)}>
          <span>#{issue.number}</span>
          <strong>{issue.title}</strong>
          <Icon name="out" />
        </button>
        <div>
          {roster.length > 0 && (
            <span className="sq-avatars" aria-hidden="true">
              {roster.slice(0, 4).map((person) => (
                <i
                  key={typeof person.id + person.id}
                  data-ai={typeof person.id === "string"}
                >
                  {person.name.slice(0, 1)}
                </i>
              ))}
            </span>
          )}
          <button onClick={() => open({ kind: "team" })}>
            <Icon name="people" />
            {t("成员", "Members")} · {roster.length}
          </button>
          <button onClick={retry} aria-label={t("刷新群聊", "Refresh chat")}>
            <Icon name="refresh" />
          </button>
        </div>
      </div>
      {error && <LoadState t={t} error={error} retry={retry} />}
      <div className="sq-mobile">
        <button aria-pressed={!mobile} onClick={() => tab(false)}>
          {t("讨论", "Discussion")}
        </button>
        <button aria-pressed={mobile} onClick={() => tab(true)}>
          {t("分工", "Tasks")} · {done}/{tasks.length}
        </button>
      </div>
      <div className="sq-grid" data-tasks={mobile}>
        <section aria-label={t("小队对话", "Discussion")} className="sq-chat">
          <div
            className="sq-log"
            ref={log}
            role="log"
            aria-live="polite"
            onScroll={(e) => {
              const el = e.currentTarget;
              bottom.current =
                el.scrollHeight - el.scrollTop - el.clientHeight < 70;
            }}
          >
            {data.hasMore && (
              <button
                className="sq-older"
                disabled={loadingOlder}
                onClick={() => {
                  bottom.current = false;
                  void older();
                }}
              >
                {loadingOlder
                  ? t("加载中…", "Loading…")
                  : t("加载更早消息", "Load earlier messages")}
              </button>
            )}
            {!messages.length && (
              <div className="ws-first">
                <i>
                  <Icon name="chat" />
                </i>
                <h2>
                  {t("把讨论和交付留在一起", "From first question to handoff")}
                </h2>
                <p>
                  {t(
                    "添加同事和 AI 角色。发给全员用于讨论，选中 AI 则由它回答。",
                    "Add colleagues and AI roles. Post to everyone or choose an AI for an answer.",
                  )}
                </p>
                {!joined && canWrite && join}
              </div>
            )}
            {messages.map((m) =>
              m.kind === "system" ? (
                <div className="sq-event" key={m.id}>
                  {m.taskId ? (
                    <button
                      title={t("查看任务", "View task")}
                      onClick={() => openTask(m.taskId!)}
                    >
                      {m.name} {m.text} <Icon name="right" />
                    </button>
                  ) : (
                    <>
                      {m.name} {m.text}
                    </>
                  )}
                </div>
              ) : (
                <article className="sq-msg" key={m.id}>
                  <i data-ai={m.kind === "agent"}>
                    {m.name?.slice(0, 1) || "·"}
                  </i>
                  <div>
                    <header>
                      <strong>{m.name}</strong>
                      {m.kind === "agent" && <b>AI</b>}
                      <time dateTime={m.createdAt}>
                        {new Date(m.createdAt).toLocaleString(
                          t("zh-CN", "en-US"),
                          {
                            month: "short",
                            day: "numeric",
                            hour: "2-digit",
                            minute: "2-digit",
                          },
                        )}
                      </time>
                    </header>
                    <div className="sq-text">{m.text}</div>
                    {m.taskId &&
                      !(byId.get(m.taskId)?.question && m.kind === "human") && (
                        <button onClick={() => openTask(m.taskId!)}>
                          {byId.get(m.taskId)?.question ? (
                            <Status task={byId.get(m.taskId)!} t={t} />
                          ) : (
                            <>
                              <Icon name="docs" />
                              {byId.get(m.taskId)?.title ||
                                t("查看任务", "View task")}
                            </>
                          )}
                          <Icon name="right" />
                        </button>
                      )}
                  </div>
                </article>
              ),
            )}
          </div>
          {!dialog && notice && <p role="alert">{notice}</p>}
          {joined ? (
            <Composer
              room={data}
              busy={busy}
              host={host}
              save={save}
              thread={thread}
              clear={() => {
                focus("");
                bottom.current = true;
              }}
            />
          ) : (
            <div className="sq-restricted">
              {canWrite
                ? messages.length
                  ? join
                  : null
                : t(
                    "你可以查看讨论和进度。需要参与时请联系项目负责人。",
                    "View only. Ask your project owner for write access.",
                  )}
            </div>
          )}
        </section>
        <section className="sq-board">
          <header>
            <h2>
              {t("任务分工", "Tasks")}{" "}
              <small>
                {done}/{tasks.length}
              </small>
            </h2>
            {joined && (
              <button onClick={() => open({ kind: "task" })}>
                <Icon name="plus" />
                {t("分配任务", "Assign task")}
              </button>
            )}
          </header>
          <SquadCoordinator
            room={data}
            t={t}
            save={save}
            busy={busy}
            openTask={openTask}
          />
          {tasks.length ? (
            <>
              <progress value={done} max={tasks.length} />
              {[...tasks].reverse().map((task) => (
                <button
                  className="sq-task"
                  key={task.id}
                  onClick={() => openTask(task.id)}
                >
                  <Status task={task} t={t} />
                  <strong>{task.title}</strong>
                  <span>
                    {owner(task, data) || t("待分配", "Unassigned")}
                    {task.artifacts?.length
                      ? " · " +
                        task.artifacts.length +
                        t(" 份产物", " artifacts")
                      : ""}
                  </span>
                </button>
              ))}
            </>
          ) : (
            <div className="sq-guide">
              <h3>{t("怎样完成一次交接？", "How do handoffs work?")}</h3>
              <ol>
                <li>
                  {t("把任务交给同事或 AI。", "Assign work to a person or AI.")}
                </li>
                <li>
                  {t(
                    "添加后续任务，选中前置任务。",
                    "Choose prerequisites for the next task.",
                  )}
                </li>
                <li>
                  {t(
                    "确认前一项的结果后，下一项即可开始。",
                    "Approve the result to unlock the next task.",
                  )}
                </li>
              </ol>
            </div>
          )}
        </section>
      </div>
      {dialog && (
        <SquadDialog
          key={dialog.kind + ("taskId" in dialog ? dialog.taskId : "")}
          host={host}
          room={data}
          editor={dialog}
          save={save}
          busy={busy}
          notice={notice}
          close={() => {
            notify("");
            edit(undefined);
          }}
          reply={(id) => {
            focus(id);
            tab(false);
            edit(undefined);
          }}
        />
      )}
    </>
  );
}
function Composer({
  room,
  host,
  busy,
  thread,
  save,
  clear,
}: {
  room: Room;
  host: Host;
  busy: boolean;
  thread: string;
  save: Save;
  clear: () => void;
}) {
  const { t } = host;
  const [text, set] = useState("");
  const [target, to] = useState("");
  const field = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    if (thread) field.current?.focus();
  }, [thread]);
  const valid = !target || room.agentIds.includes(target);
  async function send() {
    if (!valid || !text.trim() || busy) return;
    const message = { text: text.trim(), taskId: thread || undefined };
    if (
      await save(
        target
          ? { action: "ask", agentId: target, ...message }
          : { action: "message", ...message },
      )
    ) {
      set("");
      clear();
      field.current?.focus();
    }
  }
  return (
    <div className="sq-composer">
      {thread && (
        <button onClick={clear}>
          {room.tasks.find((x) => x.id === thread)?.title} ×
        </button>
      )}
      <textarea
        ref={field}
        value={text}
        readOnly={busy}
        onChange={(e) => set(e.target.value)}
        placeholder={
          target
            ? t(
                "向选中的 AI 提问，回答会发到群里…",
                "Ask the selected AI in this room…",
              )
            : t("补充需求或分享进展…", "Share an update…")
        }
        aria-label={t("群消息", "Group message")}
        rows={2}
        onKeyDown={(e) => {
          if (!e.nativeEvent.isComposing && e.key === "Enter" && !e.shiftKey) {
            e.preventDefault();
            void send();
          }
        }}
      />
      <footer>
        <select
          disabled={busy}
          value={target}
          onChange={(e) => to(e.target.value)}
          aria-label={t("发送给", "Send to")}
        >
          <option value="">{t("全员讨论", "Everyone")}</option>
          {room.agents
            .filter((a) => room.agentIds.includes(a.id))
            .map((a) => (
              <option key={a.id} value={a.id}>
                @ {a.name}
              </option>
            ))}
        </select>
        <small>
          {target
            ? t("仅问答，不检出代码", "Chat only, no checkout")
            : t("Shift + Enter 换行", "Shift + Enter for a new line")}
        </small>
        <button
          className="ws-primary"
          disabled={!valid || !text.trim() || busy}
          onClick={send}
        >
          {target ? t("提问", "Ask") : t("发送", "Send")}
          <Icon name="arrow" />
        </button>
      </footer>
    </div>
  );
}
