export const SESSION_CSS = String.raw`
.lf.lf-inline { display: inline-flex; align-items: center; min-width: 0; }
.lf-brand { display: inline-block; flex: none; object-fit: contain; border-radius: 4px; }
.lf-brand.is-dark { display: none; }
body[data-ds-dark-theme] .lf-brand.is-mono { filter: invert(1); }
body[data-ds-dark-theme] .lf-brand.is-light { display: none; }
body[data-ds-dark-theme] .lf-brand.is-dark { display: inline-block; }
.lf-monogram { display: inline-grid; place-items: center; color: #fff; font-weight: 700; line-height: 1; border-radius: 5px; }

/* —— machine › project —— */
.lfp-place { display: inline-flex; align-items: center; gap: 2px; min-width: 0; flex-wrap: wrap; color: var(--lf-fg2); }
.lfp-place.is-header { font-size: 12px; color: var(--lf-fg3); }
.lfp-place-item { display: inline-flex; align-items: center; gap: 5px; height: 28px; padding: 0 8px; border-radius: var(--lf-r-sm); border: 0; background: none; color: inherit; font: inherit; white-space: nowrap; max-width: 260px; }
.lfp-place-item > span { overflow: hidden; text-overflow: ellipsis; }
.lfp-place-item.is-button { cursor: pointer; color: var(--lf-fg); font-weight: 500; transition: background var(--lf-fast) var(--lf-ease); }
.lfp-place.is-header .lfp-place-item { height: 24px; padding: 0 6px; }
.lfp-place.is-header .lfp-place-item.is-button { color: var(--lf-fg2); font-weight: 400; }
.lfp-place-item.is-button:hover { background: var(--lf-hover); }
.lfp-place-item.is-static { cursor: default; }
.lfp-place-sep { color: var(--lf-fg4); flex: none; }
.lfp-place-error { flex-basis: 100%; margin-top: 4px; }
/* In the mode button's seat: DSH's own seat metrics (500 13/20, primary, 0 8px, gap 4, caption chevron). */
.lfp-place.is-seat { flex-wrap: nowrap; }
.lfp-place.is-seat .lfp-place-item { gap: 4px; padding: 0 8px; font: var(--dsw-font-xs-strong-13, 500 13px/20px system-ui); color: var(--lf-fg); }
.lfp-place.is-seat .lfp-place-item .lf-chevron { color: var(--lf-fg4); }
.lfp-place.is-seat .lfp-place-error { position: absolute; margin-top: 34px; }

/* —— model button: DSH's own trigger metrics (conversation.input.model) —— */
.lfc-native { display: flex; align-items: center; gap: 4px; height: 28px; max-width: 360px; padding: 0 4px 0 8px; border: 0; border-radius: var(--lf-r-sm); background: transparent; color: var(--lf-fg2); font: var(--dsw-font-xs-13, 400 13px/20px system-ui); cursor: pointer; transition: background var(--lf-fast) var(--lf-ease), color var(--lf-fast) var(--lf-ease); }
.lfc-native:hover:not(:disabled), .lfc-native[aria-expanded="true"] { background: var(--lf-hover); color: var(--lf-fg); }
.lfc-native:disabled { cursor: default; }
.lfc-native-label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfc-native-effort { flex: none; color: var(--lf-fg4); white-space: nowrap; }
.lfc-native-chevron { flex: none; color: var(--lf-fg4); transition: transform var(--lf-base) var(--lf-ease); }
.lfc-native[aria-expanded="true"] .lfc-native-chevron { transform: rotate(180deg); }
.lfc-native.is-error { cursor: default; }

.lfc-trigger { display: inline-flex; align-items: center; gap: 6px; height: 28px; max-width: 280px; padding: 0 6px 0 8px; border: 0; border-radius: var(--lf-r-sm); background: none; color: var(--lf-fg2); font: inherit; cursor: pointer; transition: background var(--lf-fast) var(--lf-ease), color var(--lf-fast); }
.lfc-trigger:hover:not(:disabled), .lfc-trigger[aria-expanded="true"] { background: var(--lf-hover); color: var(--lf-fg); }
.lfc-trigger-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfc-trigger-effort { color: var(--lf-fg3); }
.lfc-trigger.is-muted { gap: 8px; color: var(--lf-fg2); }
.lfc-trigger.is-loading { cursor: default; }
.lfc-trigger .lf-chevron { width: 14px; height: 14px; }

.lf-pop.lfc-pop { width: min(460px, calc(100vw - 16px)); max-width: min(460px, calc(100vw - 16px)); padding: 0; overflow: hidden; }
.lfc-picker { display: flex; flex-direction: column; }
.lfc-body { display: grid; grid-template-columns: 176px minmax(0, 1fr); min-height: 260px; }
.lfc-rail { display: flex; flex-direction: column; gap: 1px; padding: 6px; border-right: .5px solid var(--lf-line); background: color-mix(in srgb, var(--lf-sunken) 55%, transparent); overflow-y: auto; max-height: 340px; }
.lfc-engine { display: flex; align-items: center; gap: 8px; height: 32px; padding: 0 8px; border: 0; border-radius: 8px; background: none; color: var(--lf-fg2); font: inherit; text-align: left; cursor: pointer; transition: background var(--lf-fast) var(--lf-ease), color var(--lf-fast); }
.lfc-engine:hover:not(:disabled) { background: var(--lf-hover); color: var(--lf-fg); }
.lfc-engine.is-active { background: var(--lf-surface); color: var(--lf-fg); font-weight: 500; box-shadow: 0 0 0 .5px var(--lf-line), 0 1px 2px rgba(0,0,0,.04); }
.lfc-engine:disabled { opacity: .4; cursor: not-allowed; filter: grayscale(1); }
.lfc-engine-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lfc-models { display: flex; flex-direction: column; min-width: 0; padding: 6px 6px 4px; }
.lfc-model-list { flex: 1; max-height: 290px; }
.lfc-foot { border-top: .5px solid var(--lf-line); padding: 6px; display: flex; flex-direction: column; gap: 2px; }
.lfc-note { display: flex; align-items: center; gap: 6px; margin: 0; padding: 7px 12px; border-top: .5px solid var(--lf-line); color: var(--lf-fg3); font-size: 11.5px; line-height: 16px; }
.lfc-note > svg { flex: none; }
.lfc-row { display: flex; align-items: center; justify-content: space-between; height: 32px; padding: 0 8px; border: 0; border-radius: 8px; background: none; color: var(--lf-fg); font: inherit; cursor: pointer; }
.lfc-row:hover { background: var(--lf-hover); }
.lfc-row-label { color: var(--lf-fg2); }
.lfc-row-value { display: inline-flex; align-items: center; gap: 4px; color: var(--lf-fg); font-weight: 500; }
.lfc-approval { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 36px; padding: 0 2px 0 8px; }
.lfc-segment { position: relative; display: inline-flex; padding: 2px; border-radius: 9px; background: var(--lf-sunken); box-shadow: inset 0 0 0 .5px var(--lf-line); }
.lfc-segment-item { position: relative; height: 24px; padding: 0 10px; border: 0; border-radius: 7px; background: none; color: var(--lf-fg2); font: inherit; font-size: 12px; cursor: pointer; transition: color var(--lf-fast), background var(--lf-base) var(--lf-ease), box-shadow var(--lf-base) var(--lf-ease); }
.lfc-segment-item:hover { color: var(--lf-fg); }
.lfc-segment-item.is-on { background: var(--lf-surface); color: var(--lf-fg); font-weight: 500; box-shadow: 0 1px 2px rgba(0,0,0,.08), 0 0 0 .5px var(--lf-line); }

.lfc-effort { width: 340px; padding: 8px 12px 14px; animation: lfc-slide var(--lf-base) var(--lf-ease-out); }
@keyframes lfc-slide { from { opacity: 0; transform: translateX(10px); } to { opacity: 1; transform: none; } }
.lfc-back { display: inline-flex; align-items: center; gap: 4px; height: 26px; padding: 0 8px 0 4px; margin-left: -4px; border: 0; border-radius: 7px; background: none; color: var(--lf-fg2); font: inherit; font-size: 12px; cursor: pointer; }
.lfc-back:hover { background: var(--lf-hover); color: var(--lf-fg); }
.lfc-effort-head { display: flex; align-items: baseline; justify-content: space-between; margin: 8px 2px 14px; }
.lfc-effort-value { font: var(--dsw-font-s-strong-14, 600 14px/22px system-ui); color: var(--lf-accent); transition: color var(--lf-base); }
.lfc-effort-control { position: relative; height: 46px; margin: 0 9px; }
.lfc-effort-track { position: absolute; left: 0; right: 0; top: 9px; height: 4px; border-radius: 2px; background: var(--lf-line-strong); }
.lfc-effort-fill { position: absolute; left: 0; top: 0; bottom: 0; width: calc(var(--lfc-ratio) * 100%); border-radius: 2px; background: var(--lf-accent); }
.lfc-effort-tick { position: absolute; top: 50%; width: 6px; height: 6px; margin: -3px 0 0 -3px; border-radius: 50%; corner-shape: round; background: var(--lf-surface); box-shadow: 0 0 0 1.5px var(--lf-line-strong); transition: box-shadow var(--lf-fast); }
.lfc-effort-tick.is-on { box-shadow: 0 0 0 1.5px var(--lf-accent); }
.lfc-effort-thumb { position: absolute; top: 50%; left: calc(var(--lfc-ratio) * 100%); width: 18px; height: 18px; margin: -9px 0 0 -9px; border-radius: 50%; corner-shape: round; background: #fff; box-shadow: 0 1px 3px rgba(0,0,0,.2), 0 0 0 .5px rgba(0,0,0,.1); transition: transform var(--lf-fast) var(--lf-ease); }
.lfc-effort-control:active .lfc-effort-thumb { transform: scale(1.08); }
.lfc-effort-input { position: absolute; left: -9px; right: -9px; top: 0; width: calc(100% + 18px); height: 22px; margin: 0; opacity: 0; cursor: grab; }
.lfc-effort-input:active { cursor: grabbing; }
.lfc-effort-input:focus-visible ~ .lfc-effort-track .lfc-effort-thumb { box-shadow: 0 0 0 3px var(--lf-accent-soft), 0 1px 3px rgba(0,0,0,.2); }
.lfc-effort-labels { position: absolute; left: 0; right: 0; top: 26px; }
.lfc-effort-labels > span { position: absolute; transform: translateX(-50%); color: var(--lf-fg3); font-size: 11px; line-height: 16px; white-space: nowrap; transition: color var(--lf-fast); }
.lfc-effort-labels > span.is-on { color: var(--lf-fg); font-weight: 600; }
`
