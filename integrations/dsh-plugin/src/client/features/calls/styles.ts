export const CALLS_CSS = String.raw`
.lfl-root { height: 100%; overflow-y: auto; box-sizing: border-box; padding: 20px 24px 168px; color: var(--lf-fg); }
.lfl-root > * { max-width: 760px; margin-left: auto; margin-right: auto; }
.lfl-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.lfl-title h2 { margin: 0; font-size: 15px; line-height: 22px; font-weight: 600; }
.lfl-title p { margin: 2px 0 0; font-size: 12px; line-height: 18px; color: var(--lf-fg3); }
.lfl-facts { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 16px; }
.lfl-fact { display: inline-flex; align-items: center; gap: 6px; height: 26px; padding: 0 10px; border-radius: 13px; background: var(--lf-sunken); font-size: 12px; color: var(--lf-fg2); max-width: 100%; }
.lfl-fact b { font-weight: 500; color: var(--lf-fg3); }
.lfl-fact code { font-family: var(--dsw-font-mono, ui-monospace, monospace); font-size: 11.5px; color: var(--lf-fg); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfl-copy { font-size: 12px; }
.lfl-empty { margin: 32px 0; text-align: center; font-size: 13px; color: var(--lf-fg3); }
.lfl-turns { list-style: none; margin: 0 auto; padding: 0; display: flex; flex-direction: column; gap: 8px; }
.lfl-turn { border: .5px solid var(--lf-line); border-radius: var(--lf-r-md); background: var(--lf-surface); overflow: hidden; transition: border-color var(--lf-fast) var(--lf-ease), box-shadow var(--lf-base) var(--lf-ease); animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfl-turn:hover { border-color: var(--lf-line-strong); }
.lfl-turn.is-open { border-color: var(--lf-line-strong); box-shadow: 0 4px 18px color-mix(in srgb, var(--lf-fg) 6%, transparent); }
.lfl-turn-head { all: unset; box-sizing: border-box; width: 100%; display: flex; align-items: center; gap: 10px; padding: 10px 12px; cursor: pointer; }
.lfl-turn-head:focus-visible { outline: 2px solid var(--lf-accent); outline-offset: -2px; border-radius: var(--lf-r-md); }
.lfl-index { flex: none; min-width: 26px; font-size: 11px; font-variant-numeric: tabular-nums; color: var(--lf-fg4); }
.lfl-turn-main { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.lfl-prompt { font-size: 13px; line-height: 20px; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfl-meta { font-size: 11.5px; line-height: 16px; color: var(--lf-fg3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfl-chevron { flex: none; color: var(--lf-fg4); transition: transform var(--lf-base) var(--lf-ease); }
.lfl-turn.is-open .lfl-chevron { transform: rotate(90deg); }
.lfl-pill { flex: none; display: inline-flex; align-items: center; gap: 5px; height: 20px; padding: 0 8px; border-radius: 10px; font-size: 11px; font-weight: 500; white-space: nowrap; }
.lfl-pill.is-ok { background: var(--lf-ok-soft); color: var(--lf-ok); }
.lfl-pill.is-err { background: var(--lf-err-soft); color: var(--lf-err); }
.lfl-pill.is-warn { background: var(--lf-warn-soft); color: var(--lf-warn); }
.lfl-pill.is-run { background: var(--lf-accent-soft); color: var(--lf-accent); }
.lfl-pill.is-idle { background: var(--lf-hover); color: var(--lf-fg3); }
.lfl-pulse { width: 6px; height: 6px; border-radius: 50%; background: currentColor; animation: lfl-pulse 1.2s var(--lf-ease) infinite; }
@keyframes lfl-pulse { 0%, 100% { opacity: 1; transform: scale(1); } 50% { opacity: .35; transform: scale(.7); } }
.lfl-detail { border-top: .5px solid var(--lf-line); padding: 12px 14px 14px; display: flex; flex-direction: column; gap: 14px; animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfl-loading { flex-direction: row; align-items: center; gap: 8px; font-size: 12px; color: var(--lf-fg3); }
.lfl-verdict { display: flex; flex-direction: column; gap: 2px; padding: 8px 12px; border-radius: var(--lf-r-sm); font-size: 12px; line-height: 18px; color: var(--lf-fg2); background: var(--lf-sunken); border-left: 2px solid var(--lf-idle); }
.lfl-verdict b { font-weight: 500; color: var(--lf-fg); }
.lfl-verdict.is-ok { border-left-color: var(--lf-ok); }
.lfl-verdict.is-err { border-left-color: var(--lf-err); background: var(--lf-err-soft); }
.lfl-verdict.is-warn { border-left-color: var(--lf-warn); }
.lfl-detail section { display: flex; flex-direction: column; gap: 4px; }
.lfl-detail h3 { margin: 0 0 2px; display: flex; align-items: center; gap: 6px; font-size: 12px; font-weight: 600; color: var(--lf-fg2); }
.lfl-detail h3 span { font-weight: 400; color: var(--lf-fg4); font-variant-numeric: tabular-nums; }
.lfl-row { display: flex; align-items: center; gap: 10px; min-height: 30px; padding: 4px 8px; border-radius: var(--lf-r-sm); font-size: 12px; }
.lfl-row:hover { background: var(--lf-hover); }
.lfl-row-main { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 8px; }
.lfl-row-main b { font-weight: 500; }
.lfl-detail code, .lfl-foot code { font-family: var(--dsw-font-mono, ui-monospace, monospace); font-size: 11.5px; }
.lfl-dim { color: var(--lf-fg3); font-size: 11.5px; white-space: nowrap; }
.lfl-error { flex-basis: 100%; color: var(--lf-err); font-size: 11.5px; line-height: 17px; white-space: normal; word-break: break-word; }
.lfl-tag { padding: 0 5px; border-radius: 4px; background: var(--lf-hover); font-size: 10.5px; line-height: 16px; color: var(--lf-fg3); }
.lfl-timeline { list-style: none; margin: 0; padding: 0 0 0 8px; border-left: 1px solid var(--lf-line); display: flex; flex-direction: column; }
.lfl-timeline li { position: relative; display: grid; grid-template-columns: 58px auto 1fr; align-items: baseline; gap: 8px; padding: 3px 0 3px 10px; font-size: 12px; }
.lfl-timeline li::before { content: ''; position: absolute; left: -12px; top: 10px; width: 7px; height: 7px; border-radius: 50%; background: var(--lf-surface); border: 1.5px solid var(--lf-line-strong); }
.lfl-timeline li.is-err::before { border-color: var(--lf-err); background: var(--lf-err); }
.lfl-timeline li.is-err .lfl-event { color: var(--lf-err); }
.lfl-offset { font-family: var(--dsw-font-mono, ui-monospace, monospace); font-size: 11px; color: var(--lf-fg4); font-variant-numeric: tabular-nums; }
.lfl-event { display: inline-flex; gap: 6px; align-items: baseline; white-space: nowrap; }
.lfl-message { white-space: normal; overflow-wrap: anywhere; }
.lfl-span { font-variant-numeric: tabular-nums; }
.lfl-method { flex: none; width: 42px; font-size: 10.5px; font-weight: 600; color: var(--lf-accent); }
.lfl-path { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfl-code { flex: none; font-size: 11.5px; color: var(--lf-ok); }
.lfl-code.is-err { color: var(--lf-err); }
.lfl-foot { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding-top: 10px; border-top: .5px dashed var(--lf-line); color: var(--lf-fg4); }
.lfl-foot .lf-btn { margin-left: auto; }
`
