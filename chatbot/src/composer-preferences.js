import { useRef, useState } from "react";

const prefix = "loopforge.assistant.";

export function readComposerPreference(name) {
  try {
    return localStorage.getItem(prefix + name);
  } catch {
    return null;
  }
}

export function writeComposerPreference(name, value) {
  try {
    if (value === null) localStorage.removeItem(prefix + name);
    else localStorage.setItem(prefix + name, value);
    return true;
  } catch {
    return false;
  }
}

// Each conversation or draft has its own key. Keep choices in memory when
// browser storage is unavailable so switching away still preserves them.
export function useComposerOptions(userId) {
  const unsaved = useRef(new Map());
  const [, refresh] = useState(0);
  const keyFor = (scope) => `conversation.${userId}.${scope}`;

  function readOptions(scope) {
    if (userId == null) return {};
    const key = keyFor(scope);
    try {
      return JSON.parse(unsaved.current.get(key) ?? readComposerPreference(key)) || {};
    } catch {
      return {};
    }
  }

  function saveOptions(scope, value) {
    if (userId == null) return;
    const key = keyFor(scope);
    if (writeComposerPreference(key, value === null ? null : JSON.stringify(value)))
      unsaved.current.delete(key);
    else
      unsaved.current.set(key, JSON.stringify(value));
    refresh((version) => version + 1);
  }

  return { readOptions, saveOptions };
}

// The composer remembers the model a CLI last ran and the connection that model
// came from. A connection is the account a turn bills, so the pair travels
// together: keeping only the model is what opened a new conversation on the
// model of one connection and the default connection of another.
export function readModelChoice(executor) {
  if (!executor) return null;
  try {
    const parsed = JSON.parse(readComposerPreference(`choice.${executor}`) || "null");
    return parsed && typeof parsed === "object" ? parsed : null;
  } catch {
    return null;
  }
}

export function writeModelChoice(executor, choice) {
  if (!executor) return;
  writeComposerPreference(`choice.${executor}`, JSON.stringify({
    model: choice.model || "",
    effort: choice.effort ?? null,
    connection: choice.connection || "",
  }));
}

// draftConnection says which connection a new conversation may pre-select. The
// model itself is restored by the existing `model.<executor>` preference and
// checked against the live catalog, so the connection only comes back when the
// model it was paired with is the same one that preference names. A retired
// model therefore takes its connection with it instead of leaving the composer
// on a connection that never served the fallback model.
export function draftConnection(model, remembered, normalize = (id) => id) {
  if (!model || !remembered?.model || !remembered.connection) return "";
  return normalize(model) === normalize(remembered.model) ? remembered.connection : "";
}
