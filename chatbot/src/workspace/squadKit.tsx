import type { Room, Task } from "./squadClient";
import type { Host } from "./client";
export function owner(task: Task, data: Room) {
  return task.agentId
    ? data.agents.find((a) => a.id === task.agentId)?.name
    : data.people.find((p) => p.id === task.userId)?.name;
}
export function Status({ task, t }: { task: Task; t: Host["t"] }) {
  const waiting =
    task.status === "running" &&
    ["waiting", "paused"].includes(task.runStatus || "");
  const names = {
    blocked: t("等待交接", "Blocked"),
    ready: t("待启动", "Ready"),
    running: waiting
      ? t("需要处理", "Action needed")
      : task.question
        ? t("正在回复", "Answering")
        : task.runStatus === "queued"
          ? t("排队中", "Queued")
          : t("执行中", "Running"),
    human: t("人工处理", "In progress"),
    failed: t("执行失败", "Failed"),
    review: t("待验收", "In review"),
    done: t("已完成", "Done"),
  };
  return (
    <b className="sq-state" data-state={waiting ? "review" : task.status}>
      {names[task.status]}
    </b>
  );
}
