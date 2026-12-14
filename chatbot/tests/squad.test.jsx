import React from "react";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  cleanup,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { Squad } from "../src/workspace/Squad";
import { SquadDialog } from "../src/workspace/SquadDialog";
beforeEach(() => {
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
});
afterEach(cleanup);
const initial = {
  issueId: "r",
  projectId: "p",
  revision: 1,
  canWrite: true,
  actorId: 9,
  userIds: [9],
  agentIds: ["a", "b"],
  people: [{ id: 9, name: "Ada" }],
  agents: [
    { id: "a", name: "Writer" },
    { id: "b", name: "Reviewer" },
  ],
  messages: [],
  tasks: [],
};
function host(data = initial, post) {
  const request = vi.fn(async (url, opts) => {
    if (url.includes("overview?"))
      return {
        items: [{ title: "Export", id: "r", number: 7 }],
        more: false,
        canWrite: true,
      };
    if (opts.method === "POST") return post(JSON.parse(opts.body));
    return data;
  });
  return {
    request,
    projects: [{ id: "p", name: "Project" }],
    active: "p",
    t: (z, e) => e,
    status: (x) => x,
    go: vi.fn(),
    squad: "r",
  };
}
test("room requests are scoped. Directed chat does not send a second task", async () => {
  const post = vi.fn(async () => ({
    ...initial,
    revision: 2,
    messages: [
      {
        id: "1",
        kind: "agent",
        name: "Reviewer",
        text: "Reviewed",
        createdAt: new Date().toISOString(),
      },
    ],
  }));
  const h = host(initial, post);
  render(<Squad host={h} />);
  fireEvent.change(await screen.findByLabelText("Send to"), {
    target: { value: "b" },
  });
  const input = screen.getByLabelText("Group message");
  fireEvent.change(input, { target: { value: "Review this" } });
  fireEvent.keyDown(input, { key: "Enter", shiftKey: true });
  expect(post).not.toHaveBeenCalled();
  fireEvent.click(screen.getByText("Ask"));
  await screen.findByText("Reviewed");
  expect(post).toHaveBeenCalledTimes(1);
  expect(post).toHaveBeenCalledWith({
    action: "ask",
    agentId: "b",
    text: "Review this",
    revision: 1,
  });
  expect(h.request.mock.calls[0][0]).toMatch(
    /^\/api\/projects\/p\/overview\?view=issues&id=r/,
  );
  expect(h.request.mock.calls[1][0]).toBe("/api/issues/r/squad");
});
test("no actions or stale messages remain on switching project", async () => {
  const h = host({
    ...initial,
    canWrite: false,
    messages: [{ kind: "human", id: "1", name: "Ada", text: "Confidential" }],
  });
  const { rerender } = render(<Squad host={h} />);
  await screen.findByText("Confidential");
  expect(screen.queryByLabelText("Group message")).toBeNull();
  expect(screen.queryByText("Assign task")).toBeNull();
  rerender(<Squad key="other" host={{ ...h, active: "other" }} />);
  expect(screen.queryByText("Confidential")).toBeNull();
});
test("conflict retains the draft and does not automatically resubmit", async () => {
  const post = vi.fn(async () => {
    throw Object.assign(new Error("conflict"), { status: 409 });
  });
  render(<Squad host={host(initial, post)} />);
  const input = await screen.findByLabelText("Group message");
  fireEvent.change(input, { target: { value: "Draft" } });
  fireEvent.click(screen.getByText("Send"));
  await screen.findByText(/Someone updated/);
  expect(input.value).toBe("Draft");
  expect(post).toHaveBeenCalledTimes(1);
});
test("an approval is scoped to the displayed result and revision", async () => {
  const task = {
    id: "t",
    agentId: "a",
    title: "Analyse",
    status: "review",
    output: "New finding",
  };
  const data = { ...initial, tasks: [task] };
  const post = vi.fn(async () => ({
    ...data,
    revision: 2,
    tasks: [{ ...task, status: "done" }],
  }));
  render(<Squad host={host(data, post)} />);
  fireEvent.click(await screen.findByText("Analyse"));
  await screen.findByText("New finding");
  expect(screen.getByText("Request changes").disabled).toBe(true);
  fireEvent.click(screen.getByText("Approve"));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({
      taskId: "t",
      action: "approve",
      text: "",
      revision: 1,
    }),
  );
  await screen.findByText("Done");
});
test("the reader can page backwards while new events arrive without losing messages", async () => {
  const now = new Date().toISOString();
  const message = (id) => ({
    id,
    name: "Ada",
    kind: "human",
    text: "Message " + id,
    createdAt: now,
  });
  const h = host({
    ...initial,
    hasMore: true,
    messages: [message("b"), message("c")],
  });
  const actual = h.request;
  h.request = vi.fn(async (url, opt) => {
    if (url.endsWith("?before=b"))
      return { messages: [message("a")], hasMore: false };
    if (opt.method === "POST")
      return {
        ...initial,
        revision: 2,
        messages: [message("c"), message("d")],
        hasMore: true,
      };
    return actual(url, opt);
  });
  render(<Squad host={h} />);
  fireEvent.click(await screen.findByText("Load earlier messages"));
  await screen.findByText("Message a");
  fireEvent.change(screen.getByLabelText("Group message"), {
    target: { value: "change" },
  });
  fireEvent.click(screen.getByText("Send"));
  await screen.findByText("Message d");
  expect(screen.getAllByText(/^Message /).map((x) => x.textContent)).toEqual([
    "Message a",
    "Message b",
    "Message c",
    "Message d",
  ]);
  expect(screen.queryByText("Load earlier messages")).toBeNull();
});
test("the board distinguishes a waiting step from an active one", async () => {
  const h = host({
    ...initial,
    tasks: [
      {
        id: "t",
        status: "running",
        runStatus: "waiting",
        runId: "run1",
        title: "Verify",
      },
    ],
  });
  render(<Squad host={h} />);
  fireEvent.click(await screen.findByText("Action needed"));
  fireEvent.click(screen.getByText("Resolve waiting step"));
  expect(h.go).toHaveBeenCalledWith("run", "run1");
});

test("empty project creates only the chosen private role before explicit team save", async () => {
  const room = {
    ...initial,
    agents: [],
    agentIds: [],
    userIds: [],
    revision: 0,
  };
  const post = vi.fn(async (cmd) => ({
    ...room,
    userIds: cmd.userIds,
    agentIds: cmd.agentIds,
    revision: 1,
  }));
  const h = host(room, post);
  const usual = h.request;
  let created;
  h.request = vi.fn(async (path, opts) => {
    if (path !== "/api/agents") return usual(path, opts);
    expect(opts.method).toBe("PUT");
    created = JSON.parse(opts.body);
    return created;
  });
  render(<Squad host={h} />);
  fireEvent.click(await screen.findByText("Create squad"));
  expect(created).toBeUndefined();
  fireEvent.click(await screen.findByText(/Create Requirements analyst/));
  await screen.findByText("Requirements analyst");
  expect(created).toMatchObject({
    name: "Requirements analyst",
    projectId: "p",
    shared: false,
  });
  expect(created.id).toMatch(/^role-[a-f0-9]{32}$/);
  expect(post).not.toHaveBeenCalled();
  fireEvent.click(screen.getByText("Join and save"));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({
      action: "team",
      revision: 0,
      userIds: [9],
      agentIds: [created.id],
    }),
  );
});

test("a failed starter role creation leaves the squad unchanged", async () => {
  const h = host({ ...initial, agents: [], agentIds: [], userIds: [] });
  const usual = h.request;
  h.request = vi.fn((path, opts) =>
    path === "/api/agents"
      ? Promise.reject(new Error("offline"))
      : usual(path, opts),
  );
  render(<Squad host={h} />);
  fireEvent.click(await screen.findByText("Create squad"));
  fireEvent.click(await screen.findByText(/Create Quality reviewer/));
  await screen.findByText(/Could not confirm creation/);
  expect(h.request.mock.calls.some(([, o]) => o.method === "POST")).toBe(false);
});

const coordinatedRoom = {
  ...initial,
  autoHandoff: true,
  tasks: [
    {
      id: "draft",
      title: "Draft charter",
      status: "review",
      output: "Draft submitted",
      agentId: "a",
    },
    {
      id: "check",
      title: "Check charter",
      status: "blocked",
      dependsOn: ["draft"],
      agentId: "b",
      description: "Check the metrics",
    },
  ],
  handoffs: { draft: { taskId: "check", digest: "actor-scope", others: 1 } },
};

test("PM handoff is opt-in and enabling it does not start work", async () => {
  const post = vi.fn(async () => ({ ...coordinatedRoom, revision: 2 }));
  render(<Squad host={host(initial, post)} />);
  const toggle = await screen.findByRole("switch", { name: "PM handoff" });
  expect(toggle.getAttribute("aria-checked")).toBe("false");
  fireEvent.click(toggle);
  await screen.findByText("Awaiting review · Draft charter");
  expect(toggle.getAttribute("aria-checked")).toBe("true");
  expect(post).toHaveBeenCalledTimes(1);
  expect(post).toHaveBeenCalledWith({
    action: "coordinate",
    enabled: true,
    revision: 1,
  });
});

test("PM dispatch requires approval of the displayed role and scoped target", async () => {
  const post = vi.fn(async () => ({
    ...coordinatedRoom,
    revision: 2,
    handoffs: {},
    tasks: [],
  }));
  render(<Squad host={host(coordinatedRoom, post)} />);
  fireEvent.click(await screen.findByText("Awaiting review · Draft charter"));
  await screen.findByText("PM recommends Reviewer");
  expect(screen.getByText(/1 other AI task will unlock/)).toBeDefined();
  expect(post).not.toHaveBeenCalled();
  const approve = screen.getByText("Approve and start next");
  fireEvent.click(approve);
  fireEvent.click(approve);
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1));
  expect(post).toHaveBeenCalledWith({
    action: "approve_next",
    taskId: "draft",
    nextTaskId: "check",
    handoffDigest: "actor-scope",
    text: "",
    revision: 1,
  });
});

test("approve only preserves the manual path even in PM mode", async () => {
  const post = vi.fn(async () => ({ ...initial, revision: 2 }));
  render(<Squad host={host(coordinatedRoom, post)} />);
  fireEvent.click(await screen.findByText("Draft charter"));
  fireEvent.click(await screen.findByText("Approve only"));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({
      action: "approve",
      taskId: "draft",
      text: "",
      revision: 1,
    }),
  );
});

test("a reader sees PM status without launch or toggle controls", async () => {
  render(<Squad host={host({ ...coordinatedRoom, canWrite: false })} />);
  fireEvent.click(await screen.findByText("Draft charter"));
  await screen.findByText("Draft submitted");
  expect(screen.queryByRole("switch")).toBeNull();
  expect(screen.queryByText("Approve and start next")).toBeNull();
  expect(screen.queryByText("Approve only")).toBeNull();
});

test("a changed PM preview requires a fresh review before launch", async () => {
  const props = {
    host: host(),
    editor: { kind: "detail", taskId: "draft" },
    busy: false,
    save: vi.fn(async () => true),
    close: vi.fn(),
  };
  const { rerender } = render(
    <SquadDialog {...props} room={coordinatedRoom} />,
  );
  const updated = {
    ...coordinatedRoom,
    handoffs: { draft: { taskId: "check", digest: "new-scope" } },
  };
  rerender(<SquadDialog {...props} room={updated} />);
  await screen.findByText(/The handoff changed/);
  expect(
    screen.getByText("Approve and start next").closest("fieldset").disabled,
  ).toBe(true);
  expect(props.save).not.toHaveBeenCalled();
  fireEvent.click(screen.getByText("Reload"));
  fireEvent.click(screen.getByText("Approve and start next"));
  await waitFor(() =>
    expect(props.save).toHaveBeenCalledWith(
      expect.objectContaining({
        action: "approve_next",
        handoffDigest: "new-scope",
      }),
    ),
  );
});
