// Plugin styles. Only DSH theme tokens are referenced (with neutral fallbacks
// so a renamed token degrades appearance, never layout). Every class carries
// the `lf-` prefix; nothing here styles host elements (see compat/).

export const CSS = String.raw`
.lf {
  --lf-ease: cubic-bezier(.2, .8, .2, 1);
  --lf-ease-out: cubic-bezier(.16, 1, .3, 1);
  --lf-fast: 120ms;
  --lf-base: 180ms;
  --lf-slow: 260ms;
  --lf-fg: var(--dsw-alias-label-primary, #0f1115);
  --lf-fg2: var(--dsw-alias-label-secondary, #61666b);
  --lf-fg3: var(--dsw-alias-label-tertiary, #81858c);
  --lf-fg4: var(--dsw-alias-label-caption, #adb2b8);
  --lf-accent: var(--dsw-alias-state-business-primary, #4176e6);
  --lf-accent-soft: color-mix(in srgb, var(--lf-accent) 12%, transparent);
  --lf-ok: var(--dsw-alias-state-success-primary, #2ea043);
  --lf-ok-soft: color-mix(in srgb, var(--lf-ok) 10%, transparent);
  --lf-warn: var(--dsw-alias-state-warn-primary, #e09100);
  --lf-warn-soft: color-mix(in srgb, var(--lf-warn) 10%, transparent);
  --lf-err: var(--dsw-alias-state-error-primary, #e5484d);
  --lf-err-soft: color-mix(in srgb, var(--lf-err) 8%, transparent);
  --lf-idle: var(--dsw-alias-state-idle-primary, #adb2b8);
  --lf-line: var(--dsw-alias-border-l2, rgba(0,0,0,.08));
  --lf-line-strong: var(--dsw-alias-border-l3, rgba(0,0,0,.14));
  --lf-hover: var(--dsw-alias-interactive-bg-hover, rgba(0,0,0,.04));
  --lf-active: var(--dsw-alias-interactive-bg-active, rgba(0,0,0,.07));
  --lf-surface: var(--dsw-alias-bg-layer-1, #fff);
  --lf-sunken: var(--dsw-alias-bg-module-platform, #f5f6f7);
  --lf-menu: var(--dsw-menu-surface-fill, var(--dsw-specific-menu, rgba(255,255,255,.92)));
  --lf-r-sm: var(--dsw-radius-sm, 8px);
  --lf-r-md: var(--dsw-radius-md, 12px);
  --lf-r-lg: var(--dsw-radius-lg, 16px);
  font: var(--dsw-font-xs-13, 400 13px/20px system-ui);
  font-family: var(--dsw-font-family, system-ui);
  color: var(--lf-fg);
  -webkit-font-smoothing: antialiased;
}
.lf *, .lf *::before, .lf *::after { box-sizing: border-box; }
.lf :focus-visible { outline: 2px solid var(--lf-accent); outline-offset: 2px; }
.lf-sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }

/* —— Buttons —— */
.lf-btn {
  height: 28px; padding: 0 12px; display: inline-flex; align-items: center; justify-content: center; gap: 6px;
  border-radius: var(--lf-r-sm); border: 0.5px solid var(--lf-line-strong); background: var(--lf-surface);
  color: var(--lf-fg); font: var(--dsw-font-xs-strong-13, 500 13px/20px system-ui); cursor: pointer; white-space: nowrap;
  transition: background var(--lf-fast) var(--lf-ease), border-color var(--lf-fast) var(--lf-ease), transform var(--lf-fast) var(--lf-ease), opacity var(--lf-fast);
}
.lf-btn:hover:not(:disabled) { background: var(--lf-hover); }
.lf-btn:active:not(:disabled) { transform: scale(.98); background: var(--lf-active); }
.lf-btn:disabled { opacity: .45; cursor: not-allowed; }
.lf-btn.is-primary { background: var(--lf-fg); color: var(--dsw-alias-label-primary-inverted, #fff); border-color: transparent; }
.lf-btn.is-primary:hover:not(:disabled) { background: var(--lf-fg); opacity: .88; }
.lf-btn.is-danger { color: var(--lf-err); }
.lf-btn.is-ghost { border-color: transparent; background: transparent; color: var(--lf-fg2); padding: 0 8px; }
.lf-btn.is-ghost:hover:not(:disabled) { color: var(--lf-fg); background: var(--lf-hover); }
.lf-btn.is-link { border: 0; background: none; padding: 0; height: auto; color: var(--lf-accent); font-weight: 500; }
.lf-btn.is-link:hover:not(:disabled) { background: none; text-decoration: underline; text-underline-offset: 2px; }
.lf-btn.is-sm { height: 24px; padding: 0 8px; font-size: 12px; border-radius: 7px; }
.lf-btn .lf-spin { margin-left: -2px; }

/* —— Inputs —— */
.lf-input {
  width: 100%; height: 28px; padding: 0 10px; border-radius: var(--lf-r-sm); border: 0.5px solid var(--lf-line-strong);
  background: var(--lf-surface); color: var(--lf-fg); font: inherit; outline: none;
  transition: border-color var(--lf-fast) var(--lf-ease), box-shadow var(--lf-fast) var(--lf-ease);
}
.lf-input::placeholder { color: var(--lf-fg4); }
.lf-input:hover:not(:disabled) { border-color: var(--lf-fg4); }
.lf-input:focus { border-color: var(--lf-accent); box-shadow: 0 0 0 3px var(--lf-accent-soft); }
.lf-input[aria-invalid="true"] { border-color: var(--lf-err); box-shadow: 0 0 0 3px var(--lf-err-soft); }
.lf-input:disabled { color: var(--lf-fg3); background: var(--lf-sunken); cursor: not-allowed; }
.lf-input-wrap { position: relative; display: flex; align-items: center; }
.lf-input-wrap .lf-input { padding-right: 34px; }
.lf-input-wrap .lf-input-tail { position: absolute; right: 4px; }

/* —— Select trigger —— */
.lf-select {
  width: 100%; height: 28px; padding: 0 8px 0 10px; display: flex; align-items: center; gap: 8px; text-align: left;
  border-radius: var(--lf-r-sm); border: 0.5px solid var(--lf-line-strong); background: var(--lf-surface); color: var(--lf-fg);
  font: inherit; cursor: pointer; transition: border-color var(--lf-fast) var(--lf-ease), box-shadow var(--lf-fast) var(--lf-ease);
}
.lf-select:hover:not(:disabled) { border-color: var(--lf-fg4); }
.lf-select[aria-expanded="true"] { border-color: var(--lf-accent); box-shadow: 0 0 0 3px var(--lf-accent-soft); }
.lf-select:disabled { color: var(--lf-fg3); background: var(--lf-sunken); cursor: not-allowed; }
.lf-select-value { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; overflow: hidden; }
.lf-select-value > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lf-select-meta { color: var(--lf-fg3); font-size: 12px; white-space: nowrap; }
.lf-chevron { color: var(--lf-fg3); flex: none; transition: transform var(--lf-base) var(--lf-ease); }
[aria-expanded="true"] > .lf-chevron { transform: rotate(180deg); }

/* —— Popover / listbox —— */
.lf-overlay { position: absolute; width: 0; height: 0; overflow: visible; }
.lf-pop {
  position: fixed; z-index: 2147483000; min-width: 200px; max-width: min(420px, calc(100vw - 16px));
  padding: 4px; border-radius: var(--lf-r-md); background: var(--lf-menu);
  backdrop-filter: var(--dsw-menu-backdrop-filter, blur(40px) saturate(150%)); -webkit-backdrop-filter: var(--dsw-menu-backdrop-filter, blur(40px) saturate(150%));
  box-shadow: var(--dsw-elevation-prominent, 0 12px 32px rgba(0,0,0,.12), 0 0 0 .5px rgba(0,0,0,.08));
  transform-origin: var(--lf-origin, top left);
  animation: lf-pop-in var(--lf-base) var(--lf-ease-out);
}
.lf-pop.is-leaving { animation: lf-pop-out var(--lf-fast) var(--lf-ease) forwards; pointer-events: none; }
@keyframes lf-pop-in { from { opacity: 0; transform: translateY(var(--lf-shift, -4px)) scale(.97); } to { opacity: 1; transform: none; } }
@keyframes lf-pop-out { to { opacity: 0; transform: translateY(var(--lf-shift, -4px)) scale(.98); } }
.lf-pop-search { padding: 4px 4px 6px; }
.lf-pop-search .lf-input { height: 28px; border-radius: 7px; }
.lf-pop-list { max-height: 320px; overflow-y: auto; overscroll-behavior: contain; }
.lf-pop-group { padding: 6px 8px 2px; color: var(--lf-fg3); font: var(--dsw-font-xxxs-strong-11, 600 11px/16px system-ui); letter-spacing: .02em; }
.lf-opt {
  position: relative; display: flex; align-items: center; gap: 8px; min-height: 30px; padding: 5px 8px; border-radius: 8px;
  cursor: pointer; color: var(--lf-fg); user-select: none; transition: background var(--lf-fast) var(--lf-ease);
}
.lf-opt[data-active="true"] { background: var(--lf-hover); }
.lf-opt[aria-selected="true"] .lf-opt-check { opacity: 1; transform: scale(1); }
.lf-opt[aria-disabled="true"] { color: var(--lf-fg4); cursor: default; }
.lf-opt-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.lf-opt-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lf-opt-desc { color: var(--lf-fg3); font-size: 12px; line-height: 18px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lf-opt-meta { margin-left: auto; color: var(--lf-fg3); font-size: 12px; white-space: nowrap; display: inline-flex; align-items: center; gap: 6px; }
.lf-opt-check { color: var(--lf-accent); opacity: 0; transform: scale(.6); transition: opacity var(--lf-fast), transform var(--lf-base) var(--lf-ease-out); flex: none; }
.lf-opt-empty { padding: 14px 8px; color: var(--lf-fg3); text-align: center; font-size: 12px; }
.lf-sep { height: .5px; margin: 4px 6px; background: var(--lf-line); }

/* —— Status —— */
.lf-dot { width: 8px; height: 8px; border-radius: 50%; corner-shape: round; flex: none; background: var(--lf-idle); position: relative; }
.lf-dot.is-ok { background: var(--lf-ok); }
.lf-dot.is-warn { background: var(--lf-warn); }
.lf-dot.is-err { background: var(--lf-err); }
.lf-dot.is-busy { background: var(--lf-accent); }
.lf-dot.is-busy::after, .lf-dot.is-ok.is-live::after {
  content: ''; position: absolute; inset: -3px; border-radius: 50%; corner-shape: round; border: 1.5px solid currentColor; color: inherit;
  background: none; opacity: 0; animation: lf-ping 1.6s var(--lf-ease) infinite;
}
.lf-dot.is-busy::after { color: var(--lf-accent); }
.lf-dot.is-ok.is-live::after { color: var(--lf-ok); animation-iteration-count: 2; }
@keyframes lf-ping { 0% { opacity: .55; transform: scale(.6); } 100% { opacity: 0; transform: scale(1.6); } }
.lf-badge { display: inline-flex; align-items: center; height: 18px; padding: 0 6px; border-radius: 9px; corner-shape: round; font-size: 11px; font-weight: 600; line-height: 18px; background: var(--lf-sunken); color: var(--lf-fg2); white-space: nowrap; }
.lf-badge.is-warn { background: var(--lf-warn-soft); color: var(--lf-warn); }
.lf-badge.is-err { background: var(--lf-err-soft); color: var(--lf-err); }
.lf-badge.is-ok { background: var(--lf-ok-soft); color: var(--lf-ok); }
.lf-badge.is-accent { background: var(--lf-accent-soft); color: var(--lf-accent); }
.lf-spin { animation: lf-rotate .8s linear infinite; flex: none; }
@keyframes lf-rotate { to { transform: rotate(360deg); } }
.lf-skeleton { display: block; height: 12px; border-radius: 6px; background: linear-gradient(90deg, var(--lf-sunken) 25%, var(--lf-hover) 50%, var(--lf-sunken) 75%); background-size: 200% 100%; animation: lf-shimmer 1.4s linear infinite; }
@keyframes lf-shimmer { to { background-position: -200% 0; } }

/* —— Error notice —— */
.lf-error {
  display: grid; grid-template-columns: 16px 1fr; gap: 2px 10px; padding: 10px 12px; border-radius: var(--lf-r-md);
  background: var(--lf-err-soft); color: var(--lf-fg); animation: lf-rise var(--lf-base) var(--lf-ease-out);
}
.lf-error.is-warn { background: var(--lf-warn-soft); }
.lf-error > .lf-icon { color: var(--lf-err); margin-top: 2px; }
.lf-error.is-warn > .lf-icon { color: var(--lf-warn); }
.lf-error-title { font-weight: 500; overflow-wrap: anywhere; }
.lf-error-detail { grid-column: 2; color: var(--lf-fg2); font-size: 12px; line-height: 18px; overflow-wrap: anywhere; }
.lf-error-actions { grid-column: 2; display: flex; flex-wrap: wrap; align-items: center; gap: 4px 14px; margin-top: 4px; font-size: 12px; }
.lf-error-actions .lf-btn.is-link { font-size: 12px; }
.lf-error-trace { grid-column: 2; color: var(--lf-fg3); font: 11px/16px ui-monospace, SFMono-Regular, Menlo, monospace; user-select: all; }
.lf-error.is-compact { grid-template-columns: 14px 1fr auto; padding: 6px 8px 6px 10px; border-radius: 8px; align-items: center; }
.lf-error.is-compact > .lf-icon { margin-top: 0; }
.lf-error.is-compact .lf-error-title { font-weight: 400; font-size: 12px; line-height: 18px; }
.lf-error.is-compact .lf-error-actions { grid-column: auto; margin: 0; flex-wrap: nowrap; }
.lf-copy-fallback { grid-column: 1 / -1; width: 100%; min-height: 120px; margin-top: 6px; padding: 8px; border-radius: 8px; border: .5px solid var(--lf-line-strong); background: var(--lf-surface); color: var(--lf-fg); font: 11px/16px ui-monospace, Menlo, monospace; resize: vertical; }
@keyframes lf-rise { from { opacity: 0; transform: translateY(4px); } to { opacity: 1; transform: none; } }

/* —— Copy button morph —— */
.lf-copy { position: relative; }
.lf-copy .lf-copy-face { display: inline-flex; align-items: center; gap: 4px; transition: opacity var(--lf-fast), transform var(--lf-base) var(--lf-ease-out); }
.lf-copy .lf-copy-done { position: absolute; left: 0; opacity: 0; transform: translateY(4px); color: var(--lf-ok); }
.lf-copy.is-done .lf-copy-idle { opacity: 0; transform: translateY(-4px); }
.lf-copy.is-done .lf-copy-done { opacity: 1; transform: none; }

/* —— Tooltip —— */
.lf-tip-host { position: relative; display: inline-flex; }
.lf-tip {
  position: fixed; z-index: 2147483001; max-width: 280px; padding: 5px 8px; border-radius: 7px; pointer-events: none;
  background: var(--dsw-alias-tooltip-bg, rgba(20,22,26,.92)); color: var(--dsw-alias-label-primary-inverted, #fff);
  font-size: 12px; line-height: 18px; animation: lf-tip-in var(--lf-fast) var(--lf-ease-out);
}
@keyframes lf-tip-in { from { opacity: 0; transform: translateY(2px); } to { opacity: 1; transform: none; } }

@media (prefers-reduced-motion: reduce) {
  .lf *, .lf *::before, .lf *::after, .lf-pop, .lf-tip { animation-duration: 1ms !important; animation-iteration-count: 1 !important; transition-duration: 1ms !important; }
}
`
