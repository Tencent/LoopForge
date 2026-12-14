// Resource selection has two independent axes: where a task runs and which
// isolation profile is available there. Never derive either from a label.
export type Target = { pool?: string; runnerId?: string };
export interface Session {
  executionTarget?: Target;
  executionTargetLocked?: boolean;
  messages?: readonly unknown[];
  runId?: string;
  workspaceRunId?: string;
  ownWorkspaceRunIds?: readonly string[];
  parentSessionId?: string;
  taskId?: string;
}
export interface Machine {
  id: string;
  name?: string;
  status?: string;
  supportsConversation?: boolean;
  canUseInConversation?: boolean;
  ownerUserId?: number;
}
export interface Pool {
  configured: boolean;
  online: number;
  nativeOnly?: boolean;
  required?: boolean;
}
export interface Sandbox {
  id: string;
  name?: string;
  driver?: string;
  projectId?: string;
  shared?: boolean;
}
export interface Placement {
  session?: Session | null;
  defaultRunnerId?: string;
  cloudPool?: Pool | null;
  workspaceSandbox?: Sandbox;
  readOnly?: boolean;
  busy?: boolean;
}

export function nativeOnlyCloud(chat: Placement) {
  if (executionLocked(chat.session)) {
    const bound = chat.session?.executionTarget;
    return (
      bound?.pool === "cloud" && !!bound.runnerId?.startsWith("runner-osb-")
    );
  }
  return (
    !chat.defaultRunnerId &&
    !!chat.cloudPool?.configured &&
    !!chat.cloudPool.nativeOnly
  );
}

export function executionLocked(session?: Session | null) {
  return !!(
    session?.executionTargetLocked ||
    session?.messages?.length ||
    session?.runId ||
    session?.workspaceRunId ||
    session?.ownWorkspaceRunIds?.length ||
    session?.parentSessionId ||
    session?.taskId
  );
}
