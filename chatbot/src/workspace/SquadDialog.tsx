import { useEffect, useRef, useState } from "react";
import type { Host } from "./client";
import { Icon } from "./kit";
import type { Room, Save, Task } from "./squadClient";
import { HandoffReview } from "./SquadCoordinator";
import { owner, Status } from "./squadKit";

export type Editor =
  | { kind: "task" | "team" }
  | { kind: "detail"; taskId: string };
type Props = {
  host: Host;
  room: Room;
  editor: Editor;
  save: Save;
  busy: boolean;
  notice: string;
  close: () => void;
  reply: (taskId: string) => void;
};

export function SquadDialog(props: Props) {
  const {
    host: { t },
    room,
    editor,
    busy,
    notice,
    close,
    save,
  } = props;
  const [creating, setCreating] = useState(false);
  const ref = useRef<HTMLDialogElement>(null);
  const [opened, baseline] = useState(room);
  const stale = editor.kind === "team" && room.revision !== opened.revision;
  const task =
    editor.kind === "detail"
      ? room.tasks.find((x) => x.id === editor.taskId)
      : undefined;
  const title = task
    ? task.title
    : editor.kind === "task"
      ? t("分配任务", "Assign task")
      : t("小队成员", "Squad members");
  useEffect(() => {
    const node = ref.current!;
    node.showModal();
    return () => node.close();
  }, []);
  // Freeze the roster's version while it is edited, and require a new review
  // if another writer has changed the membership in the meantime.
  const handoffChanged =
    task?.status === "review" &&
    opened.handoffs?.[task.id]?.digest !== room.handoffs?.[task.id]?.digest;
  const changed =
    handoffChanged ||
    (stale &&
      (JSON.stringify(opened.userIds) !== JSON.stringify(room.userIds) ||
        JSON.stringify(opened.agentIds) !== JSON.stringify(room.agentIds)));
  const commit: Save = async (cmd) => {
    if (changed) return false;
    if (!(await save(cmd))) return false;
    close();
    return true;
  };
  return (
    <dialog
      className="sq-dialog"
      ref={ref}
      aria-labelledby="sq-edit-title"
      onCancel={(e) => {
        e.preventDefault();
        if (!busy && !creating) close();
      }}
    >
      <header>
        <h2 id="sq-edit-title">{title}</h2>
        <button
          disabled={busy || creating}
          aria-label={t("关闭", "Close")}
          onClick={close}
        >
          ×
        </button>
      </header>
      <fieldset disabled={busy || changed || creating}>
        {editor.kind === "team" ? (
          <Members
            key={opened.revision}
            {...props}
            save={commit}
            onCreate={setCreating}
          />
        ) : task ? (
          <Detail {...props} task={task} save={commit} />
        ) : (
          <NewTask {...props} save={commit} />
        )}
      </fieldset>
      {changed ? (
        <p role="alert">
          {handoffChanged
            ? t(
                "交接方案已变更，请重新核对交付结果和下一项任务。",
                "The handoff changed. Check the result and next task again.",
              )
            : t("其他人更新了成员列表。", "The roster changed.")}
          <button onClick={() => baseline(room)}>
            {t("重新加载", "Reload")}
          </button>
        </p>
      ) : (
        notice && <p role="alert">{notice}</p>
      )}
    </dialog>
  );
}

function toggle<T>(items: T[], item: T) {
  return items.includes(item)
    ? items.filter((i) => i !== item)
    : [...items, item];
}
function Members({
  room,
  host,
  save,
  onCreate,
}: Props & {
  onCreate: (creating: boolean) => void;
}) {
  const { actorId, canWrite, userIds, agentIds, people } = room;
  const { t, go } = host;
  const [added, setAdded] = useState<Room["agents"]>([]);
  const [problem, setProblem] = useState("");
  const [starting, setStarting] = useState("");
  const agents = [
    ...room.agents,
    ...added.filter((a) => !room.agents.some((b) => a.id === b.id)),
  ];
  const suggestions = [
    {
      name: t("需求分析师", "Requirements analyst"),
      description: t(
        "澄清目标，补全验收条件",
        "Clarify goals and acceptance criteria",
      ),
      prompt: t(
        "梳理需求的目标、用户场景和边界。区分已知事实与待确认假设。给出可检验的验收条件和必要的追问。",
        "Clarify goals, user scenarios and boundaries. Separate facts from assumptions. Provide testable criteria and focused questions.",
      ),
    },
    {
      name: t("质量评审员", "Quality reviewer"),
      description: t(
        "检查边界、回归风险和测试证据",
        "Check edge cases, risks and test evidence",
      ),
      prompt: t(
        "独立核对验收标准与已有证据。按影响列出可复现的问题和测试建议。说明尚未验证的结论，不能替用户审批。",
        "Check criteria against evidence independently. Rank reproducible issues and suggested tests by impact. Flag unverified claims. Never approve on behalf of a user.",
      ),
    },
  ].filter((item) => !agents.some((a) => a.name === item.name));
  const pending = useRef(false);
  async function create(item: (typeof suggestions)[number]) {
    if (!canWrite || pending.current) return;
    pending.current = true;
    onCreate(true);
    setStarting(item.name);
    setProblem("");
    try {
      // The catalog accepts updates by ID. Generate a fresh ID per explicit
      // creation so neither a name collision nor an edit replaces a role.
      const id =
        "role-" +
        Array.from(crypto.getRandomValues(new Uint8Array(16)), (x) =>
          x.toString(16).padStart(2, "0"),
        ).join("");
      const projectId = room.projectId;
      const result = (await host.request("/api/agents", {
        method: "PUT",
        silent: true,
        signal: AbortSignal.timeout(15000),
        body: JSON.stringify({ ...item, id, projectId, shared: false }),
      })) as { id: string; projectId: string };
      if (result.id !== id || result.projectId !== projectId) throw new Error();
      setAdded((list) => [
        ...list,
        { id, name: item.name, description: item.description },
      ]);
      choose((list) => [...list, id]);
    } catch {
      setProblem(
        t(
          "未能确认创建结果。请刷新成员列表核对，再决定是否重试。",
          "Could not confirm creation. Refresh the member list before trying again.",
        ),
      );
    } finally {
      pending.current = false;
      setStarting("");
      onCreate(false);
    }
  }
  const [users, select] = useState(() =>
    people
      .filter((p) => userIds.includes(p.id) || (p.id === actorId && canWrite))
      .map((p) => p.id),
  );
  const [roles, choose] = useState(() =>
    agents.filter((a) => agentIds.includes(a.id)).map((a) => a.id),
  );
  const joining = !userIds.includes(actorId);
  return (
    <>
      <p className="ws-hint">
        {t(
          "项目成员可查看讨论。加入小队后，可分配任务和验收结果。",
          "Project members can read this chat. Squad members can assign and review tasks.",
        )}
      </p>
      <h3>{t("项目成员", "People")}</h3>
      <div className="sq-options">
        {people
          .filter((p) => canWrite || userIds.includes(p.id))
          .map((p) => (
            <label key={p.id}>
              <input
                type="checkbox"
                checked={users.includes(p.id)}
                disabled={
                  !canWrite ||
                  p.id === actorId ||
                  (joining && userIds.includes(p.id))
                }
                onChange={() => select(toggle(users, p.id))}
              />
              {p.name}
              {p.id === actorId ? t("（我）", " (me)") : ""}
            </label>
          ))}
      </div>
      <h3>{t("AI 角色", "AI roles")}</h3>
      {canWrite &&
        suggestions.length > 0 &&
        (agents.length < 2 || added.length > 0) && (
          <div className="sq-suggestions">
            <p>
              {t(
                "创建后会保留在当前项目，保存成员后加入小队。不会启动任务。",
                "Roles stay in this project. Save members to add them to the squad. No task will start.",
              )}
            </p>
            {suggestions.map((item) => (
              <button
                type="button"
                key={item.name}
                onClick={() => create(item)}
              >
                <strong>
                  {starting === item.name
                    ? t("创建中…", "Creating…")
                    : t("＋ 创建", "＋ Create ") + item.name}
                </strong>
                <small>{item.description}</small>
              </button>
            ))}
          </div>
        )}
      {problem && <p role="alert">{problem}</p>}
      {agents.length > 0 && (
        <div className="sq-options">
          {agents
            .filter((a) => canWrite || agentIds.includes(a.id))
            .map((a) => (
              <label key={a.id}>
                <input
                  type="checkbox"
                  checked={roles.includes(a.id)}
                  disabled={!canWrite || (joining && agentIds.includes(a.id))}
                  onChange={() => choose(toggle(roles, a.id))}
                />
                <span>
                  {a.name}
                  <small>{a.description}</small>
                </span>
              </label>
            ))}
        </div>
      )}
      {canWrite && (
        <p className="ws-hint">
          <button type="button" onClick={() => go("agents")}>
            {t("配置 AI 角色", "Set up AI roles")}
          </button>
        </p>
      )}
      {canWrite && (
        <footer>
          <button
            className="ws-primary"
            onClick={() =>
              save({ action: "team", agentIds: roles, userIds: users })
            }
          >
            {joining
              ? t("加入并保存", "Join and save")
              : t("保存成员", "Save members")}
          </button>
        </footer>
      )}
    </>
  );
}

function assignee(value: string) {
  return value.startsWith("a:")
    ? { agentId: value.slice(2) }
    : { userId: Number(value.slice(2)) };
}
function Owners({ room, host: { t } }: Pick<Props, "room" | "host">) {
  return (
    <>
      <option value="">{t("选择负责人", "Choose assignee")}</option>
      {room.agents
        .filter((a) => room.agentIds.includes(a.id))
        .map((a) => (
          <option key={a.id} value={"a:" + a.id}>
            {a.name} · AI
          </option>
        ))}
      {room.people
        .filter((p) => room.userIds.includes(p.id))
        .map((p) => (
          <option key={p.id} value={"p:" + p.id}>
            {p.name}
            {p.id === room.actorId ? t("（我）", " (me)") : ""}
          </option>
        ))}
    </>
  );
}
function NewTask(props: Props) {
  const {
    room,
    host: { t },
    save,
  } = props;
  const [selected, to] = useState("");
  const [title, name] = useState("");
  const [description, describe] = useState("");
  const [deps, depend] = useState<string[]>([]);
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (title.trim() && selected)
          void save({
            action: "task",
            title,
            description,
            ...assignee(selected),
            dependsOn: deps,
          });
      }}
    >
      <label>
        {t("任务名称", "Task name")}
        <input
          required
          maxLength={160}
          value={title}
          onChange={(e) => name(e.target.value)}
          placeholder={t(
            "例如，检查导出数据的日期范围",
            "Check the exported date range",
          )}
        />
      </label>
      <label>
        {t("负责人", "Assignee")}
        <select required value={selected} onChange={(e) => to(e.target.value)}>
          <Owners {...props} />
        </select>
      </label>
      <label>
        {t("交付要求", "Deliverable")}
        <textarea
          rows={3}
          value={description}
          onChange={(e) => describe(e.target.value)}
          placeholder={t(
            "需要交付什么，怎样算完成？",
            "What should the assignee deliver?",
          )}
        />
      </label>
      {!!room.tasks.length && (
        <>
          <h3>{t("前置任务（可选）", "Prerequisites (optional)")}</h3>
          <div className="sq-options">
            {room.tasks.map((x) => (
              <label key={x.id}>
                <input
                  type="checkbox"
                  checked={deps.includes(x.id)}
                  onChange={() => depend(toggle(deps, x.id))}
                />
                {x.title}
                <Status task={x} t={t} />
              </label>
            ))}
          </div>
        </>
      )}
      <p className="ws-hint">
        {room.autoHandoff
          ? t(
              "最后一项前置任务验收时，PM 可交接给下一位 AI。无前置任务时请手动启动。",
              "The PM can hand off to AI on final prerequisite approval. Start independent tasks manually.",
            )
          : t(
              "前置任务通过验收后才能开始。AI 任务需要手动启动。",
              "Prerequisites must pass review first. Start AI tasks manually.",
            )}
      </p>
      <footer>
        <button
          type="submit"
          className="ws-primary"
          disabled={!selected || !title.trim()}
        >
          {t("创建任务", "Create task")}
        </button>
      </footer>
    </form>
  );
}
function Detail(props: Props & { task: Task }) {
  const {
    host: { t, go },
    task,
    room,
    save,
    reply,
  } = props;
  const { id, status, output, error, runId, agentId, userId } = task;
  const [text, set] = useState("");
  const [selected, to] = useState("");
  const mine = room.actorId === userId;
  const joined = room.canWrite && room.userIds.includes(room.actorId);
  const handoff =
    room.autoHandoff && status === "review" ? room.handoffs?.[id] : undefined;
  const next =
    handoff?.digest &&
    room.tasks.find(
      (x) =>
        x.id === handoff.taskId &&
        x.status === "blocked" &&
        !!x.agentId &&
        !x.question,
    );
  const change = joined && status !== "running" && status !== "done";
  const edit = (action: "takeover" | "approve" | "reject" | "submit") =>
    save({ action, taskId: id, text });
  return (
    <>
      <div className="sq-meta">
        <Status task={task} t={t} />
        {owner(task, room)}
        {joined && (
          <button onClick={() => reply(id)}>
            <Icon name="chat" />
            {t("在群里讨论", "Discuss")}
          </button>
        )}
      </div>
      <div className="sq-text">{task.description}</div>
      {!!task.dependsOn?.length && (
        <>
          <h3>{t("前置任务", "Prerequisites")}</h3>
          {room.tasks
            .filter((x) => task.dependsOn?.includes(x.id))
            .map((x) => (
              <details key={x.id}>
                <summary>
                  <Status task={x} t={t} /> {x.title}
                </summary>
                <div className="sq-text">{x.output}</div>
              </details>
            ))}
        </>
      )}
      {error && <p role="alert">{error}</p>}
      {output && (
        <>
          <h3>{t("交付结果", "Result")}</h3>
          <div className="sq-text sq-result">{output}</div>
        </>
      )}
      {task.artifacts?.map((a) => (
        <p key={a.id}>
          <Icon name="docs" /> {a.name || a.path} · {a.size} B
        </p>
      ))}
      {runId && (
        <button onClick={() => go("run", runId)}>
          {status === "running" && task.runStatus === "waiting"
            ? t("处理等待中的步骤", "Resolve waiting step")
            : t("查看运行与产物", "View run and artifacts")}
          <Icon name="out" />
        </button>
      )}
      {status === "running" && (
        <p className="ws-hint">
          {task.question
            ? t(
                "正在生成回答。你可以关闭此窗口，回答会发到群里。",
                "The answer will appear in the chat. You may close this window.",
              )
            : task.runStatus === "waiting"
              ? t(
                  "运行已暂停推进。打开运行详情检查审批请求或恢复失败的步骤。",
                  "Check the run for approval requests or a step that needs recovery.",
                )
              : t(
                  "请在运行详情里处理审批。如需接手，请先停止运行。",
                  "Use run details for approvals. Stop the run before taking over.",
                )}
        </p>
      )}
      {change && (
        <>
          {next && handoff ? (
            <HandoffReview
              t={t}
              room={room}
              next={next}
              others={handoff.others}
            />
          ) : (
            status === "review" && (
              <p className="ws-hint">
                {t(
                  "通过后将解锁后续任务。此操作只验收本项工作。",
                  "Approval unlocks dependent tasks and applies to this task only.",
                )}
              </p>
            )
          )}
          {(status === "review" || (status === "human" && mine)) && (
            <label>
              {status === "review"
                ? t("验收意见（退回时必填）", "Feedback (required for changes)")
                : t("交付说明", "Delivery notes")}
              <textarea
                rows={3}
                value={text}
                onChange={(e) => set(e.target.value)}
              />
            </label>
          )}
          {agentId && (status === "ready" || status === "failed") && (
            <p className="ws-hint">
              {task.question
                ? t("仅向 AI 提问，不检出代码。", "Question only. No checkout.")
                : t(
                    "将使用需求选定的仓库与权限启动执行。",
                    "Runs with this issue’s repositories and permissions.",
                  )}
            </p>
          )}
          <footer>
            {status !== "blocked" && (!mine || status === "review") && (
              <button onClick={() => edit("takeover")}>
                {t("我来接手", "Take over")}
              </button>
            )}
            {status === "review" ? (
              <>
                <button disabled={!text.trim()} onClick={() => edit("reject")}>
                  {t("退回修改", "Request changes")}
                </button>
                {next && handoff ? (
                  <>
                    <button onClick={() => edit("approve")}>
                      {t("仅验收", "Approve only")}
                    </button>
                    <button
                      className="ws-primary"
                      onClick={() =>
                        save({
                          action: "approve_next",
                          taskId: id,
                          text,
                          nextTaskId: next.id,
                          handoffDigest: handoff.digest,
                        })
                      }
                    >
                      {t("验收并启动下一项", "Approve and start next")}
                    </button>
                  </>
                ) : (
                  <button
                    className="ws-primary"
                    onClick={() => edit("approve")}
                  >
                    {t("验收通过", "Approve")}
                  </button>
                )}
              </>
            ) : status === "human" && mine ? (
              <button
                className="ws-primary"
                disabled={!text.trim()}
                onClick={() => edit("submit")}
              >
                {t("提交验收", "Submit for review")}
              </button>
            ) : agentId && (status === "ready" || status === "failed") ? (
              <button
                className="ws-primary"
                onClick={() => save({ action: "start", taskId: id })}
              >
                {status === "ready"
                  ? t("启动执行", "Start")
                  : t("重新执行", "Retry")}
              </button>
            ) : null}
          </footer>
          <details>
            <summary>{t("转交给其他成员", "Reassign task")}</summary>
            <select
              aria-label={t("转交给", "Reassign to")}
              value={selected}
              onChange={(e) => to(e.target.value)}
            >
              <Owners {...props} />
            </select>
            <p className="ws-hint">
              {t(
                "转交后，当前结果会保留在讨论记录中，新负责人需要重新提交。",
                "Reassigning requires a new submission. Prior results remain in the discussion.",
              )}
            </p>
            <button
              disabled={
                !selected ||
                selected === (agentId ? "a:" + agentId : "p:" + userId)
              }
              onClick={() =>
                save({ action: "assign", taskId: id, ...assignee(selected) })
              }
            >
              {t("确认转交", "Reassign")}
            </button>
          </details>
        </>
      )}
    </>
  );
}
