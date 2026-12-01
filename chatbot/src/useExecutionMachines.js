import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "./api";
import { chatT } from "./locale.js";
import { resolveExecutionMachine } from "./execution-target.js";

// Machine selection belongs to the local draft until its first turn starts.
export function useExecutionMachines(userId, busy, readOnly, onError, bindMachine, draftTarget, projectId = "") {
  const [loaded, setLoaded] = useState(null);
  const [chosen, setChosen] = useState(null);
  const scope = `${userId ?? ""}/${projectId}`;
  const machinesReady = loaded?.scope === scope;
  const machines = machinesReady ? loaded.machines : [];
  const availableMachines = machinesReady ? loaded.availableMachines : [];
  const cloudPool = machinesReady ? loaded.cloudPool : null;
  const { runnerId: defaultRunnerId, blocker } = machinesReady
    ? resolveExecutionMachine({ chosen, draftTarget, suggestedRunner: loaded.suggestedRunner, availableMachines })
    : { runnerId: "", blocker: "" };
  const [machineLoadError, setMachineError] = useState("");
  const machineError = machineLoadError || (blocker === "offline"
    ? chatT("所选执行机器已离线，请启动机器或重新选择。", "Máy thực thi đã chọn đang ngoại tuyến. Hãy khởi động máy hoặc chọn lại.", "The selected execution machine is offline. Start it or choose again.")
    : blocker === "unavailable"
      ? chatT("所选执行机器不可用或无权访问，请重新选择。", "Máy thực thi đã chọn không khả dụng hoặc không đủ quyền truy cập. Hãy chọn lại.", "The selected execution machine is unavailable or inaccessible. Choose again.")
      : "");
  const [machineSaving, setMachineSaving] = useState(false);
  const machineSavingRef = useRef(false);
  const revision = useRef(0);
  const resetMachine = useCallback(() => setChosen(null), []);

  const refreshMachines = useCallback(async (force) => {
    if (!userId || (machineSavingRef.current && force !== true)) return;
    const request = ++revision.current;
    const projectQuery = projectId ? `projectId=${encodeURIComponent(projectId)}` : "";
    const defaultQuery = projectQuery ? `${projectQuery}&conversation=1` : "conversation=1";
    try {
      const [rows, selected] = await Promise.all([
        api(`/api/runners?${projectQuery || "mine=1"}`),
        api(`/api/runners/default?${defaultQuery}`),
      ]);
      if (request !== revision.current) return;
      const machines = Array.isArray(rows) ? rows : [];
      const availableMachines = machines.filter((row) =>
        row.supportsConversation !== false && (!projectId || row.canUseInConversation),
      );
      // Do not discard an explicit selection when inventory changes.
      setLoaded({
        scope,
        machines,
        availableMachines,
        suggestedRunner: selected.runnerId || "",
        cloudPool: selected.cloudPool || null,
      });
      setMachineError("");
    } catch (e) {
      if (request === revision.current) setMachineError(e.message);
    }
  }, [projectId, scope, userId]);

  useEffect(() => {
    setLoaded(null);
    resetMachine();
    setMachineError("");
    void refreshMachines(true);
    window.addEventListener("focus", refreshMachines);
    const returnedToChat = (event) => {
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
      window.removeEventListener("focus", refreshMachines);
      window.removeEventListener("message", returnedToChat);
    };
  }, [refreshMachines, resetMachine]);

  async function selectMachine(runnerId) {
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
      return true;
    } catch (e) {
      if (request === revision.current) onError(e.message);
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
