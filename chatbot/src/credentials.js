import { chatT, chatLocale } from "./locale.js";
import { EXECUTORS, personalEngineConfigured } from "./engines.js";

// Personal credentials configured under 个人配置 → 个人凭证. Field names match
// the inputs there so the parent page can scroll to and focus the right card.
// Keep the rules in sync with credentialHint in web/app/access.js.
const agentCLIFields = EXECUTORS.filter(({ id }) => !["codebuddy", "codex", "claude-code", "grok"].includes(id))
  .map(({ id, label }) => [`agentCli.${id}`, id === "cursor" ? "Cursor CLI" : label]);

export const CREDENTIALS = {
  executors: chatT("执行器", "Trình thực thi", "Executor"),
  ...Object.fromEntries(agentCLIFields.map(([field, name]) => [field, `${name} API Key`])),
  codeBuddyApiKey: "CodeBuddy API Key",
  codexApiKey: "Codex API Key",
  claudeCodeApiKey: "Claude Code API Key",
  gitToken: "GitHub Git Token",
  gitSshKey: chatT("Git SSH 密钥", "Khóa SSH Git"),
  gitHttpCredentials: chatT("Git 访问令牌", "Token truy cập Git"),
};

export function credentialFieldForEngine(engine) {
  if (engine === "codebuddy") return "codeBuddyApiKey";
  if (engine === "codex") return "codexApiKey";
  if (engine === "claude-code") return "claudeCodeApiKey";
  const field = `agentCli.${engine}`;
  return Object.hasOwn(CREDENTIALS, field) ? field : "executors";
}

// A CodeBuddy key only works on the edition that issued it, and the CLI
// treats an unrecognized environment as 国际站. Keep in sync with
// CODEBUDDY_ENVIRONMENTS in web/app/workbench.js and
// domain.NormalizeCodeBuddyInternetEnvironment.
export const CODEBUDDY_ENVIRONMENTS = [
  {
    value: "",
    label: chatT("国际站", "Quốc tế"),
    site: "codebuddy.ai",
    keyUrl: "https://www.codebuddy.ai/profile/keys",
  },
  {
    value: "internal",
    label: chatT("国内站", "Nội địa Trung Quốc"),
    site: "copilot.tencent.com",
    keyUrl: "https://copilot.tencent.com/profile/",
  },
  {
    value: "ioa",
    label: "iOA",
    site: "tencent.sso.copilot.tencent.com",
    keyUrl: "https://tencent.sso.copilot.tencent.com/profile/keys",
  },
];

const CODEBUDDY_ENVIRONMENT_ALIASES = new Map([
  ["public", ""],
  ["intl", ""],
  ["international", ""],
  ["国际站", ""],
  ["china", "internal"],
  ["cn", "internal"],
  ["国内站", "internal"],
]);

// codeBuddyEnvironment returns null for a value the CLI would not recognize.
// The CLI receives the stored text as-is, so only the exact values count.
export function codeBuddyEnvironment(value) {
  const key = String(value || "").trim();
  return CODEBUDDY_ENVIRONMENTS.find((env) => env.value === key) || null;
}

// codeBuddyEnvironmentIntent guesses what an old free-text value meant
// (china → 国内站) so the fix can be preselected.
export function codeBuddyEnvironmentIntent(value) {
  const key = String(value || "").trim().toLowerCase();
  const normalized = CODEBUDDY_ENVIRONMENT_ALIASES.has(key)
    ? CODEBUDDY_ENVIRONMENT_ALIASES.get(key)
    : key;
  return CODEBUDDY_ENVIRONMENTS.find((env) => env.value === normalized) || null;
}

// codeBuddyEnvironmentLegacy is true for a stored value the CLI does not take
// as written; it connects to 国际站 until the value is saved again.
export function codeBuddyEnvironmentLegacy(value) {
  const raw = String(value || "").trim();
  return !!raw && !codeBuddyEnvironment(raw);
}

export function codeBuddyKeyURL(value) {
  return (codeBuddyEnvironmentIntent(value) || CODEBUDDY_ENVIRONMENTS[0])
    .keyUrl;
}

// Advisory only: a third-party model key is accepted but CodeBuddy answers it
// with 401.
export function codeBuddyKeyWarning(key) {
  const text = String(key || "").trim();
  if (!text || text.startsWith("ck_")) return "";
  return /^sk-/i.test(text)
    ? chatT("这像是 DeepSeek、OpenAI 等第三方模型的 Key，CodeBuddy 会拒绝；第三方 Key 请在个人配置中改填到 Claude Code 或 Codex 凭证并设置 Base URL", "Đây có vẻ là key của mô hình bên thứ ba như DeepSeek hoặc OpenAI; CodeBuddy sẽ từ chối. Trong cấu hình cá nhân, nhập key bên thứ ba vào thông tin xác thực Claude Code hoặc Codex và đặt Base URL.")
    : chatT("CodeBuddy API Key 通常以 ck_ 开头，请确认复制的是 CodeBuddy 的 Key", "CodeBuddy API Key thường bắt đầu bằng ck_; hãy kiểm tra đã sao chép đúng key CodeBuddy.");
}

// Where and how to get each credential. Keep in sync with
// assistantCredentialRules in internal/httpapi/assistant_run_view.go.
export const CREDENTIAL_GUIDES = {
  gitSshKey: {
    steps: [
      chatT("把专用公钥添加到代码托管账号，并按需授予仓库写权限", "Thêm khóa công khai chuyên dụng vào tài khoản lưu trữ mã và cấp quyền ghi kho mã nếu cần."),
      chatT("到「个人配置 → Git SSH 密钥」为该主机添加无口令私钥，同一主机的仓库自动共用；请平台管理员在「平台管理 → Git 主机信任」登记主机公钥", "Trong «Cấu hình cá nhân → Khóa SSH Git», thêm khóa riêng không có mật khẩu cho máy chủ này; các kho cùng máy chủ tự dùng chung. Yêu cầu quản trị viên đăng ký khóa công khai máy chủ trong «Quản trị nền tảng → Tin cậy máy chủ Git»."),
      chatT("回到这里重试", "Quay lại đây để thử lại."),
    ],
  },
  gitHttpCredentials: {
    steps: [
      chatT("在代码托管平台创建仓库级、最小权限的个人访问令牌", "Tạo token truy cập cá nhân cấp kho mã với quyền tối thiểu trên nền tảng lưu trữ mã."),
      chatT("到「个人配置 → Git 访问令牌」为该 HTTPS 主机添加令牌，并开启「提供给工作区」", "Trong «Cấu hình cá nhân → Token truy cập Git», thêm token cho máy chủ HTTPS này và bật «Cung cấp cho workspace»."),
      chatT("回到这里重试", "Quay lại đây để thử lại."),
    ],
  },
  gitToken: {
    url: "/#/settings",
    link: chatT("连接 GitHub", "Kết nối GitHub"),
    steps: [
      chatT("到「个人配置」点击「连接 GitHub」，复制设备码后前往 GitHub 授权", "Trong «Cấu hình cá nhân», nhấp «Kết nối GitHub», sao chép mã thiết bị rồi đến GitHub cấp quyền."),
      chatT("添加仓库时点击「选择我的 GitHub 仓库」，选择仓库与主分支", "Khi thêm kho mã, nhấp «Chọn kho GitHub của tôi», chọn kho và nhánh chính."),
      chatT("管理员尚未配置 GitHub 授权时，也可以手动填写有 Contents 和 Pull requests 读写权限的 PAT", "Nếu quản trị viên chưa cấu hình cấp quyền GitHub, có thể nhập PAT thủ công có quyền đọc/ghi Contents và Pull requests."),
      chatT("回到这里点「重试节点」", "Quay lại đây và nhấp «Thử lại nút»."),
    ],
  },
  codeBuddyApiKey: {
    url: CODEBUDDY_ENVIRONMENTS[0].keyUrl,
    link: chatT("打开 CodeBuddy 创建 Key", "Mở CodeBuddy để tạo key"),
    steps: [
      chatT("在 CodeBuddy 账号所在站点（国际站、国内站或 iOA）创建 API Key 并复制", "Tạo và sao chép API Key tại trang tương ứng với tài khoản CodeBuddy (quốc tế, nội địa Trung Quốc hoặc iOA)."),
      chatT("到「个人配置 → CodeBuddy API Key」选择同一网络环境，粘贴 Key 并保存；DeepSeek 等第三方模型的 Key 不能用在这里", "Trong «Cấu hình cá nhân → CodeBuddy API Key», chọn cùng môi trường mạng, dán key và lưu; key mô hình bên thứ ba như DeepSeek không dùng được tại đây."),
      chatT("回到这里点「重试节点」", "Quay lại đây và nhấp «Thử lại nút»."),
    ],
  },
  codexApiKey: {
    steps: [
      chatT("到「个人配置 → Codex API Key」填写 Key（及 Base URL）并保存，或把执行机器的认证方式切回本机登录", "Trong «Cấu hình cá nhân → Codex API Key», nhập key (và Base URL) rồi lưu, hoặc chuyển xác thực máy thực thi về đăng nhập cục bộ."),
      chatT("回到这里点「重试节点」", "Quay lại đây và nhấp «Thử lại nút»."),
    ],
  },
  claudeCodeApiKey: {
    steps: [
      chatT("到「个人配置 → Claude Code API Key」填写 Key（及 Base URL）并保存，或把执行机器的认证方式切回本机登录", "Trong «Cấu hình cá nhân → Claude Code API Key», nhập key (và Base URL) rồi lưu, hoặc chuyển xác thực máy thực thi về đăng nhập cục bộ."),
      chatT("回到这里点「重试节点」", "Quay lại đây và nhấp «Thử lại nút»."),
    ],
  },
};

// credentialGuide points the CodeBuddy link at the key page of the edition
// the credential owner has selected.
export function credentialGuide(field, owner) {
  if (field === "executors") return { steps: [chatT("在个人配置中添加要使用的执行器，再重试", "Thêm trình thực thi cần dùng trong cấu hình cá nhân rồi thử lại.", "Add the required executor in Personal settings, then retry.")] };
  if (field?.startsWith("agentCli.") && Object.hasOwn(CREDENTIALS, field)) {
    return { steps: [chatT(`到「个人配置 → ${CREDENTIALS[field]}」检查凭据，保存后重试`, `Trong «Cấu hình cá nhân → ${CREDENTIALS[field]}», kiểm tra thông tin xác thực, lưu rồi thử lại.`, `Check ${CREDENTIALS[field]} in Personal settings, save and retry.`)] };
  }
  const guide = CREDENTIAL_GUIDES[field];
  if (!guide || field !== "codeBuddyApiKey") return guide || null;
  if (owner?.codeBuddyBaseUrl) {
    return { steps: [
      chatT("在个人配置核对 CodeBuddy 自定义网关的 Base URL、密钥和模型权限", "Trong cấu hình cá nhân, kiểm tra Base URL, khóa và quyền truy cập mô hình của cổng CodeBuddy tùy chỉnh.", "In Personal settings, verify the custom CodeBuddy gateway's Base URL, key and model permissions."),
      chatT("使用「测试连接」验证网关，再返回重试", "Dùng «Kiểm tra kết nối» để xác minh cổng, sau đó quay lại thử lại.", "Use “Test connection” to verify the gateway, then return and retry."),
    ] };
  }
  const env =
    codeBuddyEnvironmentIntent(owner?.codeBuddyInternetEnvironment) ||
    CODEBUDDY_ENVIRONMENTS[0];
  const edition = env.value === "internal" ? chatT("国内站", "Nội địa Trung Quốc", "China edition")
    : env.value === "" ? chatT("国际站", "Quốc tế", "International edition") : env.label;
  return { ...guide, url: env.keyUrl, link: chatT(`打开 CodeBuddy ${env.label}创建 Key`, `Mở CodeBuddy ${edition} để tạo key`, `Open CodeBuddy ${edition} to create a key`) };
}

export function credentialFieldConfigured(user, field) {
  if (field === "executors") return EXECUTORS.some(({ id }) => personalEngineConfigured(user, id));
  if (field.startsWith("agentCli.")) return personalEngineConfigured(user, field.slice("agentCli.".length));
  return Boolean(user?.[`${field}Configured`]);
}

const RULES = [
  ["executors", /配置至少一个 CLI 的凭据|选择已配置个人凭据的执行器/],
  ...agentCLIFields.map(([field, name]) => [field, new RegExp(`\\b${name}[^。\\n]{0,20}API Key`, "i")]),
  ["codexApiKey", /Codex[^。\n]{0,64}(?:API Key|\b40[13]\b)|\b40[13]\b[^。\n]{0,64}Codex/i],
  ["claudeCodeApiKey", /Claude Code[^。\n]{0,16}API Key/i],
  [
    "codeBuddyApiKey",
    /CodeBuddy[^。\n]{0,20}(API Key|Key|凭据)/i,
  ],
  [
    "gitSshKey",
    /Git SSH (?:密钥|私钥)/i,
  ],
  [
    "gitToken",
    /Git Token|工蜂[^。\n]{0,12}令牌|could not read Username|Authentication failed|HTTP Basic: Access denied|terminal prompts disabled|requested URL returned error: 40[13]/i,
  ],
];

// credentialHint recognizes errors caused by a missing or rejected personal
// credential. owner is true when the message says the credential belongs to
// the responsible user (LOOP runs use their credentials, not the viewer's).
export function credentialHint(text) {
  const message = String(text || "");
  if (!message) return null;
  for (const [field, rule] of RULES)
    if (rule.test(message))
      return {
        field,
        label: CREDENTIALS[field],
        owner: /责任人|Owner|该账号/i.test(message),
      };
  return null;
}

export function openCredentialSettings(field, sshRemote, { returnToQuickAccess = false } = {}) {
  const credential = field === "executors" || Object.hasOwn(CREDENTIALS, field) ? field : "";
  const resume = credential === "executors" && returnToQuickAccess;
  if (window.parent !== window) {
    window.parent.postMessage(
      {
        type: "agentflow-chat-open-view", view: "settings", credential,
        ...(credential === "gitSshKey" && sshRemote ? { sshRemote } : {}),
        ...(resume ? { returnToQuickAccess: true } : {}),
      },
      location.origin,
    );
  } else if (resume) {
    const current = new URL(location.href);
    current.searchParams.set("quickAccess", "1");
    history.replaceState(history.state, "", current);
    const settings = new URL("/", location.origin);
    for (const [key, source] of [["projectId", "projectId"], ["chatSession", "session"]]) {
      const value = current.searchParams.get(source);
      if (value) settings.searchParams.set(key, value);
    }
    settings.hash = "/settings/executors/quick-access";
    location.assign(settings);
  } else {
    location.href = credential === "executors" ? "/#/settings/executors" : credential ? `/#/settings/credential/${encodeURIComponent(credential)}` : "/#/settings";
  }
}
