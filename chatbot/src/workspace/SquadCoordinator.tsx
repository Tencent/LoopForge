import type { Host } from "./client";
import { Icon } from "./kit";
import type { Room, Save, Task } from "./squadClient";
import { owner } from "./squadKit";

type Translate = Host["t"];

export function SquadCoordinator({
  room,
  t,
  save,
  busy,
  openTask,
}: {
  room: Room;
  t: Translate;
  save: Save;
  busy: boolean;
  openTask: (id: string) => void;
}) {
  const enabled = !!room.autoHandoff;
  const joined = room.canWrite && room.userIds.includes(room.actorId);
  if (!joined && !enabled) return null;
  const work = room.tasks.filter((task) => !task.question);
  const attention = work.find(
    (task) =>
      task.status === "failed" ||
      (task.status === "running" &&
        ["waiting", "paused"].includes(task.runStatus || "")),
  );
  const review = work.find((task) => task.status === "review");
  const ready = work.find((task) => task.status === "ready");
  const current = attention || review || ready;
  const label = attention
    ? t("需要处理", "Action needed")
    : review
      ? t("等待验收", "Awaiting review")
      : t("可手动启动", "Ready to start");

  return (
    <div className="sq-coordinator" data-on={enabled}>
      <div>
        <Icon name="flow" />
        <strong>{t("PM 自动交接", "PM handoff")}</strong>
        {joined ? (
          <button
            type="button"
            className="sq-switch"
            role="switch"
            aria-label={t("PM 自动交接", "PM handoff")}
            aria-checked={enabled}
            disabled={busy}
            onClick={() => save({ action: "coordinate", enabled: !enabled })}
          >
            <span />
          </button>
        ) : (
          <small>{t("已开启", "On")}</small>
        )}
      </div>
      <p>
        {enabled
          ? t(
              "由成员验收。PM 会选出下一项可交接的 AI 任务。",
              "Members approve work. The PM picks the next eligible AI task.",
            )
          : t(
              "为小队开启后，可在验收时直接启动下一项 AI 任务。",
              "Enable for this squad to start the next AI task at approval.",
            )}
      </p>
      {enabled && current && (
        <button className="sq-focus-task" onClick={() => openTask(current.id)}>
          <span>
            {label} · {current.title}
          </span>
          <Icon name="right" />
        </button>
      )}
    </div>
  );
}

export function HandoffReview({
  t,
  room,
  next,
  others,
}: {
  t: Translate;
  room: Room;
  next: Task;
  others?: number;
}) {
  return (
    <div className="sq-handoff">
      <strong>
        {t("PM 建议交给", "PM recommends")} {owner(next, room)}
      </strong>
      <div>{next.title}</div>
      {next.description && (
        <details>
          <summary>{t("查看下一项要求", "View next assignment")}</summary>
          <div className="sq-text">{next.description}</div>
        </details>
      )}
      <p>
        {t(
          "启动将使用你的执行权限和需求选定的仓库。",
          "Starting uses your permissions and the issue’s selected repositories.",
        )}
        {!!others &&
          t(
            `另有 ${others} 项 AI 任务将解锁，需手动启动。`,
            ` ${others} other AI task${others === 1 ? "" : "s"} will unlock for manual launch.`,
          )}
      </p>
    </div>
  );
}
