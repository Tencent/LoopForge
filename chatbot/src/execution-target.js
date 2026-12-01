export function executionLocked(session) {
  return !!(session?.executionTargetLocked || session?.messages?.length ||
    session?.runId || session?.workspaceRunId || session?.ownWorkspaceRunIds?.length ||
    session?.parentSessionId || session?.taskId);
}

// A draft's explicit target takes precedence over suggestions, even when the
// target is no longer available. Only an explicit choice may switch to cloud.
export function resolveExecutionMachine({ chosen, draftTarget, suggestedRunner, availableMachines }) {
  if (chosen === null && draftTarget?.pool === "runner" && !draftTarget.runnerId) {
    return { runnerId: "", blocker: "unavailable" };
  }
  const runnerId = chosen ?? (draftTarget?.pool === "runner" ? draftTarget.runnerId :
    draftTarget?.pool === "cloud" ? "" : suggestedRunner || "");
  if (!runnerId) return { runnerId: "", blocker: "" };
  const machine = availableMachines.find((row) => row.id === runnerId);
  return { runnerId, blocker: !machine ? "unavailable" : machine.status !== "online" ? "offline" : "" };
}
