export const PANEL_CSS = String.raw`
/* —— pending dock (same geometry as DSH's native dock bars) —— */
.lf.lfq-dock-root { display: block; width: calc(min(100% - 2 * var(--dsh-composer-side-clearance, 16px), var(--dsh-composer-card-max-width, 720px)) - 2 * var(--dsh-composer-dock-inset, 8px)); margin: 0 auto; }
.lfq-dock {
  display: flex; align-items: center; gap: 8px; height: 36px; padding: 0 6px 0 12px; margin: 0 0 6px;
  border-radius: var(--lf-r-md); background: var(--lf-menu);
  backdrop-filter: var(--dsw-menu-backdrop-filter, blur(40px) saturate(150%)); -webkit-backdrop-filter: var(--dsw-menu-backdrop-filter, blur(40px) saturate(150%));
  box-shadow: var(--dsw-elevation-panel, 0 4px 16px rgba(0,0,0,.08), 0 0 0 .5px rgba(0,0,0,.06));
  animation: lfq-dock-in var(--lf-slow) var(--lf-ease-out);
}
@keyframes lfq-dock-in { from { opacity: 0; transform: translateY(6px) scale(.985); } to { opacity: 1; transform: none; } }
.lfq-dock-mark { color: var(--lf-warn); font-size: 12px; }
.lfq-dock-count { font-weight: 500; white-space: nowrap; }
.lfq-dock-first { flex: 1; min-width: 0; color: var(--lf-fg2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfq-dock-go { display: inline-flex; align-items: center; gap: 2px; height: 26px; padding: 0 8px; border: 0; border-radius: 8px; background: none; color: var(--lf-accent); font: inherit; font-weight: 500; cursor: pointer; transition: background var(--lf-fast); }
.lfq-dock-go:hover { background: var(--lf-accent-soft); }

/* —— pending cards —— */
.lfq-list { display: flex; flex-direction: column; gap: 18px; }
.lfq-group { display: flex; flex-direction: column; gap: 8px; }
.lfq-group-title { display: flex; align-items: center; gap: 6px; margin: 0; color: var(--lf-fg3); font: var(--dsw-font-xxxs-strong-11, 600 11px/16px system-ui); }
.lfq-group-hint { color: var(--lf-fg4); font-weight: 400; }
.lfq-enter { animation: lf-rise var(--lf-slow) var(--lf-ease-out); }
.lfq-card { display: flex; flex-direction: column; gap: 10px; padding: 12px; border-radius: var(--lf-r-md); background: var(--lf-surface); box-shadow: 0 0 0 .5px color-mix(in srgb, var(--lf-warn) 45%, transparent), 0 1px 2px rgba(0,0,0,.03); }
.lfq-card.is-accent { box-shadow: 0 0 0 .5px color-mix(in srgb, var(--lf-accent) 40%, transparent), 0 1px 2px rgba(0,0,0,.03); }
.lfq-head { display: flex; gap: 10px; align-items: flex-start; }
.lfq-icon { width: 28px; height: 28px; flex: none; display: grid; place-items: center; border-radius: 8px; background: var(--lf-warn-soft); color: var(--lf-warn); font-size: 13px; }
.lfq-card.is-accent .lfq-icon { background: var(--lf-accent-soft); color: var(--lf-accent); }
.lfq-glyph { font-size: 12px; line-height: 1; }
.lfq-titles { min-width: 0; display: flex; flex-direction: column; }
.lfq-eyebrow { display: flex; align-items: center; gap: 6px; color: var(--lf-fg3); font-size: 12px; line-height: 18px; }
.lfq-title { margin: 0; font: var(--dsw-font-xs-strong-13, 500 13px/20px system-ui); color: var(--lf-fg); overflow-wrap: anywhere; }
.lfq-body { display: flex; flex-direction: column; gap: 6px; }
.lfq-text { margin: 0; color: var(--lf-fg2); font-size: 12px; line-height: 18px; overflow-wrap: anywhere; }
.lfq-mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 11px; }
.lfq-k { display: inline-block; margin-right: 6px; color: var(--lf-fg3); font-size: 11px; font-weight: 600; }
.lfq-hint { margin: 0; padding: 6px 8px; border-radius: 8px; background: var(--lf-accent-soft); color: var(--lf-fg); font-size: 12px; line-height: 18px; }
.lfq-review { margin: 0; padding: 6px 8px; border-radius: 8px; background: var(--lf-sunken); font-size: 12px; line-height: 18px; color: var(--lf-fg2); }
.lfq-review strong { margin-right: 6px; color: var(--lf-fg); font-weight: 600; }
.lfq-warn { display: flex; gap: 6px; align-items: flex-start; margin: 0; color: var(--lf-warn); font-size: 12px; line-height: 18px; }
.lfq-warn svg { margin-top: 2px; flex: none; }
.lfq-outputs { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; }
.lfq-params-toggle { display: inline-flex; align-items: center; gap: 2px; padding: 0; border: 0; background: none; color: var(--lf-fg3); font: inherit; font-size: 12px; cursor: pointer; }
.lfq-params-toggle:hover { color: var(--lf-fg); }
.lfq-params-toggle svg { transition: transform var(--lf-base) var(--lf-ease); }
.lfq-params.is-open .lfq-params-toggle svg { transform: rotate(90deg); }
.lfq-code { margin: 6px 0 0; padding: 8px 10px; max-height: 220px; overflow: auto; border-radius: 8px; background: var(--dsw-alias-markdown-code-block, var(--lf-sunken)); font: 11px/16px ui-monospace, SFMono-Regular, Menlo, monospace; color: var(--lf-fg); animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfq-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 6px; }
.lfq-reject { display: flex; flex-direction: column; gap: 6px; padding-top: 4px; animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfq-textarea { height: auto; min-height: 64px; padding: 6px 10px; line-height: 20px; resize: vertical; }
.lfq-target { display: grid; grid-template-columns: auto 1fr; align-items: center; gap: 8px; }

/* —— panel —— */
.lf.lfx-root { display: block; height: 100%; min-height: 0; }
.lfx { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.lfx-tabs { display: flex; align-items: center; gap: 2px; padding: 8px 10px 0; box-shadow: inset 0 -.5px 0 var(--lf-line); }
.lfx-tab { position: relative; display: inline-flex; align-items: center; gap: 5px; height: 32px; padding: 0 8px; border: 0; background: none; color: var(--lf-fg2); font: inherit; cursor: pointer; transition: color var(--lf-fast); }
.lfx-tab:hover { color: var(--lf-fg); }
.lfx-tab[aria-selected="true"] { color: var(--lf-fg); font-weight: 500; }
.lfx-tab::after { content: ''; position: absolute; left: 8px; right: 8px; bottom: -.5px; height: 2px; border-radius: 1px; background: var(--lf-fg); transform: scaleX(0); transition: transform var(--lf-base) var(--lf-ease-out); }
.lfx-tab[aria-selected="true"]::after { transform: scaleX(1); }
.lfx-tab.is-pending { animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfx-tab-badge { min-width: 16px; height: 16px; padding: 0 5px; border-radius: 8px; corner-shape: round; background: var(--lf-sunken); color: var(--lf-fg2); font-size: 11px; font-weight: 600; line-height: 16px; text-align: center; }
.lfx-tab-badge.is-hot { background: var(--lf-err); color: #fff; }
.lfx-tabs-spacer { flex: 1; }
.lfx-error { padding: 10px 12px 0; }
.lfx-body { flex: 1; min-height: 0; overflow-y: auto; padding: 12px; animation: lfx-fade var(--lf-base) var(--lf-ease); }
@keyframes lfx-fade { from { opacity: 0; } to { opacity: 1; } }
/* The tab's close button sits over the end of its title: leave it room. */
.lfx-title { display: inline-flex; align-items: center; gap: 6px; padding-right: 18px; }
.lfx-blank { display: flex; flex-direction: column; align-items: center; text-align: center; padding: 64px 24px 40px; animation: lf-rise var(--lf-slow) var(--lf-ease-out); }
.lfx-blank-icon { position: relative; display: grid; place-items: center; width: 52px; height: 52px; margin-bottom: 18px; border-radius: 16px; corner-shape: squircle; color: var(--lf-fg2); background: linear-gradient(180deg, var(--lf-surface), color-mix(in srgb, var(--lf-sunken) 70%, var(--lf-surface))); box-shadow: 0 0 0 .5px var(--lf-line), 0 1px 2px color-mix(in srgb, var(--lf-fg) 5%, transparent), 0 6px 16px -6px color-mix(in srgb, var(--lf-fg) 12%, transparent); }
.lfx-blank-icon::before { content: ''; position: absolute; inset: -9px; border-radius: 22px; corner-shape: squircle; border: 1px dashed color-mix(in srgb, var(--lf-fg) 10%, transparent); }
.lfx-blank-title { margin: 0; color: var(--lf-fg); font-size: 13px; font-weight: 500; line-height: 20px; }
.lfx-blank-text { margin: 4px 0 0; max-width: 260px; color: var(--lf-fg3); font-size: 12px; line-height: 18px; text-wrap: balance; overflow-wrap: anywhere; }
.lfx-blank-action { margin-top: 16px; }
.lfx-blank-action .lf-btn { gap: 5px; text-decoration: none; }
.lfx-skeleton { display: flex; flex-direction: column; gap: 10px; padding: 8px 0; }
.lfx-section-list { display: flex; flex-direction: column; gap: 6px; }
.lfx-search { margin-bottom: 4px; }
.lfx-h { margin: 8px 2px 2px; color: var(--lf-fg3); font: var(--dsw-font-xxxs-strong-11, 600 11px/16px system-ui); }
.lfx-h:first-child { margin-top: 0; }

.lfx-run { border-radius: var(--lf-r-md); background: var(--lf-surface); box-shadow: 0 0 0 .5px var(--lf-line); overflow: hidden; }
.lfx-run-head { width: 100%; display: flex; align-items: center; gap: 8px; padding: 9px 10px 7px 8px; border: 0; background: none; color: inherit; font: inherit; text-align: left; cursor: pointer; }
.lfx-run-head:hover { background: var(--lf-hover); }
.lfx-run-chevron { color: var(--lf-fg3); flex: none; transition: transform var(--lf-base) var(--lf-ease); }
.lfx-run.is-open .lfx-run-chevron, .lfx-change.is-open .lfx-run-chevron { transform: rotate(90deg); }
.lfx-run-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.lfx-run-name { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfx-run-meta { color: var(--lf-fg3); font-size: 12px; line-height: 18px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfx-pill { display: inline-flex; align-items: center; gap: 5px; flex: none; height: 20px; padding: 0 7px; border-radius: 10px; background: var(--lf-sunken); color: var(--lf-fg2); font-size: 11px; font-weight: 500; }
.lfx-pill.is-ok { background: var(--lf-ok-soft); color: var(--lf-ok); }
.lfx-pill.is-warn { background: var(--lf-warn-soft); color: var(--lf-warn); }
.lfx-pill.is-err { background: var(--lf-err-soft); color: var(--lf-err); }
.lfx-pill.is-busy { background: var(--lf-accent-soft); color: var(--lf-accent); }
.lfx-pill .lf-dot { width: 6px; height: 6px; }
.lfx-progress { height: 2px; margin: 0 10px 8px 30px; border-radius: 1px; background: var(--lf-line); overflow: hidden; }
.lfx-progress > span { display: block; height: 100%; background: var(--lf-ok); transform-origin: left; transition: transform var(--lf-slow) var(--lf-ease-out); }
.lfx-progress > span.is-busy { background: var(--lf-accent); }
.lfx-progress > span.is-warn { background: var(--lf-warn); }
.lfx-progress > span.is-err { background: var(--lf-err); }
.lfx-run-body { display: grid; grid-template-rows: 0fr; transition: grid-template-rows var(--lf-slow) var(--lf-ease); }
.lfx-run.is-open .lfx-run-body { grid-template-rows: 1fr; }
.lfx-run-body > div { overflow: hidden; padding: 0 10px; }
.lfx-run.is-open .lfx-run-body > div { padding-bottom: 10px; }
.lfx-steps { list-style: none; margin: 0 0 8px 20px; padding: 0; position: relative; }
.lfx-steps::before { content: ''; position: absolute; left: 3.5px; top: 8px; bottom: 8px; width: 1px; background: var(--lf-line-strong); }
.lfx-step { position: relative; display: flex; align-items: center; gap: 8px; min-height: 28px; font-size: 12px; }
.lfx-step-dot { position: relative; z-index: 1; width: 8px; height: 8px; border-radius: 50%; corner-shape: round; background: var(--lf-surface); box-shadow: 0 0 0 1.5px var(--lf-idle); flex: none; }
.lfx-step.is-ok .lfx-step-dot { background: var(--lf-ok); box-shadow: 0 0 0 1.5px var(--lf-ok); }
.lfx-step.is-warn .lfx-step-dot { background: var(--lf-warn); box-shadow: 0 0 0 1.5px var(--lf-warn); }
.lfx-step.is-err .lfx-step-dot { background: var(--lf-err); box-shadow: 0 0 0 1.5px var(--lf-err); }
.lfx-step.is-busy .lfx-step-dot { box-shadow: 0 0 0 1.5px var(--lf-accent); animation: lf-ping-soft 1.4s var(--lf-ease) infinite; }
@keyframes lf-ping-soft { 50% { box-shadow: 0 0 0 4px var(--lf-accent-soft); } }
.lfx-step-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfx-step-status { color: var(--lf-fg3); }
.lfx-studio { font-size: 12px; }

.lfx-file { width: 100%; display: flex; align-items: center; gap: 10px; padding: 8px 10px; border: 0; border-radius: var(--lf-r-md); background: var(--lf-surface); box-shadow: 0 0 0 .5px var(--lf-line); color: inherit; font: inherit; text-align: left; text-decoration: none; cursor: pointer; transition: background var(--lf-fast), box-shadow var(--lf-fast); }
.lfx-file:hover { background: var(--lf-hover); }
.lfx-file-icon { width: 30px; height: 30px; flex: none; display: grid; place-items: center; border-radius: 8px; background: var(--lf-sunken); color: var(--lf-fg2); font: 600 9px/1 ui-monospace, Menlo, monospace; letter-spacing: .02em; }
.lfx-file-icon.is-loop { background: var(--lf-accent-soft); }
.lfx-file-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.lfx-file-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfx-file-meta { margin: 0; color: var(--lf-fg3); font-size: 12px; line-height: 18px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfx-file-go { color: var(--lf-fg4); flex: none; }
.lfx-preview { display: flex; flex-direction: column; gap: 6px; animation: lfc-slide var(--lf-base) var(--lf-ease-out); }
.lfx-preview-title { margin: 4px 0 0; font: var(--dsw-font-xs-strong-13, 500 13px/20px system-ui); }
.lfx-pre { margin: 4px 0 0; padding: 10px 12px; border-radius: 10px; background: var(--dsw-alias-markdown-code-block, var(--lf-sunken)); font: 12px/18px ui-monospace, SFMono-Regular, Menlo, monospace; white-space: pre-wrap; overflow-wrap: anywhere; color: var(--lf-fg); }
.lfx-change { display: flex; flex-direction: column; gap: 6px; }
.lfx-change-status { width: 22px; height: 22px; flex: none; display: grid; place-items: center; border-radius: 6px; background: var(--lf-sunken); font: 600 11px/1 ui-monospace, Menlo, monospace; color: var(--lf-fg2); }
.lfx-change-status.is-M { color: var(--lf-warn); background: var(--lf-warn-soft); }
.lfx-change-status.is-A, .lfx-change-status.is-\? { color: var(--lf-ok); background: var(--lf-ok-soft); }
.lfx-change-status.is-D { color: var(--lf-err); background: var(--lf-err-soft); }
.lfx-diff .is-add { color: var(--dsw-alias-file-diff-added-marker, var(--lf-ok)); background: var(--dsw-alias-file-diff-added-bg, var(--lf-ok-soft)); display: block; }
.lfx-diff .is-del { color: var(--dsw-alias-file-diff-deleted-marker, var(--lf-err)); background: var(--dsw-alias-file-diff-deleted-bg, var(--lf-err-soft)); display: block; }
.lfx-diff .is-hunk { color: var(--lf-accent); }
.lfv-bar { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.lfv-actions { display: inline-flex; align-items: center; gap: 4px; }
.lfv-act { height: 24px; font-size: 12px; text-decoration: none; gap: 4px; }
.lfv-seg { display: inline-flex; padding: 2px; border-radius: 8px; background: var(--lf-sunken); margin-right: 4px; }
.lfv-seg button { all: unset; cursor: pointer; height: 20px; padding: 0 8px; border-radius: 6px; font-size: 11.5px; color: var(--lf-fg3); transition: background var(--lf-fast) var(--lf-ease), color var(--lf-fast) var(--lf-ease); }
.lfv-seg button[aria-pressed="true"] { background: var(--lf-surface); color: var(--lf-fg); box-shadow: 0 1px 2px color-mix(in srgb, var(--lf-fg) 10%, transparent); }
.lfv-loading { height: 160px; margin-top: 8px; border-radius: 10px; background: linear-gradient(90deg, var(--lf-sunken), var(--lf-hover), var(--lf-sunken)); background-size: 200% 100%; animation: lfv-shimmer 1.2s linear infinite; }
@keyframes lfv-shimmer { from { background-position: 200% 0; } to { background-position: -200% 0; } }
.lfv-media { margin-top: 8px; border-radius: 10px; overflow: hidden; border: .5px solid var(--lf-line); display: flex; justify-content: center; background: var(--lf-sunken); }
.lfv-media img, .lfv-media video { display: block; max-width: 100%; max-height: 70vh; object-fit: contain; }
.lfv-checker { background-color: var(--lf-surface); background-image: linear-gradient(45deg, var(--lf-hover) 25%, transparent 25%, transparent 75%, var(--lf-hover) 75%), linear-gradient(45deg, var(--lf-hover) 25%, transparent 25%, transparent 75%, var(--lf-hover) 75%); background-size: 16px 16px; background-position: 0 0, 8px 8px; }
.lfv-frame { display: block; width: 100%; height: 70vh; margin-top: 8px; border: .5px solid var(--lf-line); border-radius: 10px; background: #fff; }
.lfv-audio { width: 100%; margin-top: 10px; }
.lfv-empty { margin-top: 8px; padding: 28px 16px; border: .5px dashed var(--lf-line-strong); border-radius: 12px; display: flex; flex-direction: column; align-items: center; gap: 6px; text-align: center; font-size: 12px; color: var(--lf-fg3); }
.lfv-empty b { font-size: 13px; font-weight: 500; color: var(--lf-fg); }
.lfv-empty .lf-btn { margin-top: 6px; text-decoration: none; }
.lfv-note { margin: 6px 0 0; font-size: 11.5px; color: var(--lf-fg3); }
.lfv-code { padding-left: 0; white-space: pre; overflow-x: auto; counter-reset: none; }
.lfv-line { display: block; padding-right: 12px; }
.lfv-no { display: inline-block; width: 36px; margin-right: 12px; padding-right: 8px; text-align: right; color: var(--lf-fg4); border-right: .5px solid var(--lf-line); user-select: none; }
.lfv-table-wrap { margin-top: 8px; overflow: auto; max-height: 70vh; border: .5px solid var(--lf-line); border-radius: 10px; }
.lfv-table { border-collapse: collapse; width: max-content; min-width: 100%; font-size: 12px; }
.lfv-table th, .lfv-table td { padding: 5px 10px; border-bottom: .5px solid var(--lf-line); text-align: left; white-space: nowrap; }
.lfv-table th { position: sticky; top: 0; background: var(--lf-sunken); font-weight: 500; color: var(--lf-fg2); }
.lfv-table tr:hover td { background: var(--lf-hover); }
.lfv-md { margin-top: 6px; font-size: 13px; line-height: 21px; color: var(--lf-fg); overflow-wrap: anywhere; }
.lfv-md h2, .lfv-md h3, .lfv-md h4, .lfv-md h5, .lfv-md h6 { margin: 14px 0 6px; line-height: 1.4; }
.lfv-md h2 { font-size: 16px; } .lfv-md h3 { font-size: 14.5px; } .lfv-md h4, .lfv-md h5, .lfv-md h6 { font-size: 13px; }
.lfv-md p { margin: 6px 0; }
.lfv-md ul, .lfv-md ol { margin: 6px 0; padding-left: 20px; }
.lfv-md li { margin: 2px 0; }
.lfv-md blockquote { margin: 8px 0; padding: 2px 12px; border-left: 2px solid var(--lf-line-strong); color: var(--lf-fg2); }
.lfv-md code { padding: 1px 5px; border-radius: 4px; background: var(--lf-sunken); font: 12px ui-monospace, SFMono-Regular, Menlo, monospace; }
.lfv-md pre code { padding: 0; background: none; }
.lfv-md a { color: var(--lf-accent); text-decoration: none; }
.lfv-md a:hover { text-decoration: underline; }
.lfv-md hr { border: 0; border-top: .5px solid var(--lf-line); margin: 12px 0; }
`
