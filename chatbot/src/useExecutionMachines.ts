import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "./api";

import type { Machine, Pool, Target } from "./execution-target";

interface Selection {
  scope: string;
  machines: Machine[];
  availableMachines: Machine[];
  suggestedRunner: string;
  cloudPool: Pool | null;
}

// Machine selection belongs to the local draft until its first turn starts.
export function useExecutionMachines(
  userId: number | null | undefined,
  busy: boolean,
  readOnly: boolean,
  onError: (message: string) => void,
  bindMachine: (id: string) => Promise<Target>,
  draftTarget?: Target | null,
  projectId = "",
) {
  const [loaded, setLoaded] = useState<Selection | null>(null);
  const [chosen, setChosen] = useState<string | null>(null);
  const scope = `${userId ?? ""}/${projectId}`;
  const machinesReady = loaded?.scope === scope;
  const machines = machinesReady ? loaded.machines : [];
  const availableMachines = machinesReady ? loaded.availableMachines : [];
  const cloudPool = machinesReady ? loaded.cloudPool : null;
  let defaultRunnerId = "";
  if (machinesReady) {
    if (chosen !== null) defaultRunnerId = chosen;
    else if (
      draftTarget?.pool === "runner" &&
      availableMachines.some((row) => row.id === draftTarget.runnerId)
    )
      defaultRunnerId = draftTarget.runnerId || "";
    else if (draftTarget?.pool !== "cloud")
      defaultRunnerId = loaded.suggestedRunner;
  }
  const [machineError, setMachineError] = useState("");
  const [machineSaving, setMachineSaving] = useState(false);
  const machineSavingRef = useRef(false);
  const revision = useRef(0);
  const pending = useRef<AbortController | null>(null);
  const resetMachine = useCallback(() => setChosen(null), []);

  const refreshMachines = useCallback(
    async (force = false) => {
      if (!userId || (machineSavingRef.current && force !== true)) return;
      if (pending.current && !force) return;
      pending.current?.abort();
      const request = ++revision.current;
      const controller = new AbortController();
      pending.current = controller;
      setMachineError("");
      const timer = setTimeout(() => controller.abort(), 15000);
      const projectQuery = projectId
        ? `projectId=${encodeURIComponent(projectId)}`
        : "";
      const defaultQuery = projectQuery
        ? `${projectQuery}&conversation=1`
        : "conversation=1";
      try {
        const [rows, selected] = await Promise.all([
          api(`/api/runners?${projectQuery || "mine=1"}`, {
            signal: controller.signal,
          }),
          api(`/api/runners/default?${defaultQuery}`, {
            signal: controller.signal,
          }),
        ]);
        if (request !== revision.current) return;
        if (
          !Array.isArray(rows) ||
          !selected ||
          typeof selected !== "object" ||
          rows.some((row) => !row || typeof row.id !== "string" || !row.id)
        ) {
          throw new Error("执行机器列表加载失败，请重试。");
        }
        const machines: Machine[] = rows;
        const availableMachines = machines.filter(
          (row) =>
            row.supportsConversation !== false &&
            (!projectId || row.canUseInConversation),
        );
        const hasMachine = (id: string) =>
          availableMachines.some((row) => row.id === id);
        setChosen((current) =>
          current && !hasMachine(current) ? null : current,
        );
        setLoaded({
          scope,
          machines,
          availableMachines,
          suggestedRunner: hasMachine(selected.runnerId)
            ? selected.runnerId
            : "",
          cloudPool: selected.cloudPool || null,
        });
        setMachineError("");
      } catch (e) {
        if (request === revision.current)
          setMachineError(
            controller.signal.aborted
              ? "执行环境连接超时，请重试。"
              : (e instanceof Error && e.message) ||
                  "执行环境连接失败，请重试。",
          );
      } finally {
        clearTimeout(timer);
        if (pending.current === controller) pending.current = null;
      }
    },
    [projectId, scope, userId],
  );

  useEffect(() => {
    setLoaded(null);
    resetMachine();
    setMachineError("");
    void refreshMachines(true);
    // Focusing the frame while typing must not restart a slow initial request.
    const onFocus = () => {
      if (!pending.current) void refreshMachines();
    };
    window.addEventListener("focus", onFocus);
    const returnedToChat = (event: MessageEvent) => {
      if (
        event.source === window.parent &&
        event.origin === location.origin &&
        event.data?.type === "agentflow-environments-changed"
      )
        void refreshMachines();
    };
    window.addEventListener("message", returnedToChat);
    return () => {
      ++revision.current;
      pending.current?.abort();
      window.removeEventListener("focus", onFocus);
      window.removeEventListener("message", returnedToChat);
    };
  }, [refreshMachines, resetMachine]);

  async function selectMachine(runnerId: string) {
    if (
      !userId ||
      busy ||
      readOnly ||
      !machinesReady ||
      machineSavingRef.current ||
      (runnerId && !availableMachines.some((row) => row.id === runnerId))
    )
      return false;
    machineSavingRef.current = true;
    setMachineSaving(true);
    const request = ++revision.current;
    onError("");
    try {
      const selected = await bindMachine(runnerId);
      if (request !== revision.current) return false;
      setChosen(selected.runnerId || "");
      setMachineError("");
      return true;
    } catch (e) {
      if (request === revision.current)
        onError(e instanceof Error ? e.message : "无法切换执行环境，请重试。");
      return false;
    } finally {
      machineSavingRef.current = false;
      setMachineSaving(false);
    }
  }

  return {
    machines,
    availableMachines,
    defaultRunnerId,
    cloudPool,
    machinesReady,
    machineError,
    machineSaving,
    machineSavingRef,
    selectMachine,
    refreshMachines,
    resetMachine,
  };
}
