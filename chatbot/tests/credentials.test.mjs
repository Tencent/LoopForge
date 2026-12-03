import { test } from "vitest";
import assert from "node:assert/strict";
import {
  CREDENTIAL_GUIDES,
  codeBuddyEnvironment,
  codeBuddyEnvironmentIntent,
  codeBuddyEnvironmentLegacy,
  codeBuddyKeyURL,
  codeBuddyKeyWarning,
  credentialGuide,
  credentialFieldConfigured,
  credentialHint,
} from "../src/credentials.js";

test("CodeBuddy key links follow the selected network environment", () => {
  assert.equal(codeBuddyKeyURL(""), "https://www.codebuddy.ai/profile/keys");
  assert.equal(codeBuddyKeyURL("internal"), "https://copilot.tencent.com/profile/");
  assert.equal(
    codeBuddyKeyURL(" iOA "),
    "https://tencent.sso.copilot.tencent.com/profile/keys",
  );
  assert.equal(codeBuddyKeyURL("typo"), "https://www.codebuddy.ai/profile/keys");
  assert.equal(codeBuddyKeyURL("china"), "https://copilot.tencent.com/profile/");
  // The CLI gets the stored text as-is, so only exact values are recognized.
  assert.equal(codeBuddyEnvironment(" internal ")?.value, "internal");
  for (const raw of ["china", "public", "iOA", "private-net"])
    assert.equal(codeBuddyEnvironment(raw), null, raw);
  assert.equal(codeBuddyEnvironmentIntent("china")?.value, "internal");
  assert.equal(codeBuddyEnvironmentIntent("public")?.value, "");
  assert.equal(codeBuddyEnvironmentIntent(" iOA ")?.value, "ioa");
  assert.equal(codeBuddyEnvironmentIntent("private-net"), null);
  assert.deepEqual(
    ["", "internal", "ioa", "china", "iOA", "private-net"].map(
      codeBuddyEnvironmentLegacy,
    ),
    [false, false, false, true, true, true],
  );
  assert.match(
    credentialGuide("codeBuddyApiKey", { codeBuddyInternetEnvironment: "china" })
      .link,
    /国内站/,
  );

  const intl = credentialGuide("codeBuddyApiKey", {});
  assert.equal(intl.url, "https://www.codebuddy.ai/profile/keys");
  const china = credentialGuide("codeBuddyApiKey", {
    codeBuddyInternetEnvironment: "internal",
  });
  assert.equal(china.url, "https://copilot.tencent.com/profile/");
  assert.match(china.link, /国内站/);
  assert.deepEqual(china.steps, CREDENTIAL_GUIDES.codeBuddyApiKey.steps);
  assert.equal(credentialGuide("gitToken", {}), CREDENTIAL_GUIDES.gitToken);
  assert.equal(credentialGuide("unknown", {}), null);
});

test("third-party model keys are flagged before CodeBuddy rejects them", () => {
  assert.equal(codeBuddyKeyWarning(""), "");
  assert.equal(codeBuddyKeyWarning("ck_abc"), "");
  assert.match(codeBuddyKeyWarning("sk-abc"), /第三方/);
  assert.match(codeBuddyKeyWarning("abc"), /ck_/);
});

test("credential errors from the platform link to the right setting", () => {
  const cases = [
    ["平台共享 CodeBuddy 支持以下模型（flash）。使用其他模型时，请选择已配置个人凭据的执行器", "executors", false],
    ["请先在个人配置中配置自己的 CodeBuddy API Key", "codeBuddyApiKey", false],
    ["请先配置个人 CodeBuddy API Key", "codeBuddyApiKey", false],
    [
      "CodeBuddy 拒绝了你的 API Key（401/403）：请在「个人配置 → CodeBuddy API Key」确认网络环境与创建 Key 的站点一致，且填的是 CodeBuddy 的 Key，而不是 DeepSeek、OpenAI 等第三方模型的 Key",
      "codeBuddyApiKey",
      false,
    ],
    [
      "当前责任人未配置 CodeBuddy API Key：请先在个人配置中配置",
      "codeBuddyApiKey",
      true,
    ],
    [
      "当前责任人未配置 Codex API Key：请先在个人配置中配置，或将执行机器认证方式切回本机登录",
      "codexApiKey",
      true,
    ],
    [
      "需求责任人未配置 Claude Code API Key，请在个人配置中配置",
      "claudeCodeApiKey",
      true,
    ],
    [
      "git clone https://github.com/a/b.git: exit status 128 (fatal: could not read Username for 'https://github.com': terminal prompts disabled)",
      "gitToken",
      false,
    ],
    [
      "项目责任人未配置工蜂 Git Token（未指定责任人时用项目 Owner），请让该账号到「个人配置 → 个人凭证」填写",
      "gitToken",
      true,
    ],
    [
      "git clone https://git.example.com/a/b.git: exit status 128 (fatal: could not read Username for 'https://git.example.com': terminal prompts disabled)",
      "gitToken",
      false,
    ],
    [
      "git clone: exit status 128: remote: HTTP Basic: Access denied\nfatal: Authentication failed for 'https://git.example.com/a/b.git/'",
      "gitToken",
      false,
    ],
    [
      "当前配置的是工蜂「私人令牌」，只能用于 API，不能克隆或推送仓库",
      "gitToken",
      false,
    ],
  ];
  for (const [message, field, owner] of cases) {
    const hint = credentialHint(message);
    assert.equal(hint?.field, field, message);
    assert.equal(hint.owner, owner, message);
  }
});

test("unknown credential errors do not point at a hidden credential", () => {
  assert.equal(credentialHint("当前责任人未配置个人令牌：请先在个人凭证中配置"), null);
});

test("MCP calls missing a GitHub token point at the Git token", () => {
  assert.equal(credentialHint("MCP GitHub 需要 GitHub Git Token：请先在个人凭证中配置")?.field, "gitToken");
});

test("the Git token guide opens the GitHub connection settings", () => {
  const hint = credentialHint("git clone: exit status 128: Authentication failed");
  assert.equal(hint.label, "GitHub Git Token");
  assert.equal(CREDENTIAL_GUIDES.gitToken.url, "/#/settings");
});

test("unrelated errors do not suggest personal credentials", () => {
  for (const message of [
    "",
    null,
    "连接暂时中断，正在重连…",
    "群协作暂不可用：服务端未配置 AGENTFLOW_PLATFORM_MCP_URL",
    "云端执行池未配置，无法为该运行分配执行机器",
    "git clone: fatal: unable to access 'https://git.example.com/': Could not resolve host",
    "TAPD 同步未配置",
    "executor reported an error: 401 Unauthorized",
  ])
    assert.equal(credentialHint(message), null, String(message));
});


test("each agent CLI rejection links to its own credential and retry guide", () => {
  for (const [id, label] of Object.entries({cursor: "Cursor CLI", opencode: "OpenCode", agy: "Antigravity", kimi: "Kimi Code", pi: "Pi", dsh: "DeepSeek Harness", zcode: "ZCode"})) {
    const hint = credentialHint(`${label} 拒绝了你的 API Key（401/403）`);
    assert.equal(hint?.field, `agentCli.${id}`);
    assert.ok(credentialGuide(hint.field).steps[0].includes(label));
    assert.ok(credentialFieldConfigured({agentCliCredentials: {[id]: {apiKeyConfigured: true}}}, hint.field));
  }
  assert.equal(credentialHint("拒绝了你的 API Key"), null);
});

test("a run credentialIssue picks the page that fixes it", async () => {
  const {
    REPO_ACCOUNT_FIELD,
    REPO_ACCOUNT_GUIDE,
    credentialIssueTarget,
    openCredentialSettings,
  } = await import("../src/credentials.js");
  const issue = {
    code: "no_access", host: "github.com", repoPath: "acme/api",
    repositoryId: "repo-gh", projectId: "project-1", account: "GitHub · alice",
  };
  const target = credentialIssueTarget(issue, "");
  assert.equal(target.field, REPO_ACCOUNT_FIELD);
  assert.equal(target.label, "我的账号");
  assert.equal(target.projectId, "project-1");
  assert.equal(target.repositoryId, "repo-gh");
  // Without the project and repository ids the repository page cannot be
  // opened, so the account list in 个人配置 has to take over — the button must
  // not disappear even when the issue carries no fallback text.
  assert.equal(credentialIssueTarget({ ...issue, projectId: "" }, "").field, "gitHttpCredentials");
  assert.equal(credentialIssueTarget({ ...issue, repositoryId: "" }, "").field, "gitHttpCredentials");
  assert.equal(
    credentialIssueTarget({ code: "no_access" }, "").field,
    "gitHttpCredentials",
  );
  assert.equal(credentialIssueTarget({ code: "expired" }, "").field, "gitHttpCredentials");
  assert.equal(credentialIssueTarget({ code: "no_account" }, "").field, "gitHttpCredentials");
  assert.equal(
    credentialIssueTarget({ code: "other" }, "运行责任人未连接可用的 GitHub 账号，无法访问 acme/api").field,
    "gitHttpCredentials",
  );
  assert.equal(credentialIssueTarget(undefined, "git clone: Authentication failed").field, "gitToken");
  // Text alone cannot address a repository, so it lands on 个人配置.
  assert.equal(
    credentialIssueTarget(undefined, "GitHub 账号 GitHub · alice 无权访问 acme/api").field,
    "gitHttpCredentials",
  );
  // The new text rules must win over the generic Git token rule.
  assert.equal(credentialHint("GitHub 账号 GitHub · alice 授权已过期，请重新连接").field, "gitHttpCredentials");
  assert.equal(credentialHint("你未连接可用的 GitHub 账号，无法访问 acme/api").field, "gitHttpCredentials");
  assert.equal(credentialHint("运行责任人未配置 Git Token，无法拉取仓库").field, "gitToken");
  assert.equal(credentialGuide(REPO_ACCOUNT_FIELD), REPO_ACCOUNT_GUIDE);

  // Inside the web shell the message carries the repository to open.
  const descriptor = Object.getOwnPropertyDescriptor(window, "parent");
  const parent = { postMessage: (message, origin) => parent.sent.push([message, origin]) };
  parent.sent = [];
  Object.defineProperty(window, "parent", { configurable: true, get: () => parent });
  try {
    openCredentialSettings(REPO_ACCOUNT_FIELD, undefined, {
      projectId: issue.projectId,
      repositoryId: issue.repositoryId,
    });
    assert.deepEqual(parent.sent, [[
      {
        type: "agentflow-chat-open-view", view: "settings",
        credential: REPO_ACCOUNT_FIELD, projectId: "project-1", repositoryId: "repo-gh",
      },
      location.origin,
    ]]);
    // An expired or missing account still lands on the personal Git tokens.
    openCredentialSettings("gitHttpCredentials");
    assert.deepEqual(parent.sent[1][0], {
      type: "agentflow-chat-open-view", view: "settings", credential: "gitHttpCredentials",
    });
  } finally {
    if (descriptor) Object.defineProperty(window, "parent", descriptor);
    else delete window.parent;
  }
});
