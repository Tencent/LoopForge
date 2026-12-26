import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  api,
  write,
  sessionPath,
  messageOffset,
  newId,
  mergeEvents,
  projectChange,
  canChatInProject,
  restoreStream,
  confirmationCaption,
  parseReply,
} from "./api";
import { reviewedOperation, operationError, sameDraftHistory } from "./operations.js";
import { displayProjectName, uiText } from "./display-copy.js";
import { credentialHint, credentialFieldConfigured } from "./credentials.js";
import { cliFailureSettles, isCLIInstallNotice } from "./cli-install.jsx";
import { useExecutionMachines } from "./useExecutionMachines.js";
import { executionLocked } from "./execution-target.js";
import { knownEffort, modelEffort } from "./effort.js";
import { EXECUTORS, concreteModel, conversationEngine, engineModels, engineOfModel, personalEngineConfigured, validCustomModelID } from "./engines.js";

// engineModels lists the default connection's models. A second connection can
// offer models of its own, and those have to stay selectable and sendable.
function withConnectionModels(list, connections, executor) {
  const extra = [];
  for (const connection of connections || []) {
    for (const model of connection.models || []) {
      if (!list.some((item) => item.id === model.id) && !extra.some((item) => item.id === model.id)) {
        extra.push({ ...model, engine: model.engine || executor });
      }
    }
  }
  return extra.length ? [...list, ...extra] : list;
}
import {
  draftConnection, readComposerPreference, readModelChoice, useComposerOptions, writeComposerPreference, writeModelChoice,
} from "./composer-preferences.js";
import {
  enqueue,
  holdQueue,
  nextQueued,
  queuedApproval,
  queuedMessage,
  readQueues,
  removeQueued,
  restoreQueued,
  writeQueues,
} from "./message-queue.js";
function knownExecutor(id) {
  if (id === "claude") return "claude-code";
  return EXECUTORS.some((item) => item.id === id) ? id : "codebuddy";
}
function storedExecutor() {
  return knownExecutor(readComposerPreference("executor"));
}

// A CLI's fallback list uses bare model IDs, while the personal catalog
// prefixes them with the CLI. Both spellings share the same preference.
function unprefixedModel(executor, model) {
  const prefix = executor + ":";
  return model?.startsWith(prefix) ? model.slice(prefix.length) : model;
}

function findExecutorModel(list, executor, model) {
  const id = unprefixedModel(executor, model);
  if (!id) return undefined;
  return list.find((item) => unprefixedModel(executor, item.id) === id) ??
    list.find((item) => item.efforts?.some((level) => item.effortModelIds?.[level] === id));
}

function effortPreference(executor, model) {
  return `effort.${executor}.${unprefixedModel(executor, model)}`;
}

const runnerLoginExecutors = ["codex", "claude-code", "agy"];
const historyPendingMessage = "正在补齐更早的对话，请稍候再操作。";

function usesRunnerLogin(machine, executor) {
  return runnerLoginExecutors.includes(executor) &&
    machine?.runtimes?.some((runtime) => runtime.provider === executor && runtime.authMode !== "personal");
}

function runnerModelEntries(models, executor) {
  return (models || []).filter((model) => concreteModel(model, executor)).map((model) => ({
    id: `${executor}:${model.id}`,
    engine: executor,
    name: model.name || model.id,
    efforts: model.reasoningEfforts ?? model.discoveredReasoningEfforts,
    effortModelIds: model.efforts,
  }));
}

// Use the first requested preference that is available for this executor.
function preferredModel(list, executor, allowCustom, ...preferences) {
  const available = list.filter((model) => !model.disabled && !model.unavailable);
  for (const id of preferences) {
    if (!concreteModel({ id }, executor)) continue;
    const listed = findExecutorModel(available, executor, id);
    if (listed) return id;
    if (allowCustom && !EXECUTORS.some((other) => other.id !== executor && id.startsWith(other.id + ":"))) {
      const bare = unprefixedModel(executor, id);
      if (validCustomModelID(bare)) return executor + ":" + bare;
    }
  }
  return available[0]?.id || "";
}

// Mirrors errAssistantSponsoredModel in internal/httpapi/assistant_sponsor.go;
// credentialHint turns it into a "去配置" button.
export function sponsoredModelMessage(models = []) {
  return `平台共享 CodeBuddy 支持以下模型（${models.join("、")}）。使用其他模型时，请选择已配置个人凭据的执行器`;
}

// The models a user without their own key may chat with, the default first.
export function sponsoredModelList(catalog) {
  const listed = Array.isArray(catalog?.sponsoredModels) ? catalog.sponsoredModels.filter(Boolean) : [];
  if (listed.length) return listed;
  return catalog?.sponsoredModel ? [catalog.sponsoredModel] : [];
}
const PROJECT_LIST_TOOLS = new Set([
  "projects_save",
  "projects_delete",
  "projects_restore",
]);
const initialProject =
  new URLSearchParams(location.search).get("projectId") || "";

class ComposerModelError extends Error {}

function withSessionTitle(session, source) {
  const { title, displayTitle, titleEdited, titleGenerated } = source;
  if (session.title === title && session.displayTitle === displayTitle &&
      session.titleEdited === titleEdited && session.titleGenerated === titleGenerated) return session;
  return { ...session, title, displayTitle, titleEdited, titleGenerated };
}

export function useChat() {
  const stopRequestRef = useRef(null);
  const accountDefaultsRef = useRef(null);
  const draftExecutorPicked = useRef(false);
  const userRead = useRef(0);
  const [identity, setIdentity] = useState(null),
    [projects, setProjects] = useState([]),
    [sandboxes, setSandboxes] = useState([]),
    [draftKnowledgeRefs,setDraftKnowledgeRefs]=useState([]),
    [sandboxProfileId, setSandboxProfileId] = useState(""),
    [sandboxBusy, setSandboxBusy] = useState(false),
    [loadedWorkspace, setLoadedWorkspace] = useState(null),
    [users, setUsers] = useState([]),
    [draftIssueId, setDraftIssueId] = useState(
      new URLSearchParams(location.search).get("issueId") || "",
    ),
    [models, setModels] = useState([]),
    [catalogEngines, setCatalogEngines] = useState([]),
    [accountDefaults, setAccountDefaults] = useState(null),
    [modelCatalogRefresh, requestModelCatalogRefresh] = useState(0),
    [sessions, setSessions] = useState([]),
    [session, setSession] = useState(null),
    [activeId, setActiveId] = useState(
      new URLSearchParams(location.search).get("session") || null,
    ),
    // The last conversation reached by opening it rather than by creating it;
    // the header reveals that conversation's title once it has loaded.
    [revealId, setRevealId] = useState(activeId),
    [projectId, setProjectId] = useState(initialProject),
    [selection, setSelection] = useState(() => {
      const executor = storedExecutor();
      return {
        executor,
        model: null,
        effort: null,
        connection: draftConnection(
          readComposerPreference(`model.${executor}`),
          readModelChoice(executor),
          (value) => unprefixedModel(executor, value),
        ),
      };
    }),
    [codeBuddyDefault, setCodeBuddyDefault] = useState({ id: "default", name: "默认" }),
    [sponsoredModels, setSponsoredModels] = useState([]),
    [providerCatalogs, setProviderCatalogs] = useState({}),
    [generation, setGeneration] = useState(null),
    [stopRequest, setStopRequest] = useState(null),
    [live, setLive] = useState({ answer: "", thinking: "", tools: [] }),
    [error, setError] = useState(""),
    [ready, setReady] = useState(false),
    [submitting, setSubmitting] = useState(false),
    [steerOnSend, setSteerOnSend] = useState(false),
    // Messages sent while a reply runs, per conversation (see message-queue.js).
    [queues, setQueues] = useState(readQueues),
    // The generation whose final transcript has been loaded. A queued message
    // waits for it, so it is sent after the finished (or unfinished) reply.
    [settledId, setSettledId] = useState(null),
    // The conversation whose reply status has been fetched since it was
    // opened. Until then a reply may still be running there, so queued
    // messages must not go out (they would be rejected and get lost).
    [generationKnown, setGenerationKnownState] = useState(null),
    // A queued message sent with "send now": it interrupts the running reply
    // and stays on screen until the server's follow-up turn has started.
    [steering, setSteering] = useState(null);
  // The users endpoint returns a complete snapshot. Credentials omitted
  // after deletion must not survive in the authenticated user's profile.
  const user = useMemo(() => identity && { ...identity, ...users.find(row => row.id === identity.id) }, [identity, users]);
  const generationKnownRef = useRef(null);
  const generationRevision = useRef(0);
  const setGenerationKnown = useCallback((id) => {
    generationKnownRef.current = id;
    setGenerationKnownState(id);
  }, []);
  const { readOptions, saveOptions } = useComposerOptions(user?.isGuest ? "guest" : user?.id);
  const executionMachines = useExecutionMachines(
    user?.isGuest ? null : user?.id,
    submitting || generation?.status === "running",
    !!session?.readOnly,
    setError,
    bindExecutionMachine,
    session?.executionTarget,
    projectId,
  );
  const currentId = useRef(activeId),
    sessionRef = useRef(session),
    projectRef = useRef(projectId),
    globalProject = useRef(initialProject),
    submittingRef = useRef(false),
    savingDraft = useRef(null),
    catalogRequests = useRef(new Map()),
    sandboxBusyRef = useRef(false),
    applyingRef = useRef(new Set()),
    dispatchingRef = useRef(false),
    steeringRef = useRef(null),
    selectRef = useRef(null);
  currentId.current = activeId;
  sessionRef.current = session;
  projectRef.current = projectId;
  const renamedTitles = useRef(new Map());
  const mergeRenamedTitle = useCallback((stored, titlesAtRequest) => {
    const renamed = renamedTitles.current.get(stored?.id);
    return renamed && renamed !== titlesAtRequest.get(stored.id)
      ? withSessionTitle(stored, renamed)
      : stored;
  }, []);
  const readSession = useCallback(async (id, { recent = false, view = "" } = {}) => {
    const titlesAtRequest = renamedTitles.current;
    const mode = recent ? "recent" : view;
    const path = sessionPath(id) + (mode ? `?view=${mode}` : "");
    return mergeRenamedTitle(await api(path), titlesAtRequest);
  }, [mergeRenamedTitle]);
  const activityRequests = useRef(new Map());
  const loadActivity = useCallback((id, index, ref, cursor = 0, dispatch = "") => {
    const query = new URLSearchParams({ view: "activity", index, ref, cursor });
    if (dispatch) query.set("dispatch", dispatch);
    const path = `${sessionPath(id)}?${query}`;
    const pending = activityRequests.current.get(path);
    if (pending) return pending;
    const request = api(path).then(page => Array.isArray(page) ? { events: page } : page)
      .finally(() => activityRequests.current.delete(path));
    activityRequests.current.set(path, request);
    return request;
  }, []);
  const refreshSessions = useCallback(async () => {
    const titlesAtRequest = renamedTitles.current;
    const rows = (await api("/api/assistant/sessions") || [])
      .map((row) => mergeRenamedTitle(row, titlesAtRequest));
    setSessions(rows);
    const row = rows.find((item) => item.id === currentId.current);
    if (row?.title) {
      setSession((prev) =>
        prev?.id === row.id && (!prev.titleEdited || row.titleEdited)
          ? withSessionTitle(prev, row)
          : prev,
      );
    }
  }, [mergeRenamedTitle]);
  const changeURL = useCallback((id) => {
    const url = new URL(location.href);
    url.searchParams.delete("issueId");
    if (id) url.searchParams.set("session", id);
    else url.searchParams.delete("session");
    history.replaceState({}, "", url);
    window.parent !== window &&
      window.parent.postMessage(
        { type: "agentflow-chat-session", sessionId: id || "" },
        location.origin,
      );
  }, []);
  const syncProject = useCallback((id) => {
    globalProject.current = id;
    window.parent !== window &&
      window.parent.postMessage(
        { type: "agentflow-chat-project", projectId: id },
        location.origin,
      );
  }, []);
  const open = useCallback(
    (id) => {
      if (id === currentId.current && sessionRef.current?.id === id) return;
      setError("");
      generationRevision.current++;
      setGeneration(null);
      setGenerationKnown(null);
      setSettledId(null);
      setLive({ answer: "", thinking: "", tools: [] });
      sessionRef.current = null;
      setSession(null);
      executionMachines.resetMachine();
      draftExecutorPicked.current = false;
      // A new conversation restores the model it last used, and with it the
      // connection that served that model. A model pinned in Personal settings
      // is a different model, so it keeps its own connection.
      setSelection((options) => {
        if (id) return { executor: options.executor, model: null, effort: null, connection: null };
        const next = accountDefaultsRef.current?.executor || storedExecutor();
        const pinned = accountDefaultsRef.current?.executor === next ? accountDefaultsRef.current?.model : "";
        return {
          executor: next,
          model: null,
          effort: null,
          connection: draftConnection(
            pinned || readComposerPreference(`model.${next}`),
            readModelChoice(next),
            (value) => unprefixedModel(next, value),
          ),
        };
      });
      setSandboxProfileId("");
      setDraftKnowledgeRefs([]);
      currentId.current = id;
      setActiveId(id);
      if (id) setRevealId(id);
      changeURL(id);
    },
    [changeURL, executionMachines.resetMachine, setGenerationKnown],
  );
  const newChat = useCallback(() => {
    setDraftIssueId("");
    open(null);
  }, [open]);
  function restoreConversationModel(stored, { running = false, preserveChoice = false } = {}) {
    const picked = readOptions(`model.${stored.id}`);
    const recordedExecutor = knownExecutor(stored.executor || engineOfModel(stored.model, models));
    const locked = conversationEngine(stored.messages, models, recordedExecutor) ||
      (running ? recordedExecutor : "");
    const engine = knownExecutor(locked || picked.executor || recordedExecutor);
    const selection = picked.executor === engine ? picked : stored;
    const choice = { executor: engine, model: selection.model || null, effort: selection.effort ?? "", connection: selection.connection ?? stored.connection ?? null };
    setSelection((current) => {
      // None of these sources knows about the connection the composer just
      // picked, so an untouched executor keeps its own.
      const kept = choice.connection ?? (current.executor === engine ? current.connection : null);
      const next = { ...choice, connection: kept };
      if (!preserveChoice || (locked && current.executor !== engine) ||
          (current.executor === engine && picked.executor !== engine)) return next;
      return current;
    });
    return choice;
  }
  // History can arrive before the model catalog. Use the current catalog even
  // for a read that started during boot, and restore older unprefixed models
  // once the catalog becomes available.
  const restoreReceivedModel = useRef(null);
  restoreReceivedModel.current = ready ? restoreConversationModel : null;
  useEffect(() => {
    if (ready && sessionRef.current) restoreReceivedModel.current(sessionRef.current);
  }, [ready]);
  function receiveSession(stored, running = false) {
    if (!stored || currentId.current !== stored.id) return;
    // A tail that arrives after the full transcript must not hide earlier turns.
    if (sessionRef.current?.id === stored.id && !sessionRef.current.messagesPartial && stored.messagesPartial) return;
    const opening = sessionRef.current?.id !== stored.id;
    restoreReceivedModel.current?.(stored, { running, preserveChoice: !opening });
    if (opening) {
      changeURL(stored.id);
      setProjectId(stored.projectId || "");
      syncProject(stored.projectId || "");
    }
    sessionRef.current = stored;
    setSession(stored);
  }
  const applyModelCatalog = useCallback((catalog) => {
    accountDefaultsRef.current = catalog.preferences || null;
    setAccountDefaults(accountDefaultsRef.current);
    setModels(catalog.models || []);
    setCatalogEngines(catalog.engines || []);
    setCodeBuddyDefault({ id: catalog.default || "default", name: "默认", efforts: catalog.defaultEfforts });
    setSponsoredModels(sponsoredModelList(catalog));
  }, []);
  useEffect(() => {
    if (!user?.id || user.isGuest) {
      setSteerOnSend(false);
      return;
    }
    let current = true, revision = 0;
    const refresh = () => {
      const requested = ++revision;
      return api("/api/assistant/preferences")
        .then((prefs) => {
          if (current && requested === revision) setSteerOnSend(!!prefs?.steerOnSend);
        })
        .catch(() => {});
    };
    const onMessage = (event) => {
      if (event.source === window.parent && event.origin === location.origin &&
          event.data?.type === "agentflow-assistant-preferences-changed")
        void refresh();
    };
    const onVisibilityChange = () => {
      if (document.visibilityState === "visible") void refresh();
    };
    void refresh();
    document.addEventListener("visibilitychange", onVisibilityChange);
    window.addEventListener("message", onMessage);
    return () => {
      current = false;
      document.removeEventListener("visibilitychange", onVisibilityChange);
      window.removeEventListener("message", onMessage);
    };
  }, [user?.id, user?.isGuest]);
  useEffect(() => {
    let current = true,
      timer,
      connectionError = "";
    async function load() {
      try {
        const [, projectRows, catalog, users, sandboxRows] = await Promise.all([
          api("/api/auth/current").then((auth) => {
            if (current) setIdentity(auth.user);
          }),
          api("/api/projects"),
          api("/api/assistant/models"),
          api("/api/users"),
          api("/api/sandboxes"),
        ]);
        if (!current) return;
        setUsers(users || []);
        setProjects(projectRows || []);
        setSandboxes(sandboxRows || []);
        applyModelCatalog(catalog);
        if (catalog.cursorModelsPending) requestModelCatalogRefresh((revision) => revision + 1);
        if (!current) return;
        const recovered = connectionError;
        setError((old) => (old === recovered ? "" : old));
        setReady(true);
        // The history list fills the sidebar. It must not sit in front of the
        // open conversation or the signal that the workbench can be shown.
        void refreshSessions().catch(() => {});
      } catch (e) {
        if (!current) return;
        const retry = !e.status || e.status >= 500;
        connectionError = retry ? "连接暂时中断，正在重连…" : e.message;
        setError(connectionError);
        if (retry) timer = setTimeout(load, 2000);
      }
    }
    void load();
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [applyModelCatalog, refreshSessions]);
  const identityKnown = !!identity;
  useEffect(() => {
    if (!identityKnown || !activeId) return;
    // send/edit already supplied this session. Reloading it here can return an
    // older empty snapshot and erase the optimistic message during generation.
    if (sessionRef.current?.id === activeId) return;
    let current = true,
      timer,
      connectionError = "";
    async function load() {
      try {
        if (sessionRef.current?.id !== activeId) {
          const preview = await readSession(activeId, { recent: true });
          if (!current || currentId.current !== activeId) return;
          if (sessionRef.current?.id !== activeId) {
            receiveSession(preview);
            const recovered = connectionError;
            setError((old) => (old === recovered ? "" : old));
          }
        }
        if (!current || currentId.current !== activeId || !sessionRef.current?.messagesPartial) return;
        const stored = await readSession(activeId, { view: "transcript" });
        if (!current || currentId.current !== activeId) return;
        // This read only completes the tail. A write made meanwhile (binding a
        // project, sandbox, knowledge, linked issue) already replaced the tail
        // with the complete conversation it saved; the server may have served
        // this read before that write, so it must not undo it.
        if (sessionRef.current?.id === activeId && !sessionRef.current.messagesPartial) return;
        receiveSession(stored);
        const recovered = connectionError;
        setError((old) => (old === recovered ? "" : old));
      } catch (e) {
        if (!current || currentId.current !== activeId) return;
        // The tail is already on screen. A failed full read still has to retry,
        // otherwise the composer stays blocked on messagesPartial.
        if (sessionRef.current?.id === activeId && !sessionRef.current.messagesPartial) return;
        const retry = !e.status || e.status >= 500;
        if (!retry && sessionRef.current?.id === activeId) {
          // The server refused the full transcript (deleted, access revoked).
          // Drop the tail too: it cannot be completed, so it must not stay on
          // screen as a conversation that only waits for its history.
          sessionRef.current = null;
          setSession(null);
        }
        connectionError = retry ? "连接暂时中断，正在重连…" : e.message;
        setError(connectionError);
        if (retry) timer = setTimeout(load, 2000);
      }
    }
    void load();
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [activeId, identityKnown, readSession, syncProject]);
  useEffect(() => {
    if (!ready) return;
    const timer = setInterval(
      () => void refreshSessions().catch(() => {}),
      10000,
    );
    return () => clearInterval(timer);
  }, [ready, refreshSessions]);
  const titlePrompt = (session?.messages || []).find((message) => message.role === "user")?.content || "";
  useEffect(() => {
    if (!ready || !session?.id || session.titleEdited || session.titleGenerated) return;
    if (!titlePrompt.trim()) return;
    let cancelled = false;
    const timer = setInterval(async () => {
      try {
        const stored = await readSession(session.id, { view: "title" });
        if (cancelled || currentId.current !== session.id || !stored?.title) return;
        if (stored.title === sessionRef.current?.title && !stored.titleGenerated && !stored.titleEdited) return;
        setSession((prev) =>
          prev && prev.id === stored.id && !prev.titleEdited
            ? withSessionTitle(prev, stored)
            : prev,
        );
        setSessions((rows) =>
          (rows || []).map((item) =>
            item.id === stored.id
              ? withSessionTitle(item, stored)
              : item,
          ),
        );
      } catch {
        // The next tick retries. The prompt title stays until a summary arrives.
      }
    }, 2000);
    const stop = setTimeout(() => clearInterval(timer), 30000);
    return () => {
      cancelled = true;
      clearInterval(timer);
      clearTimeout(stop);
    };
  }, [readSession, ready, session?.id, session?.title, session?.titleEdited, session?.titleGenerated, titlePrompt]);
  const openedId = session?.id;
  useEffect(() => {
    if (!ready || !activeId || openedId !== activeId) return;
    let cancelled = false,
      timer,
      source,
      cursor = 0,
      genId = null,
      loaded = null,
      connectionError = "";
    let accumulated = { answer: "", thinking: "", tools: [] };
    const isCurrent = (revision) =>
      !cancelled && currentId.current === activeId && generationRevision.current === revision;
    const schedulePoll = (delay) => {
      if (cancelled || currentId.current !== activeId) return;
      clearTimeout(timer);
      timer = setTimeout(poll, delay);
    };
    const consume = async (g, revision) => {
      if (!isCurrent(revision)) return;
      if (connectionError) {
        const recovered = connectionError;
        connectionError = "";
        setError((current) => (current === recovered ? "" : current));
      }
      const running = g.status === "running";
      const staleTranscript = !!g.sessionUpdatedAt && sessionRef.current?.updatedAt !== g.sessionUpdatedAt;
      const needsTranscript = running ? genId !== g.id : loaded !== g.id || staleTranscript;
      const sameTranscript = !running && !!g.sessionUpdatedAt && !staleTranscript &&
        sessionRef.current?.messages?.at(-1)?.generationId === g.id;
      if (needsTranscript) {
        // Pause sends until the transcript and CLI for this turn are loaded.
        // A new turn can come from steering or from another member.
        setGenerationKnown(null);
        if (!running) {
          source?.close();
          source = null;
        }
        if (!sameTranscript) {
          const stored = await readSession(activeId, { view: "transcript" });
          if (!isCurrent(revision)) return;
          receiveSession(stored, running);
        }
        if (!running) {
          loaded = g.id;
          setSettledId(g.id);
        }
      }
      if (genId !== g.id) {
        genId = g.id;
        cursor = 0;
        accumulated = { answer: "", thinking: "", tools: [] };
      }
      if (g.stream) {
        accumulated = restoreStream(g.stream);
        cursor = g.stream.sequence;
      }
      const events = (g.events || []).filter((e) => e.sequence > cursor);
      // Old persisted generations can lack a snapshot; use their surviving tail
      // once instead of polling the same missing beginning forever.
      cursor = Math.max(cursor, ...events.map((e) => e.sequence));
      accumulated = mergeEvents(accumulated, events);
      setLive(accumulated);
      setGeneration(g);
      setGenerationKnown(activeId);
      if (!running) setStopRequest((old) => old?.generationId === g.id ? null : old);
      if (running && ["platform", "workspace"].includes(g.runtimeMode)) {
        setSession((stored) => {
          if (stored?.id !== activeId) return stored;
          const workspaceRunId = g.workspaceRunId || stored.workspaceRunId;
          if (stored.runtimeMode === g.runtimeMode && workspaceRunId === stored.workspaceRunId) return stored;
          return { ...stored, runtimeMode: g.runtimeMode, workspaceRunId };
        });
      }
      if (!running && needsTranscript) {
        if (!sameTranscript) await refreshSessions();
        if (isCurrent(revision) && g.error && !["canceled", "cancelled"].includes(g.status))
          setError(g.error);
      }
    };
    const connect = (revision) => {
      if (source || cancelled || typeof EventSource === "undefined")
        return false;
      source = new EventSource(`${sessionPath(activeId)}/generation?stream=1`);
      const stream = source;
      const close = () => {
        if (source !== stream) return;
        stream.close();
        source = null;
      };
      let updates = Promise.resolve();
      stream.addEventListener("generation", (e) => {
        const g = JSON.parse(e.data);
        updates = updates
          .then(async () => {
            if (cancelled || source !== stream) return;
            await consume(g, revision);
            if (!isCurrent(revision)) {
              close();
              schedulePoll(200);
            } else if (g.status !== "running") schedulePoll(2000);
          })
          .catch((error) => {
            if (cancelled || (source && source !== stream)) return;
            close();
            if (isCurrent(revision)) setError(error.message);
            schedulePoll(2000);
          });
      });
      stream.onerror = () => {
        stream.close();
        void updates.then(() => {
          if (cancelled || source !== stream) return;
          close();
          schedulePoll(500);
        });
      };
      return true;
    };
    const poll = async () => {
      let generationFound = false;
      const revision = generationRevision.current;
      try {
        if (submittingRef.current) {
          schedulePoll(500);
          return;
        }
        // Older replies may have their only surviving trace in /generation.
        // Ask for just the status when this exact reply already owns a trace.
        const reply = sessionRef.current?.messages?.at(-1);
        const saved = reply?.role === "assistant" && (reply.activityRef || reply.activity?.length)
          ? reply.generationId : "";
        const condition = saved ? "&savedReply=" + encodeURIComponent(saved) : "";
        const g = await api(
          `${sessionPath(activeId)}/generation?after=${cursor}${condition}`,
        );
        if (!isCurrent(revision)) return schedulePoll(200);
        generationFound = true;
        await consume(g, revision);
        if (!isCurrent(revision)) return schedulePoll(200);
        if (g.status === "running" && connect(revision)) return;
        schedulePoll(g.status === "running" ? 200 : 2000);
      } catch (e) {
        if (!isCurrent(revision)) return schedulePoll(200);
        // No reply was ever started here: nothing can be running.
        if (e.status === 404 && !generationFound) setGenerationKnown(activeId);
        else {
          connectionError = e.status ? e.message : "连接暂时中断，正在重连…";
          setError(connectionError);
        }
        schedulePoll(2000);
      }
    };
    void poll();
    return () => {
      cancelled = true;
      clearTimeout(timer);
      source?.close();
    };
  }, [activeId, openedId, readSession, ready, refreshSessions, setGenerationKnown]);
  const selectProject = useCallback(
    async (id, { external = false } = {}) => {
      const current = sessionRef.current;
      const strategy = projectChange(current, id);
      setError("");
      if (strategy === "bind") {
        if (generation?.status === "running" || submittingRef.current) {
          setError("请先停止当前生成，再绑定项目。");
          return;
        }
        try {
          const saved = await write(
            sessionPath(current.id),
            // Another device may have renamed the session since this one read it.
            // Binding changes metadata only. Without messages the server keeps
            // the stored transcript, so a recent-only view or a copy that missed
            // newer turns cannot overwrite it.
            {
              ...current, projectId: id,
              title: undefined, titleEdited: undefined, titleGenerated: undefined,
              messages: undefined, messagesPartial: undefined, messagesOffset: undefined,
            },
            "PUT",
          );
          if (currentId.current === current.id) sessionRef.current = saved;
          setSession(saved);
          setProjectId(id);
          syncProject(id);
          await refreshSessions();
        } catch (e) {
          setError(e.message);
        }
        return;
      }
      if (strategy === "new") newChat();
      if (id !== projectRef.current) {
        setSandboxProfileId(""); setDraftKnowledgeRefs([]);
        setDraftIssueId("");
        const url = new URL(location.href);
        url.searchParams.delete("issueId");
        history.replaceState({}, "", url);
      }
      setProjectId(id);
      syncProject(id);
    },
    [generation?.status, newChat, refreshSessions, syncProject],
  );
  selectRef.current = selectProject;
  // Starts a new conversation in a project without binding or leaving the
  // conversation that is open now (selectProject would bind a personal one).
  const startProjectDraft = useCallback(
    (id) => {
      newChat();
      if (id === projectRef.current) return;
      setSandboxProfileId(""); setDraftKnowledgeRefs([]);
      setProjectId(id);
      syncProject(id);
    },
    [newChat, syncProject],
  );
  // The page's project switcher defaults to the first project, which a new
  // user usually has not joined. Start their new chats as personal chats
  // instead of failing on the first message. The parent page keeps its
  // project; only this draft drops it.
  useEffect(() => {
    if (!ready || activeId || !projectId) return;
    const project = projects.find((p) => p.id === projectId);
    if (project && !canChatInProject(project, user)) setProjectId("");
  }, [ready, activeId, projectId, projects, user]);
  useEffect(() => {
    const listener = (e) => {
      if (
        e.source !== window.parent ||
        e.origin !== location.origin
      ) return;
      if (e.data?.type === "agentflow-environments-changed" && ready) {
        void Promise.all([api("/api/sandboxes"), api("/api/projects")])
          .then(([sandboxRows, projectRows]) => {
            if (Array.isArray(sandboxRows)) setSandboxes(sandboxRows);
            if (Array.isArray(projectRows)) setProjects(projectRows);
          }).catch(() => {});
        return;
      }
      if (e.data?.type === "agentflow-chat-open-session") {
        const sid = typeof e.data.sessionId === "string" ? e.data.sessionId.trim() : "";
        if (!sid) return;
        const pid = typeof e.data.projectId === "string" ? e.data.projectId.trim() : "";
        if (pid) globalProject.current = pid;
        setRevealId(sid);
        setActiveId(sid);
        setError("");
        void api("/api/assistant/sessions")
          .then((rows) => {
            if (Array.isArray(rows)) setSessions(rows);
          })
          .catch(() => {});
        return;
      }
      if (e.data?.type !== "agentflow-project-context") return;
      // A restored shell default is only a default for a new conversation.
      if (e.data.initial && currentId.current) return;
      const id = e.data.projectId || "";
      if (id === globalProject.current) return;
      globalProject.current = id;
      void selectRef.current?.(id, { external: true });
    };
    window.addEventListener("message", listener);
    if (ready)
      window.parent !== window &&
        window.parent.postMessage(
          { type: "agentflow-chat-ready" },
          location.origin,
        );
    return () => window.removeEventListener("message", listener);
  }, [ready]);
  // The composer can restore this user's draft once their identity is known.
  // The chat already renders its own loading state for a pending transcript.
  useEffect(() => {
    if (identityKnown && window.parent !== window)
      window.parent.postMessage({ type: "agentflow-chat-visible" }, location.origin);
  }, [identityKnown]);
  const missingKey = !!user && !user.codeBuddyApiKeyConfigured;
  // Without their own key users chat on the platform's shared key, limited to
  // the models the administrator allowed (the first is the default).
  const sponsoredModel = sponsoredModels[0] || "";
  function composerRunnerId(conversation) {
    if (!executionLocked(conversation)) return executionMachines.defaultRunnerId;
    return conversation.executionTarget?.pool === "runner" ? conversation.executionTarget.runnerId : "";
  }
  const runnerId = composerRunnerId(session);
  const runner = executionMachines.machines.find(machine => machine.id === runnerId && machine.ownerUserId === user?.id);
  const checkServerCLI = executionMachines.machinesReady && !runnerId &&
    !(session?.executionTarget?.pool === "cloud" && session.executionTarget.runnerId) &&
    !session?.runId && session?.runtimeMode !== "workspace";
  const availableExecutors = EXECUTORS.flatMap(item => {
    if (usesRunnerLogin(runner, item.id)) return [{ ...item, detail: "使用执行机器上的本机登录态。" }];
    const option = catalogEngines.find(engine => engine.id === item.id);
    const configured = option?.configured ?? personalEngineConfigured(user, item.id);
    if (!configured && !(item.id === "codebuddy" && sponsoredModel)) return [];
    return [checkServerCLI && option?.serverMissing
      ? { ...item, detail: "平台服务器未安装 CLI" }
      : item];
  });
  // Drafts can use any available executor. A recorded conversation keeps its
  // executor even if its authentication changes.
  const availableExecutor = id => availableExecutors.find(item => item.id === id);
  const preferred = !activeId && !draftExecutorPicked.current && availableExecutor(accountDefaults?.executor);
  const keepSessionExecutor = activeId && (session?.id !== activeId || submitting ||
    generation?.status === "running" || conversationEngine(session?.messages, models, session?.executor) ||
    (session?.executionTarget?.pool === "runner" && !executionMachines.machinesReady));
  const executor = keepSessionExecutor || !user || user.isGuest ? selection.executor :
    (preferred || availableExecutor(selection.executor) || availableExecutors[0])?.id || "";
  const missingServerCLI = checkServerCLI
    ? catalogEngines.find(item => item.id === executor && item.serverMissing)
    : undefined;
  const { model, effort } = executor === selection.executor ? selection : { model: null, effort: null };
  // The catalog arrives once for every CLI, so a CLI's connections travel with
  // its engine entry. That list only remembers saved models; the per-CLI
  // catalog below replaces it once discovery has asked each connection.
  const savedConnections = catalogEngines.find((item) => item.id === executor)?.connections || [];
  const foundConnections = providerCatalogs[executor]?.connections || [];
  const connections = foundConnections.length ? foundConnections : savedConnections;
  const connection = executor === selection.executor ? selection.connection || "" : "";
  function resolveComposerModel(
    { executor, model, effort }, conversation, draft,
    catalogs = providerCatalogs, machines = executionMachines.machines,
  ) {
    const personalMachineId = composerRunnerId(conversation);
    const personalMachine = machines.find(
      (machine) => machine.id === personalMachineId && machine.ownerUserId === user?.id,
    );
    const useLogin = usesRunnerLogin(personalMachine, executor);
    const agyAccountKey = useLogin && executor === "agy"
      ? `agy-account:${user.id}:${personalMachine.id}` : "";
    const codeBuddy = executor === "codebuddy";
    const runnerCatalog = useLogin && executor !== "agy";
    const catalogKey = agyAccountKey || (runnerCatalog ? `builtin:${executor}` : executor);
    const providerCatalog = catalogs[catalogKey];
    const listed = runnerCatalog
      ? runnerModelEntries(personalMachine.loginModels?.[executor], executor)
      : withConnectionModels(engineModels(models, executor), connections, executor);
    const usesProviderCatalog = !!executor && !codeBuddy && (!!agyAccountKey || !listed.length);
    const catalogToLoad = usesProviderCatalog && !providerCatalog ? catalogKey : "";
    const executorModels = usesProviderCatalog
      ? (providerCatalog?.models || []).filter((model) => concreteModel(model, executor))
      : listed;
    const canEnterCustomModel = usesProviderCatalog && !useLogin && !!providerCatalog?.customModel && !executorModels.length;
    const sponsored = codeBuddy && missingKey && !user.isGuest && !!sponsoredModel;
    const listedModel = findExecutorModel(executorModels, executor, model);
    const concrete = concreteModel({ id: model }, executor);
    const changedDraftRunner = conversation?.executionTarget?.pool === "runner" &&
      conversation.executionTarget.runnerId !== personalMachineId;
    const keepConversationModel = conversation &&
      (executionLocked(conversation) || (!runnerCatalog && !changedDraftRunner));
    const hasSelectedModel = concrete && !listedModel?.disabled && !listedModel?.unavailable &&
      (keepConversationModel || !executorModels.length || listedModel);
    const inheritsDefault = !!conversation && !concrete;
    const saved = (draft || inheritsDefault) && !sponsored && accountDefaults?.executor === executor ? accountDefaults : null;
    const savedModel = saved ? findExecutorModel(executorModels, executor, saved.model) : null;
    const selectedModel = hasSelectedModel ? model : preferredModel(
      executorModels, executor, canEnterCustomModel,
      savedModel?.id ?? saved?.model,
      inheritsDefault ? (codeBuddy ? codeBuddyDefault.id : providerCatalog?.default) : null,
      draft && (!saved || canEnterCustomModel) ? readComposerPreference(`model.${executor}`) : null,
    );
    const availableModel = sponsored && !sponsoredModels.includes(selectedModel) ? sponsoredModel : selectedModel;
    const catalogEntry = findExecutorModel(executorModels, executor, availableModel);
    const activeModel = catalogEntry?.id ?? availableModel;
    const requestedModelId = unprefixedModel(executor, availableModel);
    const unavailableAgyVariant = agyAccountKey && providerCatalog && !catalogEntry &&
      /-(?:low|medium|high|xhigh|max)$/.test(requestedModelId || "");
    // Older sessions and preferences stored the ID of the selected effort variant.
    const legacyEffort = requestedModelId !== unprefixedModel(executor, activeModel)
      ? catalogEntry?.efforts?.find((level) => catalogEntry.effortModelIds?.[level] === requestedModelId)
      : undefined;
    // null follows the browser preference, while "" is the CLI's default level.
    const preferredEffort = (!inheritsDefault && (model === null || hasSelectedModel) ? effort : null) ??
      (savedModel?.id === availableModel && saved ? saved.effort ?? "" :
        draft ? readComposerPreference(effortPreference(executor, availableModel)) : null);
    // Custom models can remain usable without a picker entry. Keep their
    // saved effort visible and let the server validate it on send.
    const historical = conversation && activeModel && !unavailableAgyVariant && availableModel === selectedModel;
    const activeModelEntry = catalogEntry ?? (historical
      ? { id: activeModel, efforts: [knownEffort(preferredEffort)] }
      : undefined);
    const activeEffort = modelEffort(activeModelEntry, preferredEffort || legacyEffort);
    return {
      personalMachineId, agyAccountKey, catalogToLoad, codeBuddy, executorModels, canEnterCustomModel,
      sponsored, activeModelEntry, activeModel, activeEffort, unavailableAgyVariant,
    };
  }
  const composerModel = resolveComposerModel({ executor, model, effort }, session, !activeId);
  const {
    personalMachineId, agyAccountKey, catalogToLoad, codeBuddy, executorModels, canEnterCustomModel,
    sponsored, activeModelEntry, activeModel, activeEffort,
  } = composerModel;
  let modelCredentialSource = "";
  if (sponsored) modelCredentialSource = "平台共享模型";
  else if (usesRunnerLogin(runner, executor)) modelCredentialSource = "执行机器本机登录";
  else if (executor && personalEngineConfigured(user, executor)) {
    modelCredentialSource = codeBuddy ? "个人 API Key" : "个人凭据";
  }
  const loadProviderCatalog = useCallback((key, executor, runnerId) => {
    const existing = catalogRequests.current.get(key);
    if (existing) return existing;
    const request = runnerId
      ? write(`/api/runners/${encodeURIComponent(runnerId)}/models/probe`, { provider: executor, useSaved: true })
      : api(`/api/assistant/models?executor=${encodeURIComponent(executor)}${key.startsWith("builtin:") ? "&builtin=1" : ""}`);
    const loading = request
      .then((catalog) => {
        if (catalogRequests.current.get(key) !== loading)
          throw new ComposerModelError("模型目录已更新，请重新发送。");
        if (catalog.error) throw new Error(catalog.error);
        const result = runnerId ? { models: runnerModelEntries(catalog.models, executor) } : catalog;
        setProviderCatalogs((old) => ({ ...old, [key]: result }));
        return result;
      })
      .catch((error) => {
        if (catalogRequests.current.get(key) === loading) catalogRequests.current.delete(key);
        throw error;
      });
    catalogRequests.current.set(key, loading);
    return loading;
  }, []);
  useEffect(() => {
    // A CLI with several connections needs the per-CLI catalog, because the
    // shared one only carries what each connection had saved.
    if (savedConnections.length < 2 || providerCatalogs[executor]) return;
    void loadProviderCatalog(executor, executor).catch(() => {});
  }, [savedConnections.length, executor, loadProviderCatalog, providerCatalogs]);
  useEffect(() => {
    if (!catalogToLoad) return;
    let current = true;
    void loadProviderCatalog(catalogToLoad, executor, agyAccountKey ? personalMachineId : "")
      .catch((e) => { if (current) setError(e.message); });
    return () => {
      current = false;
    };
  }, [agyAccountKey, catalogToLoad, executor, personalMachineId, providerCatalogs, loadProviderCatalog]);

  function composerModelError(resolved) {
    if (resolved.unavailableAgyVariant) return "当前模型已不在该执行机器的账号目录，请重新选择模型。";
    if (!resolved.activeModel) return "当前 CLI 暂无可用模型，请在个人配置中获取或添加模型。";
    return "";
  }
  async function modelForRequest(selection, conversation, resolved) {
    const visibleModel = resolved.activeModel;
    const visibleEffort = resolved.activeEffort;
    let machines = executionMachines.machines;
    if (runnerLoginExecutors.includes(selection.executor) && resolved.personalMachineId && !executionMachines.machinesReady) {
      const rows = await api("/api/runners?mine=1");
      machines = Array.isArray(rows) ? rows : [];
      resolved = resolveComposerModel(selection, conversation, false, providerCatalogs, machines);
    }
    const key = resolved.catalogToLoad;
    if (key) {
      const runnerId = resolved.agyAccountKey ? resolved.personalMachineId : "";
      const catalog = await loadProviderCatalog(key, selection.executor, runnerId);
      resolved = resolveComposerModel(selection, conversation, false, { ...providerCatalogs, [key]: catalog }, machines);
    }
    if (visibleModel) {
      const catalogModel = findExecutorModel(resolved.executorModels, selection.executor, visibleModel);
      if (unprefixedModel(selection.executor, catalogModel?.id ?? visibleModel) !==
          unprefixedModel(selection.executor, resolved.activeModel) ||
          (visibleEffort && visibleEffort !== resolved.activeEffort)) {
        throw new ComposerModelError("当前执行环境不支持所选的模型或思考强度，请重新选择。");
      }
    }
    const error = composerModelError(resolved);
    if (error) throw new ComposerModelError(error);
    // The connection rides with the turn: a runner machine has its own default,
    // and the turn must not silently fall back to it.
    const chosen = selection.connection ? connections.find((item) => item.id === selection.connection) : null;
    if (selection.connection && !chosen) throw new ComposerModelError("所选连接已不存在，请重新选择模型。");
    // A model id typed by hand is in no catalog, so only a model the catalogs know
    // is checked against the connection it picked; the provider reports the rest.
    const bindsToKnownModel = (item) => (item.models || []).some((model) =>
      unprefixedModel(selection.executor, model.id) === unprefixedModel(selection.executor, resolved.activeModel));
    if (chosen && connections.some(bindsToKnownModel) && !bindsToKnownModel(chosen))
      throw new ComposerModelError("所选连接没有提供该模型，请重新选择。");
    return { model: resolved.activeModel, effort: resolved.activeEffort, connection: chosen ? chosen.id : "" };
  }
  function sessionLoading() {
    return !!currentId.current && sessionRef.current?.id !== currentId.current;
  }
  // A recent view holds only the tail of the transcript. Its message indices
  // are not transcript indices, and writing it back would drop earlier turns,
  // so every index-based or whole-transcript write waits for the full read.
  function historyPending() {
    return !!sessionRef.current?.messagesPartial && sessionRef.current.id === currentId.current;
  }
  function replyStatePending() {
    const id = currentId.current;
    if (!id) return false;
    return generationKnown !== id || generationKnownRef.current !== id ||
      (!!generation && generation.status !== "running" && settledId !== generation.id);
  }

  function chooseExecutor(id) {
    if (id === "claude") id = "claude-code";
    if (sessionLoading() || replyStatePending() || submittingRef.current || generation?.status === "running" ||
        !availableExecutor(id) || id === executor) return;
    const current = sessionRef.current;
    const locked = conversationEngine(current?.messages, models, current?.executor);
    writeComposerPreference("executor", id);
    if (locked && locked !== id) open(null);
    else if (current?.id === activeId) saveOptions(`model.${activeId}`, { executor: id });
    draftExecutorPicked.current = true;
    setSelection({ executor: id, model: null, effort: null });
  }

  function isDraftVisible(draft) {
    return draft && !currentId.current && projectRef.current === draft.projectId &&
      (!draft.isActive || draft.isActive());
  }

  function rememberModelChoice(id, level, connection = "") {
    writeComposerPreference("executor", executor);
    writeComposerPreference(`model.${executor}`, id);
    writeComposerPreference(effortPreference(executor, id), level);
    // The connection is part of the choice, not a detail of the model: the next
    // new conversation pre-fills from this pair.
    writeModelChoice(executor, { model: id, effort: level, connection });
    const choice = { executor, model: id, effort: level, connection: connection || null };
    const draft = savingDraft.current;
    if (sessionRef.current?.id === activeId) saveOptions(`model.${activeId}`, choice);
    else if (isDraftVisible(draft) && draft.issueId === draftIssueId)
      draft.choice = choice;
  }

  function chooseModel(id, connection = "") {
    if (sessionLoading() || replyStatePending()) return false;
    if (sponsored && !sponsoredModels.includes(id)) {
      setError(sponsoredModelMessage(sponsoredModels));
      return false;
    }
    const entry = executorModels.find((item) => item.id === id);
    const manual = canEnterCustomModel && id?.startsWith(executor + ":") && validCustomModelID(unprefixedModel(executor, id));
    if ((!entry && !manual) || entry?.disabled || entry?.unavailable) return false;
    const savedLevel = readComposerPreference(effortPreference(executor, id));
    const level = id === activeModel && !connection ? activeEffort : modelEffort(entry, savedLevel ?? activeEffort);
    setSelection({ executor, model: id, effort: level, connection: connection || null });
    rememberModelChoice(id, level, connection);
    return true;
  }

  function chooseEffort(value) {
    if (sessionLoading() || replyStatePending()) return;
    const level = modelEffort(activeModelEntry, value);
    setSelection({ executor, model: activeModelEntry ? activeModel : model, effort: level, connection: selection.connection || null });
    if (activeModelEntry) {
      rememberModelChoice(activeModel, level, selection.connection || "");
    }
  }
  const refreshUser = useCallback(async () => {
    const read = ++userRead.current;
    try {
      const rows = await api("/api/users");
      if (read !== userRead.current) return;
      setUsers(rows || []);
      const fresh = rows?.find(row => row.id === identity?.id);
      // Drop a "please configure X" error once X is configured.
      setError(old => {
        const hint = credentialHint(old);
        return hint && credentialFieldConfigured(fresh, hint.field) ? "" : old;
      });
    } catch {}
  }, [identity?.id]);
  const refreshCredentials = useCallback(() => {
    catalogRequests.current.clear();
    setProviderCatalogs({});
    requestModelCatalogRefresh((revision) => revision + 1);
  }, []);
  useEffect(() => {
    const onMessage = (e) => {
      if (
        e.source === window.parent &&
        e.origin === location.origin &&
        e.data?.type === "agentflow-credentials-changed"
      ) {
        refreshCredentials();
      }
    };
    const onFocus = () => requestModelCatalogRefresh(revision => revision + 1);
    window.addEventListener("message", onMessage);
    if (ready && !user?.isGuest) window.addEventListener("focus", onFocus);
    return () => {
      window.removeEventListener("message", onMessage);
      window.removeEventListener("focus", onFocus);
    };
  }, [ready, user?.isGuest, refreshCredentials]);
  useEffect(() => {
    if (!ready || !modelCatalogRefresh) return;
    void refreshUser();
    const request = new AbortController();
    // Cursor discovery can run for up to 30 seconds in the background.
    const deadline = Date.now() + 40000;
    let timer;
    async function refreshModels() {
      try {
        const catalog = await api("/api/assistant/models", { signal: request.signal });
        if (request.signal.aborted) return;
        applyModelCatalog(catalog);
        if (!catalog.cursorModelsPending) return;
      } catch (error) {
        if (error.status >= 400 && error.status < 500) return;
      }
      if (!request.signal.aborted && Date.now() < deadline) timer = setTimeout(refreshModels, 1500);
    }
    void refreshModels();
    return () => {
      request.abort();
      clearTimeout(timer);
    };
  }, [ready, modelCatalogRefresh, refreshUser, applyModelCatalog]);
  useEffect(() => writeQueues(queues), [queues]);
  useEffect(() => {
    const s = steeringRef.current;
    if (!s) return;
    const done = () => {
      steeringRef.current = null;
      setSteering(null);
    };
    // Another conversation is open (the server still follows up there), or
    // the follow-up turn has started and owns the conversation now.
    if (s.sessionId !== activeId || (generation?.id && generation.id !== s.generationId))
      return done();
    if (generation?.id !== s.generationId || generation.status === "running") return;
    if (settledId !== s.generationId) return;
    if (!generation.steer) {
      // The POST can still reject the message after the reply finishes.
      if (s.pending) return;
      // The reply ended before the message was taken: send it next instead.
      done();
      setQueues((old) => restoreQueued(old, s.sessionId, s.item, false));
      return;
    }
    s.endedAt ||= Date.now();
    if (Date.now() - s.endedAt > 30000) {
      done();
      setError("插入的消息已记录，但新一轮回复没有开始，请重新发送。");
    }
  });
  useEffect(() => {
    const id = activeId;
    const next = nextQueued(queues, id);
    if (!next || dispatchingRef.current || submittingRef.current) return;
    if (steeringRef.current) return;
    if (generation?.status === "running" || sessionRef.current?.id !== id) return;
    if (replyStatePending()) return;
    dispatchingRef.current = true;
    setQueues((old) => removeQueued(old, id, next.id));
    void send({ ...next, fromQueue: true })
      .then((ok) => {
        if (!ok) setQueues((old) => restoreQueued(old, id, next));
      })
      .catch(() => setQueues((old) => restoreQueued(old, id, next)))
      .finally(() => {
        dispatchingRef.current = false;
      });
  });
  const removeQueuedMessage = useCallback(
    (itemId) => setQueues((old) => removeQueued(old, currentId.current, itemId)),
    [],
  );
  const resumeQueue = useCallback(() => {
    setError("");
    setQueues((old) => holdQueue(old, currentId.current, false));
  }, []);
  // "Send now" on a queued message. Like Codex, it interrupts the running
  // reply: what that reply already wrote stays in the conversation and the
  // assistant continues with this message. The rest of the queue keeps
  // waiting. Without a running reply the message is simply sent first.
  async function sendNow(itemId) {
    const id = currentId.current;
    const item = id ? queues[id]?.items.find((m) => m.id === itemId) : null;
    if (!item || replyStatePending() || steeringRef.current || dispatchingRef.current) return false;
    if (generation?.status !== "running" || !generation.id) {
      if (submittingRef.current) return false;
      dispatchingRef.current = true;
      setQueues((old) => removeQueued(old, id, item.id));
      try {
        const ok = await send({ ...item, fromQueue: true });
        if (!ok) setQueues((old) => restoreQueued(old, id, item));
        return ok;
      } catch {
        setQueues((old) => restoreQueued(old, id, item));
        return false;
      } finally {
        dispatchingRef.current = false;
      }
    }
    return steerMessage(id, item);
  }
  async function steerMessage(id, item) {
    const from = generation.id;
    const conversation = sessionRef.current;
    const request = { sessionId: id, generationId: from, item, pending: true };
    steeringRef.current = request;
    setSteering({ sessionId: id, item });
    setQueues((old) => removeQueued(old, id, item.id));
    setError("");
    try {
      const chosen = await modelForRequest({ executor, model, effort, connection }, conversation, composerModel);
      await write(
        `${sessionPath(id)}/generation/steer?generationId=${encodeURIComponent(from)}`,
        {
          content: item.text || "请阅读本轮附件并回答。",
          attachments: item.attachments || [],
          references: item.references || [],
          requireExactModel: true,
          ...chosen,
          ...queuedApproval(item, user?.id, conversation?.projectId || ""),
        },
      );
      request.pending = false;
      if (steeringRef.current === request) setSteering({ sessionId: id, item });
      return true;
    } catch (e) {
      if (steeringRef.current === request) {
        steeringRef.current = null;
        setSteering(null);
      }
      const turnEnded = e.status === 409 &&
        /^(当前没有进行中的回复|这一轮已经结束，请重新发送|生成已结束或不存在)$/.test(e.message);
      const held = e instanceof ComposerModelError || (!turnEnded && e.status >= 400 && e.status < 500);
      setQueues((old) => restoreQueued(old, id, item, held));
      if (!turnEnded && currentId.current === id) setError(e.message);
      return false;
    }
  }
  async function send({
    text,
    attachments = [],
    references = [],
    approvalMode = "confirm",
    approvalUserId,
    approvalProjectId,
    onSessionCreated,
    isDraftActive,
    messagesOverride = null,
    expectedSessionUpdatedAt,
    fromQueue = false,
  }) {
    if (!text.trim() && !attachments.length) return false;
    if (sessionLoading() || replyStatePending()) {
      setError("会话仍在加载，请稍候再发送。");
      return false;
    }
    if (historyPending()) {
      setError("正在补齐更早的对话，请稍候再发送。");
      return false;
    }
    if (!executor || missingServerCLI) return false;
    const currentProjectId = sessionRef.current?.projectId || "";
    const approval = fromQueue
      ? queuedApproval({ approvalMode, approvalUserId, approvalProjectId }, user?.id, currentProjectId)
      : { approvalMode, approvalUserId: user?.id };
    if (
      submittingRef.current ||
      generation?.status === "running" ||
      steeringRef.current?.sessionId === currentId.current
    ) {
      const modelError = composerModelError(composerModel);
      if (modelError) {
        setError(modelError);
        return false;
      }
      // Internal follow-ups (confirmed drafts) never queue or interrupt.
      if (messagesOverride || fromQueue || !currentId.current) {
        setError("当前回复仍在生成，请稍后再试。");
        return false;
      }
      const id = currentId.current;
      const item = queuedMessage({ text, attachments, references, ...approval, approvalProjectId: currentProjectId });
      if (steerOnSend && generation?.status === "running" && generation.id &&
          !submittingRef.current && !steeringRef.current && !dispatchingRef.current &&
          !stopRequestRef.current) {
        // Failed steering restores the message to the queue, so the composer
        // can clear without losing it. Further sends wait for this handoff.
        await steerMessage(id, item);
        return true;
      }
      setQueues((old) => enqueue(old, id, item));
      setError("");
      return true;
    }
    if (sandboxBusyRef.current) { setError("运行环境仍在保存，请稍后发送。"); return false; }
    if (executionMachines.machineSavingRef.current) { setError("执行机器仍在保存，请稍后发送。"); return false; }
    if (!executionLocked(sessionRef.current) && !executionMachines.machinesReady) {
      setError(executionMachines.machineError || "执行机器仍在加载，请稍后发送。");
      return false;
    }
    // Claim the send and its target before a credential check can yield.
    let s = sessionRef.current?.id === currentId.current ? sessionRef.current : null;
    const draft = s ? null : {
      projectId: projectRef.current, issueId: draftIssueId, isActive: isDraftActive, choice: null,
    };
    savingDraft.current = draft;
    const viewingTarget = () => s ? currentId.current === s.id : isDraftVisible(draft);
    generationRevision.current++;
    submittingRef.current = true;
    setSubmitting(true);
    setError("");
    const previousGeneration = generation?.id;
    let clientRequestId;
    setGeneration(null);
    try {
      // Recheck credentials before creating the session in case the user
      // configured a key elsewhere after this tab loaded.
      const account = users.find((u) => u.id === user?.id) ?? user;
      if (codeBuddy && user && !user.isGuest && !sponsoredModel && !account?.codeBuddyApiKeyConfigured) {
        const read = userRead.current;
        const rows = await api("/api/users").catch(() => null);
        if (rows && read === userRead.current) setUsers(rows);
        const fresh = rows?.find((u) => u.id === user.id) ?? account;
        if (!fresh?.codeBuddyApiKeyConfigured) {
          if (viewingTarget()) setError("请先在个人配置中配置自己的 CodeBuddy API Key");
          return false;
        }
        requestModelCatalogRefresh((revision) => revision + 1);
        if (!composerModel.activeModel) {
          if (viewingTarget()) setError("CodeBuddy 凭证已更新，正在刷新模型列表，请稍后重试。");
          return false;
        }
      }
      const chosen = await modelForRequest({ executor, model, effort, connection }, s, composerModel);
      if (!s) {
        const id = newId();
        s = await write(
          sessionPath(id),
          {
            id,
            projectId: draft.projectId,
            issueId: draft.issueId,
            knowledgeRefs: draftKnowledgeRefs,
            sandboxProfileId,
            executionTarget: {pool: executionMachines.defaultRunnerId ? "runner" : "cloud", runnerId: executionMachines.defaultRunnerId || ""},
            ...chosen,
            executor,
            title: text.trim().slice(0, 36) || "图片与文件",
            approvalUserId: approval.approvalUserId,
            messages: [],
          },
          "PUT",
        );
        onSessionCreated?.(s);
        if (draft.choice) saveOptions(`model.${s.id}`, draft.choice);
        if (isDraftVisible(draft)) {
          setSelection(draft.choice ?? { executor, ...chosen });
          currentId.current = s.id;
          setActiveId(s.id);
          changeURL(s.id);
        }
      }
      const content = text.trim() || "请阅读本轮附件并回答。";
      const pending = {
        role: "user",
        authorId: user?.id,
        authorName: user?.loginName,
        content,
        // Shown until the stored transcript (stamped by the server) arrives.
        createdAt: new Date().toISOString(),
        ...(attachments.length ? { attachments } : {}),
        ...(references.length ? { references } : {}),
      };
      const messages = [...(messagesOverride || s.messages || []), pending];
      if (viewingTarget()) {
        setSession({
          ...s,
          messages,
          participants:
            user &&
            !confirmationCaption(pending, messages.at(-2)) &&
            !s.participants?.some((p) => p.id === user.id)
              ? [...(s.participants || []), { id: user.id, name: user.loginName }]
              : s.participants,
        });
        setLive({ answer: "", thinking: "", tools: [] });
      }
      const executionTarget = executionLocked(s) ? s.executionTarget : {
        pool: executionMachines.defaultRunnerId ? "runner" : "cloud",
        runnerId: executionMachines.defaultRunnerId || "",
      };
      clientRequestId = newId();
      if (currentId.current === s.id) setGenerationKnown(null);
      const g = await write("/api/assistant/generations", {
        clientRequestId,
        requireExactModel: true,
        sessionId: s.id,
        ...(expectedSessionUpdatedAt ? { expectedSessionUpdatedAt } : {}),
        projectId: s.projectId || "",
        runId: s.runId || "",
        executor,
        ...chosen,
        ...approval,
        executionTarget,
        messages,
      });
      if (currentId.current === s.id) {
        setSession((old) => old?.id === s.id ? { ...old, executionTargetLocked: true,
          executionTarget: g.executionTarget || executionTarget,
          issueUnavailable: g.issueUnavailable ?? old.issueUnavailable } : old);
        setGeneration(g);
        setGenerationKnown(s.id);
      }
      void refreshSessions().catch(() => {});
      return true;
    } catch (e) {
      if (clientRequestId) {
        const mayHaveReachedServer = !e.status || e.status >= 500;
        const g = await api(`${sessionPath(s.id)}/generation`).catch(() => null);
        if (g && g.id !== previousGeneration && currentId.current === s.id) {
          setGeneration(g);
          setGenerationKnown(null);
        }
        // The generation itself can acknowledge the send even when loading
        // the transcript fails. The session keeps receipts for earlier turns.
        if (mayHaveReachedServer && g?.clientRequestId === clientRequestId) return true;
        try {
          const stored = await readSession(s.id);
          receiveSession(stored, g?.status === "running");
          if (g?.status === "running" && currentId.current === s.id) setGenerationKnown(s.id);
          if (mayHaveReachedServer && stored?.recentClientRequestIds?.includes(clientRequestId)) return true;
        } catch {}
      }
      if (viewingTarget()) setError(e.message);
      return false;
    } finally {
      if (savingDraft.current === draft) savingDraft.current = null;
      submittingRef.current = false;
      setSubmitting(false);
    }
  }
  async function stop() {
    if (!activeId || generation?.status !== "running" || generation.cancelRequested ||
      (stopRequestRef.current?.sessionId === activeId && stopRequestRef.current.generationId === generation.id)) return;
    const request = { sessionId: activeId, generationId: generation.id };
    stopRequestRef.current = request;
    setStopRequest(request);
    // Stopping means "wait for me": queued messages stay, but do not go out.
    setQueues((old) => holdQueue(old, activeId, true));
    try {
      await write(
        `${sessionPath(activeId)}/generation/cancel?generationId=${encodeURIComponent(generation?.id || "")}`,
        {},
      );
      if (currentId.current === request.sessionId) setError("");
    } catch (e) {
      if (stopRequestRef.current === request) stopRequestRef.current = null;
      setStopRequest((old) => old === request ? null : old);
      if (currentId.current === request.sessionId) setError(e.message);
    }
  }
  async function rename(id, title) {
    const saved = await write(`${sessionPath(id)}/title`, { title }, "PUT");
    // Requests started before this rename can still return an older title.
    renamedTitles.current = new Map(renamedTitles.current).set(id, saved);
    setSession((current) => current?.id === id ? withSessionTitle(current, saved) : current);
    setSessions((rows) => rows.map((row) => row.id === id ? withSessionTitle(row, saved) : row));
    return true;
  }
  async function archive(id, archived) {
    try {
      await write(`${sessionPath(id)}/archive`, { archived });
      if (id === currentId.current) newChat();
      await refreshSessions();
    } catch (e) {
      setError(e.message);
    }
  }
  async function remove(id) {
    try {
      await api(sessionPath(id), { method: "DELETE" });
      saveOptions(`model.${id}`, null);
      if (id === currentId.current) newChat();
      await refreshSessions();
    } catch (e) {
      setError(e.message);
    }
  }
  async function edit(index, content, fork = false) {
    if (historyPending()) {
      setError(historyPendingMessage);
      return null;
    }
    try {
      const stored = await write(
        `${sessionPath(activeId)}/${fork ? "fork" : "edit"}`,
        { messageIndex: index, content, updatedAt: session.updatedAt },
      );
      open(stored.id);
      setSession(stored);
      restoreConversationModel(stored);
      await refreshSessions();
      return stored;
    } catch (e) {
      setError(e.message);
      return null;
    }
  }
  // An edit to a shared branch can return its main conversation. Resolve
  // the generation from that session even before React renders it.
  async function regenerate(stored, approvalMode = "confirm") {
    try {
      generationRevision.current++;
      submittingRef.current = true;
      setSubmitting(true);
      open(stored.id);
      setSession(stored);
      const selection = restoreConversationModel(stored);
      const resolved = resolveComposerModel(selection, stored, false);
      const chosen = await modelForRequest(selection, stored, resolved);
      if (currentId.current === stored.id) setGenerationKnown(null);
      const g = await write("/api/assistant/generations", {
        sessionId: stored.id,
        requireExactModel: true,
        projectId: stored.projectId || "",
        runId: stored.runId || "",
        executor: selection.executor,
        ...chosen,
        messages: stored.messages,
        approvalMode: ["confirm", "assisted", "auto"].includes(approvalMode) ? approvalMode : "confirm",
        approvalUserId: user?.id,
      });
      if (currentId.current === stored.id) {
        setSession((old) => old?.id === stored.id ? {
          ...old, issueUnavailable: g.issueUnavailable ?? old.issueUnavailable,
        } : old);
        setGeneration(g);
        setGenerationKnown(stored.id);
      }
      await refreshSessions();
      return true;
    } catch (e) {
      if (currentId.current === stored.id) setError(e.message);
      return false;
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  }
  async function applyDraft(messageIndex, draftIndex, review = {}) {
    if (historyPending()) throw Error(historyPendingMessage);
    const id = activeId;
    const key = `${id}:${messageIndex}:${draftIndex}`;
    if (applyingRef.current.has(key)) throw Error("这项操作正在执行，请稍候。");
    applyingRef.current.add(key);
    let executed = false;
    try {
      // The first read may already include another client's turn. We can
      // still record the operation, but must not resume that client's goal.
      const clicked = sessionRef.current;
      let stored = await readSession(id);
      let canContinue = sameDraftHistory(clicked, stored);
      let reply = JSON.parse(stored.messages[messageIndex].content);
      let draft = reply.drafts[draftIndex];
      if (draft.saved || draft.inherited || draft.decision === "rejected") return null;
      if (generation?.status === "running")
        throw Error("请等待回复结束后再确认操作。");
      // A pending card already accepted on another device belongs to that
      // device's execution. An explicitly retried, already accepted card is different.
      const acceptedElsewhere = draft.proposal && draft.decision === "accepted" &&
        parseReply(clicked?.messages?.[messageIndex] || {}).drafts?.[draftIndex]?.decision !== "accepted";
      if (draft.proposal && !draft.decision) {
        // Accept before running it: once the timeout has handed the work to
        // the assistant, the accept fails and the operation must not run.
        const before = stored;
        const proposal = { messageIndex, draftIndex, decision: "accepted" };
        try {
          stored = (await write(`${sessionPath(id)}/proposals`, proposal)).session;
        } catch (error) {
          void readSession(id)
            .then((latest) => currentId.current === id && setSession(latest))
            .catch(() => {});
          throw error;
        }
        canContinue &&= sameDraftHistory(before, stored, proposal);
        reply = JSON.parse(stored.messages[messageIndex].content);
        draft = reply.drafts[draftIndex];
        if (draft.saved || draft.inherited) {
          if (currentId.current === id) setSession(stored);
          return null;
        }
      }
      if (acceptedElsewhere || (draft.proposal && draft.decision !== "accepted")) {
        if (currentId.current === id) setSession(stored);
        throw Error("这条建议已经处理过，不能执行。");
      }
      try {
        Object.assign(draft, reviewedOperation(draft, review));
      } catch (error) {
        if (error.draftChanged && currentId.current === id) setSession(stored);
        throw error;
      }
      // The session header lets a confirmed LOOP continue in this
      // conversation's workspace.
      const result = await api("/mcp", {
        method: "POST",
        headers: { "x-agentflow-chat-session": id },
        body: JSON.stringify({
          jsonrpc: "2.0",
          id: Date.now(),
          method: "tools/call",
          params: {
            name: draft.tool,
            arguments: {
              ...(draft.path ? { path: draft.path } : {}),
              ...(draft.query ? { query: draft.query } : {}),
              ...(draft.body ? { body: draft.body } : {}),
            },
          },
        }),
      });
      if (result.error || result.result?.isError || !result.result)
        throw Error(
          operationError(
            result.error?.message ||
              result.result?.content?.[0]?.text ||
              "操作失败",
          ),
        );
      executed = true;
      draft.saved = true;
      draft.savedResult = result.result.structuredContent?.data || null;
      if (PROJECT_LIST_TOOLS.has(draft.tool)) {
        // A project created or removed here must show up in both project
        // pickers right away, not after a hard refresh of the page.
        void api("/api/projects")
          .then((rows) => Array.isArray(rows) && setProjects(rows))
          .catch(() => {});
        window.parent !== window &&
          window.parent.postMessage(
            { type: "agentflow-projects-changed" },
            location.origin,
          );
      }
      const original = stored.messages[messageIndex];
      const saveReceipt = async (session) => {
        const messages = session.messages.slice();
        messages[messageIndex] = { ...messages[messageIndex], content: JSON.stringify(reply) };
        const receipt = {
          ...session, messages, title: undefined, titleEdited: undefined, titleGenerated: undefined,
        };
        const saved = await write(sessionPath(id), receipt, "PUT");
        // PUT returns a fresh read, possibly including another write.
        canContinue &&= sameDraftHistory(receipt, saved);
        return saved;
      };
      let saved;
      try {
        saved = await saveReceipt(stored);
      } catch (error) {
        if (error.status !== 409 || error.code !== "session_version_conflict") throw error;
        // The tool already ran. Retry only the receipt, once, and only if
        // the original assistant message is still in the same place.
        const latest = await readSession(id);
        const message = latest.messages?.[messageIndex];
        if (message?.role !== "assistant" || message.content !== original.content ||
            message.createdAt !== original.createdAt || message.generationId !== original.generationId ||
            latest.historyRevision !== stored.historyRevision)
          throw error;
        canContinue &&= sameDraftHistory(stored, latest);
        saved = await saveReceipt(latest);
      }
      if (currentId.current === id) {
        sessionRef.current = saved;
        setSession(saved);
        if (!canContinue || !saved.updatedAt) return draft;
        // Confirmation resumes the original goal, while subsequent writes still
        // require their own confirmation. A failed receipt must never be replayed.
        await send({
          text: `已确认并执行 ${draft.tool}。请核对这条草稿的保存回执，继续完成原始请求；不要重复刚才的写入，下一项需要确认时提交草稿，全部完成时总结实际结果。`,
          messagesOverride: saved.messages,
          expectedSessionUpdatedAt: saved.updatedAt,
          approvalMode: "confirm",
        });
      }
      return draft;
    } catch (e) {
      setError(
        (executed
          ? "操作已执行，但回执保存失败，请先核对结果，不要重复执行。"
          : "") + e.message,
      );
      throw Object.assign(e, { executed });
    } finally {
      applyingRef.current.delete(key);
    }
  }
  // Answers an assistant proposal card. Declining work the assistant had not
  // started continues with the turn the server returns.
  async function decideProposal(messageIndex, draftIndex, decision, approvalMode = "confirm") {
    if (historyPending()) throw Error(historyPendingMessage);
    const id = activeId;
    if (generation?.status === "running")
      throw Error("请等待回复结束后再处理建议。");
    const key = `${id}:${messageIndex}:${draftIndex}`;
    if (applyingRef.current.has(key)) throw Error("这条建议正在处理，请稍候。");
    applyingRef.current.add(key);
    try {
      const result = await write(`${sessionPath(id)}/proposals`, {
        messageIndex,
        draftIndex,
        decision,
      });
      if (currentId.current !== id) return;
      setSession(result.session);
      if (result.followUp)
        await send({
          text: result.followUp.text,
          messagesOverride: result.session.messages,
          expectedSessionUpdatedAt: result.session.updatedAt,
          approvalMode,
        });
    } catch (e) {
      setError(e.message);
      throw e;
    } finally {
      applyingRef.current.delete(key);
    }
  }
  async function linkIssue(issueId) {
    if (submittingRef.current || generation?.status === "running") {
      setError("请等待回复结束或停止生成，再关联需求。");
      return false;
    }
    const s = sessionRef.current;
    if (currentId.current && s?.id !== currentId.current) {
      setError("会话仍在加载，请稍后关联需求。");
      return false;
    }
    setError("");
    if (!s) {
      setDraftIssueId(issueId);
      const url = new URL(location.href);
      if (issueId) url.searchParams.set("issueId", issueId);
      else url.searchParams.delete("issueId");
      history.replaceState({}, "", url);
      return true;
    }
    try {
      const saved = await write(
        `${sessionPath(s.id)}/issue`,
        { issueId, updatedAt: s.updatedAt },
        "PUT",
      );
      if (currentId.current === s.id) {
        sessionRef.current = saved;
        setSession(saved);
      }
      await refreshSessions();
      return true;
    } catch (e) {
      setError(e.message);
      return false;
    }
  }
  async function bindExecutionMachine(runnerId) {
    if (submittingRef.current || executionLocked(sessionRef.current)) throw new Error("会话执行机器已固定，请新建对话。");
    if (currentId.current && !sessionRef.current) throw new Error("会话仍在加载，请稍后选择。");
    return {runnerId};
  }
  async function selectSandbox(id) {
    const current = sessionRef.current;
    if (submittingRef.current || sandboxBusyRef.current || generation?.status === "running") return false;
    if (current?.runId) {
      setError("任务会话使用任务的运行环境，不能切换。"); return false;
    }
    if (!currentId.current) { setSandboxProfileId(id); return true; }
    if (!current || current.id !== currentId.current) return false;
    sandboxBusyRef.current = true;
    setSandboxBusy(true);
    setError("");
    try {
      const saved = await write(`${sessionPath(current.id)}/sandbox`, { sandboxProfileId: id }, "PUT");
      if (currentId.current === current.id) { sessionRef.current = saved; setSession(saved); }
      return true;
    } catch (e) { setError(e.message); return false; }
    finally { sandboxBusyRef.current = false; setSandboxBusy(false); }
  }
  const workspaceRunId = session?.workspaceRunId || session?.runId;
  useEffect(() => {
    if (!workspaceRunId) return;
    let current = true;
    void api(`/api/runs/${encodeURIComponent(workspaceRunId)}`).then((run) => {
      if (!current) return;
      setLoadedWorkspace({
        id: workspaceRunId,
        workflow: run.workflowSnapshot,
        execution: run.executionContext || {},
      });
    }).catch(() => {
      if (current) setLoadedWorkspace({ id: workspaceRunId, error: "无法加载工作区执行机器" });
    });
    return () => { current = false; };
  }, [workspaceRunId]);
  const workspace = loadedWorkspace?.id === workspaceRunId ? loadedWorkspace : null;
  const sandboxSnapshot = workspace?.workflow?.sandboxSnapshot?.profile;
  const workspaceSandboxId = sandboxSnapshot?.id || workspace?.workflow?.sandboxProfileId;
  const workspaceSandbox = workspaceSandboxId && (
    sandboxSnapshot
      ? { ...sandboxSnapshot, id: workspaceSandboxId }
      : sandboxes.find((row) => row.id === workspaceSandboxId) || { id: workspaceSandboxId }
  );
  async function refresh() {
    await executionMachines.refreshMachines();
    const sandboxRows = await api("/api/sandboxes").catch(() => null);
    if (Array.isArray(sandboxRows)) setSandboxes(sandboxRows);
    const projectRows = await api("/api/projects").catch(() => null);
    if (Array.isArray(projectRows)) setProjects(projectRows);
    if (activeId) {
      const stored = await readSession(activeId);
      if (currentId.current === activeId) setSession(stored);
    }
    await refreshSessions();
  }
  const adoptCLIInstall = useCallback((message, engine) => {
    const usesEngine = (stored) => stored &&
      knownExecutor(stored.executor || engineOfModel(stored.model)) === engine;
    const sameEngine = usesEngine(sessionRef.current);
    setCatalogEngines((current) => current.map((item) =>
      item.id === engine && item.serverMissing ? { ...item, serverMissing: false } : item,
    ));
    refreshCredentials();
    setError((current) =>
      !current || isCLIInstallNotice(current) || cliFailureSettles(current, engine, sameEngine)
        ? message : current,
    );
    setGeneration((current) =>
      current?.status !== "running" &&
      (cliFailureSettles(current?.error, engine, sameEngine) ||
        cliFailureSettles(current?.failure?.message, engine, sameEngine))
        ? { ...current, error: message, failure: null }
        : current,
    );
    setSession((current) => {
      if (!current?.messages?.length) return current;
      const matches = usesEngine(current);
      const messages = current.messages.map((item) =>
        cliFailureSettles(item.unfinished, engine, matches) ||
        cliFailureSettles(item.failure?.message, engine, matches)
          ? { ...item, unfinished: message, failure: null }
          : item,
      );
      return messages.some((item, index) => item !== current.messages[index])
        ? { ...current, messages } : current;
    });
  }, [refreshCredentials]);
  const visibleProjects = useMemo(() => projects.map((project) => {
    const name = displayProjectName(project.id, project.name);
    return name === project.name ? project : { ...project, name };
  }), [projects]);
  return {
    user,
    loadActivity,
    defaultApproval: accountDefaults?.approval,
    refreshCredentials,
    users,
    issueId: session?.issueId || (!activeId ? draftIssueId : ""),
    linkIssue,
    projects: visibleProjects,
    sandboxes,
    sandboxProfileId: activeId ? session?.sandboxProfileId || "" : sandboxProfileId,
    sandboxLocked: !!session?.runId,
    sandboxBusy,
    workspaceSandbox: workspaceSandbox || null,
    workspaceExecution: workspace?.execution || null,
    workspaceExecutionError: workspace?.error || "",
    ...executionMachines,
    selectSandbox,
    knowledgeRefs:activeId ? session?.knowledgeRefs || [] : draftKnowledgeRefs,
    async saveKnowledgeRefs(refs){
      const id=activeId;
      if((id||"")!==(currentId.current||"") || projectId!==projectRef.current)throw new Error(uiText("会话已切换，请重新选择知识库", "Conversation changed; please re-select knowledge bases"));
      if (!id){setDraftKnowledgeRefs(refs);return}
      const saved=await write(sessionPath(id)+"/knowledge",{knowledgeRefs:refs},"PUT");
      if(currentId.current===id){sessionRef.current=saved;setSession(saved)}
    },
    models: executorModels,
    modelCredentialSource,
    canEnterCustomModel,
    executor,
    executors: user ? availableExecutors : [],
    missingServerCLI,
    setExecutor: chooseExecutor,
    sessions,
    session,
    activeId,
    revealId,
    projectId,
    model: activeModel,
    connections,
    connection,
    modelDetails: activeModelEntry,
    effort: activeEffort,
    setEffort: chooseEffort,
    sponsored,
    sponsoredModel,
    sponsoredModels,
    generation,
    live,
    error,
    ready,
    replyStatePending: replyStatePending(),
    submitting,
    busy: submitting || generation?.status === "running",
    stopping: generation?.status === "running" && (generation.cancelRequested ||
      (stopRequest?.sessionId === activeId && stopRequest.generationId === generation.id)),
    queue: (activeId && queues[activeId]?.items) || [],
    queueHeld: !!(activeId && queues[activeId]?.held),
    removeQueued: removeQueuedMessage,
    resumeQueue,
    sendNow,
    steering: (steering?.sessionId === activeId && steering.item) || null,
    readOnly: !!session?.readOnly,
    setError,
    adoptCLIInstall,
    setModel: chooseModel,
    setSession,
    open,
    newChat,
    selectProject,
    startProjectDraft,
    send,
    stop,
    rename,
    archive,
    remove,
    edit,
    regenerate,
    applyDraft,
    decideProposal,
    refresh,
    refreshSessions,
  };
}
