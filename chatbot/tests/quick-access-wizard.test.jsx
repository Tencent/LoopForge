import React from "react";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, test, vi } from "vitest";

const { project, user, apiMock, writeMock, mockState } = vi.hoisted(() => {
  const project = {
    id: "p1", key: "P1", name: "项目一", ownerId: 1, members: [1],
    workflowId: "generic-backend-delivery",
  };
  const user = {
    id: 1, loginName: "tester", chineseName: "测试",
    gitHubCredentialConfigured: true, codeBuddyApiKeyConfigured: true,
  };
  const apiMock = vi.fn(async (path) => {
  if (path === "/api/users")
    return [mockState.unconfigured ? {
      id: 1, loginName: "tester", chineseName: "测试",
      gitHubCredentialConfigured: false, codeBuddyApiKeyConfigured: false,
      ...mockState.savedCredentials,
    } : { ...user, gitHttpCredentialsConfigured: Boolean(mockState.httpCredentials.length) }];
  if (path === "/api/projects") return [project];
  if (path === "/api/repositories") return mockState.repositories || [];
  if (path === "/api/users/1/git-ssh-keys") return mockState.sshKeys || [];
  if (path === "/api/users/1/git-http-credentials") return mockState.httpCredentials;
  if (path === "/api/git-http-hosts") return mockState.httpAuthorizations;
  if (path === "/api/workflows" && !mockState.emptyCatalog)
    return [
      {
        id: "generic-backend-delivery",
        name: "通用后端交付 LOOP",
        generic: true,
        nodes: [{ id: "build", name: "实现", type: "agent" }],
      },
    ];
  if (path === "/api/agents") return [];
  if (path.includes("/agents")) return [];
  return [];
  });
  const mockState = { failClone: false, unconfigured: false, sshKeys: null, httpCredentials: [], httpAuthorizations: [], savedCredentials: {}, gitVerification: null, emptyCatalog: false };
  const writeMock = vi.fn(async (path, body) => {
    if (path === "/api/users/1/git-token/verify") return mockState.gitVerification;
    if (path === "/api/auth/codeup/verify") return { valid: true, login: "clone-account" };
    if (path === "/api/users/1/git-http-credentials") {
      const { id = "saved", name, host, platform, username } = body;
      return [{ id, name, host, platform, username }];
    }
    if (path.includes("/git-http-credentials/") && path.endsWith("/verify")) return { valid: true, login: "clone-account" };
    if (path === "/api/projects") return { ...project, ...body };
    if (path.includes("/clone")) {
      if (mockState.failClone) throw new Error("clone unavailable");
      return { id: "generic-backend-delivery-p1", name: "后端交付 LOOP" };
    }
    if (path.includes("/publish") && !mockState.emptyCatalog)
      return { id: "generic-backend-delivery-p1", name: "后端交付 LOOP", status: "published" };
    if (path.includes("/publish")) {
      const id = path.split("/").at(-2);
      return { ...writeMock.mock.calls.find(([url, row]) => url === "/api/workflows" && row.id === id)?.[1], status: "published" };
    }
    return { id: body?.id || "saved", ...body };
  });
  return { project, user, apiMock, writeMock, mockState };
});

vi.mock("../src/api.js", async (original) => ({
  ...(await original()),
  api: apiMock,
  write: writeMock,
}));

import QuickAccessWizard, {
  HarnessSelect,
  HarnessSwitch,
  parseGongfengRepo,
  sharedModelNames,
} from "../src/QuickAccessWizard.jsx";

describe("QuickAccessWizard", () => {
  test("names the shared models an administrator allowed", () => {
    expect(sharedModelNames(["glm-5.1", "deepseek-v4.1-flash"])).toBe("glm-5.1、Deepseek-V4.1-Flash");
    expect(sharedModelNames([], "deepseek-v4.1-flash")).toBe("Deepseek-V4.1-Flash");
    expect(sharedModelNames(undefined)).toBe("");
  });

  test("parses supported repository addresses", () => {
    expect(parseGongfengRepo("acme/widgets")).toBeNull();
    expect(parseGongfengRepo("https://git.review.test:8443/acme/widgets", "git.review.test:8443")).toMatchObject({
      provider: "gongfeng", project: "acme/widgets", cloneUrl: "https://git.review.test:8443/acme/widgets.git",
    });
    expect(parseGongfengRepo("http://git.review.test:8443/acme/widgets.git", "git.review.test:8443")).toMatchObject({
      provider: "gongfeng", project: "acme/widgets", cloneUrl: "https://git.review.test:8443/acme/widgets.git",
    });
    expect(parseGongfengRepo("git clone http://git.review.test:8443/acme/widgets.git", "git.review.test:8443")).toMatchObject({
      provider: "http", host: "http://git.review.test:8443", cloneUrl: "http://git.review.test:8443/acme/widgets.git",
    });
    expect(parseGongfengRepo("https://github.com/acme/widgets")).toEqual({
      project: "github:acme/widgets",
      provider: "github",
      name: "widgets",
      webUrl: "https://github.com/acme/widgets",
      cloneUrl: "https://github.com/acme/widgets.git",
    });
    // Preserve explicit SSH transport for GitHub as for other hosts.
    for (const address of ["git@github.com:acme/widgets.git", "ssh://git@github.com/acme/widgets.git"]) {
      expect(parseGongfengRepo(address)).toMatchObject({ provider: "ssh", host: "github.com:22" });
    }
    expect(parseGongfengRepo("ssh://git@github.com:2222/acme/widgets.git")?.provider).toBe("ssh");
    expect(parseGongfengRepo("git clone ssh://git@gitlab.example.org:2222/team/sub/app.git")).toMatchObject({
      provider: "ssh", name: "app", cloneUrl: "ssh://git@gitlab.example.org:2222/team/sub/app.git",
    });
    expect(parseGongfengRepo("github:acme/widgets")?.cloneUrl).toBe("https://github.com/acme/widgets.git");
    expect(parseGongfengRepo("git clone https://github.com/acme/widgets.git")?.name).toBe("widgets");
    expect(parseGongfengRepo("https://token@github.com/acme/widgets")).toBeNull();
    expect(parseGongfengRepo("https://github.com/acme")).toBeNull();
    expect(parseGongfengRepo("git@git.example.com:team/repo.git")?.provider).toBe("ssh");
    expect(parseGongfengRepo("https://git.example.com/team/repo/-/tree/main")?.name).toBe("repo");
    expect(parseGongfengRepo("https://example.com/team/repo")).toMatchObject({provider:"https",cloneUrl:"https://example.com/team/repo"});
    // 云效地址保留组织 ID，SSH 与简写形式都转换为 HTTPS。
    expect(parseGongfengRepo("https://codeup.aliyun.com/org123/ai/loopforge.git")).toEqual({
      provider: "codeup",
      host: "codeup.aliyun.com",
      organizationId: "org123",
      project: "codeup:org123/ai/loopforge",
      name: "loopforge",
      webUrl: "https://codeup.aliyun.com/org123/ai/loopforge",
      cloneUrl: "https://codeup.aliyun.com/org123/ai/loopforge.git",
    });
    expect(parseGongfengRepo("git@codeup.aliyun.com:org123/ai/loopforge.git")?.provider).toBe("codeup");
    expect(parseGongfengRepo("codeup:org123/ai/loopforge")?.cloneUrl).toBe("https://codeup.aliyun.com/org123/ai/loopforge.git");
    expect(parseGongfengRepo("https://codeup.aliyun.com/org123/loopforge")).toBeNull();
    expect(parseGongfengRepo("")).toBeNull();
  });

  test("select and switch controls respond to keyboard and pointer input", async () => {
    const userAction = userEvent.setup();
    const changed = vi.fn();
    render(
      <>
        <HarnessSelect
          value=""
          options={[{ value: "one", label: "选项一" }, { value: "two", label: "选项二" }]}
          onChange={changed}
          ariaLabel="测试选择"
          searchable
          allowCustom
        />
        <HarnessSwitch checked={false} onChange={changed} label="测试开关" />
      </>,
    );
    await userAction.click(screen.getByLabelText("测试选择"));
    await userAction.click(screen.getByText("选项二"));
    await userAction.click(screen.getByRole("switch"));
    expect(changed).toHaveBeenCalled();
  });

  test("walks through existing-project setup to success", async () => {
    const userAction = userEvent.setup();
    const completed = vi.fn();
    render(
      <QuickAccessWizard
        open
        user={user}
        projects={[project]}
        projectId="p1"
        sponsoredModel="m1"
        onClose={vi.fn()}
        onCompleted={completed}
        onOpenView={vi.fn()}
      />,
    );
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await waitFor(() => expect(apiMock).toHaveBeenCalledWith("/api/projects"));

    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    await screen.findByText("项目与仓库", { selector: "h3" });
    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    await screen.findByText("默认角色与 LOOP", { selector: "h3" });
    await userAction.click(screen.getByRole("button", { name: "完成接入" }));

    expect(await screen.findByText("快速接入已完成")).toBeInTheDocument();
    const roles = screen.getByText("默认角色与流程").closest("section");
    expect(within(roles).getAllByText("默认角色")).toHaveLength(7);
    expect(within(roles).getByText("交付汇总")).toBeInTheDocument();
    expect(completed).toHaveBeenCalledWith("p1");
  });

  test("renders each English step and provisions English roles when the catalog is empty", async () => {
    const lang = document.documentElement.dataset.lang;
    document.documentElement.dataset.lang = "en";
    mockState.emptyCatalog = true;
    writeMock.mockClear();
    try {
      const action = userEvent.setup();
      render(<QuickAccessWizard open user={user} projects={[project]} projectId={project.id} />);
      const dialog = await screen.findByRole("dialog", { name: "Quick setup" });
      const expectEnglishCopy = () => {
        const copy = dialog.cloneNode(true);
        copy.querySelectorAll("[data-i18n-skip]").forEach((el) => el.remove());
        expect(copy.textContent).not.toMatch(/\p{Script=Han}/u);
        for (const el of copy.querySelectorAll("[aria-label], [placeholder]")) {
          expect(el.getAttribute("aria-label") || el.getAttribute("placeholder")).not.toMatch(/\p{Script=Han}/u);
        }
      };

      expect(screen.getByText("Step 1 of 3")).toBeInTheDocument();
      await action.click(screen.getByText("Use an access token (advanced)"));
      expect(screen.getByLabelText("GitHub personal access token")).toBeVisible();
      expectEnglishCopy();

      await action.click(screen.getByRole("button", { name: "Next" }));
      expect(screen.getByText("Step 2 of 3")).toBeInTheDocument();
      expect(screen.getByText(project.name)).toBeVisible();
      await action.type(screen.getByPlaceholderText("https://github.com/owner/repo"), "invalid");
      await action.click(screen.getByRole("button", { name: "Next" }));
      expect(screen.getByRole("alert")).toHaveTextContent("Enter a Git HTTP(S) repository URL or a Git SSH clone URL.");
      await action.click(screen.getByRole("switch", { name: "Add or link a repository" }));
      expectEnglishCopy();

      await action.click(screen.getByRole("button", { name: "Next" }));
      expect(screen.getByText("Step 3 of 3")).toBeInTheDocument();
      expect(screen.getByText("Stage 1")).toBeVisible();
      await action.click(screen.getByRole("combobox", { name: "Default delivery LOOP" }));
      expect(within(screen.getByRole("listbox")).getByText("7 stages · Platform template")).toBeVisible();
      await action.keyboard("{Escape}");
      await action.click(screen.getByRole("tab", { name: /Default roles/ }));
      expect(screen.getByText("Requirements clarification")).toBeVisible();
      expectEnglishCopy();

      await action.click(screen.getByRole("button", { name: "Finish setup" }));
      expect(await screen.findByRole("heading", { name: "Quick setup complete" })).toBeVisible();
      expectEnglishCopy();
      const agents = writeMock.mock.calls.filter(([url]) => url === "/api/agents").map(([, row]) => row);
      expect(agents).toHaveLength(7);
      for (const { name, description, prompt } of agents) {
        expect([name, description, prompt].join(" ")).not.toMatch(/\p{Script=Han}/u);
        expect(prompt).toContain("Task input: {{input}}");
      }
    } finally {
      if (lang) document.documentElement.dataset.lang = lang;
      else delete document.documentElement.dataset.lang;
      mockState.emptyCatalog = false;
      writeMock.mockClear();
    }
  });

  test("warns only when the selected SSH host has no personal key and refreshes after settings changes", async () => {
    mockState.sshKeys = [{ id: "gitlab", name: "GitLab", host: "gitlab.example.org:22" }];
    const userAction = userEvent.setup();
    try {
      render(<QuickAccessWizard open user={{ ...user, gitSshKeyConfigured: true }} projects={[project]} projectId="p1" sponsoredModel="m1" onClose={vi.fn()} onCompleted={vi.fn()} onOpenView={vi.fn()} />);
      await screen.findByRole("dialog");
      await waitFor(() => expect(apiMock).toHaveBeenCalledWith("/api/users/1/git-ssh-keys"));
      await userAction.click(screen.getByRole("button", { name: "下一步" }));
      await screen.findByText("项目与仓库", { selector: "h3" });
      const address = screen.getByPlaceholderText(/https:\/\/github.com\/owner\/repo/);
      await userAction.type(address, "git@gitlab.example.org:team/repo.git");
      expect(screen.queryByText(/尚未配置 .* 的 SSH 密钥/)).toBeNull();
      expect(screen.queryByRole("button", { name: "配置此仓库的 SSH 密钥" })).toBeNull();
      await userAction.clear(address);
      await userAction.type(address, "ssh://git@gitlab.example.org:2222/team/repo.git");
      expect(screen.getByRole("alert")).toHaveTextContent("尚未配置 gitlab.example.org:2222 的 SSH 密钥");
      expect(screen.getByRole("alert").querySelector("button")).toBeNull();
      mockState.sshKeys = [...mockState.sshKeys, { id: "port", name: "Other SSH port", host: "gitlab.example.org:2222" }];
      window.dispatchEvent(new MessageEvent("message", { origin: location.origin, source: window.parent, data: { type: "agentflow-credentials-changed" } }));
      await waitFor(() => expect(screen.queryByText(/尚未配置 .* 的 SSH 密钥/)).toBeNull());
      expect(address).toHaveValue("ssh://git@gitlab.example.org:2222/team/repo.git");
      await userAction.clear(address);
      await userAction.type(address, "git@gitea.example.org:team/repo.git");
      expect(screen.getByRole("alert")).toHaveTextContent("尚未配置 gitea.example.org:22 的 SSH 密钥");
      await userAction.clear(address);
      await userAction.type(address, "https://github.com/team/repo");
      expect(screen.queryByText(/尚未配置 .* 的 SSH 密钥/)).toBeNull();
      await userAction.clear(address);
      await userAction.type(address, "git@gitea.example.org:team/repo.git");
      expect(screen.getByRole("alert")).toHaveTextContent("可稍后");
      await userAction.click(screen.getByRole("button", { name: "下一步" }));
      await screen.findByText("默认角色与 LOOP", { selector: "h3" });
      await userAction.click(screen.getByRole("button", { name: "完成接入" }));
      expect(await screen.findByText("快速接入已完成")).toBeInTheDocument();
      expect(writeMock).toHaveBeenCalledWith("/api/repositories", expect.objectContaining({ provider: "ssh", cloneUrl: "git@gitea.example.org:team/repo.git" }));
    } finally {
      mockState.sshKeys = null;
    }
  });

  test("shows the HTTP token as unavailable when the instance authorization is revoked", async () => {
    const host = "http://git.review.test:8080";
    mockState.httpCredentials = [{ id: "token", host }];
    mockState.httpAuthorizations = [{ host, platform: "other" }];
    const userAction = userEvent.setup();
    try {
      render(<QuickAccessWizard open user={user} projects={[project]} projectId="p1" sponsoredModel="m1" />);
      await waitFor(() => expect(apiMock).toHaveBeenCalledWith("/api/git-http-hosts"));
      await userAction.click(screen.getByRole("button", { name: "下一步" }));
      const address = await screen.findByPlaceholderText(/https:\/\/github.com\/owner\/repo/);
      await userAction.type(address, `${host}/team/repo.git`);
      await userAction.click(screen.getByRole("button", { name: "下一步" }));
      expect(await screen.findByText(/Git HTTP 已配置/)).toBeVisible();

      mockState.httpAuthorizations = [];
      await act(async () => {
        window.dispatchEvent(new MessageEvent("message", {
          origin: location.origin,
          source: window.parent,
          data: { type: "agentflow-credentials-changed" },
        }));
      });
      expect(await screen.findByText(/Git HTTP 未配置/)).toBeVisible();
    } finally {
      mockState.httpCredentials = [];
      mockState.httpAuthorizations = [];
    }
  });

  test("keeps the wizard open when configuring an executor and refreshes it on return", async () => {
    mockState.unconfigured = true;
    const userAction = userEvent.setup();
    const onClose = vi.fn();
    const parentFrame = document.createElement("iframe");
    document.body.append(parentFrame);
    const parent = parentFrame.contentWindow;
    const post = vi.spyOn(parent, "postMessage").mockImplementation(() => {});
    const parentWindow = vi.spyOn(window, "parent", "get").mockReturnValue(parent);
    try {
      render(
        <QuickAccessWizard
          open
          user={{ id: 1, loginName: "tester" }}
          projects={[project]}
          projectId="p1"
          onClose={onClose}
        />,
      );
      expect(screen.getByRole("heading", { name: "凭据与授权", level: 3 })).toBeVisible();
      expect(screen.getByText("第 1 步，共 3 步")).toBeVisible();
      expect(screen.getByText("配置任意一项即可继续。下一步选择项目和仓库。")).toBeVisible();
      const next = screen.getByRole("button", { name: "下一步" });
      await waitFor(() => expect(next).toBeEnabled());
      await userAction.click(next);
      expect(screen.getByRole("alert")).toHaveTextContent("请先添加一个 Git 凭据或执行器。");

      await userAction.click(screen.getByRole("button", { name: "执行器配置", exact: true }));
      expect(post).toHaveBeenCalledWith(
        { type: "agentflow-chat-open-view", view: "settings", credential: "executors", returnToQuickAccess: true },
        location.origin,
      );
      expect(onClose).not.toHaveBeenCalled();
      mockState.savedCredentials = { codeBuddyApiKeyConfigured: true };
      const data = { type: "agentflow-credentials-changed" };
      await act(async () => {
        window.dispatchEvent(new MessageEvent("message", { data, origin: location.origin, source: window }));
        window.dispatchEvent(new MessageEvent("message", { data, origin: "https://other.example.org", source: parent }));
      });
      expect(screen.getByText("尚未配置执行器")).toBeVisible();

      await act(async () => {
        window.dispatchEvent(new MessageEvent("message", { data, origin: location.origin, source: parent }));
        window.dispatchEvent(new MessageEvent("message", { data: { type: "agentflow-chat-resume-quick-access" }, origin: location.origin, source: parent }));
      });
      expect(screen.getByRole("heading", { name: "凭据与授权", level: 3 })).toHaveFocus();
      expect(screen.getByText(/可以继续选择项目和仓库/)).toBeVisible();
      await userAction.click(next);
      expect(await screen.findByRole("heading", { name: "项目与仓库", level: 3 })).toBeInTheDocument();
      expect(onClose).not.toHaveBeenCalled();
    } finally {
      parentWindow.mockRestore();
      post.mockRestore();
      parentFrame.remove();
      mockState.unconfigured = false;
      mockState.savedCredentials = {};
    }
  });

  test("validates the optional GitHub token before advancing or saving it", async () => {
    mockState.unconfigured = true;
    const actions = userEvent.setup();
    try {
      render(<QuickAccessWizard open user={{ id: 1, loginName: "tester" }} projects={[project]} projectId="p1" />);
      await actions.click(screen.getByText("使用访问令牌（高级）"));
      await actions.type(screen.getByLabelText("GitHub 个人访问令牌"), "token-value");
      mockState.gitVerification = { valid: false, error: "测试校验拒绝" };
      const next = screen.getByRole("button", { name: "下一步" });
      await actions.click(next);
      expect(await screen.findByText("测试校验拒绝")).toBeVisible();
      expect(writeMock.mock.calls.some(([path]) => path === "/api/users/1/git-http-credentials")).toBe(false);
      mockState.gitVerification = { valid: true };
      await actions.click(next);
      expect(await screen.findByRole("heading", { name: "项目与仓库", level: 3 })).toBeVisible();
      expect(writeMock).toHaveBeenCalledWith(
        "/api/users/1/git-http-credentials", expect.objectContaining({ host: "github.com", token: "token-value" }), "PUT",
      );
    } finally {
      mockState.unconfigured = false;
      mockState.gitVerification = null;
    }
  });

  test("校验并连接只在校验通过后保存令牌，之后按凭据 ID 重新校验", async () => {
    mockState.unconfigured = true;
    writeMock.mockClear();
    const action = userEvent.setup();
    const saved = vi.fn();
    try {
      render(<QuickAccessWizard open user={{ id: 1 }} projects={[project]} projectId="p1" onCredentialsSaved={saved} />);
      await action.click(screen.getByText("直接填写令牌（高级）"));
      const token = screen.getByLabelText("云效个人访问令牌");
      const verify = screen.getByRole("button", { name: "校验并连接" });
      await action.type(token, "pt-token");
      await action.click(verify);
      expect(await screen.findByText(/请填写云效 HTTPS 克隆账号/)).toBeVisible();
      expect(writeMock).not.toHaveBeenCalled();
      await action.type(screen.getByLabelText("云效 HTTPS 克隆账号"), "clone-account");
      expect(within(screen.getByRole("region", { name: "云效 Codeup 仓库授权" })).getByText("待配置")).toBeVisible();
      await action.click(verify);
      expect(await screen.findByText("管理云效授权")).toBeVisible();
      expect(writeMock.mock.calls).toEqual([
        ["/api/auth/codeup/verify", { token: "pt-token", username: "clone-account" }],
        ["/api/users/1/git-http-credentials", expect.objectContaining({
          host: "codeup.aliyun.com", platform: "codeup", username: "clone-account", token: "pt-token",
        }), "PUT"],
      ]);
      expect(token).toHaveValue("");
      await action.click(verify);
      expect(writeMock).toHaveBeenLastCalledWith("/api/users/1/git-http-credentials/saved/verify", {});
      await action.click(screen.getByRole("button", { name: "下一步" }));
      expect(await screen.findByText("项目与仓库", { selector: "h3" })).toBeVisible();
      expect(writeMock).toHaveBeenCalledTimes(3);
      expect(saved).toHaveBeenCalledTimes(1);
    } finally {
      mockState.unconfigured = false;
    }
  });

  test("已有云效凭据时校验接口不可用也不覆盖原令牌", async () => {
    mockState.httpCredentials = [{ id: "existing", host: "codeup.aliyun.com", username: "account" }];
    writeMock.mockClear();
    const action = userEvent.setup();
    try {
      render(<QuickAccessWizard open user={user} projects={[project]} projectId="p1" />);
      await screen.findByText("管理云效授权");
      await action.click(screen.getByText("直接填写令牌（高级）"));
      const token = screen.getByLabelText("云效个人访问令牌");
      await action.type(token, "replacement");
      writeMock.mockRejectedValueOnce(Object.assign(new Error("校验接口不可用"), { status: 404 }));
      await action.click(screen.getByRole("button", { name: "校验并连接" }));
      expect(await screen.findByText("校验接口不可用")).toBeVisible();
      expect(token).toHaveValue("replacement");
      expect(writeMock.mock.calls).toEqual([
        ["/api/auth/codeup/verify", { username: "account", token: "replacement" }],
      ]);
    } finally {
      mockState.httpCredentials = [];
    }
  });

  test("下一步拒绝无效云效令牌，修正后校验并更新同一条凭据", async () => {
    mockState.httpCredentials = [{ id: "existing", host: "codeup.aliyun.com", username: "account", name: "原名称" }];
    writeMock.mockClear();
    const action = userEvent.setup();
    try {
      render(<QuickAccessWizard open user={user} projects={[project]} projectId="p1" />);
      await screen.findByText("管理云效授权");
      await action.click(screen.getByText("直接填写令牌（高级）"));
      const token = screen.getByLabelText("云效个人访问令牌");
      const next = screen.getByRole("button", { name: "下一步" });
      await action.type(token, "invalid");
      writeMock.mockResolvedValueOnce({ valid: false, error: "云效拒绝了此令牌" });
      await action.click(next);
      expect(await screen.findByText("云效拒绝了此令牌")).toBeVisible();
      expect(screen.getByRole("alert")).toHaveTextContent("云效令牌未保存");
      expect(writeMock.mock.calls).toEqual([
        ["/api/auth/codeup/verify", { username: "account", token: "invalid" }],
      ]);
      await action.clear(token);
      await action.type(token, "corrected");
      await action.click(next);
      expect(await screen.findByText("项目与仓库", { selector: "h3" })).toBeVisible();
      expect(writeMock.mock.calls.slice(1)).toEqual([
        ["/api/auth/codeup/verify", { username: "account", token: "corrected" }],
        ["/api/users/1/git-http-credentials", expect.objectContaining({
          id: "existing", name: "原名称", username: "account", token: "corrected",
        }), "PUT"],
      ]);
    } finally {
      mockState.httpCredentials = [];
    }
  });

  test.each([
    ["新建", "git@codeup.aliyun.com:org/group/app.git", false],
    ["更新", "ssh://git@codeup.aliyun.com/org/group/app.git", true],
  ])("%s仓库时云效 SSH 输入按预览的 HTTPS 地址绑定", async (_, remote, existing) => {
    const webUrl = "https://codeup.aliyun.com/org/group/app";
    const cloneUrl = webUrl + ".git";
    mockState.repositories = existing ? [{ id: "old", projectId: "p1", name: "app", provider: "codeup", webUrl, cloneUrl }] : [];
    mockState.httpCredentials = [{ id: "credentials", host: "codeup.aliyun.com", username: "account" }];
    writeMock.mockClear();
    const action = userEvent.setup();
    try {
      render(<QuickAccessWizard open user={user} projects={[project]} projectId="p1" />);
      await screen.findByText("管理云效授权");
      await action.click(screen.getByRole("button", { name: "下一步" }));
      await action.type(await screen.findByPlaceholderText("https://github.com/owner/repo"), remote);
      expect(screen.getByText(cloneUrl)).toBeVisible();
      expect(screen.queryByText(/的 SSH 密钥/)).toBeNull();
      await action.click(screen.getByRole("button", { name: "下一步" }));
      expect(await screen.findByText(/云效 Codeup 已配置/)).toBeVisible();
      await action.click(screen.getByRole("button", { name: "完成接入" }));
      expect(await screen.findByText(/云效 Codeup 访问：已就绪/)).toBeVisible();
      expect(writeMock.mock.calls.filter(([url]) => url === "/api/repositories")).toEqual([[
        "/api/repositories",
        expect.objectContaining({
          ...(existing ? { id: "old" } : {}),
          provider: "codeup", gongfengProjectId: "codeup:org/group/app", repoUrl: cloneUrl, cloneUrl, webUrl,
        }),
        ...(existing ? ["PUT"] : []),
      ]]);
    } finally {
      mockState.httpCredentials = [];
      mockState.repositories = [];
    }
  });

  test("沿用已有 SSH 仓库时不把云效令牌当作 SSH 密钥", async () => {
    mockState.repositories = [{ id: "old", projectId: "p1", name: "app", provider: "ssh", cloneUrl: "git@codeup.aliyun.com:org/group/app.git" }];
    mockState.httpCredentials = [{ id: "credentials", host: "codeup.aliyun.com", username: "account" }];
    const action = userEvent.setup();
    try {
      render(<QuickAccessWizard open user={user} projects={[project]} projectId="p1" />);
      await screen.findByText("管理云效授权");
      await action.click(screen.getByRole("button", { name: "下一步" }));
      expect(await screen.findByRole("alert")).toHaveTextContent("尚未配置 codeup.aliyun.com:22 的 SSH 密钥");
      await action.click(screen.getByRole("button", { name: "下一步" }));
      expect(await screen.findByText(/Git SSH 未配置/)).toBeVisible();
    } finally {
      mockState.httpCredentials = [];
      mockState.repositories = [];
    }
  });

  test("a sponsored model lets new users skip credentials", async () => {
    mockState.unconfigured = true;
    const userAction = userEvent.setup();
    render(
      <QuickAccessWizard
        open
        user={{ id: 1, loginName: "tester", chineseName: "测试" }}
        projects={[project]}
        projectId="p1"
        sponsoredModel="m1"
        onClose={vi.fn()}
        onCompleted={vi.fn()}
        onOpenView={vi.fn()}
      />,
    );
    await screen.findByRole("dialog");
    expect(screen.getByText(/平台共享模型可用，可直接继续/)).toBeVisible();
    expect(screen.getByText("可使用平台共享模型")).toBeVisible();
    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    expect(await screen.findByText("项目与仓库", { selector: "h3" })).toBeInTheDocument();
    mockState.unconfigured = false;
  });

  test("creates a project, binds a parsed repository, and previews roles", async () => {
    mockState.failClone = true;
    const userAction = userEvent.setup();
    render(
      <QuickAccessWizard
        open
        user={user}
        projects={[project]}
        projectId="p1"
        onClose={vi.fn()}
        onCompleted={vi.fn()}
        onOpenView={vi.fn()}
      />,
    );
    await screen.findByRole("dialog");
    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    await screen.findByText("项目与仓库", { selector: "h3" });
    await userAction.click(screen.getByRole("tab", { name: /新建项目/ }));
    const name = screen.getByPlaceholderText("例如：智能网关");
    await userAction.clear(name);
    await userAction.type(name, "新项目");
    await userAction.type(
      screen.getByPlaceholderText("https://github.com/owner/repo"),
      "https://github.com/team/repo",
    );
    expect(screen.getByText(/已识别仓库/)).toBeInTheDocument();
    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    await screen.findByText("默认角色与 LOOP", { selector: "h3" });
    await userAction.click(screen.getByRole("tab", { name: /默认角色/ }));
    expect(screen.getByText("需求定型")).toBeInTheDocument();
    await userAction.click(screen.getByRole("button", { name: "完成接入" }));
    expect(await screen.findByText("快速接入已完成")).toBeInTheDocument();
    expect(writeMock).toHaveBeenCalledWith(
      "/api/sandboxes",
      expect.objectContaining({ driver: "native" }),
      "PUT",
    );
    expect(writeMock).toHaveBeenCalledWith(
      "/api/repositories",
      expect.objectContaining({
        provider: "github",
        gongfengProjectId: "github:team/repo",
        cloneUrl: "https://github.com/team/repo.git",
        defaultBranch: "main",
      }),
    );
    const roleWrites = writeMock.mock.calls.filter(([path]) => path === "/api/agents");
    expect(roleWrites).toHaveLength(7);
    for (const [, role] of roleWrites) expect(role.executorId).toBeFalsy();
    mockState.failClone = false;
  });
});

describe("QuickAccessWizard repository permission (#122)", () => {
  const welcome = {
    id: "welcome", key: "WELCOME", name: "LoopForge 体验项目", ownerId: 99,
    members: [{ userId: 1, role: "member" }], workflowId: "generic-backend-delivery",
  };
  const member = { ...user, isPlatformAdmin: false };
  const renderWizard = () =>
    render(
      <QuickAccessWizard
        open
        user={member}
        projects={[welcome]}
        projectId="welcome"
        sponsoredModel="m1"
        onClose={vi.fn()}
        onCompleted={vi.fn()}
        onOpenView={vi.fn()}
      />,
    );
  const openProjectStep = async (userAction) => {
    await screen.findByRole("dialog");
    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    await screen.findByText("项目与仓库", { selector: "h3" });
  };

  test("explains on the project step that a member cannot bind the shared project", async () => {
    apiMock.mockImplementation(async (path) => {
      if (path === "/api/projects") return [welcome];
      if (path === "/api/users") return [member];
      if (path === "/api/workflows") return [{ id: "generic-backend-delivery", name: "通用后端交付 LOOP", generic: true, nodes: [] }];
      return [];
    });
    writeMock.mockClear();
    const userAction = userEvent.setup();
    renderWizard();
    await openProjectStep(userAction);
    expect(screen.getByRole("note")).toHaveTextContent("只有它的 Owner 或平台管理员可以绑定仓库");
    const input = screen.getByPlaceholderText("https://github.com/owner/repo");
    await userAction.type(input, "https://github.com/team/repo");
    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    // Blocked here, not on the last step, and nothing was written.
    expect(await screen.findByText(/不能为它绑定仓库/)).toBeInTheDocument();
    expect(screen.queryByText("默认角色与 LOOP", { selector: "h3" })).toBeNull();
    expect(writeMock).not.toHaveBeenCalledWith("/api/repositories", expect.anything());
    expect(writeMock).not.toHaveBeenCalledWith("/api/repositories", expect.anything(), expect.anything());

    // "Create my own project" keeps the typed repository.
    await userAction.click(screen.getByRole("button", { name: "新建自己的项目并绑定" }));
    expect(screen.getByRole("tab", { name: /新建项目/ })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByPlaceholderText("https://github.com/owner/repo")).toHaveValue("https://github.com/team/repo");
    expect(screen.queryByRole("note")).toBeNull();
    apiMock.mockReset();
  });

  test("creating a project without binding a repository leaves the previous project's default behind", async () => {
    apiMock.mockImplementation(async (path) => {
      if (path === "/api/projects") return [welcome];
      if (path === "/api/users") return [member];
      if (path === "/api/repositories") return [{id: "previous-repo", projectId: welcome.id, name: "previous"}];
      if (path === "/api/workflows") return [{id:"generic-backend-delivery", name:"通用后端交付 LOOP", generic:true, nodes:[]}];
      return [];
    });
    writeMock.mockClear();
    const action = userEvent.setup();
    renderWizard();
    await openProjectStep(action);
    await action.click(screen.getByRole("tab", {name:/新建项目/}));
    await action.type(screen.getByPlaceholderText("例如：智能网关"), "new-workspace");
    await action.click(screen.getByRole("switch", {name:"添加或绑定代码仓库"}));
    await action.click(screen.getByRole("button", {name:"下一步"}));
    await action.click(screen.getByRole("button", {name:"完成接入"}));
    expect(await screen.findByText("快速接入已完成")).toBeInTheDocument();
    expect(writeMock).toHaveBeenCalledWith("/api/projects", expect.objectContaining({id:"new-workspace", defaultRepositoryId:""}), "PUT");
    apiMock.mockReset();
  });

  test("skipping the binding continues with the shared project and writes no repository", async () => {
    apiMock.mockImplementation(async (path) => {
      if (path === "/api/projects") return [welcome];
      if (path === "/api/users") return [member];
      if (path === "/api/workflows") return [{ id: "generic-backend-delivery", name: "通用后端交付 LOOP", generic: true, nodes: [] }];
      return [];
    });
    writeMock.mockClear();
    const userAction = userEvent.setup();
    renderWizard();
    await openProjectStep(userAction);
    await userAction.type(screen.getByPlaceholderText("https://github.com/owner/repo"), "https://github.com/team/repo");
    await userAction.click(screen.getByRole("button", { name: "跳过绑定，继续体验" }));
    await userAction.click(screen.getByRole("button", { name: "下一步" }));
    await screen.findByText("默认角色与 LOOP", { selector: "h3" });
    expect(screen.getByText("项目与仓库", { selector: "dt" }).parentElement)
      .toHaveTextContent("使用已有项目「LoopForge 体验项目」");
    expect(screen.queryByText(/绑定 repo/)).toBeNull();
    await userAction.click(screen.getByRole("button", { name: "完成接入" }));
    expect(await screen.findByText("快速接入已完成")).toBeInTheDocument();
    expect(writeMock.mock.calls.some(([path]) => path === "/api/repositories")).toBe(false);
    apiMock.mockReset();
  });
});

describe("QuickAccessWizard demo project name in English (#1851)", () => {
  test("the built-in demo project shows its English display name", async () => {
    const previousLang = document.documentElement.dataset.lang;
    document.documentElement.dataset.lang = "en";
    window.eval(readFileSync(path.resolve(process.cwd(), "../web/i18n-en.js"), "utf8"));
    window.eval(readFileSync(path.resolve(process.cwd(), "../web/i18n.js"), "utf8"));
    const welcome = {
      id: "welcome", key: "WELCOME", name: "LoopForge 体验项目", ownerId: 99,
      members: [{ userId: 1, role: "member" }], workflowId: "generic-backend-delivery",
    };
    const member = { ...user, isPlatformAdmin: false };
    const userAction = userEvent.setup();
    let view;
    try {
      apiMock.mockImplementation(async (path) => {
        if (path === "/api/projects") return [welcome];
        if (path === "/api/users") return [member];
        return [];
      });
      view = render(
        <QuickAccessWizard
          open
          user={member}
          projects={[welcome]}
          projectId="welcome"
          sponsoredModel="m1"
          onClose={vi.fn()}
          onCompleted={vi.fn()}
          onOpenView={vi.fn()}
        />,
      );
      await screen.findByRole("dialog");
      await userAction.click(screen.getByRole("button", { name: /下一步|Next/ }));
      await screen.findByText(/项目与仓库|Projects & repositories/, { selector: "h3" });
      // The preselected welcome project shows its English display name.
      await waitFor(() => expect(screen.getByText("LoopForge demo project")).toBeInTheDocument());
      // Any leftover raw demo name must be in a data-i18n-skip span (a name
      // shown as typed), never in a DOM-pass-translatable position.
      for (const node of screen.queryAllByText("LoopForge 体验项目")) {
        expect(node.closest("[data-i18n-skip]")).not.toBeNull();
      }
    } finally {
      view?.unmount();
      document.documentElement.dataset.lang = previousLang || "";
      apiMock.mockReset();
    }
  });
});
