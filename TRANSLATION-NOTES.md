# English UI translation notes

Branch: `feat/english-chat-workbench` (based on `main` @ 502994f)

## Scope

Translates the visible user interface to English while keeping Chinese as the
default and preserving behavior:

- Native chat (React in `chatbot/src`): surfaces, states, approvals, activity,
  diagnostics, pickers, wizard, errors, accessibility labels.
- Web shell (`web/`): app modules (`web/app/*.js`, root modules), static pages
  (`index.html`, bot bind / approve, OAuth returns), shared translator
  (`i18n.js`), the zh→en dictionary (`i18n-en.js`), and Go tests under `web/`.

## How the web translation works

- `web/i18n-en.js` holds the zh→en dictionary used two ways: exact whole-node
  lookup, and fragment lookup (`fragmentRE`) that rewrites dictionary keys
  found inside longer text; length-6+ keys also run unbounded (`sentenceRE`).
- `web/i18n.js` adds number/date patterns (units after digits, `共 N 条`,
  万/亿 scales, relative times) with CJK-boundary guards so counted phrases
  inside user-typed names stay as typed.
- `window.LF_I18N_WHOLE_EN` lists keys that translate only whole text nodes;
  they are excluded from the fragment passes so short labels never collide
  inside longer sentences or names.
- App modules use `lfT(zh, en)` for dynamic/interpolated copy; the dictionary
  covers the rest via the DOM observer.
- Nodes inside user-data regions (`.detail-desc`, `.ai-user-bubble`, …) are
  translated only by exact dictionary match (`translateExact`), never by
  fragments, so user content is preserved.

## Verification

- Webtest suite (jsdom, `webtest/`): 592 tests, 0 failures.
- Chat unit tests: 95 files, 710 tests passing (`npm test --run` with
  `NODE_OPTIONS=--no-experimental-webstorage` on Node 26).
- Chat production build: `npm run build` succeeds (pre-existing chunk size
  warning only).
- Go: `go test ./web` passes; `gofmt -l web` reports no diffs.
- Coverage audits: string-level scan of all `chatbot/src` and `web/` literals
  plus a DOM-text simulation of the translator; every remaining CJK hit was
  verified to flow through a bilingual mechanism or is documented below.

## Documented exceptions (not translated, by design)

- `cli-install.jsx` `installNoticeSuffix`: part of the install-detection
  protocol (`text.endsWith(...)`); changing it would break detection.
- `local-conversation-fixtures.js`: preview/demo conversation content that
  simulates user and agent data; excluded per translation boundaries.
- Backend-generated run detail strings (e.g. `internal/engine/
  workflow_routing.go`, `node_execute.go` produce `… 的产物 … 未匹配条件 …`,
  `… 已跳过（…）`); the web `startsWith`/`split` markers in `app/runs.js`
  parse these server texts and are kept in Chinese accordingly.
- `web/i18n.js` `UNITS` map: internal translator data pairing Chinese measure
  words with English plurals (already a bilingual mechanism).
- `app/harness-motion.js`: vendored third-party SVG artwork metadata
  (MIT harness-ui); internal animation notes, not UI copy.
- Test files (`*_test.js`, `webtest/tests/*`): assertions and fixtures, not
  user-facing UI.
- Unknown/external values (user content, agent output, server-provided names)
  are passed through untouched; user-data regions are translated only by
  exact dictionary match.

## Known limitations

- Coverage is verified by string-level audit, translator simulation and the
  upstream webtest suite, not by an exhaustive visual walkthrough of every
  screen state.
- Pre-existing `innerHTML`-based rendering and redirect handling in
  `bot-bind.js`, `bot-approve.js`, `app/access.js`, `app/sync-schedule.js` was
  left untouched (verified identical on `main`); hardening those is a separate
  security review, outside this translation change.
- The web shell translator only translates text nodes and a fixed attribute
  list; dynamically composed server strings remain as delivered.

## Final audit (2026-12-02)

After the dictionary batches, unit/date patterns with CJK guards, the
whole-node key list, and per-site `lfT` fixes, a runtime audit of every
remaining Chinese-bearing template in `web/` (excluding `lfT(...)` arguments,
which are never rendered in English, plus test fixtures and vendored files)
was checked against the real translator (`lfTranslate` via the EN test
harness):

- **0 chunks still contain Chinese after real translation**, except:
  - `app/approvals.js` lines 52-55: Chinese `zh`-string pieces inside
    `lfT(zh, en)` composition helpers; a full parallel English branch exists
    and renders in EN mode (verified in source). Static scanners flag them as
    false positives.
  - `app/observability.js` line 99 / 580 and `evolution-sop.js` reflection
    strings: Chinese template arguments of existing `lfT(...)` calls (EN is
    used directly at render time).
- Number/date/unit leftovers that simulation-only audits report are covered
  at runtime by the pattern list (e.g. `第 N 页`, `每 N 天`, `N 字`) and by
  whole-node entries for composed captions (`逐月/周/日数据`).
