import React, {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import "../../web/app/git-ssh.js";
import HarnessIcon from "./HarnessIcon";
import SlidingTabs from "./SlidingTabs";
import { api, canChatInProject, canManageProjectRepos, write } from "./api";
import { usePanelPresence } from "./usePanelPresence";
import { EXECUTORS, personalEngineConfigured } from "./engines.js";
import { openCredentialSettings } from "./credentials";
import { t } from "./i18n.js";
import "./quick-access-wizard.css";

const DEFAULT_SOP_ID = "generic-backend-delivery";
const CREDENTIALS_REQUIRED = "请先添加一个 Git 凭据或执行器。";

// Display names for the models users without their own key may use.
export function sharedModelNames(models, fallback = "") {
  const list = Array.isArray(models) && models.length ? models : fallback ? [fallback] : [];
  return list
    .map((id) => (id === "deepseek-v4.1-flash" ? "Deepseek-V4.1-Flash" : id))
    .join("、");
}

const STEPS = [
  {
    id: "auth",
    title: "凭据与授权", titleEn: "Credentials and authorization",
    desc: "仓库访问与执行器", descEn: "Repository access and executors",
  },
  {
    id: "project",
    title: "项目与仓库", titleEn: "Project and repository",
    desc: "选择或新建项目，绑定 Git 仓库", descEn: "Select or create a project and link a Git repository",
  },
  {
    id: "workflow",
    title: "默认角色与 LOOP", titleEn: "Default roles and LOOP",
    desc: "使用平台默认角色与通用交付流程", descEn: "Use the platform's default roles and delivery workflow",
  },
  {
    id: "done",
    title: "完成", titleEn: "Finish",
    desc: "保存配置，直接开始使用", descEn: "Save the configuration and get started",
  },
];

const FALLBACK_ROLES = [
  {
    id: "loopforge-requirement",
    name: "需求定型",
    description: "澄清需求边界与验收标准",
    prompt: "根据需求输入与代码库现状，确认目标、范围、排除项与验收标准，产出结构化需求说明与执行计划。\n\n任务输入：{{input}}",
    artifactId: "requirement-report",
    artifactPath: "requirement-report.md",
  },
  {
    id: "loopforge-design",
    name: "方案设计",
    description: "产出技术方案与实现计划",
    prompt: "分析受影响模块与调用链，设计接口、数据模型与最小改动方案，明确风险与验证范围。\n\n任务输入：{{input}}",
    artifactId: "tech-design",
    artifactPath: "tech-design.md",
  },
  {
    id: "loopforge-implement",
    name: "代码实现",
    description: "在工作分支实现并自测",
    prompt: "按方案与计划完成代码实现，运行受影响模块的单元测试并记录变更报告。\n\n任务输入：{{input}}",
    artifactId: "change-report",
    artifactPath: "change-report.md",
  },
  {
    id: "loopforge-review",
    name: "独立评审",
    description: "审查改动质量与规范",
    prompt: "独立审查代码改动的正确性、回归风险、安全边界与测试证据，给出评审结论。\n\n任务输入：{{input}}",
    artifactId: "review-report",
    artifactPath: "review-report.md",
  },
  {
    id: "loopforge-test",
    name: "测试验证",
    description: "运行测试并给出验收结论",
    prompt: "按验收标准执行自动化或回归测试，核对每条验收项并输出测试报告。\n\n任务输入：{{input}}",
    artifactId: "test-report",
    artifactPath: "test-report.md",
  },
  {
    id: "loopforge-mr",
    name: "发起 MR",
    description: "推送分支并创建合并请求",
    prompt: "将工作分支推送到代码仓库，创建或更新 Pull Request 并整理变更摘要。\n\n任务输入：{{input}}",
    artifactId: "mr-body",
    artifactPath: "mr-body.md",
  },
  {
    id: "loopforge-summary",
    name: "交付汇总",
    description: "汇总产物与沉淀知识",
    prompt: "汇总本次交付的改动、验证结果与 MR 链接，提炼可复用的项目经验。\n\n任务输入：{{input}}",
    artifactId: "summary-report",
    artifactPath: "summary-report.md",
  },
];

const FALLBACK_NODES = [
  { id: "requirement", name: "需求定型", type: "agent", agentId: "loopforge-requirement", metricStage: "clarification" },
  { id: "design", name: "方案设计", type: "agent", agentId: "loopforge-design", metricStage: "development" },
  { id: "implement", name: "代码实现", type: "agent", agentId: "loopforge-implement", metricStage: "development" },
  { id: "review", name: "独立评审", type: "agent", agentId: "loopforge-review", metricStage: "testing" },
  { id: "test", name: "测试验证", type: "agent", agentId: "loopforge-test", metricStage: "testing" },
  { id: "mr", name: "发起 MR", type: "agent", agentId: "loopforge-mr", metricStage: "development" },
  { id: "summary", name: "交付汇总", type: "agent", agentId: "loopforge-summary", metricStage: "none" },
];

// Localize only the built-in fallbacks; workflow and role names from the server
// may have been customized and must remain unchanged.
const FALLBACK_NAMES_EN = ["Requirements", "Design", "Implementation", "Independent review", "Testing", "Create MR", "Delivery summary"];
const FALLBACK_DESCRIPTIONS_EN = ["Clarify scope and acceptance criteria", "Produce a technical design and implementation plan", "Implement and test on a working branch", "Review change quality and standards", "Run tests and report acceptance", "Push the branch and create a merge request", "Summarize artifacts and capture knowledge"];
function fallbackLabel(item, list, english, field = "name") {
  const index = list.indexOf(item);
  return index < 0 ? item[field] : t(item[field], english[index]);
}

const BRANCH_OPTIONS = [
  { value: "main", label: "main", hint: "GitHub 默认主分支" },
  { value: "master", label: "master", hint: "传统主分支" },
  { value: "preview", label: "preview", hint: "预发验证分支" },
  { value: "develop", label: "develop", hint: "开发集成分支" },
];

let closeActiveSelect = null;

/**
 * HarnessSelect: adapted from Harness UI's AppSelect.vue.
 * Supports searchable filtering, custom typed value, keyboard navigation,
 * animated chevron rotation, and a portal dropdown with presence transition.
 */
export function HarnessSelect({
  value,
  options = [],
  onChange,
  placeholder = t("请选择", "Select an option"),
  ariaLabel,
  searchable = false,
  searchPlaceholder = t("搜索选项…", "Search options…"),
  allowCustom = false,
  disabled = false,
}) {
  const selectId = `qa-select-${useId().replaceAll(":", "")}`;
  const listboxId = `${selectId}-listbox`;
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const [position, setPosition] = useState({
    top: 0,
    left: 0,
    width: 240,
    maxHeight: 280,
    placement: "bottom",
  });
  const presence = usePanelPresence(open, 160);
  const triggerRef = useRef(null);
  const panelRef = useRef(null);
  const searchRef = useRef(null);

  const matched = useMemo(
    () => options.find((opt) => opt.value === value),
    [options, value],
  );
  const selectedLabel = matched
    ? matched.label
    : allowCustom && value
      ? value
      : placeholder;
  const isPlaceholder = !matched && !(allowCustom && value);

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase();
    const filtered =
      !q || !searchable
        ? options
        : options.filter(
            (opt) =>
              opt.label.toLowerCase().includes(q) ||
              opt.value.toLowerCase().includes(q) ||
              (opt.hint || "").toLowerCase().includes(q),
          );
    const trimmed = query.trim();
    const canCustom =
      allowCustom &&
      searchable &&
      trimmed &&
      !options.some((opt) => opt.value === trimmed);
    const customRow = canCustom
      ? [
          {
            value: trimmed,
            label: t(`使用 "${trimmed}"`, `Use "${trimmed}"`),
            hint: t("自定义", "Custom"),
            custom: true,
          },
        ]
      : [];
    return [...customRow, ...filtered];
  }, [options, query, searchable, allowCustom]);

  const close = useCallback(() => {
    setOpen(false);
    setQuery("");
  }, []);

  const place = useCallback(() => {
    const trig = triggerRef.current;
    if (!trig) return;
    const rect = trig.getBoundingClientRect();
    const margin = 8;
    const gap = 6;
    const maxPanelHeight = 280;
    const panelHeight = Math.min(
      panelRef.current?.offsetHeight || maxPanelHeight,
      maxPanelHeight,
    );
    const below = window.innerHeight - rect.bottom - gap - margin;
    const above = rect.top - gap - margin;
    const flipUp = below < panelHeight && above > below;
    const maxHeight = Math.max(
      120,
      Math.min(maxPanelHeight, flipUp ? above : below),
    );
    const visibleHeight = Math.min(panelHeight, maxHeight);
    const top = flipUp
      ? Math.max(margin, rect.top - gap - visibleHeight)
      : Math.min(rect.bottom + gap, window.innerHeight - margin - visibleHeight);
    const width = Math.max(180, rect.width);
    const left = Math.max(
      margin,
      Math.min(rect.left, window.innerWidth - width - margin),
    );
    setPosition({
      top: Math.round(top),
      left: Math.round(left),
      width: Math.round(width),
      maxHeight: Math.round(maxHeight),
      placement: flipUp ? "top" : "bottom",
    });
  }, []);

  useLayoutEffect(() => {
    if (presence.mounted) place();
  }, [presence.mounted, rows.length, place]);

  useEffect(() => {
    if (!open) return undefined;
    if (closeActiveSelect && closeActiveSelect !== close) closeActiveSelect();
    closeActiveSelect = close;
    const idx = Math.max(
      0,
      options.findIndex((opt) => opt.value === value),
    );
    setActiveIndex(idx);
    const frame = requestAnimationFrame(() => {
      if (searchable) searchRef.current?.focus({ preventScroll: true });
    });
    return () => {
      cancelAnimationFrame(frame);
      if (closeActiveSelect === close) closeActiveSelect = null;
    };
  }, [open, close, options, searchable, value]);

  useEffect(() => {
    if (!presence.mounted) return undefined;
    const onOutside = (event) => {
      if (
        triggerRef.current?.contains(event.target) ||
        panelRef.current?.contains(event.target)
      )
        return;
      close();
    };
    window.addEventListener("resize", place);
    window.addEventListener("scroll", place, true);
    document.addEventListener("pointerdown", onOutside, true);
    return () => {
      window.removeEventListener("resize", place);
      window.removeEventListener("scroll", place, true);
      document.removeEventListener("pointerdown", onOutside, true);
    };
  }, [presence.mounted, place, close]);

  function choose(nextValue) {
    if (disabled) return;
    onChange?.(nextValue);
    close();
    triggerRef.current?.focus({ preventScroll: true });
  }

  function onKeyDown(event) {
    if (disabled || event.isComposing) return;
    if (!open) {
      if (["ArrowDown", "ArrowUp", "Enter", " "].includes(event.key)) {
        event.preventDefault();
        setOpen(true);
      }
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close();
      triggerRef.current?.focus({ preventScroll: true });
      return;
    }
    if (event.key === "Tab") {
      close();
      return;
    }
    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (rows.length) setActiveIndex((i) => (i + 1) % rows.length);
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      if (rows.length)
        setActiveIndex((i) => (i - 1 + rows.length) % rows.length);
      return;
    }
    if (event.key === "Enter" || (event.key === " " && !searchable)) {
      event.preventDefault();
      const target = rows[activeIndex];
      if (target) choose(target.value);
    }
  }

  return (
    <div className="qa-select-root">
      <button
        ref={triggerRef}
        type="button"
        className={`qa-select-trigger ${open ? "is-open" : ""}`}
        disabled={disabled}
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listboxId : undefined}
        aria-label={ariaLabel}
        onClick={() => !disabled && setOpen((v) => !v)}
        onKeyDown={onKeyDown}
      >
        <span
          className={`qa-select-value ${isPlaceholder ? "is-placeholder" : ""}`}
        >
          {selectedLabel}
        </span>
        {matched?.hint ? (
          <span className="qa-select-trigger-hint">{matched.hint}</span>
        ) : null}
        <HarnessIcon
          name="chevron-down"
          size={14}
          interactive={false}
          className={`qa-select-chevron ${open ? "is-open" : ""}`}
        />
      </button>

      {presence.mounted
        ? createPortal(
            <div
              ref={panelRef}
              className="qa-select-panel"
              data-phase={presence.phase}
              data-placement={position.placement}
              style={{
                top: position.top,
                left: position.left,
                width: position.width,
                maxHeight: position.maxHeight,
              }}
              onKeyDown={onKeyDown}
            >
              {searchable ? (
                <label className="qa-select-search">
                  <HarnessIcon name="search" size={14} interactive={false} />
                  <input
                    ref={searchRef}
                    type="search"
                    value={query}
                    placeholder={searchPlaceholder}
                    aria-label={searchPlaceholder}
                    onChange={(event) => {
                      setQuery(event.target.value);
                      setActiveIndex(0);
                    }}
                  />
                </label>
              ) : null}
              <div
                id={listboxId}
                role="listbox"
                aria-label={ariaLabel}
                className="qa-select-options"
              >
                {rows.length ? (
                  rows.map((row, index) => {
                    const selected = row.value === value;
                    const active = index === activeIndex;
                    return (
                      <button
                        key={(row.custom ? "custom:" : "opt:") + row.value}
                        type="button"
                        role="option"
                        aria-selected={selected}
                        className={[
                          "qa-select-option",
                          selected && "is-selected",
                          active && "is-active",
                        ]
                          .filter(Boolean)
                          .join(" ")}
                        onMouseEnter={() => setActiveIndex(index)}
                        onClick={() => choose(row.value)}
                      >
                        <span className="qa-select-option-label">
                          {row.label}
                        </span>
                        {row.hint ? (
                          <span className="qa-select-option-hint">
                            {row.hint}
                          </span>
                        ) : null}
                        {selected ? (
                          <HarnessIcon
                            name="check"
                            size={14}
                            interactive={false}
                            className="qa-select-option-check"
                          />
                        ) : null}
                      </button>
                    );
                  })
                ) : (
                  <p className="qa-select-empty">{t("没有匹配的选项", "No matching options")}</p>
                )}
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

/**
 * HarnessSwitch: adapted from Harness UI's AppSwitch.vue.
 */
export function HarnessSwitch({ checked, onChange, disabled = false, label }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      className={`qa-switch ${checked ? "is-on" : ""}`}
      onClick={() => !disabled && onChange?.(!checked)}
    >
      <span className="qa-switch-thumb" aria-hidden="true" />
    </button>
  );
}

/** Pill whose dot pops once each time `ok` flips; alternating keyframe names restart it. */
function StatusPill({ ok, okLabel = t("已就绪", "Ready"), needLabel = t("待配置", "Not configured") }) {
  const previous = useRef(ok);
  const [pops, setPops] = useState(0);
  useEffect(() => {
    if (previous.current === ok) return;
    previous.current = ok;
    setPops((n) => n + 1);
  }, [ok]);
  return (
    <span
      className={`qa-status-pill ${ok ? "is-ok" : "is-need"}`}
      data-pop={pops ? (pops % 2 ? "a" : "b") : undefined}
    >
      {ok ? okLabel : needLabel}
    </span>
  );
}

function VerifyMessage({ result, okText }) {
  const text = result.valid
    ? okText
    : result.error || t(`缺少权限：${(result.missing || []).join("、")}`, `Missing permissions: ${(result.missing || []).join(", ")}`);
  return (
    <p
      key={text}
      className={`qa-verify-msg qa-msg-in ${result.valid ? "is-ok" : "is-err"}`}
    >
      <HarnessIcon
        name={result.valid ? "check" : "info"}
        size={13}
        interactive={false}
      />
      <span>{text}</span>
    </p>
  );
}

/** Both labels share one grid cell so the button keeps its widest width while busy. */
function BusyLabel({ busy, busyLabel, children }) {
  return (
    <span className="qa-btn-label">
      <span className="qa-btn-label-cell" aria-hidden={busy || undefined}>
        {children}
      </span>
      <span className="qa-btn-label-cell" aria-hidden={!busy || undefined}>
        <HarnessIcon
          name="arc-spinner"
          size={14}
          motion={busy ? "busy" : "idle"}
          interactive={false}
        />
        {busyLabel}
      </span>
    </span>
  );
}

function parseGitHubRepo(raw) {
  let value = String(raw || "")
    .trim()
    .replace(/^['"]+|['"]+$/g, "")
    .replace(/^git\s+clone\s+/i, "")
    .replace(/^github:/i, "https://github.com/")
    .replace(/^(?:git@github\.com:|ssh:\/\/git@github\.com(?::22)?\/)/i, "https://github.com/");
  if (/^github\.com\//i.test(value)) value = `https://${value}`;
  let url;
  try {
    url = new URL(value);
  } catch {
    return null;
  }
  if (
    url.hostname !== "github.com" ||
    url.username ||
    url.password ||
    !["http:", "https:"].includes(url.protocol)
  )
    return null;
  const [owner = "", rawName = ""] = url.pathname.split("/").filter(Boolean);
  const name = rawName.replace(/\.git$/i, "");
  const valid = (seg) =>
    /^[A-Za-z0-9_.-]+$/.test(seg) && seg !== "." && seg !== "..";
  if (!valid(owner) || !valid(name)) return null;
  return {
    project: `github:${owner}/${name}`,
    provider: "github",
    name,
    webUrl: `https://github.com/${owner}/${name}`,
    cloneUrl: `https://github.com/${owner}/${name}.git`,
  };
}

// An ordinary managed link keeps its provider identity. Clone commands can
// explicitly choose plaintext transport.
export function parseGongfengRepo(raw, host = "") {
  if (globalThis.LoopForgeExplicitHTTPClone(raw)) {
    return globalThis.LoopForgeGitHTTPRepository(raw);
  }
  return globalThis.LoopForgeGitSSH(raw) ||
    globalThis.LoopForgeGongfengRepository(raw, host) ||
    parseGitHubRepo(raw) ||
    globalThis.LoopForgeGitHTTPRepository(raw);
}

function parseSavedRepo(repo, host) {
  return parseGongfengRepo(repo?.provider === "http" ? globalThis.LoopForgeGitRepositoryReference(repo) : repo?.cloneUrl, host);
}

function slugifyProjectId(value) {
  return String(value || "")
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9-_]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 48);
}

function deriveProjectKey(value) {
  const clean = String(value || "")
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, "")
    .slice(0, 8);
  return clean || "PROJ";
}

async function provisionFallbackProjectSOP(projectId, workflowId, owner) {
  const sandboxId = `local-${projectId}`.slice(0, 60);
  await write(
    "/api/sandboxes",
    {
      id: sandboxId,
      name: "本地开发沙箱",
      projectId,
      driver: "native",
      shared: false,
    },
    "PUT",
  );

  const agentIdMap = {};
  for (const role of FALLBACK_ROLES) {
    const agentId = `${role.id}-${projectId}`.slice(0, 60);
    agentIdMap[role.id] = agentId;
    await write(
      "/api/agents",
      {
        id: agentId,
        name: role.name,
        projectId,
        version: 1,
        description: role.description,
        prompt: role.prompt,
        artifactOutputs: [
          {
            name: role.artifactId,
            path: role.artifactPath,
            mediaType: "text/markdown",
            required: true,
          },
        ],
      },
      "PUT",
    );
  }

  const nodes = FALLBACK_NODES.map((node, index) => ({
    id: node.id,
    name: node.name,
    type: "agent",
    agentId: agentIdMap[node.agentId] || node.agentId,
    metricStage: node.metricStage || "development",
    maxAttempts: 1,
    maxReworks: 1,
    position: { x: 80 + index * 220, y: 200 },
    artifactOutputs: [
      {
        name: `${node.id}-report`,
        path: `${node.id}-report.md`,
        mediaType: "text/markdown",
        required: true,
      },
    ],
  }));

  const edges = nodes.slice(1).map((node, index) => ({
    id: `e-${nodes[index].id}-${node.id}`,
    source: nodes[index].id,
    target: node.id,
    when: "success",
  }));

  const draft = await write(
    "/api/workflows",
    {
      id: workflowId,
      name: "后端交付 LOOP",
      projectId,
      owner,
      status: "draft",
      version: 1,
      revision: 0,
      sopLane: "backend",
      sandboxProfileId: sandboxId,
      tags: ["快速接入", `generic-source:${DEFAULT_SOP_ID}`],
      description:
        "从需求定型、方案设计、代码实现、独立评审、测试验证到发起 MR 的标准交付流程。",
      nodes,
      edges,
    },
    "PUT",
  );
  return write(
    `/api/workflows/${encodeURIComponent(draft.id)}/publish`,
    {},
  ).catch(() => draft);
}

export default function QuickAccessWizard({
  open,
  user,
  projects = [],
  projectId = "",
  sponsoredModel = "",
  sponsoredModels = [],
  onClose,
  onCompleted,
  onCredentialsSaved,
  onOpenView,
}) {
  const [step, setStep] = useState(0);
  const [phase, setPhase] = useState("wizard");
  const [credentialUser, setCredentialUser] = useState(null);
  const storedUser = credentialUser?.id === user?.id ? credentialUser || user : user;
  const { id: userId, loginName, chineseName, isPlatformAdmin, platformRole, isGuest } = user || {};
  const [credentialsPending, setCredentialsPending] = useState(false);
  const [gitHttpHosts, setGitHttpHosts] = useState([]);
  const [gongfengHost, setGongfengHost] = useState("");
  const [sshCredentials, setSSHCredentials] = useState({ userId: null, keys: null, error: false });
  const [catalogProjects, setCatalogProjects] = useState(projects);
  const [repositories, setRepositories] = useState([]);
  const [workflows, setWorkflows] = useState([]);
  const [projectAgents, setProjectAgents] = useState([]);
  const [templateAgents, setTemplateAgents] = useState([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [gitToken, setGitToken] = useState("");
  const [verifyingGit, setVerifyingGit] = useState(false);
  const [gitVerify, setGitVerify] = useState(null);
  const [projectMode, setProjectMode] = useState("existing");
  const [selectedProjectId, setSelectedProjectId] = useState(projectId);
  const [newProjectName, setNewProjectName] = useState("");
  const [newProjectId, setNewProjectId] = useState("");
  const [newProjectKey, setNewProjectKey] = useState("");
  const [idTouched, setIdTouched] = useState(false);
  const [keyTouched, setKeyTouched] = useState(false);
  const [repoUrl, setRepoUrl] = useState("");
  const [repoBranch, setRepoBranch] = useState("main");
  const [bindRepoNow, setBindRepoNow] = useState(true);
  const [makeDefaultRepo, setMakeDefaultRepo] = useState(true);
  const [selectedWorkflowId, setSelectedWorkflowId] =
    useState(DEFAULT_SOP_ID);
  const [previewTab, setPreviewTab] = useState("stages");
  const [completedSummary, setCompletedSummary] = useState(null);
  const [direction, setDirection] = useState("forward");
  const [stepAnimated, setStepAnimated] = useState(false);
  const headingRef = useRef(null);
  const bodyRef = useRef(null);
  const presence = usePanelPresence(open, 300);
  const reopenedWhileClosing = presence.phase === "closing";

  const editableProjects = useMemo(
    () =>
      (catalogProjects || []).filter((project) =>
        canChatInProject(project, storedUser || user),
      ),
    [catalogProjects, storedUser, user],
  );

  const projectSelectOptions = useMemo(
    () =>
      editableProjects.map((project) => ({
        value: project.id,
        label: project.name,
        hint: project.key || project.id,
      })),
    [editableProjects],
  );

  const genericWorkflows = useMemo(() => {
    const rows = (workflows || []).filter((workflow) => workflow.generic);
    return rows.length
      ? rows
      : [
          {
            id: DEFAULT_SOP_ID,
            name: "通用后端交付 LOOP",
            description:
              "从需求定型、方案设计、代码实现、独立评审、测试验证到发起 MR 的标准交付链路。",
            generic: true,
            nodes: FALLBACK_NODES,
          },
        ];
  }, [workflows]);

  const currentProject = useMemo(
    () =>
      editableProjects.find((project) => project.id === selectedProjectId) ||
      editableProjects[0] ||
      null,
    [editableProjects, selectedProjectId],
  );

  // A member can work in a shared project (e.g. the welcome project) without
  // owning it; binding a repository there would only fail at the last step.
  const repoBindBlocked =
    projectMode === "existing" &&
    Boolean(currentProject) &&
    !canManageProjectRepos(currentProject, storedUser || user);

  const projectRepos = useMemo(
    () =>
      currentProject
        ? (repositories || []).filter(
            (repo) => repo.projectId === currentProject.id,
          )
        : [],
    [currentProject, repositories],
  );

  const defaultRepo = useMemo(() => {
    if (projectMode !== "existing" || !currentProject) return null;
    return (
      projectRepos.find(
        (repo) => repo.id === currentProject.defaultRepositoryId,
      ) ||
      projectRepos[0] ||
      null
    );
  }, [projectMode, currentProject, projectRepos]);

  const availableWorkflows = useMemo(() => {
    const projectIdTarget =
      projectMode === "existing" ? currentProject?.id : "";
    const ownedOrShared = (workflows || []).filter(
      (workflow) =>
        !workflow.generic &&
        ((projectIdTarget && workflow.projectId === projectIdTarget) ||
          workflow.shared),
    );
    const seen = new Set(ownedOrShared.map((item) => item.id));
    const merged = [...ownedOrShared];
    for (const generic of genericWorkflows) {
      if (!seen.has(generic.id)) merged.push(generic);
    }
    return merged;
  }, [workflows, genericWorkflows, projectMode, currentProject]);

  const sopSelectOptions = useMemo(
    () =>
      availableWorkflows.map((workflow) => {
        const stageCount = (workflow.nodes || FALLBACK_NODES).filter(
          (n) => n.type === "agent",
        ).length;
        const scopeLabel = workflow.generic
          ? t("平台默认模板", "Default platform template")
          : projectMode === "existing" &&
              workflow.projectId === currentProject?.id
            ? t("本项目已有 LOOP（直接复用）", "Existing project LOOP (reused)")
            : t("共享 LOOP", "Shared LOOP");
        return {
          value: workflow.id,
          label: workflow.name,
          hint: t(`${stageCount} 个阶段 · ${scopeLabel}`, `${stageCount} ${stageCount === 1 ? "stage" : "stages"} · ${scopeLabel}`),
        };
      }),
    [availableWorkflows, currentProject, projectMode],
  );

  const activeWorkflow = useMemo(
    () =>
      availableWorkflows.find(
        (workflow) => workflow.id === selectedWorkflowId,
      ) || availableWorkflows[0],
    [availableWorkflows, selectedWorkflowId],
  );

  const parsedRepo = useMemo(() => parseGongfengRepo(repoUrl, gongfengHost), [repoUrl, gongfengHost]);
  useEffect(() => {
    if (!open) return;
    let current = true;
    api("/api/auth/gongfeng").then(status => {
      if (current) setGongfengHost(status?.host || "");
    }).catch(() => {});
    return () => { current = false; };
  }, [open]);

  // Reopening during the exit transition reverses it onto the same content.
  useEffect(() => {
    if (!open || reopenedWhileClosing) return;
    setStep(0);
    setDirection("forward");
    setStepAnimated(false);
    setPhase("wizard");
    setError("");
    setGitToken("");
    setGitVerify(null);
    setCredentialUser(null);
    setCredentialsPending(false);
    setGitHttpHosts([]);
    setCompletedSummary(null);
    setBindRepoNow(true);
    setPreviewTab("stages");
    setIdTouched(false);
    setKeyTouched(false);
  }, [open]);

  useEffect(() => {
    if (!open) return undefined;
    let active = true;
    async function load() {
      setLoading(true);
      try {
        const [projectsRes, reposRes, workflowsRes, agentsRes] =
          await Promise.all([
            api("/api/projects").catch(() => projects),
            api("/api/repositories").catch(() => []),
            api("/api/workflows").catch(() => []),
            api("/api/agents").catch(() => []),
          ]);
        if (!active) return;
        const nextProjects = Array.isArray(projectsRes)
          ? projectsRes
          : projects;
        setCatalogProjects(nextProjects);
        setRepositories(Array.isArray(reposRes) ? reposRes : []);
        const nextWorkflows = Array.isArray(workflowsRes) ? workflowsRes : [];
        setWorkflows(nextWorkflows);
        setProjectAgents(Array.isArray(agentsRes) ? agentsRes : []);
        const actor = userId == null ? null : { id: userId, isPlatformAdmin, platformRole };
        const mine = nextProjects.filter((project) => canChatInProject(project, actor));
        const preferred =
          mine.find((project) => project.id === projectId) || mine[0] || null;
        if (preferred) {
          setProjectMode("existing");
          setSelectedProjectId(preferred.id);
          const ownedSop = nextWorkflows.find(
            (w) =>
              !w.generic &&
              w.projectId === preferred.id &&
              (w.id === preferred.workflowId || w.status === "published"),
          );
          if (ownedSop) setSelectedWorkflowId(ownedSop.id);
          else if (preferred.workflowId)
            setSelectedWorkflowId(preferred.workflowId);
        } else {
          setProjectMode("create");
          const login = loginName || "team";
          const suggestedName = `${chineseName || login} 的项目`;
          setNewProjectName(suggestedName);
          setNewProjectId(slugifyProjectId(`${login}-project`) || "my-project");
          setNewProjectKey(deriveProjectKey(login));
        }
      } finally {
        if (active) setLoading(false);
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [open, projectId, projects, userId, loginName, chineseName, isPlatformAdmin, platformRole]);

  useEffect(() => {
    if (!open || !userId || isGuest) return undefined;
    let active = true;
    let generation = 0;
    const refresh = () => {
      const version = ++generation;
      const current = () => active && version === generation;
      api("/api/users")
        .then(async rows => {
          const fresh = rows?.find(item => Number(item.id) === Number(userId));
          if (!current() || !fresh) return;
          setCredentialUser(fresh);
          const http = fresh.gitHttpCredentialsConfigured
            ? await api(`/api/users/${encodeURIComponent(userId)}/git-http-credentials`).catch(() => [])
            : [];
          const savedHosts = Array.isArray(http) ? http.map(item => item.host) : [];
          const authorized = savedHosts.some(host => host.startsWith("http://"))
            ? await api("/api/git-http-hosts").catch(() => [])
            : [];
          if (current()) {
            const authorizedHosts = new Set(Array.isArray(authorized) ? authorized.map(item => item.host) : []);
            setGitHttpHosts(savedHosts.filter(host => !host.startsWith("http://") || authorizedHosts.has(host)));
          }
        })
        .catch(() => {})
        .finally(() => { if (current()) setCredentialsPending(false); });
      api(`/api/users/${encodeURIComponent(userId)}/git-ssh-keys`)
        .then((keys) => {
          if (current()) setSSHCredentials({ userId, keys: Array.isArray(keys) ? keys : [], error: false });
        })
        .catch(() => {
          if (current()) setSSHCredentials({ userId, keys: [], error: true });
        });
    };
    const credentialsChanged = (event) => {
      if (event.source !== window.parent || event.origin !== location.origin) return;
      if (event.data?.type === "agentflow-chat-resume-quick-access") {
        headingRef.current?.focus({ preventScroll: true });
        refresh();
        return;
      }
      if (event.data?.type !== "agentflow-credentials-changed") return;
      setCredentialsPending(true);
      setError(previous => previous === CREDENTIALS_REQUIRED ? "" : previous);
      refresh();
    };
    refresh();
    window.addEventListener("focus", refresh);
    window.addEventListener("message", credentialsChanged);
    return () => {
      active = false;
      window.removeEventListener("focus", refresh);
      window.removeEventListener("message", credentialsChanged);
    };
  }, [open, userId, isGuest]);

  useEffect(() => {
    if (!open || !selectedWorkflowId) return undefined;
    // Only platform templates have template roles; a project LOOP would 404.
    const known = (workflows || []).find((w) => w.id === selectedWorkflowId);
    if (known && !known.generic) {
      setTemplateAgents([]);
      return undefined;
    }
    let active = true;
    api(`/api/workflows/${encodeURIComponent(selectedWorkflowId)}/agents`)
      .then((rows) => {
        if (active && Array.isArray(rows) && rows.length)
          setTemplateAgents(rows);
      })
      .catch(() => {
        if (active) setTemplateAgents([]);
      });
    return () => {
      active = false;
    };
  }, [open, selectedWorkflowId, workflows]);

  useEffect(() => {
    if (!open) return;
    if (bodyRef.current) bodyRef.current.scrollTop = 0;
    headingRef.current?.focus({ preventScroll: true });
  }, [open, step, phase]);

  useEffect(() => {
    if (!open) return undefined;
    const onKeyDown = (event) => {
      if (event.key === "Escape" && !saving && !verifyingGit && !closeActiveSelect) onClose?.();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, saving, verifyingGit, onClose]);

  useEffect(() => {
    if (projectMode !== "create" || !parsedRepo) return;
    if (!newProjectName.trim()) setNewProjectName(parsedRepo.name);
    if (!idTouched)
      setNewProjectId(slugifyProjectId(parsedRepo.name) || "my-project");
    if (!keyTouched) setNewProjectKey(deriveProjectKey(parsedRepo.name));
  }, [parsedRepo, projectMode, newProjectName, idTouched, keyTouched]);

  useEffect(() => {
    if (!open || projectMode !== "existing" || !currentProject) return;
    const ownedSop = (workflows || []).find(
      (w) =>
        !w.generic &&
        w.projectId === currentProject.id &&
        (w.id === currentProject.workflowId || w.status === "published"),
    );
    if (ownedSop) setSelectedWorkflowId(ownedSop.id);
    else if (currentProject.workflowId)
      setSelectedWorkflowId(currentProject.workflowId);
    else setSelectedWorkflowId(DEFAULT_SOP_ID);
  }, [open, projectMode, currentProject?.id]);

  // A new project starts from the platform template; the LOOP picked for the
  // previously selected project belongs to that project and is not offered.
  useEffect(() => {
    if (open && projectMode === "create") setSelectedWorkflowId(DEFAULT_SOP_ID);
  }, [open, projectMode]);

  const roles = useMemo(() => {
    if (activeWorkflow && !activeWorkflow.generic) {
      const boundIds = new Set(
        (activeWorkflow.nodes || []).map((n) => n.agentId).filter(Boolean),
      );
      const matched = (projectAgents || []).filter(
        (a) =>
          boundIds.has(a.id) ||
          a.projectId === (activeWorkflow.projectId || currentProject?.id),
      );
      if (matched.length) return matched;
    }
    return templateAgents.length ? templateAgents : FALLBACK_ROLES;
  }, [activeWorkflow, projectAgents, currentProject?.id, templateAgents]);

  if (!presence.mounted) return null;

  const closing = presence.phase === "closing";
  const activeStepIndex = phase === "success" ? STEPS.length - 1 : step;
  const activeStep = STEPS[activeStepIndex] || STEPS[0];
  const wizardStepCount = STEPS.length - 1;
  const gitHubReady = Boolean(storedUser?.gitHubCredentialConfigured);
  const gongfengReady = Boolean(storedUser?.gitTokenOAuth);
  const hasGit = gitHubReady || gongfengReady || Boolean(storedUser?.gitSshKeyConfigured) || gitHttpHosts.length > 0;
  const sshKeysLoaded = sshCredentials.userId === user?.id && sshCredentials.keys !== null;
  const hasSSHKey = (remote) => sshKeysLoaded && !sshCredentials.error && sshCredentials.keys.some(
    (key) => globalThis.LoopForgeGitSSHHost(key.host) === remote?.host,
  );
  const gitAccess = (repo) => {
    if (repo?.provider === "ssh") return { label: "Git SSH", ready: hasSSHKey(repo) };
    if (["http", "https"].includes(repo?.provider)) return { label: `Git ${repo.provider.toUpperCase()}`, ready: gitHttpHosts.includes(repo.host) };
    if (repo?.provider === "github") return { label: "GitHub", ready: gitHubReady };
    if (repo?.provider === "gongfeng") return { label: "工蜂", ready: gongfengReady };
    return { label: "Git", ready: hasGit };
  };
  const selectedRepo = (bindRepoNow && parsedRepo) || parseSavedRepo(defaultRepo, gongfengHost);
  const repoAccess = gitAccess(selectedRepo);
  const readyCLIs = EXECUTORS.filter(cli => personalEngineConfigured(storedUser, cli.id));
  const cliReady = readyCLIs.length > 0 || Boolean(sponsoredModel);
  const nodes =
    activeWorkflow?.nodes?.filter((node) => node.type === "agent") ||
    FALLBACK_NODES;

  function goToStep(next) {
    setDirection(next < step ? "back" : "forward");
    setStepAnimated(true);
    setStep(next);
  }

  async function verifyGit() {
    if (!userId || verifyingGit) return false;
    const secret = gitToken.trim();
    const userPath = `/api/users/${encodeURIComponent(userId)}`;
    setVerifyingGit(true);
    setGitVerify(null);
    setError("");
    try {
      const result = secret
        ? await write(`${userPath}/git-token/verify`, { token: secret })
        : await api(`${userPath}/git-token/verify`);
      if (result.valid && secret) {
        const endpoint = `${userPath}/git-http-credentials`;
        const credentials = await api(endpoint);
        const existing = credentials.find(credential => credential.host === "github.com");
        await write(endpoint, {
          ...(existing ? { id: existing.id } : {}),
          host: "github.com", platform: "github", name: "GitHub", username: "x-access-token", token: secret,
        }, "PUT");
        setCredentialUser({ ...storedUser, id: userId, gitHubCredentialConfigured: true, gitHttpCredentialsConfigured: true });
        setGitToken("");
        onCredentialsSaved?.();
        if (window.parent !== window) {
          window.parent.postMessage({ type: "agentflow-credentials-changed" }, location.origin);
        }
      }
      setGitVerify(result);
      return result.valid;
    } catch (failure) {
      setGitVerify({ valid: false, error: failure.message });
      return false;
    } finally {
      setVerifyingGit(false);
    }
  }

  async function nextStep() {
    if (saving || verifyingGit) return;
    setError("");
    if (activeStep.id === "auth") {
      if (gitToken.trim()) {
        if (!(await verifyGit())) {
          setError(t("GitHub 令牌未保存，请检查校验结果。", "GitHub token was not saved; check the verification result."));
          return;
        }
      } else if (!hasGit && !cliReady) {
        setError(CREDENTIALS_REQUIRED);
        return;
      }
      goToStep(1);
      return;
    }
    if (activeStep.id === "project") {
      if (projectMode === "create") {
        const id = slugifyProjectId(newProjectId || newProjectName);
        if (!id || !newProjectName.trim()) {
          setError(t("请填写项目名称和项目标识。", "Enter a project name and project ID."));
          return;
        }
        // Saving a project with an existing id replaces it (members, TAPD
        // settings), so "new project" must never land on an existing one.
        if (catalogProjects.some((item) => item.id === id)) {
          setError(
            t(`项目标识「${id}」已被现有项目使用。请换一个标识，或切换到「选择已有项目」。`, `Project ID “${id}” is already in use. Choose another ID or select an existing project.`),
          );
          return;
        }
      } else if (!currentProject) {
        setError(t("请选择一个项目，或切换到新建项目。", "Select a project or create a new one."));
        return;
      }
      if (bindRepoNow && repoUrl.trim() && repoBindBlocked) {
        setError(
          t(`你不是「${currentProject?.name || "该项目"}」的 Owner，不能为它绑定仓库。请新建自己的项目并绑定，或关闭「绑定仓库」继续体验。`, `You do not own “${currentProject?.name || "this project"}” and cannot link a repository to it. Create your own project or disable repository linking to continue.`),
        );
        return;
      }
      if (bindRepoNow && repoUrl.trim() && !parsedRepo) {
        setError(
          t("请输入 Git HTTP(S) 仓库链接或 Git SSH 克隆地址。", "Enter a Git HTTP(S) repository URL or Git SSH clone address."),
        );
        return;
      }
      goToStep(2);
      return;
    }
    if (activeStep.id === "workflow") {
      await finishSetup();
    }
  }

  async function finishSetup() {
    setSaving(true);
    setError("");
    try {
      let targetProject = currentProject;
      // Save the LOOP the page shows; a stale id hidden by the current
      // filter must never be bound to the project.
      const sopId = activeWorkflow?.id || DEFAULT_SOP_ID;
      if (projectMode === "create") {
        const id = slugifyProjectId(newProjectId || newProjectName);
        const key = deriveProjectKey(newProjectKey || id);
        if (catalogProjects.some((item) => item.id === id))
          throw new Error(
            t(`项目标识「${id}」已被现有项目使用，请换一个标识。`, `Project ID “${id}” is already in use; choose another ID.`),
          );
        targetProject = await write(
          "/api/projects",
          {
            id,
            key,
            name: newProjectName.trim(),
            description: "",
            color: "#536dfe",
            ownerId: Number(user?.id) || 0,
            workflowId: sopId,
            members: [],
          },
          "POST",
        );
      } else if (
        targetProject &&
        targetProject.workflowId !== sopId &&
        Number(targetProject.ownerId) === Number(user?.id)
      ) {
        targetProject = await write(
          "/api/projects",
          { ...targetProject, workflowId: sopId },
          "PUT",
        );
      }

      let boundRepo = defaultRepo;
      if (bindRepoNow && parsedRepo && targetProject?.id && !repoBindBlocked) {
        const existingRepo = (repositories || []).find(
          (repo) =>
            repo.projectId === targetProject.id &&
            (["ssh", "http", "https"].includes(parsedRepo.provider)
              ? repo.cloneUrl === parsedRepo.cloneUrl
              : repo.gongfengProjectId === parsedRepo.project ||
                repo.webUrl === parsedRepo.webUrl),
        );
        if (existingRepo) {
          boundRepo = await write(
            "/api/repositories",
            {
              ...existingRepo,
              provider: parsedRepo.provider,
              name: parsedRepo.name,
              gongfengProjectId: parsedRepo.project,
              webUrl: parsedRepo.webUrl || existingRepo.webUrl,
              cloneUrl: parsedRepo.cloneUrl,
              defaultBranch: repoBranch.trim() || "main",
              repoUrl: repoUrl.trim(),
            },
            "PUT",
          );
        } else {
          boundRepo = await write("/api/repositories", {
            projectId: targetProject.id,
            provider: parsedRepo.provider || "gongfeng",
            name: parsedRepo.name,
            gongfengProjectId: parsedRepo.project,
            webUrl: parsedRepo.webUrl,
            cloneUrl: parsedRepo.cloneUrl,
            defaultBranch: repoBranch.trim() || "main",
            repoUrl: repoUrl.trim(),
          });
        }
      }

      let provisionedWorkflow = activeWorkflow;
      if (targetProject?.id) {
        const selectedConcrete = (workflows || []).find(
          (item) => item.id === sopId && !item.generic,
        );
        const existingProjectSop =
          selectedConcrete ||
          (workflows || []).find(
            (item) =>
              !item.generic &&
              item.projectId === targetProject.id &&
              ((item.tags || []).includes(`generic-source:${sopId}`) ||
                item.id === `${sopId}-${targetProject.id}` ||
                item.name === (activeWorkflow?.name || "通用后端交付 LOOP")),
          );
        if (existingProjectSop) {
          provisionedWorkflow = existingProjectSop;
        } else {
          const hasStoredGeneric = (workflows || []).some(
            (item) => item.id === sopId && item.generic,
          );
          const cloneId = `${sopId}-${targetProject.id}`.slice(0, 60);
          const ownerName =
            user?.chineseName || user?.loginName || "平台";
          if (hasStoredGeneric) {
            try {
              const cloned = await write(
                `/api/workflows/${encodeURIComponent(sopId)}/clone`,
                {
                  id: cloneId,
                  name: (activeWorkflow?.name || "通用后端交付 LOOP").replace(
                    /^通用/,
                    "",
                  ),
                  owner: ownerName,
                  projectId: targetProject.id,
                },
              );
              provisionedWorkflow = await write(
                `/api/workflows/${encodeURIComponent(cloned.id)}/publish`,
                {},
              ).catch(() => cloned);
            } catch {
              provisionedWorkflow = await provisionFallbackProjectSOP(
                targetProject.id,
                cloneId,
                ownerName,
              );
            }
          } else {
            provisionedWorkflow = await provisionFallbackProjectSOP(
              targetProject.id,
              cloneId,
              ownerName,
            );
          }
        }

        if (
          Number(targetProject.ownerId) === Number(user?.id) &&
          (boundRepo?.id || provisionedWorkflow?.id)
        ) {
          const nextDefaultRepoId =
            boundRepo?.id &&
            (projectMode === "create" ||
              !targetProject.defaultRepositoryId ||
              makeDefaultRepo)
              ? boundRepo.id
              : targetProject.defaultRepositoryId || "";
          targetProject = await write(
            "/api/projects",
            {
              ...targetProject,
              workflowId:
                provisionedWorkflow?.id || targetProject.workflowId || sopId,
              defaultRepositoryId: nextDefaultRepoId,
            },
            "PUT",
          );
        }
      }

      if (window.parent !== window) {
        window.parent.postMessage(
          {
            type: "agentflow-quick-access-completed",
            projectId: targetProject?.id || "",
          },
          location.origin,
        );
      }

      setCompletedSummary({
        project: targetProject,
        repository: boundRepo,
        workflow: provisionedWorkflow || activeWorkflow,
        roles: roles.map(({ id, name }) => ({ id, name })),
        gitAccess: gitAccess(parseSavedRepo(boundRepo, gongfengHost)),
        cliNames: EXECUTORS.filter(cli => personalEngineConfigured(storedUser, cli.id)).map(cli => cli.label),
      });
      setPhase("success");
      await onCompleted?.(targetProject?.id || "");
    } catch (err) {
      setError(err.message || t("保存快速接入配置失败", "Failed to save quick setup configuration"));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div
      className="qa-backdrop"
      role="presentation"
      data-phase={presence.phase}
      inert={closing}
      aria-hidden={closing || undefined}
      onClick={(event) => {
        if (event.target === event.currentTarget && !saving && !verifyingGit && !closing)
          onClose?.();
      }}
    >
      <div
        className="qa-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="qa-wizard-title"
      >
        <aside className="qa-rail" aria-label={t("快速接入步骤", "Quick setup steps")}>
          <div className="qa-rail-head">
            <div className="qa-brand-mark">
              <HarnessIcon name="sparkles" size={20} />
            </div>
            <h2 id="qa-wizard-title">{t("快速接入", "Quick setup")}</h2>
            <p>{t("提供最低限度的鉴权与仓库，直接使用默认角色和 LOOP。", "Set up essential credentials and a repository to use the default roles and LOOP.")}</p>
          </div>
          <ol className="qa-steps">
            {STEPS.map((item, index) => {
              const done = index < activeStepIndex;
              const current = index === activeStepIndex;
              return (
                <li
                  key={item.id}
                  className={[
                    "qa-step",
                    done && "is-done",
                    current && "is-active",
                  ]
                    .filter(Boolean)
                    .join(" ")}
                  aria-current={current ? "step" : undefined}
                >
                  <div className="qa-step-mark">
                    <span
                      className="qa-step-no"
                      aria-hidden={done || undefined}
                    >
                      {item.id === "done" ? (
                        <HarnessIcon name="flag" size={13} interactive={false} />
                      ) : (
                        index + 1
                      )}
                    </span>
                    <span className="qa-step-check" aria-hidden="true">
                      <HarnessIcon name="check" size={13} interactive={false} />
                    </span>
                  </div>
                  <div className="qa-step-copy">
                    <div className="qa-step-title">{t(item.title, item.titleEn)}</div>
                    <div className="qa-step-desc">{t(item.desc, item.descEn)}</div>
                  </div>
                </li>
              );
            })}
          </ol>
          <p className="qa-rail-foot">{t("所有配置之后都能在个人配置与项目配置里修改。", "You can change these settings later in personal and project settings.")}</p>
        </aside>

        <div className="qa-main">
          <button
            type="button"
            className="qa-close"
            aria-label={t("关闭快速接入", "Close quick setup")}
            disabled={saving || verifyingGit}
            onClick={onClose}
          >
            <HarnessIcon name="close" size={16} />
          </button>

          {phase === "success" ? (
            <>
              <div ref={bodyRef} className="qa-body">
                <div className="qa-success">
                  <div className="qa-success-head">
                    <div className="qa-success-mark" aria-hidden="true">
                      <svg viewBox="0 0 48 48" width="52" height="52">
                        <circle
                          className="qa-success-ring"
                          cx="24"
                          cy="24"
                          r="22"
                          pathLength="1"
                        />
                        <path
                          className="qa-success-tick"
                          d="M15 24.5l6 6 12-13"
                          pathLength="1"
                        />
                      </svg>
                    </div>
                    <h3
                      ref={headingRef}
                      tabIndex={-1}
                      className="qa-title qa-success-item"
                      style={{ "--i": 0 }}
                    >
                      {t("快速接入已完成", "Quick setup complete")}
                    </h3>
                    <p className="qa-lede qa-success-item" style={{ "--i": 1 }}>
                      {t("已关联默认角色与「", "Default roles and “")}
                      {completedSummary?.workflow?.name || t("通用后端交付 LOOP", "Generic backend delivery LOOP")}
                      {t("」，现在可以直接在工作台对话或派发需求。", "” are linked. You can now chat or dispatch a task from the workbench.")}
                    </p>
                  </div>

                  <div className="qa-success-grid">
                    <section
                      className="qa-card qa-success-item"
                      style={{ "--i": 2 }}
                    >
                      <div className="qa-card-title">{t("默认角色与流程", "Default roles and workflow")}</div>
                      <ul className="qa-role-list">
                        {(completedSummary?.roles || []).map((role) => (
                          <li key={role.id}>
                            <span className="qa-avatar">
                              {(role.name || "角").slice(0, 1)}
                            </span>
                            <span>{role.name}</span>
                            <small>{t("默认角色", "Default role")}</small>
                          </li>
                        ))}
                        <li>
                          <span className="qa-avatar is-flow">
                            <HarnessIcon name="workflow" size={13} />
                          </span>
                          <span>
                            {completedSummary?.workflow?.name ||
                              t("通用后端交付 LOOP", "Generic backend delivery LOOP")}
                          </span>
                          <small>{t("已绑定", "Linked")}</small>
                        </li>
                      </ul>
                    </section>

                    <section
                      className="qa-card qa-success-item"
                      style={{ "--i": 3 }}
                    >
                      <div className="qa-card-title">{t("已生效配置", "Active configuration")}</div>
                      <ul className="qa-status-list">
                        <li
                          className={
                            completedSummary?.gitAccess.ready ? "is-ok" : "is-warn"
                          }
                        >
                          <HarnessIcon
                            name={completedSummary?.gitAccess.ready ? "check" : "info"}
                            size={14}
                          />
                          <span>
                            {completedSummary?.gitAccess.label || "Git"}{t(" 访问：", " access: ")}
                            {completedSummary?.gitAccess.ready
                              ? t("已就绪", "Ready")
                              : t("未配置，克隆/推送私有仓库前可在个人配置补齐", "Not configured; add credentials in personal settings before cloning or pushing private repositories.")}
                          </span>
                        </li>
                        <li className={completedSummary?.cliNames?.length || sponsoredModel ? "is-ok" : "is-warn"}>
                          <HarnessIcon name={completedSummary?.cliNames?.length ? "check" : "info"} size={14} />
                          <span>
                            {t("模型 CLI", "Model CLI")} · {completedSummary?.cliNames?.join(t("、", ", ")) ||
                              (sponsoredModel
                                ? t(`平台共享模型（${sharedModelNames(sponsoredModels, sponsoredModel)}）`, `Shared platform model (${sharedModelNames(sponsoredModels, sponsoredModel)})`)
                                : t("可在个人配置或执行机器设置中准备", "Configure in personal or execution machine settings"))}
                          </span>
                        </li>
                        <li className="is-ok">
                          <HarnessIcon name="check" size={14} />
                          <span>
                            {t("项目：", "Project: ")}
                            {completedSummary?.project?.name || t("当前项目", "Current project")}
                            {completedSummary?.repository?.name
                              ? t(` · 仓库 ${completedSummary.repository.name}`, ` · Repository ${completedSummary.repository.name}`)
                              : t(" · 仓库可在运行时指定", " · Repository can be selected at runtime")}
                          </span>
                        </li>
                      </ul>
                    </section>

                    <button
                      type="button"
                      className="qa-action is-primary qa-success-item"
                      style={{ "--i": 4 }}
                      onClick={() => onClose?.()}
                    >
                      <span className="qa-action-icon">
                        <HarnessIcon name="play" size={16} />
                      </span>
                      <span className="qa-action-copy">
                        <strong>{t("开始第一条需求", "Start your first task")}</strong>
                        <small>
                          {t("回到工作台输入框，直接描述要做的需求或问题", "Return to the workbench and describe your task or question.")}
                        </small>
                      </span>
                      <HarnessIcon
                        name="chevron-right"
                        size={16}
                        className="qa-action-chevron"
                      />
                    </button>
                    <button
                      type="button"
                      className="qa-action qa-success-item"
                      style={{ "--i": 5 }}
                      data-hover-ink-control=""
                      onClick={() => {
                        onClose?.();
                        onOpenView?.("sops");
                      }}
                    >
                      <span className="qa-action-icon">
                        <HarnessIcon name="workflow" size={16} />
                      </span>
                      <span className="qa-action-copy">
                        <strong>{t("查看或修改 LOOP", "View or edit LOOP")}</strong>
                        <small>
                          {t("在流程模板里查看默认 LOOP，或复制到项目自由调整", "View the default LOOP in workflow templates, or copy it to a project to customize it.")}
                        </small>
                      </span>
                      <HarnessIcon
                        name="chevron-right"
                        size={16}
                        className="qa-action-chevron"
                      />
                    </button>
                  </div>
                </div>
              </div>
              <footer className="qa-footer">
                <div className="qa-footer-spacer" />
                <button
                  type="button"
                  className="qa-btn qa-btn-ghost"
                  data-hover-ink-control=""
                  onClick={onClose}
                >
                  {t("关闭", "Close")}
                </button>
              </footer>
            </>
          ) : (
            <>
              <div ref={bodyRef} className="qa-body">
                <div
                  key={activeStep.id}
                  className={`qa-stage ${stepAnimated ? "is-entering" : ""}`}
                  data-direction={direction}
                >
                  <header className="qa-stage-heading">
                    <div className="qa-kicker">
                      <span className="qa-kicker-name" aria-hidden="true">{t("快速接入", "Quick setup")}</span>
                      {t(`第 ${activeStepIndex + 1} 步，共 ${wizardStepCount} 步`, `Step ${activeStepIndex + 1} of ${wizardStepCount}`)}
                    </div>
                    <h3 ref={headingRef} tabIndex={-1} className="qa-title">
                      {t(activeStep.title, activeStep.titleEn)}
                    </h3>
                    {activeStep.id === "auth" ? (
                      <p className="qa-lede">
                        {hasGit || readyCLIs.length
                          ? t("可以继续选择项目和仓库，也可以先补齐下面的配置。", "Continue to select a project and repository, or complete the settings below first.")
                          : sponsoredModel
                            ? t("平台共享模型可用，可直接继续。需要操作私有仓库时，可以在这里添加 Git 凭据。", "A shared platform model is available. You can continue, or add Git credentials here for private repositories.")
                            : t("配置任意一项即可继续。下一步选择项目和仓库。", "Configure either option to continue, then select a project and repository.")}
                      </p>
                    ) : null}
                  </header>

                  {error ? (
                    <p key={error} className="qa-note is-err" role="alert">
                      <HarnessIcon name="info" size={14} interactive={false} />
                      <span>{error === CREDENTIALS_REQUIRED ? t(error, "Add a Git credential or an executor first.") : error}</span>
                    </p>
                  ) : null}

                  {activeStep.id === "auth" ? (
                    <div className="qa-pane">
                      <section className="qa-cred-card" aria-labelledby="qa-github-title">
                        <header className="qa-cred-head">
                          <div>
                            <strong id="qa-github-title">{t("GitHub 代码仓库授权", "GitHub repository authorization")}</strong>
                            <span>{t("用于克隆私有仓库、创建分支、推送代码与发起 PR", "Clone private repositories, create branches, push code and open PRs")}</span>
                          </div>
                          <StatusPill ok={gitHubReady} />
                        </header>
                        <div className="qa-cred-body">
                          <button type="button" className="qa-btn qa-btn-primary qa-btn-sm" disabled={verifyingGit} onClick={() => openCredentialSettings("gitToken")}>
                            {gitHubReady ? t("管理 GitHub 授权", "Manage GitHub authorization") : t("连接 GitHub", "Connect GitHub")}
                          </button>
                          <p className="qa-hint">{t("在个人配置中完成授权，返回后继续。", "Complete authorization in personal settings, then return to continue.")}</p>
                          <p className="qa-hint">{t("GitLab 等 SSH 仓库：", "SSH repositories such as GitLab: ")}<button type="button" className="qa-link-btn" disabled={verifyingGit} onClick={() => openCredentialSettings("gitSshKey")}>{storedUser?.gitSshKeyConfigured ? t("管理 Git SSH 密钥", "Manage Git SSH key") : t("配置 Git SSH 密钥", "Configure Git SSH key")}</button></p>
                          <p className="qa-hint">{t("GitLab、GitHub Enterprise 等 HTTPS 主机：", "HTTPS hosts such as GitLab and GitHub Enterprise: ")}<button type="button" className="qa-link-btn" disabled={verifyingGit} onClick={() => openCredentialSettings("gitHttpCredentials")}>{storedUser?.gitHttpCredentialsConfigured ? t("管理 Git 访问令牌", "Manage Git access tokens") : t("配置 Git 访问令牌", "Configure Git access tokens")}</button></p>
                          <details>
                            <summary>{t("使用访问令牌（高级）", "Use an access token (advanced)")}</summary>
                            <div className="qa-input-row">
                              <input
                                type="password"
                                className="qa-input"
                                value={gitToken}
                                onChange={(event) => { setGitToken(event.target.value); setGitVerify(null); }}
                                placeholder={gitHubReady ? t("已配置，留空保持不变", "Configured; leave blank to keep unchanged") : t("GitHub 个人访问令牌（PAT）", "GitHub personal access token (PAT)")}
                                aria-label={t("GitHub 个人访问令牌", "GitHub personal access token")}
                                autoComplete="new-password"
                                disabled={verifyingGit}
                              />
                              <button type="button" className="qa-btn qa-btn-outline qa-btn-sm qa-btn-field" data-hover-ink-control="" disabled={!userId || verifyingGit || (!gitToken.trim() && !gitHubReady)} aria-busy={verifyingGit || undefined} onClick={verifyGit}>
                                <BusyLabel busy={verifyingGit} busyLabel={t("校验中…", "Verifying…")}>{t("校验", "Verify")}</BusyLabel>
                              </button>
                              <a className="qa-link" data-hover-ink-control="" href="https://github.com/settings/tokens" target="_blank" rel="noopener noreferrer">{t("申请令牌 ↗", "Get a token ↗")}</a>
                            </div>
                            {gitVerify ? <VerifyMessage result={gitVerify} okText={t(`令牌有效${gitVerify.login ? `（${gitVerify.login}）` : ""}`, `Token valid${gitVerify.login ? ` (${gitVerify.login})` : ""}`)} /> : null}
                          </details>
                        </div>
                      </section>
                      <section className="qa-cred-card" aria-labelledby="qa-executors-title">
                        <header className="qa-cred-head">
                          <div>
                            <strong id="qa-executors-title">{t("执行器", "Executors")}</strong>
                            <span>{readyCLIs.length ? readyCLIs.map(cli => cli.label).join(t("、", ", ")) : sponsoredModel ? t("可使用平台共享模型", "Shared platform model available") : t("尚未配置执行器", "No executor configured")}</span>
                          </div>
                          <StatusPill ok={cliReady} />
                        </header>
                        <div className="qa-cred-body">
                          <button type="button" className="qa-btn qa-btn-secondary" disabled={verifyingGit} onClick={() => openCredentialSettings("executors", undefined, { returnToQuickAccess: true })}>{t("执行器配置", "Executor settings")}</button>
                          <p className="qa-hint">{t("在个人配置中保存后，点击「返回快速接入」继续。", "After saving in personal settings, select Return to quick setup to continue.")}</p>
                        </div>
                      </section>
                    </div>
                  ) : null}

                  {activeStep.id === "project" ? (
                    <div className="qa-pane">
                      {editableProjects.length ? (
                        <SlidingTabs
                          className="qa-sliding-tabs qa-sliding-tabs-inline"
                          aria-label={t("项目选择方式", "Project selection mode")}
                        >
                          <button
                            type="button"
                            role="tab"
                            aria-selected={projectMode === "existing"}
                            onClick={() => setProjectMode("existing")}
                          >
                            <HarnessIcon name="folder" size={14} />
                            {t("选择已有项目", "Select an existing project")}
                            <span className="sliding-tab-count">
                              {editableProjects.length}
                            </span>
                          </button>
                          <button
                            type="button"
                            role="tab"
                            aria-selected={projectMode === "create"}
                            onClick={() => setProjectMode("create")}
                          >
                            <HarnessIcon name="sparkles" size={14} />
                            {t("新建项目", "Create a project")}
                          </button>
                        </SlidingTabs>
                      ) : null}

                      {projectMode === "existing" && editableProjects.length ? (
                        <section
                          key="existing"
                          className="qa-section qa-fade-in"
                        >
                          <div className="qa-field">
                            <span className="qa-label">{t("选择项目", "Select project")}</span>
                            <HarnessSelect
                              value={currentProject?.id || ""}
                              options={projectSelectOptions}
                              onChange={setSelectedProjectId}
                              searchable={projectSelectOptions.length > 4}
                              searchPlaceholder={t("搜索项目名称或 Key…", "Search project name or key…")}
                              ariaLabel={t("选择项目", "Select project")}
                            />
                          </div>
                          {projectRepos.length ? (
                            <div className="qa-bound-repo-list">
                              {projectRepos.map((repo) => {
                                const isDef =
                                  repo.id ===
                                  (currentProject?.defaultRepositoryId ||
                                    defaultRepo?.id);
                                return (
                                  <div key={repo.id} className="qa-bound-repo">
                                    <span
                                      className={`qa-status-pill ${isDef ? "is-ok" : ""}`}
                                    >
                                      {isDef ? t("默认仓库", "Default repository") : t("已关联仓库", "Linked repository")}
                                    </span>
                                    <strong>{repo.name}</strong>
                                    <code>
                                      {repo.provider === "github" && repo.webUrl
                                        ? repo.webUrl.replace(
                                            /^https?:\/\//,
                                            "",
                                          )
                                        : repo.gongfengProjectId || repo.webUrl || repo.cloneUrl}
                                    </code>
                                    <small>
                                      {repo.defaultBranch || "main"}
                                    </small>
                                  </div>
                                );
                              })}
                            </div>
                          ) : null}
                        </section>
                      ) : (
                        <section
                          key="create"
                          className="qa-section qa-grid-3 qa-fade-in"
                        >
                          <label className="qa-field">
                            <span className="qa-label">
                              {t("项目名称", "Project name")} <em>*</em>
                            </span>
                            <input
                              className="qa-input"
                              value={newProjectName}
                              onChange={(e) => {
                                const value = e.target.value;
                                setNewProjectName(value);
                                if (!idTouched)
                                  setNewProjectId(
                                    slugifyProjectId(value) || "my-project",
                                  );
                                if (!keyTouched)
                                  setNewProjectKey(deriveProjectKey(value));
                              }}
                              placeholder={t("例如：智能网关", "For example: Smart Gateway")}
                            />
                          </label>
                          <label className="qa-field">
                            <span className="qa-label">
                              {t("项目标识", "Project ID")} <em>*</em>
                            </span>
                            <input
                              className="qa-input qa-mono"
                              value={newProjectId}
                              onChange={(e) => {
                                setIdTouched(true);
                                setNewProjectId(e.target.value);
                              }}
                              placeholder="gateway-service"
                            />
                          </label>
                          <label className="qa-field">
                            <span className="qa-label">{t("项目 Key", "Project key")}</span>
                            <input
                              className="qa-input qa-mono"
                              value={newProjectKey}
                              onChange={(e) => {
                                setKeyTouched(true);
                                setNewProjectKey(e.target.value.toUpperCase());
                              }}
                              placeholder="GW"
                            />
                          </label>
                        </section>
                      )}

                      <section
                        className={`qa-cred-card ${bindRepoNow ? "" : "is-collapsed"}`}
                      >
                        <header className="qa-cred-head">
                          <div>
                            <strong>
                              {projectMode === "existing" && projectRepos.length
                                ? t("为该项目添加 GitHub 仓库", "Add a GitHub repository to this project")
                                : t("绑定默认 GitHub 仓库", "Link a default GitHub repository")}
                            </strong>
                            <span
                              key={String(bindRepoNow)}
                              className="qa-fade-in"
                            >
                              {projectMode === "existing" && projectRepos.length
                                ? bindRepoNow
                                  ? t("旧项目可直接追加新仓库，复用已有流程与角色；留空则沿用现有仓库", "Add a repository to the existing project and reuse its workflows and roles; leave blank to keep the current repository.")
                                  : t("沿用项目现有仓库与流程", "Keep the project's current repository and workflow")
                                : bindRepoNow
                                  ? t("粘贴 Git HTTP(S) 链接或 Git SSH 地址，自动设为项目默认仓库", "Paste a Git HTTP(S) or SSH URL to set it as the project's default repository.")
                                  : t("已跳过，可在派发需求或项目配置中再绑定", "Skipped; you can link a repository when dispatching a task or in project settings.")}
                            </span>
                          </div>
                          <HarnessSwitch
                            checked={bindRepoNow}
                            onChange={setBindRepoNow}
                            label={t("添加或绑定代码仓库", "Add or link a repository")}
                          />
                        </header>

                        <div
                          className={`qa-collapse ${bindRepoNow ? "" : "is-closed"}`}
                          inert={!bindRepoNow}
                          aria-hidden={!bindRepoNow || undefined}
                        >
                          <div className="qa-collapse-inner">
                            <div className="qa-cred-body">
                              {repoBindBlocked ? (
                                <div
                                  className="qa-hint is-warn qa-repo-permission"
                                  role="note"
                                >
                                  <p>
                                    {t(`「${currentProject?.name}」是已有项目，只有它的 Owner 或平台管理员可以绑定仓库。你可以：`, `Only the owner or a platform administrator can link repositories to the existing project “${currentProject?.name}”. You can:`)}
                                  </p>
                                  <div className="qa-repo-permission-actions">
                                    <button
                                      type="button"
                                      className="qa-link-btn"
                                      onClick={() => {
                                        setError("");
                                        setProjectMode("create");
                                      }}
                                    >
                                      {t("新建自己的项目并绑定", "Create your own project and link it")}
                                    </button>
                                    <button
                                      type="button"
                                      className="qa-link-btn"
                                      onClick={() => {
                                        setError("");
                                        setBindRepoNow(false);
                                      }}
                                    >
                                      {t("跳过绑定，继续体验", "Skip linking and continue")}
                                    </button>
                                  </div>
                                </div>
                              ) : null}
                              <div className="qa-repo-grid">
                                <label className="qa-field">
                                  <span className="qa-label">
                                    {projectMode === "existing" &&
                                    projectRepos.length
                                      ? t("新增仓库地址（可选）", "New repository URL (optional)")
                                      : t("Git HTTP(S) 链接或 Git SSH 地址", "Git HTTP(S) or SSH URL")}
                                  </span>
                                  <input
                                    className="qa-input qa-mono"
                                    value={repoUrl}
                                    onChange={(e) => setRepoUrl(e.target.value)}
                                    placeholder="https://github.com/owner/repo"
                                  />
                                </label>
                                <div className="qa-field">
                                  <span className="qa-label">{t("默认分支", "Default branch")}</span>
                                  <HarnessSelect
                                    value={repoBranch}
                                    options={BRANCH_OPTIONS.map((option, index) => ({ ...option, hint: t(option.hint, ["GitHub default branch", "Traditional default branch", "Pre-release validation branch", "Development integration branch"][index]) }))}
                                    onChange={setRepoBranch}
                                    searchable
                                    allowCustom
                                    searchPlaceholder={t("选择或输入分支名…", "Select or enter a branch name…")}
                                    ariaLabel={t("默认分支", "Default branch")}
                                  />
                                </div>
                              </div>
                              {projectMode === "existing" &&
                              projectRepos.length &&
                              parsedRepo ? (
                                <div className="qa-repo-default-row qa-msg-in">
                                  <span>
                                    {t("已识别 ", "Recognized ")}<code>{parsedRepo.project}</code>
                                    {t("，同时设为项目默认仓库", "; also set it as the project's default repository")}
                                  </span>
                                  <HarnessSwitch
                                    checked={makeDefaultRepo}
                                    onChange={setMakeDefaultRepo}
                                    label={t("设为项目默认仓库", "Set as project default repository")}
                                  />
                                </div>
                              ) : parsedRepo ? (
                                <p
                                  key="recognized"
                                  className="qa-hint is-ok qa-msg-in"
                                >
                                  {t("已识别仓库：", "Recognized repository: ")}
                                  <code>{parsedRepo.project}</code>
                                  {t("（仓库名 ", " (repository name ")}<code>{parsedRepo.name}</code>{t("）", ")")}
                                </p>
                              ) : (
                                <p key="help" className="qa-hint">
                                  {t("支持 Git HTTP(S) 链接或 Git SSH 地址，例如 ", "Git HTTP(S) and SSH URLs are supported, for example ")}<code>git@gitlab.com:group/repo.git</code>。
                                </p>
                              )}
                              {selectedRepo?.provider === "ssh" && sshKeysLoaded && !repoAccess.ready ? (
                                <p className="qa-hint is-error" role="alert">
                                  {sshCredentials.error ? t("无法读取 SSH 密钥配置，请稍后重试。", "Could not read SSH key settings. Please try again later.") : t(`尚未配置 ${selectedRepo.host} 的 SSH 密钥，可返回上一步添加，也可稍后在个人配置中添加。`, `No SSH key is configured for ${selectedRepo.host}. Go back to add one, or add it later in personal settings.`)}
                                </p>
                              ) : null}
                            </div>
                          </div>
                        </div>
                      </section>
                    </div>
                  ) : null}

                  {activeStep.id === "workflow" ? (
                    <div className="qa-pane">
                      <div className="qa-field">
                        <span className="qa-label">{t("默认交付 LOOP", "Default delivery LOOP")}</span>
                        <HarnessSelect
                          value={activeWorkflow?.id || DEFAULT_SOP_ID}
                          options={sopSelectOptions}
                          onChange={setSelectedWorkflowId}
                          ariaLabel={t("默认交付 LOOP", "Default delivery LOOP")}
                        />
                      </div>

                      <section className="qa-card qa-canvas">
                        <div className="qa-canvas-head">
                          <SlidingTabs
                            className="qa-sliding-tabs qa-sliding-tabs-inline"
                            aria-label={t("流程与角色预览", "Workflow and role preview")}
                          >
                            <button
                              type="button"
                              role="tab"
                              aria-selected={previewTab === "stages"}
                              onClick={() => setPreviewTab("stages")}
                            >
                              <HarnessIcon name="workflow" size={14} />
                              {t("阶段链路", "Stages")}
                              <span className="sliding-tab-count">
                                {nodes.length}
                              </span>
                            </button>
                            <button
                              type="button"
                              role="tab"
                              aria-selected={previewTab === "roles"}
                              onClick={() => setPreviewTab("roles")}
                            >
                              <HarnessIcon name="user" size={14} />
                              {t("默认角色", "Default roles")}
                              <span className="sliding-tab-count">
                                {roles.length}
                              </span>
                            </button>
                          </SlidingTabs>
                        </div>

                        {previewTab === "stages" ? (
                          <div
                            key="stages"
                            className="qa-flow-track qa-stagger"
                            aria-label={t("LOOP 阶段预览", "LOOP stage preview")}
                          >
                            <div
                              className="qa-flow-node is-edge"
                              style={{ "--i": 0 }}
                            >
                              <strong>{t("开始", "Start")}</strong>
                              <span>{t("需求输入", "Task input")}</span>
                            </div>
                            {nodes.map((node, index) => (
                              <React.Fragment key={node.id || index}>
                                <span
                                  className="qa-flow-arrow"
                                  aria-hidden="true"
                                  style={{ "--i": index * 2 + 1 }}
                                >
                                  →
                                </span>
                                <div
                                  className="qa-flow-node"
                                  style={{ "--i": index * 2 + 2 }}
                                >
                                  <strong>{fallbackLabel(node, FALLBACK_NODES, FALLBACK_NAMES_EN)}</strong>
                                  <span>{t(`阶段 ${index + 1}`, `Stage ${index + 1}`)}</span>
                                </div>
                              </React.Fragment>
                            ))}
                            <span
                              className="qa-flow-arrow"
                              aria-hidden="true"
                              style={{ "--i": nodes.length * 2 + 1 }}
                            >
                              →
                            </span>
                            <div
                              className="qa-flow-node is-edge"
                              style={{ "--i": nodes.length * 2 + 2 }}
                            >
                              <strong>{t("完成", "Finish")}</strong>
                              <span>{t("MR 与产物", "MR and artifacts")}</span>
                            </div>
                          </div>
                        ) : (
                          <div key="roles" className="qa-role-chips qa-stagger">
                            {roles.map((role, index) => (
                              <span
                                key={role.id}
                                className="qa-role-chip"
                                style={{ "--i": index }}
                              >
                                <i>{(fallbackLabel(role, FALLBACK_ROLES, FALLBACK_NAMES_EN) || t("角", "R")).slice(0, 1)}</i>
                                <b>{fallbackLabel(role, FALLBACK_ROLES, FALLBACK_NAMES_EN)}</b>
                                {role.description ? (
                                  <small>{fallbackLabel(role, FALLBACK_ROLES, FALLBACK_DESCRIPTIONS_EN, "description")}</small>
                                ) : null}
                              </span>
                            ))}
                          </div>
                        )}
                      </section>

                      <section className="qa-card">
                        <div className="qa-card-title">{t("将要生效的配置", "Configuration to apply")}</div>
                        <dl className="qa-summary">
                          <div>
                            <dt>{t("凭据", "Credentials")}</dt>
                            <dd>
                              <span
                                className={`qa-dot ${repoAccess.ready && cliReady ? "is-ok" : ""}`}
                              />
                              <span>
                                {repoAccess.label} {repoAccess.ready ? t("已配置", "Configured") : t("未配置", "Not configured")} ·
                                CLI · {readyCLIs.length ? readyCLIs.map(cli => cli.label).join(t("、", ", ")) :
                                  sponsoredModel ? t("使用平台共享模型", "Using shared platform model") : t("未配置", "Not configured")}
                              </span>
                            </dd>
                          </div>
                          <div>
                            <dt>{t("项目与仓库", "Project and repository")}</dt>
                            <dd>
                              <span className="qa-dot is-ok" />
                              <span>
                                {projectMode === "create"
                                  ? t(`新建项目「${newProjectName || "新项目"}」`, `Create project “${newProjectName || "New project"}”`)
                                  : t(`使用已有项目「${currentProject?.name || "当前项目"}」`, `Use existing project “${currentProject?.name || "Current project"}”`)}
                                {" · "}
                                {bindRepoNow && parsedRepo && !repoBindBlocked
                                  ? t(`绑定 ${parsedRepo.name}`, `Link ${parsedRepo.name}`)
                                  : defaultRepo?.name || t("运行时指定仓库", "Select repository at runtime")}
                              </span>
                            </dd>
                          </div>
                          <div>
                            <dt>{t("默认 LOOP", "Default LOOP")}</dt>
                            <dd>
                              <span className="qa-dot is-ok" />
                              <span>
                                {activeWorkflow?.name || t("通用后端交付 LOOP", "Generic backend delivery LOOP")}
                                {t(`（${roles.length} 个默认角色）`, ` (${roles.length} default ${roles.length === 1 ? "role" : "roles"})`)}
                              </span>
                            </dd>
                          </div>
                        </dl>
                      </section>
                    </div>
                  ) : null}
                </div>
              </div>

              <footer className="qa-footer">
                <button
                  type="button"
                  className="qa-btn qa-btn-ghost"
                  data-hover-ink-control=""
                  disabled={saving}
                  onClick={onClose}
                >
                  {t("稍后再说", "Maybe later")}
                </button>
                <div className="qa-footer-spacer" />
                {step > 0 ? (
                  <button
                    type="button"
                    className={`qa-btn qa-btn-outline ${stepAnimated && step === 1 && direction === "forward" ? "qa-back-enter" : ""}`}
                    data-hover-ink-control=""
                    disabled={saving}
                    onClick={() => {
                      setError("");
                      goToStep(Math.max(0, step - 1));
                    }}
                  >
                    <HarnessIcon name="chevron-left" size={14} />
                    {t("上一步", "Back")}
                  </button>
                ) : null}
                <button
                  type="button"
                  className="qa-btn qa-btn-primary"
                  aria-busy={saving || undefined}
                  disabled={verifyingGit || ((loading || (activeStep.id === "auth" && credentialsPending)) && !saving)}
                  onClick={nextStep}
                >
                  <BusyLabel busy={saving} busyLabel={t("正在保存…", "Saving…")}>
                    {activeStep.id === "workflow" ? t("完成接入", "Finish setup") : t("下一步", "Next")}
                    <HarnessIcon
                      name={
                        activeStep.id === "workflow"
                          ? "sparkles"
                          : "chevron-right"
                      }
                      size={14}
                    />
                  </BusyLabel>
                </button>
              </footer>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
