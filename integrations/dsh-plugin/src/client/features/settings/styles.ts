export const SETTINGS_CSS = String.raw`
.lfs { display: flex; flex-direction: column; gap: 4px; padding: 4px 0 8px; max-width: 760px; }
.lfs-head { display: flex; align-items: flex-start; gap: 12px; margin-bottom: 8px; }
.lfs-mark { width: 40px; height: 40px; flex: none; display: grid; place-items: center; border-radius: 12px; background: var(--lf-sunken); box-shadow: inset 0 0 0 .5px var(--lf-line); }
.lfs-title { margin: 1px 0 0; font: var(--dsw-font-s-strong-14, 600 14px/22px system-ui); color: var(--lf-fg); }
.lfs-sub { margin: 2px 0 0; color: var(--lf-fg2); font: var(--dsw-font-xxs-12, 400 12px/18px system-ui); max-width: 600px; }
.lfs-note { margin: 0 0 8px; padding: 8px 12px; border-radius: 10px; background: var(--lf-sunken); color: var(--lf-fg2); font-size: 12px; line-height: 18px; }

.lfs-section { margin-top: 14px; transition: opacity var(--lf-base) var(--lf-ease); }
.lfs-section-title { display: flex; align-items: center; gap: 8px; margin: 0 0 8px 2px; color: var(--lf-fg3); font: var(--dsw-font-xxxs-strong-11, 600 11px/16px system-ui); letter-spacing: .02em; }
.lfs-locked { font-weight: 400; color: var(--lf-fg4); letter-spacing: 0; }
.lfs-section.is-locked .lfs-card { opacity: .62; }
.lfs-card { border-radius: var(--lf-r-md); background: var(--lf-surface); box-shadow: 0 0 0 .5px var(--lf-line); padding: 2px 16px; transition: opacity var(--lf-base) var(--lf-ease); }

.lfs-row { display: grid; grid-template-columns: minmax(120px, 176px) minmax(0, 1fr); gap: 4px 20px; padding: 12px 0; align-items: start; }
.lfs-row + .lfs-row, .lfs-advanced + .lfs-row, .lfs-row + .lfs-advanced { box-shadow: 0 -.5px 0 var(--lf-line); }
.lfs-label { padding-top: 4px; font-weight: 500; color: var(--lf-fg); }
.lfs-control { min-width: 0; display: flex; flex-direction: column; gap: 6px; }
.lfs-hint { margin: 0; color: var(--lf-fg3); font: var(--dsw-font-xxs-12, 400 12px/18px system-ui); }
.lfs-hint.is-error { color: var(--lf-err); animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfs-hint.is-warn { color: var(--lf-warn); animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfs-link { color: var(--lf-accent); text-decoration: none; display: inline-flex; align-items: center; gap: 2px; font-weight: 500; }
.lfs-link:hover { text-decoration: underline; text-underline-offset: 2px; }
.lfs-inline { font-size: 12px; gap: 3px; vertical-align: baseline; }
.lfs-inline svg { position: relative; top: 1px; }

.lfs-token { padding-left: 30px !important; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; letter-spacing: .02em; }
.lfs-token::placeholder { font-family: var(--dsw-font-family, system-ui); letter-spacing: 0; }
.lfs-token-state { position: absolute; left: 9px; display: inline-flex; color: var(--lf-fg4); transition: color var(--lf-base) var(--lf-ease); pointer-events: none; }
.lfs-token-state.is-on { color: var(--lf-ok); }

.lfs-status { display: flex; flex-direction: column; gap: 8px; }
.lfs-status-line { display: flex; align-items: center; gap: 8px; min-height: 28px; }
.lfs-status-text { flex: 1; min-width: 0; color: var(--lf-fg); overflow-wrap: anywhere; }

.lfs-advanced { padding: 4px 0; }
.lfs-advanced-toggle { display: inline-flex; align-items: center; gap: 4px; height: 28px; padding: 0 6px 0 2px; margin-left: -2px; border: 0; background: none; color: var(--lf-fg2); font: inherit; font-size: 12px; cursor: pointer; border-radius: 6px; }
.lfs-advanced-toggle:hover { color: var(--lf-fg); background: var(--lf-hover); }
.lfs-advanced-chevron { transition: transform var(--lf-base) var(--lf-ease); }
.lfs-advanced.is-open .lfs-advanced-chevron { transform: rotate(90deg); }
.lfs-advanced-body { display: grid; grid-template-rows: 0fr; transition: grid-template-rows var(--lf-slow) var(--lf-ease); }
.lfs-advanced.is-open .lfs-advanced-body { grid-template-rows: 1fr; }
.lfs-advanced-body > div { overflow: hidden; }

.lfs-savebar { position: sticky; bottom: 12px; z-index: 2; display: grid; grid-template-rows: 0fr; margin: 0; transition: grid-template-rows var(--lf-slow) var(--lf-ease), margin var(--lf-slow) var(--lf-ease); }
.lfs-savebar.is-shown { grid-template-rows: 1fr; margin-top: 14px; }
.lfs-savebar > .lfs-savebar-inner { overflow: hidden; }
.lfs-savebar-inner {
  display: flex; align-items: center; gap: 8px; flex-wrap: wrap; padding: 0 10px 0 12px;
  border-radius: var(--lf-r-md); background: var(--lf-menu);
  backdrop-filter: var(--dsw-menu-backdrop-filter, blur(40px) saturate(150%)); -webkit-backdrop-filter: var(--dsw-menu-backdrop-filter, blur(40px) saturate(150%));
  box-shadow: var(--dsw-elevation-panel, 0 4px 16px rgba(0,0,0,.08), 0 0 0 .5px rgba(0,0,0,.06));
  transform: translateY(8px); opacity: 0; transition: transform var(--lf-slow) var(--lf-ease-out), opacity var(--lf-base) var(--lf-ease), padding var(--lf-slow) var(--lf-ease);
}
.lfs-savebar.is-shown .lfs-savebar-inner { transform: none; opacity: 1; padding: 8px 10px 8px 12px; }
.lfs-savebar-inner > .lf-error { flex: 1 1 100%; }
.lfs-savebar-state { flex: 1; min-width: 0; }
.lfs-saved { display: inline-flex; align-items: center; gap: 6px; color: var(--lf-ok); font-weight: 500; animation: lf-rise var(--lf-base) var(--lf-ease-out); }

.lfs-diag { padding: 12px 0; display: flex; flex-direction: column; gap: 10px; }
.lfs-diag-head { display: flex; align-items: center; gap: 12px; justify-content: space-between; }
.lfs-diag-version { color: var(--lf-fg2); font-size: 12px; }
.lfs-diag-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.lfs-diag-item { display: grid; grid-template-columns: 72px minmax(0, 1fr) auto; gap: 12px; align-items: center; min-height: 32px; padding: 4px 6px; margin: 0 -6px; border-radius: 8px; animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfs-diag-item:hover { background: var(--lf-hover); }
.lfs-diag-time { color: var(--lf-fg3); font: 12px/18px ui-monospace, Menlo, monospace; }
.lfs-diag-what { display: flex; gap: 8px; min-width: 0; font-size: 12px; line-height: 18px; }
.lfs-diag-what > span:first-child { flex: none; color: var(--lf-fg); font-weight: 500; }
.lfs-diag-msg { color: var(--lf-fg2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

@media (max-width: 640px) {
  .lfs-row { grid-template-columns: 1fr; gap: 6px; }
  .lfs-label { padding-top: 0; }
}
`
