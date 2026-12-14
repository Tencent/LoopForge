import test from "node:test";
import { resourcesModule } from "../lib/load-settings.mjs";
import assert from "node:assert/strict";
import { loadApp, settle } from "../lib/load-app.mjs";

test("resource inventory distinguishes queued work and releases a whole sampled sandbox only after confirmation", async (t) => {
  const app = await loadApp();
  t.after(app.close);
  resourcesModule(app.context);
  const endpoint = "/api/runners/mine/resources";
  const { document, router } = app;
  router.get("/api/runners", [
    { id: "mine", name: "Own", ownerUserId: 1, status: "online" },
    { id: "other", name: "Shared", ownerUserId: 2, status: "online" },
  ]);
  router.get("/api/runners/default", {
    platformRunner: { name: "Platform", status: "online" },
  });
  router.post("/api/runners/bind-codes", {
    code: "BIND",
    expiresAt: "2099-01-01T00:00:00Z",
  });
  router.get(endpoint, {
    machine: {
      at: "2026-01-01T10:00:00Z",
      cores: 4,
      workspaces: [
        {
          runId: "run-a",
          exists: true,
          containers: [
            {
              id: "a",
              name: "<img onerror=bad>",
              state: "running",
              memory: 1024,
            },
            { id: "b", name: "browser", state: "exited" },
          ],
        },
        {
          runId: "run-b",
          busy: true,
          containers: [{ id: "c", name: "busy", state: "running" }],
        },
        { runId: "run-c", exists: true, containers: [] },
      ],
    },
    runs: {
      "run-a": {
        revision: 3,
        task: "queued",
        release: true,
        lastUsed: "2026-01-01T08:00:00Z",
      },
      "run-b": { task: "running" },
      "run-c": { failure: "limit" },
    },
    tasks: { queued: 1, running: 1 },
    limit: 8,
  });
  router.post(endpoint, { outcome: "completed" });
  await app.evaluate("state.currentUser={id:1};refreshRunners()");
  const find = (s) => document.querySelector(s);
  assert.equal(find('[data-resources="other"]'), null);
  find('[data-resources="mine"]').click();
  await settle(5);
  assert.match(find("#runnerResources").textContent, /1 \/ 8/);
  assert.equal(find("#runnerResources img"), null);
  assert.equal(find('[data-pick="run-b"]').disabled, true);
  find('[data-rc="select"]').click();
  await settle(2);
  assert.equal(find('[data-pick="run-a"]').checked, true);
  find('[data-rc="bulk"] [data-rc="release"]').click();
  await settle(3);
  const posts = () =>
    router.calls.filter((c) => c.method === "POST" && c.path === endpoint);
  assert.equal(posts().length, 0);
  find("#confirmOkBtn").click();
  await settle(6);
  assert.deepEqual(
    posts().map((c) => c.body),
    [
      {
        action: "release",
        runId: "run-a",
        revision: 3,
        ids: ["a", "b"],
        confirm: "",
      },
    ],
  );
  find('[data-rc="workspaces"]').click();
  await settle(2);
  assert.match(find("#runnerResources").textContent, /归档超限/);
  find('[data-rc="close"]').click();
  assert.equal(find("#runnerResources").hidden, true);
});

test("closing or switching machines invalidates a disk scan and clears selections", async (t) => {
  const app = await loadApp();
  t.after(app.close);
  resourcesModule(app.context);
  const find = (s) => app.document.querySelector(s);
  const { router } = app;
  let resolve;
  const old = new Promise((done) => {
    resolve = done;
  });
  const sample = (runId) => ({
    machine: {
      at: new Date().toISOString(),
      cores: 4,
      workspaces: [
        { runId, containers: [{ id: runId, name: runId, state: "running" }] },
      ],
    },
    runs: { [runId]: { revision: 1, release: true } },
  });
  router.get("/api/runners/resource-machines", [
    { id: "a", status: "online" },
    { id: "b", status: "online" },
  ]);
  router.get("/api/runners/a/resources", (call) =>
    call.search ? old : sample("run-a"),
  );
  router.get("/api/runners/b/resources", sample("run-b"));
  app.evaluate(
    'document.getElementById("runnersView").insertAdjacentHTML("afterbegin",\'<button id="inspect" data-resources="">open</button>\')',
  );
  find("#inspect").click();
  await settle(6);
  find('[data-rc="select"]').click();
  await settle(2);
  find('[data-rc="sizes"]').click();
  await settle(2);
  const scan = router.calls.find((c) => c.search === "?sizes=1");
  assert.ok(scan);
  const select = find('[data-rc="machine"]');
  select.value = "b";
  select.dispatchEvent(new app.window.Event("change", { bubbles: true }));
  await settle(5);
  assert.equal(scan.options.signal.aborted, true);
  resolve(sample("run-stale"));
  await settle(4);
  assert.ok(find('[data-pick="run-b"]'));
  assert.equal(find('[data-pick="run-b"]').checked, false);
  assert.equal(find('[data-pick="run-stale"]'), null);
  find('[data-rc="close"]').click();
  assert.equal(find("#runnerResources").hidden, true);
});

test("an offline machine still shows its scoped cleanup history", async (t) => {
  const app = await loadApp();
  t.after(app.close);
  resourcesModule(app.context);
  app.router.get("/api/runners/resource-machines", [
    { id: "machine", status: "offline" },
  ]);
  app.router.get(
    "/api/runners/machine/resources",
    { error: "Runner offline" },
    503,
  );
  app.router.get("/api/runners/machine/resources?history=1", [
    { runId: "run-previous", action: "release", outcome: "completed" },
  ]);
  app.evaluate(
    'document.getElementById("runnersView").insertAdjacentHTML("afterbegin",\'<button id="inspect" data-resources="">open</button>\')',
  );
  app.document.querySelector("#inspect").click();
  await settle(8);
  assert.match(
    app.document.querySelector("#runnerResources").textContent,
    /run-previous/,
  );
  assert.equal(
    app.document.querySelector("#runnerResources [data-rc=discard]"),
    null,
  );
});
