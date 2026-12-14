import { test } from "vitest";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { mentionAt, insertMention } from "../src/mentions.js";
import {
  operationValidation,
  reviewedOperation,
  sessionWithDraftReceipt,
  operationSummary,
  operationError,
  repositoryIds,
  operationReferenceLookups,
  operationReferenceProject,
} from "../src/operations.js";
import { actionName } from "../src/platform.js";
import { collectArtifacts } from "../src/api.js";

test("mentions replace only the active token and retain the surrounding user text", () => {
  const text = "请参考@排版继续分析";
  const range = mentionAt(text, 6);
  assert.deepEqual(range, { start: 3, end: 6, query: "排版" });
  assert.deepEqual(insertMention(text, range, { name: "排版 LOOP" }), {
    text: "请参考@排版 LOOP 继续分析",
    caret: 12,
  });
  assert.equal(mentionAt("mail@example.com", 16), null);
  assert.equal(mentionAt("@排版 LOOP 后续", 10, [{ name: "排版 LOOP" }]), null);
  assert.deepEqual(
    mentionAt("@排版 LOOP 后续 @角", 14, [{ name: "排版 LOOP" }]),
    { start: 12, end: 14, query: "角" },
  );
});
const draft = {
  tool: "issues_import_tapd",
  body: {
    projectId: "p",
    url: "https://tapd.example/story/1",
    repositoryIds: [],
  },
};
test("TAPD import requires the target project, link and an explicit repository", () => {
  assert.match(operationValidation(draft), /代码仓库/);
  assert.match(
    operationValidation({ ...draft, body: { ...draft.body, url: 123 } }),
    /链接/,
  );
  assert.match(
    operationValidation({ ...draft, body: { url: "url" } }),
    /目标项目/,
  );
  assert.equal(
    operationValidation({
      ...draft,
      body: { ...draft.body, repositoryId: "r" },
    }),
    "",
  );
  assert.deepEqual(
    repositoryIds({ repositoryId: " r ", repositoryIds: ["r", "", null] }),
    ["r"],
  );
});
test("confirmation applies only the reviewed repository change, leaving the original draft untouched", () => {
  const reviewed = reviewedOperation(draft, {
    expected: {
      body: { url: draft.body.url, repositoryIds: [], projectId: "p" },
      tool: draft.tool,
    },
    bodyPatch: { repositoryIds: ["r"], projectId: "another" },
  });
  assert.equal(reviewed.body.projectId, "p");
  assert.deepEqual(reviewed.body.repositoryIds, ["r"]);
  assert.deepEqual(draft.body.repositoryIds, []);
  assert.throws(() => reviewedOperation(draft), /代码仓库/);
  assert.throws(
    () =>
      reviewedOperation(
        { ...draft, body: { ...draft.body, projectId: "changed" } },
        { expected: draft, bodyPatch: { repositoryIds: ["r"] } },
      ),
    /已更新/,
  );
});
test("a receipt preserves a sibling card's result and recognizes a replaced message", () => {
  const first = { tool: "issues_save", body: { title: "需求一" } };
  const second = { tool: "issues_save", body: { title: "需求二" } };
  const receipt = { ...first, saved: true, savedResult: { id: "i1" } };
  const sibling = { ...second, saved: true, savedResult: { id: "i2" } };
  const withCards = (drafts) => ({
    id: "s1",
    messages: [{ role: "assistant", content: JSON.stringify({ message: "请确认", drafts }) }],
  });
  const original = withCards([first, second]);
  const latest = withCards([first, sibling]);
  const updated = sessionWithDraftReceipt(original, latest, 0, 0, receipt);
  assert.deepEqual(JSON.parse(updated.messages[0].content).drafts, [receipt, sibling]);
  latest.messages[0].content = "这张草稿已移除";
  assert.throws(() => sessionWithDraftReceipt(original, latest, 0, 0, receipt), /草稿已更改/);
});
test("operation summaries identify the action, real project and target instead of a generic platform operation", () => {
  const summary = operationSummary(
    { ...draft, body: { ...draft.body, repositoryIds: ["r"] } },
    {
      projects: [{ id: "p", name: "Payments" }],
      references: [{ type: "repository", id: "r", name: "后台仓库" }],
    },
  );
  assert.equal(summary.title, "导入 TAPD 需求");
  assert.deepEqual(summary.fields.slice(0, 3), [
    ["项目", "Payments"],
    ["TAPD 链接", draft.body.url],
    ["代码仓库", "后台仓库"],
  ]);
  assert.equal(actionName("mcp_servers_save"), "保存MCP 服务");
  assert.equal(actionName("unknown_tool"), "执行 unknown_tool");
  assert.equal(
    operationError('{"error":"请至少选择一个代码仓库"}'),
    "请至少选择一个代码仓库",
  );
  assert.equal(operationError("连接失败"), "连接失败");
});
test("a new project drafted inside another project's chat is not shown as belonging to it", () => {
  const projects = [{ id: "skillhub", name: "SkillHub" }];
  // Drafts stored before the fix still carry the session project in the body.
  for (const body of [
    { id: "okr", name: "OKR系统" },
    { id: "okr", name: "OKR系统", projectId: "skillhub" },
  ]) {
    const summary = operationSummary(
      { tool: "projects_save", body },
      { projects, projectId: "skillhub" },
    );
    assert.equal(
      summary.fields.find(([label]) => label === "项目"),
      undefined,
    );
    assert.deepEqual(summary.fields.slice(0, 2), [
      ["名称", "OKR系统"],
      ["目标", "okr"],
    ]);
    assert.match(summary.effect, /新建一个独立项目/);
  }
  assert.match(
    operationSummary(
      { tool: "projects_save", body: { id: "skillhub", name: "SkillHub" } },
      { projects, projectId: "skillhub" },
    ).effect,
    /修改这个项目/,
  );
  // A new project is bound to the generic backend LOOP unless one is chosen;
  // the card says so, so the reply cannot claim "not bound".
  const sopOf = (body, references = []) =>
    operationSummary({ tool: "projects_save", body }, { projects, references, projectId: "skillhub" })
      .fields.find(([label]) => label === "LOOP")?.[1];
  assert.equal(sopOf({ id: "okr", name: "OKR系统" }), "通用后端交付 LOOP（默认）");
  assert.equal(
    sopOf({ id: "okr", name: "OKR系统" }, [{ type: "sop", id: "generic-backend-delivery", name: "通用后端交付 LOOP（LoopForge）" }]),
    "通用后端交付 LOOP（LoopForge）（默认）",
  );
  assert.equal(
    sopOf({ id: "okr", name: "OKR系统", workflowId: "generic-frontend-delivery" }, [{ type: "sop", id: "generic-frontend-delivery", name: "通用前端交付 LOOP" }]),
    "通用前端交付 LOOP",
  );
  assert.equal(sopOf({ id: "skillhub", name: "SkillHub" }), undefined);
  // Project-scoped resources still show the session project.
  assert.deepEqual(
    operationSummary(
      { tool: "agents_save", body: { id: "a", name: "A" } },
      { projects, projectId: "skillhub" },
    ).fields[0],
    ["项目", "SkillHub"],
  );
});
test("every write tool's card shows the chat's project only for project resources", () => {
  // The scope table lives with the backend guard test, so a tool classified
  // there (and a new global tool) cannot drift from what the card shows.
  const goTest = readFileSync(
    resolve(process.cwd(), "../internal/httpapi/assistant_draft_scope_test.go"),
    "utf8",
  );
  const scopes = [...goTest.matchAll(/^\s*"([a-z_]+)":\s*"(global|project|none)",$/gm)];
  assert.ok(scopes.length > 10, "scope table not found");
  const projects = [{ id: "skillhub", name: "SkillHub" }];
  for (const [, tool, scope] of scopes) {
    if (scope === "none") continue;
    for (const body of [
      { id: "x", name: "X" },
      { id: "x", name: "X", projectId: "skillhub" },
    ]) {
      const row = operationSummary(
        { tool, body },
        { projects, projectId: "skillhub" },
      ).fields.find(([label]) => label === "项目");
      if (scope === "global") assert.equal(row, undefined, tool);
      else assert.deepEqual(row, ["项目", "SkillHub"], tool);
    }
  }
});
test("a requirement saved without a LOOP says so instead of naming the LOOP it drops", () => {
  const references = [{ type: "sop", id: "wf", name: "后端交付 LOOP" }];
  const sopOf = (body) =>
    operationSummary(
      {
        tool: "issues_save",
        body: { projectId: "p", title: "导出 CSV", ...body },
      },
      { references },
    ).fields.find(([label]) => label === "LOOP")?.[1];
  assert.equal(sopOf({ sopMode: "none", workflowId: "wf" }), "不使用 LOOP");
  assert.equal(sopOf({ workflowId: "wf" }), "后端交付 LOOP");
  assert.equal(sopOf({}), "不使用 LOOP");
  assert.equal(sopOf({ workflowId: " " }), "不使用 LOOP");
  for (const body of [
    { id: "existing" }, { kind: "issue" }, { source: "gongfeng" },
    { sopMode: "sop" }, { playbookId: "chosen" },
    { sopBindings: [{ workflowId: "wf" }] },
  ]) assert.equal(sopOf(body), undefined);
});

test("a requirement card shows the title it saves, not a name the model added", () => {
  // Issues have no name field: PUT /api/issues stores the title and drops "name".
  const draft = {
    tool: "issues_save",
    body: { id: "sw-currency-round", name: "sw-currency-round", projectId: "p", title: "货币金额按币种精度取整" },
  };
  const fields = Object.fromEntries(operationSummary(draft, { projects: [] }).fields);
  assert.equal(fields["名称"], "货币金额按币种精度取整");
  const [card] = collectArtifacts({ messages: [{ role: "assistant", content: JSON.stringify({ message: "", drafts: [draft] }) }] })
    .filter((a) => a.kind === "operation");
  assert.equal(card.name, "货币金额按币种精度取整");
  // Other resources are still named by their name field.
  const loop = { tool: "workflows_save", body: { id: "wf", name: "后端交付", title: "ignored" } };
  assert.equal(Object.fromEntries(operationSummary(loop, { projects: [] }).fields)["名称"], "后端交付");
});

test("confirmation cards name the LOOP, repositories and target instead of internal IDs", () => {
  const projects = [{ id: "unitkit", name: "unitkit 走查" }];
  const references = [
    { type: "sop", id: "sop-mx2wdu0t-00nl", name: "后端交付 LOOP" },
    { type: "repository", id: "repo-1796", name: "loopforge-sweep" },
    { type: "issue", id: "gh-repo-1796-3", name: "wrap_words 遇到超长单词应强制断行" },
    { type: "run", id: "run-1", name: "缺陷修复 LOOP · run-1" },
  ];
  const fields = (draft) =>
    Object.fromEntries(
      operationSummary(draft, { projects, references, projectId: "unitkit" }).fields,
    );
  // Editing a synced requirement: the LOOP and repository are names, and the
  // target that only repeats the title is dropped.
  const edit = fields({
    tool: "issues_save",
    body: {
      id: "gh-repo-1796-3",
      projectId: "unitkit",
      title: "wrap_words 遇到超长单词应强制断行",
      repositoryId: "repo-1796",
      workflowId: "sop-mx2wdu0t-00nl",
    },
  });
  assert.equal(edit["LOOP"], "后端交付 LOOP");
  assert.equal(edit["代码仓库"], "loopforge-sweep");
  assert.equal(edit["目标"], undefined);
  // Dispatching a requirement names it.
  assert.equal(
    fields({ tool: "issues_dispatch", path: { id: "gh-repo-1796-3" }, body: { projectId: "unitkit" } })["目标"],
    "wrap_words 遇到超长单词应强制断行",
  );
  assert.equal(
    fields({ tool: "runs_approve", path: { id: "run-1" }, body: { nodeId: "accept" } })["目标"],
    "缺陷修复 LOOP · run-1",
  );
  // Unknown IDs still show, so nothing disappears from the card.
  assert.equal(
    fields({ tool: "issues_dispatch", path: { id: "issue-9" }, body: { workflowId: "sop-x" } })["目标"],
    "issue-9",
  );
  assert.equal(
    fields({ tool: "issues_dispatch", path: { id: "issue-9" }, body: { workflowId: "sop-x" } })["LOOP"],
    "sop-x",
  );
  // The clarification a dispatch hands to the LOOP is shown before confirming.
  assert.equal(
    fields({ tool: "issues_dispatch", path: { id: "issue-9" }, body: { clarification: "问：按用户还是 IP？\n答：按用户" } })["澄清结论"],
    "问：按用户还是 IP？\n答：按用户",
  );
  assert.equal(
    fields({ tool: "issues_save", body: { title: "x", clarification: "ignored" } })["澄清结论"],
    undefined,
  );
  // An existing project's target is its name.
  assert.equal(
    fields({ tool: "projects_save", path: { id: "unitkit" }, body: { description: "x" } })["目标"],
    "unitkit 走查",
  );
});

test("the card looks up only the IDs it shows, in the draft's project", () => {
  assert.deepEqual(
    operationReferenceLookups({
      tool: "issues_save",
      body: {
        id: "i1",
        workflowId: " sop-1 ",
        repositoryIds: ["r1", "r2"],
        repositoryId: "r1",
      },
    }),
    [
      { type: "sop", id: "sop-1" },
      { type: "repository", id: "r1" },
      { type: "repository", id: "r2" },
      { type: "issue", id: "i1" },
    ],
  );
  // TAPD import loads its own repository choices.
  assert.deepEqual(
    operationReferenceLookups({ tool: "issues_import_tapd", body: { repositoryIds: ["r1"] } }),
    [],
  );
  assert.deepEqual(operationReferenceLookups({ tool: "runs_reject", path: { id: "run-1" } }), [
    { type: "run", id: "run-1" },
  ]);
  assert.deepEqual(operationReferenceLookups(null), []);
  assert.equal(operationReferenceProject({ tool: "issues_save", body: { projectId: "p2" } }, "p1"), "p2");
  assert.equal(operationReferenceProject({ tool: "issues_dispatch", path: { id: "i" } }, "p1"), "p1");
  // A project save is not inside a project; its LOOP is named from the chat's.
  assert.equal(operationReferenceProject({ tool: "projects_save", body: { projectId: "p2" } }, "p1"), "p1");
});

test("a run card names the LOOP and the node from the conversation's loaded run", () => {
  const runs = [
    {
      id: "run-17960233",
      workflowSnapshot: {
        name: "后端交付 LOOP",
        nodes: [
          { id: "test", name: "测试验证" },
          { id: "accept", name: "人工验收" },
        ],
      },
    },
  ];
  const fields = (draft) =>
    Object.fromEntries(operationSummary(draft, { projectId: "unitkit", runs }).fields);
  assert.deepEqual(
    fields({ tool: "runs_approve", path: { id: "run-17960233" }, body: { nodeId: "accept" } }),
    { 项目: "unitkit", 目标: "后端交付 LOOP · run-17960233", 节点: "人工验收" },
  );
  // A run outside the conversation keeps its IDs (or a looked-up name).
  assert.deepEqual(
    fields({ tool: "runs_reject", path: { id: "run-other" }, body: { nodeId: "accept" } }),
    { 项目: "unitkit", 目标: "run-other", 节点: "accept" },
  );
});

test("a requirement draft is shown by the title it will be saved with", () => {
  // issues_save persists `title`; models sometimes add an ignored `name`
  // (often the requirement ID), which the card must not present as its name.
  const summary = operationSummary(
    {
      tool: "issues_save",
      body: {
        id: "ledger-summary",
        name: "ledger-summary",
        title: "按分类汇总支出并校验 CSV 导入",
        projectId: "ledger",
      },
    },
    { projects: [{ id: "ledger", name: "家庭账本" }] },
  );
  assert.deepEqual(summary.fields.slice(0, 3), [
    ["项目", "家庭账本"],
    ["名称", "按分类汇总支出并校验 CSV 导入"],
    ["目标", "ledger-summary"],
  ]);
  // Other resources keep their name.
  assert.deepEqual(
    operationSummary({
      tool: "agents_save",
      body: { id: "rev", name: "独立评审", title: "x" },
    }).fields[0],
    ["名称", "独立评审"],
  );
});
test("a requirement save card shows the priority it will store", () => {
  const priorityOf = (priority) =>
    operationSummary(
      { tool: "issues_save", body: { id: "i1", title: "登录", priority } },
      { projectId: "p" },
    ).fields.find(([label]) => label === "优先级")?.[1];
  assert.equal(priorityOf("high"), "高");
  assert.equal(priorityOf("URGENT"), "紧急");
  // A value the platform does not know is shown as written, not hidden.
  assert.equal(priorityOf("P1"), "P1");
  assert.equal(priorityOf(undefined), undefined);
  assert.equal(
    operationSummary(
      { tool: "projects_save", body: { id: "p", name: "P", priority: "high" } },
      { projectId: "p" },
    ).fields.find(([label]) => label === "优先级"),
    undefined,
  );
});
