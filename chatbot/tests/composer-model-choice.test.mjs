import { beforeEach, describe, expect, test } from "vitest";
import {
  draftConnection,
  readModelChoice,
  writeModelChoice,
} from "../src/composer-preferences.js";

describe("composer model choice", () => {
  beforeEach(() => localStorage.clear());

  test("keeps the connection next to the model it came from", () => {
    writeModelChoice("opencode", { model: "mock-model-b", effort: "high", connection: "mock B" });
    expect(readModelChoice("opencode")).toEqual({ model: "mock-model-b", effort: "high", connection: "mock B" });
  });

  test("reads an old or broken entry as no choice", () => {
    localStorage.setItem("loopforge.assistant.choice.opencode", "{not json");
    expect(readModelChoice("opencode")).toBeNull();
    expect(readModelChoice("")).toBeNull();
  });

  test("a new conversation pre-selects the connection of the model it restores", () => {
    const remembered = { model: "opencode:mock-model-b", effort: "high", connection: "mock B" };
    expect(draftConnection("opencode:mock-model-b", remembered, (id) => id.replace(/^opencode:/, "")))
      .toBe("mock B");
  });

  test("a pinned model that is not the remembered one keeps the default connection", () => {
    const remembered = { model: "mock-model-b", effort: "", connection: "mock B" };
    // The pinned model belongs to another connection; carrying mock B over would
    // have sent a model that connection may not serve.
    expect(draftConnection("mock-model", remembered)).toBe("");
  });

  test("a model that fell back to the list keeps the default connection", () => {
    const remembered = { model: "retired-model", effort: "", connection: "mock B" };
    expect(draftConnection("", remembered)).toBe("");
  });

  test("a remembered model without a connection keeps the default", () => {
    expect(draftConnection("mock-model", { model: "mock-model", effort: "", connection: "" })).toBe("");
  });
});
