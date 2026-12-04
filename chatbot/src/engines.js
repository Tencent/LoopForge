import { chatT } from "./locale.js";
// CLIs that AI 对话 can run on. The list comes from GET /api/assistant/models
// (`engines`); models without `engine` run on CodeBuddy.
export const defaultEngine = "codebuddy";

// Main Bot can run on any configured agent CLI.
export const EXECUTORS = [
  { id: "codebuddy", icon: "sparkles", label: "CodeBuddy", detail: chatT("可使用平台启用的共享模型，或配置自己的 CodeBuddy API Key。", "Dùng mô hình chia sẻ đã bật trên nền tảng hoặc cấu hình API Key CodeBuddy riêng.", "Use a platform-enabled shared model or configure your own CodeBuddy API Key.") },
  { id: "codex", icon: "terminal", label: "Codex", detail: chatT("使用 Codex CLI 与个人 Codex API Key。", "Dùng Codex CLI và Codex API Key cá nhân.") },
  { id: "claude-code", icon: "brain", label: "Claude Code", detail: chatT("使用 Claude Code CLI 与个人 Claude Code API Key。", "Dùng Claude Code CLI và Claude Code API Key cá nhân.") },
  { id: "grok", icon: "sparkles", label: "Grok Build", detail: chatT("使用个人 Runner 上的 Grok Build OAuth；ACP 工作区需单独启用。", "Dùng OAuth Grok Build trên Runner cá nhân; ACP workspace cần bật riêng.", "Use Grok Build OAuth on a personal Runner; ACP workspace requires opt-in.") },
  { id: "opencode", icon: "terminal", label: "OpenCode", detail: chatT("使用 OpenCode 与个人 API Key。", "Dùng OpenCode và API Key cá nhân.") },
  { id: "cursor", icon: "terminal", label: "Cursor", detail: chatT("使用 Cursor CLI 与个人 API Key。", "Dùng Cursor CLI và API Key cá nhân.") },
  { id: "agy", icon: "sparkles", label: "Antigravity", detail: chatT("使用 Antigravity 与个人 API Key。", "Dùng Antigravity và API Key cá nhân.") },
  { id: "kimi", icon: "sparkles", label: "Kimi Code", detail: chatT("使用 Kimi Code 与个人 API Key。", "Dùng Kimi Code và API Key cá nhân.") },
  { id: "pi", icon: "terminal", label: "Pi", detail: chatT("使用 Pi 与个人 API Key。", "Dùng Pi và API Key cá nhân.") },
  { id: "dsh", icon: "terminal", label: "DeepSeek Harness", detail: chatT("使用 DeepSeek Harness 与个人 API Key。", "Dùng DeepSeek Harness và API Key cá nhân.") },
  { id: "zcode", icon: "terminal", label: "ZCode", detail: chatT("使用 ZCode 与个人 API Key。", "Dùng ZCode và API Key cá nhân.") },
];

// Bundled logo per CLI; an unknown CLI falls back to its model's brand.
const brands = {
  codebuddy: "codebuddy", codex: "codex", "claude-code": "claude", grok: "grok",
  opencode: "opencode", cursor: "cursor", agy: "antigravity", kimi: "kimi-code", pi: "pi", dsh: "deepseek", zcode: "zhipu",
};
export const engineBrand = (id) => Object.hasOwn(brands, id) ? brands[id] : "";

export function personalEngineConfigured(user, engine) {
  switch (engine) {
    case "codebuddy": return Boolean(user?.codeBuddyApiKeyConfigured);
    case "codex": return Boolean(user?.codexApiKeyConfigured);
    case "claude-code": return Boolean(user?.claudeCodeApiKeyConfigured);
    case "grok": return false;
    default: return Boolean(user?.agentCliCredentials?.[engine]?.apiKeyConfigured);
  }
}

export const modelEngine = (model) => model?.engine || defaultEngine;

const modelEnginePrefix = (id) => /^([a-z][a-z0-9-]*):./.exec(id || "")?.[1];

/** The CLI an ID runs on: the catalog entry, else the "cli:model" prefix. */
export function engineOfModel(id, models = []) {
  const listed = models.find((m) => m.id === id);
  if (listed) return modelEngine(listed);
  return modelEnginePrefix(id) || defaultEngine;
}

export const concreteModel = (model, engine = modelEngine(model)) =>
  !!model?.id && model.id !== "default" && model.id !== `${engine}:default` &&
  (engine !== "codebuddy" || (model.id !== "default-model" && model.id !== "codebuddy:default-model"));

// Match assistantValidEngineModel and reserve the platform default sentinel.
export function validCustomModelID(id) {
  return !!id && id !== "default" && new TextEncoder().encode(id).length <= 128 &&
    !id.startsWith("-") && !/[\x00-\x20\x7f"'\x60\\]/u.test(id);
}

export const engineModels = (models, engine) =>
  (models || []).filter((m) => modelEngine(m) === engine && concreteModel(m, engine));

// Mirrors assistantEngineMissingKey in internal/httpapi/assistant_engines.go;
// credentialHint turns it into a "去配置" button.
export function engineMissingKeyMessage(engine) {
  if (engine.id === "grok") return chatT("Grok Build 需要在个人 Runner 上登录 OAuth；请在「机器可用」中选择已登录的 Runner。", "Grok Build cần đăng nhập OAuth trên Runner cá nhân; chọn Runner đã đăng nhập trong Máy khả dụng.", "Sign in to Grok Build OAuth on your personal Runner, then select it in Available Machines.");
  if (engine.id === defaultEngine) return chatT("请先在个人配置中配置自己的 CodeBuddy API Key", "Trước tiên cấu hình CodeBuddy API Key riêng trong Cài đặt cá nhân");
  return chatT(`请先在个人配置中配置 ${engine.name} API Key 后再使用 ${engine.name} 模型`, `Cấu hình API Key ${engine.name} trong Cài đặt cá nhân trước khi dùng mô hình ${engine.name}`);
}

const executorLabels = new Map(EXECUTORS.map(({ id, label }) => [id, label]));

function legacyEngine(id) {
  id = String(id ?? "").trim().toLowerCase();
  if (id === "claude") return "claude-code";
  return id !== defaultEngine && executorLabels.has(id) ? id : "";
}

/** CLI label for a saved reply, including messages from before model prefixes. */
export function replyEngineLabel(model, legacyExecutor, speakerAgentId) {
  const label = executorLabels.get(modelEnginePrefix(model));
  if (label) return label;
  if (!model || speakerAgentId) return "";
  return executorLabels.get(legacyEngine(legacyExecutor) || defaultEngine);
}

/**
 * The CLI that wrote a conversation's latest own reply, "" before the first.
 * Mirrors assistantConversationEngine: a conversation stays on that CLI,
 * because its native session holds tool calls another CLI cannot resume.
 * An unprefixed model falls back to the session's stored executor.
 */
export function conversationEngine(messages, models = [], legacyExecutor = "") {
  for (let i = (messages?.length || 0) - 1; i >= 0; i--) {
    const m = messages[i];
    if (m?.role !== "assistant" || m.speakerAgentId || !m.model) continue;
    if (executorLabels.has(modelEnginePrefix(m.model))) return engineOfModel(m.model, models);
    const legacy = legacyEngine(legacyExecutor);
    if (legacy) return legacy;
    return engineOfModel(m.model, models);
  }
  return "";
}

export function engineDetail(engine, models) {
  if (engine.id === "grok") {
    const count = engineModels(models, engine.id).length;
    return count ? chatT("OAuth Runner · " + count + " 个可用模型", "Runner OAuth · " + count + " mô hình khả dụng", "OAuth Runner · " + count + " available models") : chatT("需要已登录 OAuth 的个人 Runner；ACP 工作区需单独启用", "Cần Runner cá nhân đã đăng nhập OAuth; ACP workspace cần bật riêng", "Requires a personal Runner signed in with OAuth; ACP workspace requires opt-in");
  }
  if (!engine.configured) return chatT(`未配置 ${engine.name} API Key，选择后去个人配置填写`, `Chưa cấu hình API Key ${engine.name}; sau khi chọn, điền trong Cài đặt cá nhân`);
  const count = engineModels(models, engine.id).length;
  return count ? chatT(`${count} 个可用模型`, `${count} mô hình khả dụng`) : chatT("暂无可用模型", "Chưa có mô hình khả dụng");
}
