# English UI translation notes

Branch: `feat/english-chat-workbench` (based on `main` @ 502994f)

## Scope

Translates the visible user interface to English while keeping Chinese as the
default and preserving behavior:

- Native chat (React in `chatbot/src`): surfaces, states, approvals, activity,
  diagnostics, pickers, wizard, errors, accessibility labels.
- Web shell (`web/`): static pages (`index.html` boot translations, bot bind /
  approve, OAuth returns), app modules (`access.js`, `sync-schedule.js`,
  composer and schedule surfaces), shared translator (`i18n.js`,
  `oauth-done-i18n.js`).
- Go tests under `web/` updated for localized scheduled-task rendering.

## Verification

- Chat unit tests: 95 files, 710 tests passing (`npm test --run` with
  `NODE_OPTIONS=--no-experimental-webstorage` on Node 26).
- Chat production build: `npm run build` succeeds (pre-existing chunk size
  warning only).
- Go: `go test ./web` passes; `gofmt -l web` reports no diffs.
- Coverage audit: scanned all `chatbot/src` string literals for Chinese text
  without an English pair; every remaining hit was confirmed to flow through a
  bilingual mechanism (`t(zh, en)`, `*En` sibling keys, parallel English maps,
  `language()` branches, or render-site mapping).

## Documented exceptions (not translated, by design)

- `cli-install.jsx` `installNoticeSuffix`: part of the install-detection
  protocol (`text.endsWith(...)`); changing it would break detection.
- `local-conversation-fixtures.js`: preview/demo conversation content that
  simulates user and agent data; excluded per translation boundaries.
- Internal source/status markers such as `"AI 生成"`, `"上传的文件"`,
  `"交付物"`, `"节点产物"`: protocol values matched elsewhere; English variants
  are applied at display time via maps (`api.js` labels, `t()` at render).
- Unknown/external values (user content, agent output, server-provided names)
  are passed through untouched.

## Known limitations

- Coverage is verified by string-level audit and unit tests, not by an
  exhaustive visual walkthrough of every screen state.
- The web shell translator only translates marked static nodes; dynamically
  composed server strings remain as delivered.
