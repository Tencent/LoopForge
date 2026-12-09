// @vitest-environment node
import { test } from "vitest";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const styles = readFileSync(new URL("../src/styles.css", import.meta.url), "utf8");
const app = readFileSync(new URL("../src/App.jsx", import.meta.url), "utf8");

function rule(selector, source = styles) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\>]/g, "\\$&");
  const match = source.match(new RegExp(`(?:^|\\n)\\s*${escaped}\\s*\\{([^}]*)\\}`));
  assert.ok(match, `missing rule for ${selector}`);
  return match[1];
}

function ruleWith(selector, marker) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\>]/g, "\\$&");
  const match = styles.match(new RegExp(`\\n${escaped}\\s*\\{([^}]*${marker}[^}]*)\\}`));
  assert.ok(match, `missing ${selector} rule with ${marker}`);
  return match[1];
}

function mediaBlock(query) {
  const start = styles.indexOf(`@media (${query})`);
  assert.notEqual(start, -1, `missing @media (${query})`);
  let depth = 0;
  for (let i = styles.indexOf("{", start); i < styles.length; i += 1) {
    if (styles[i] === "{") depth += 1;
    if (styles[i] === "}" && --depth === 0) return styles.slice(start, i + 1);
  }
  throw new Error(`unterminated @media (${query})`);
}

test("the title button has no fixed 450px cap and ellipsizes", () => {
  const button = rule(".conversation-title > button");
  assert.doesNotMatch(button, /max-width/);
  assert.match(button, /text-overflow:\s*ellipsis/);
  assert.match(rule(".conversation-title > button.title-typing"), /text-overflow:\s*clip/);
  assert.doesNotMatch(styles, /\.conversation-title[^{]*\{[^}]*max-width:\s*450px/);
});

test("the title segment floor counts its own parts and is capped by the header actions' icon floor", () => {
  const segment = ruleWith(".conversation-title", "--title-reserve");
  assert.match(segment, /--title-reserve:\s*150px/);
  assert.match(segment, /--title-siblings:\s*calc\(\s*19px \+ var\(--title-chip\) \+ var\(--title-rename\) \+ var\(--title-engine\)\s*\)/);
  assert.match(rule(".conversation-title:has(> .conversation-status-chip)"), /--title-chip:\s*57px/);
  assert.match(rule(".conversation-title:has(> .icon-button)"), /--title-rename:\s*27px/);
  assert.match(rule(".conversation-title:has(> .conversation-engine)"), /--title-engine:\s*105px/);
  assert.match(rule(".conversation-title:has(> .conversation-visibility)"), /--title-badge:\s*65px/);
  const floor = rule(".conversation-title:not(:empty)");
  assert.match(floor, /clamp\(0px,\s*\(var\(--title-fit\) - 320px\) \* 1000,\s*var\(--title-badge\)\)/);
  assert.match(floor, /calc\(100% - var\(--header-actions-floor\)\)/);
  assert.doesNotMatch(floor, /50%/);
  assert.match(ruleWith(".conversation-header", "--header-actions-floor"), /--header-actions-floor:\s*calc\(\s*46px/);
  for (const [entry, value] of [
    [".header-actions .machine-context", "--actions-machine: 33px"],
    [".header-actions > .conversation-project-anchor", "--actions-project: 33px"],
    [".header-actions > .knowledge-picker", "--actions-knowledge: 27px"],
    [".header-actions .sandbox-context", "--actions-sandbox: 33px"],
    [".header-actions > .changes-toggle", "--actions-changes: 39px"],
  ]) {
    assert.match(rule(`.conversation-header:has(${entry})`), new RegExp(value));
  }
  const actions = styles.match(/\n\.header-actions\s*\{([^}]*margin-left:\s*10px[^}]*)\}/);
  assert.ok(actions, "missing header-actions sizing rule");
  assert.match(actions[1], /flex:\s*0 1 auto/);
  assert.match(actions[1], /min-width:\s*0/);
  assert.doesNotMatch(actions[1], /flex-shrink:\s*0/);
});

test("the engine badge yields to its icon before the title loses a character", () => {
  const title = rule(".conversation-title > button:not(.icon-button)");
  assert.match(title, /flex-shrink:\s*0/);
  assert.match(title, /max\(\s*var\(--title-reserve\),/);
  assert.match(styles, /@container conversation-title \(max-width: 320px\)\s*\{\s*\.conversation-title > button:not\(\.icon-button\)\s*\{\s*--title-badge-shown:\s*0px/);
  const engine = rule(".conversation-title > .conversation-engine");
  assert.match(engine, /flex-shrink:\s*1/);
  assert.match(engine, /min-width:\s*26px/);
  assert.match(engine, /overflow:\s*hidden/);
  assert.match(rule(".conversation-engine > span"), /text-overflow:\s*ellipsis/);
  assert.match(app, /className="conversation-engine"[\s\S]*?<span>\{pinnedExecutor\.label\}<\/span>/);
});

test("status icon, pencil and badges keep their size; header labels shorten first", () => {
  assert.match(rule(".conversation-status"), /flex-shrink:\s*0/);
  assert.match(rule(".conversation-title > .icon-button"), /flex-shrink:\s*0/);
  assert.match(rule(".conversation-status-chip"), /flex:\s*none/);
  assert.match(rule(".conversation-title > .preview-badge"), /flex-shrink:\s*0/);
  assert.match(rule(".conversation-project"), /min-width:\s*0/);
  assert.doesNotMatch(rule(".conversation-project"), /flex-shrink:\s*0/);
  assert.doesNotMatch(rule(".conversation-project-anchor"), /flex-shrink:\s*0/);
  assert.match(
    styles,
    /\.header-actions \.machine-context,\s*\.header-actions \.sandbox-context,\s*\.header-actions > \.knowledge-picker,\s*\.header-actions \.conversation-project\s*\{\s*min-width:\s*24px/,
  );
  assert.match(rule(".header-actions > .conversation-project-anchor"), /min-width:\s*30px/);
  assert.match(rule(".header-actions > .knowledge-picker > span"), /text-overflow:\s*ellipsis/);
});

test("the project name renders as a theme-aware capsule", () => {
  const project = rule(".conversation-project");
  assert.match(project, /border:\s*1px solid var\(--line\)/);
  assert.match(project, /background:\s*var\(--subtle\)/);
  assert.match(project, /color:\s*var\(--navigation-secondary/);
  assert.match(project, /border-radius:\s*999px/);
  assert.match(project, /padding:\s*1px 8px/);
  assert.match(project, /font-size:\s*11px/);
  assert.match(project, /max-width:\s*180px/);
  assert.match(project, /margin-right:\s*6px/);
  assert.doesNotMatch(project, /margin-left/);
  assert.match(project, /text-overflow:\s*ellipsis/);
});

test("an empty project name does not render an empty capsule", () => {
  assert.match(app, /\{projectName \? \(\s*<div className="menu-anchor conversation-project-anchor">/);
});

test("the project capsule is a button that opens the project switcher", () => {
  const actions = app.slice(app.indexOf('<div className="header-actions">'));
  const capsule = actions.slice(actions.indexOf('className="conversation-project"') - 200, actions.indexOf("<Participants session={chat.session}"));
  assert.match(capsule, /<button\s+ref=\{headerProjectPicker\}\s+type="button"/);
  assert.match(capsule, /aria-haspopup="listbox"/);
  assert.match(capsule, /aria-expanded=\{menu\?\.type === "header-project"\}/);
  assert.match(capsule, /<SelectMenu\s+open=\{menu\?\.type === "header-project"\}[\s\S]*onSelect=\{chooseProject\}[\s\S]*anchorRef=\{headerProjectPicker\}/);
  assert.match(rule(".conversation-project"), /cursor:\s*pointer/);
  assert.match(rule(".conversation-project > span"), /text-overflow:\s*ellipsis/);
});

test("the project capsule sits in header-actions just before the participants", () => {
  const title = app.slice(app.indexOf('<div className="conversation-title">'), app.indexOf('<div className="header-actions">'));
  assert.doesNotMatch(title, /conversation-project/);
  const actions = app.slice(app.indexOf('<div className="header-actions">'));
  const project = actions.indexOf('className="conversation-project"');
  const participants = actions.indexOf("<Participants session={chat.session}");
  assert.notEqual(project, -1);
  assert.ok(project < participants, "project capsule should precede Participants");
});

test("the title icon shows the same reply status as the sidebar", () => {
  assert.match(app, /import ConversationStatusIcon from "\.\/ConversationStatusIcon"/);
  assert.match(
    app,
    /<ConversationStatusIcon\s+status=\{sessionReplyStatus\(chat\.session, \{\s*generation: chat\.generation,\s*busy: chat\.busy,\s*approvalCount: approvals\.count,\s*\}\)\}/,
  );
  assert.doesNotMatch(app, /conversation-title-icon/);
  const icon = readFileSync(new URL("../src/ConversationStatusIcon.jsx", import.meta.url), "utf8");
  assert.match(icon, /data-conversation-status=\{status\.state\}/);
  assert.match(icon, /role="img"/);
  assert.match(icon, /aria-label=\{status\.label\}/);
  assert.match(icon, /title=\{status\.label\}/);
  assert.match(icon, /M21 12a8 8 0 0 1-11\.3 7\.3L4 20l\.7-5\.7A8 8 0 1 1 21 12z/);
  assert.equal(icon.match(/className="conversation-status-dot"/g)?.length, 3);
  assert.match(icon, /className="conversation-status-mark"/);
});

test("status icon colours follow the sidebar palette in both themes", () => {
  assert.match(rule(".conversation-status"), /color:\s*var\(--muted\)/);
  assert.match(rule(".conversation-status"), /transition:\s*color 200ms/);
  assert.match(rule(".conversation-status"), /width:\s*14px/);
  const colours = {
    running: ["#5273dc", "#9cafff"],
    failed: ["#ce4444", "#f38989"],
    interrupted: ["#b87819", "#e7b76b"],
    waiting_approval: ["#b7791f", "#f2c46d"],
  };
  for (const [state, [light, dark]] of Object.entries(colours)) {
    const selector = `.conversation-status[data-conversation-status="${state}"]`;
    assert.match(rule(selector), new RegExp(`color:\\s*${light}`));
    assert.match(rule(`[data-theme="dark"] ${selector}`), new RegExp(`color:\\s*${dark}`));
  }
});

test("running animates the dots; failed, interrupted and cancelled show the corner mark", () => {
  assert.match(rule(".conversation-status-dot"), /opacity:\s*0/);
  const running = rule('.conversation-status[data-conversation-status="running"] .conversation-status-dot');
  assert.match(running, /opacity:\s*1/);
  assert.match(running, /animation:\s*conversation-status-dot 1s/);
  assert.match(styles, /:nth-of-type\(2\)\s*\{\s*animation-delay:\s*0\.15s/);
  assert.match(styles, /:nth-of-type\(3\)\s*\{\s*animation-delay:\s*0\.3s/);
  assert.match(styles, /@keyframes conversation-status-dot[^@]*translateY\(-1\.6px\)/);
  const mark = rule(".conversation-status-mark");
  assert.match(mark, /width:\s*7px/);
  assert.match(mark, /box-shadow:\s*0 0 0 1\.5px var\(--surface\)/);
  assert.match(mark, /transform:\s*scale\(0\)/);
  for (const state of ["failed", "interrupted", "cancelled"]) {
    assert.match(
      styles,
      new RegExp(`\\.conversation-status\\[data-conversation-status="${state}"\\] \\.conversation-status-mark[^{]*\\{[^}]*transform:\\s*scale\\(1\\)`),
    );
  }
  assert.doesNotMatch(styles, /data-conversation-status="(idle|completed)"/);
});

test("reduced motion stops the status dot animation", () => {
  assert.match(
    styles,
    /@media \(prefers-reduced-motion: reduce\)\s*\{\s*\.conversation-status,\s*\.conversation-status-dot,\s*\.conversation-status-mark\s*\{\s*animation:\s*none/,
  );
});

test("the rename pencil keeps its slot but only shows on hover or focus", () => {
  assert.match(rule(".conversation-title > .icon-button"), /opacity:\s*0/);
  const reveal = styles.match(
    /\.conversation-title:hover > \.icon-button,\s*\.conversation-title:focus-within > \.icon-button\s*\{([^}]*)\}/,
  );
  assert.ok(reveal, "missing hover/focus-within reveal rule");
  assert.match(reveal[1], /opacity:\s*1/);
  assert.match(rule(".chat-shell .conversation-title > button.icon-button"), /opacity 150ms/);
  assert.match(mediaBlock("hover: none"), /\.conversation-title > \.icon-button\s*\{\s*opacity:\s*1/);
  assert.match(
    styles,
    /@media \(prefers-reduced-motion: reduce\)\s*\{\s*\.chat-shell \.conversation-title > button\.icon-button\s*\{\s*transition:\s*none/,
  );
});

test("the project switcher stays visible on laptop widths and hides only at phone width", () => {
  assert.doesNotMatch(mediaBlock("max-width: 1250px"), /conversation-project/);
  assert.match(mediaBlock("max-width: 520px"), /\.conversation-project-anchor\s*\{\s*display:\s*none/);
  assert.match(mediaBlock("max-width: 850px"), /\.conversation-title\s*\{\s*display:\s*none/);
});

test("screen-reader-only notes stay visually hidden globally so they cannot squeeze the title", () => {
  const srOnly = rule(".sr-only");
  assert.match(srOnly, /position:\s*absolute/);
  assert.match(srOnly, /width:\s*1px/);
  assert.match(srOnly, /height:\s*1px/);
  assert.match(srOnly, /overflow:\s*hidden/);
  assert.match(srOnly, /clip-path:\s*inset\(50%\)/);
  assert.match(srOnly, /white-space:\s*nowrap/);
  assert.match(app, /className="conversation-visibility"[\s\S]*?<span className="sr-only">\{conversationVisibility\}<\/span>/);
});

test("the visibility badge stays single-line and yields when the title container gets cramped", () => {
  const visibility = rule(".conversation-visibility");
  assert.match(visibility, /flex:\s*none/);
  assert.match(visibility, /white-space:\s*nowrap/);
  assert.match(styles, /\.conversation-title\s*\{[^}]*container:\s*conversation-title\s*\/\s*inline-size/);
  assert.match(
    styles,
    /@container\s+conversation-title\s*\(max-width:\s*320px\)\s*\{\s*\.conversation-visibility\s*\{\s*display:\s*none/,
  );
});
