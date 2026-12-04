// Audit source/VI key parity. The exact Tencent catalog is presentation-only:
// only the trusted DOM consumer may use it, never generic fragments or user data.
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import vm from 'node:vm';

// Reviewed upstream fragments are not independent platform labels. The two
// slash commands are executable identifiers; sentence fragments must stay
// attached to a vetted, source-authored template (not translated as raw data).
// Pin the upstream English values so an edited/new message cannot silently
// inherit this exception.
export const DEFERRED_EXACT_EN = Object.freeze({
  '/建需求': '/new issue',
  '/跑': '/run',
  '」的': "'s ",
  '」的正文。': "'s body accordingly.",
  '」的节点': '" nodes',
  '」选择至少一个子知识库': '',
  '」重新启动': '", keeping completed upstream results. Existing files and platform changes are not reverted; downstream nodes will re-check the current workspace.',
  '会加载到本平台的个人与项目对话和定时任务。': '',
  '）直接调用平台侧功能：需求、任务、运行、项目等平台操作。': ' (',
  '，以': ' and LOOP nodes running with ',
  '，保留已完成的上游结果。已有文件和平台变更不会回退，后续节点将重新检查当前工作区。': '',
});

const nonempty = value => typeof value === 'string' && value.trim().length > 0;
const tokens = value => value.match(/\$\{[^}]+\}|\{\{[^}]+\}\}|%[sdif]|\$\d+|\n|\\n/g) || [];
const sameTokens = (a, b) => JSON.stringify(tokens(a)) === JSON.stringify(tokens(b));

// This source-level gate complements the behavioral DOM collision tests. It
// prevents the strict checker from counting exact-only entries when an older
// runtime ignores them or could apply them to arbitrary user/provider data.
export function runtimeSupportsTrustedExact(source = '') {
  // A source-owned platform caption may opt in explicitly; all unmarked data
  // fields must remain untouched, even on whole-string dictionary collisions.
  const rawDataGuard =
    /if\s*\(parent\.closest\(DATA_SEL\)\)\s*return;/.test(source) ||
    /if\s*\(parent\.closest\(DATA_SEL\)\s*&&\s*!parent\.matches\(['"]\[data-i18n-platform\]['"]\)\)\s*return;/.test(source);
  return /LF_I18N_EXACT_VI/.test(source) &&
    /const\s+dict\s*=\s*\{\.\.\.fragmentsDict,\s*\.\.\.exactDict\}/.test(source) &&
    /Object\.keys\(fragmentsDict\)/.test(source) &&
    rawDataGuard &&
    /if\s*\(dataAttr\(el,\s*name\)\)\s*continue;/.test(source);
}

export function auditCatalogs({
  normalEnglish = {}, normalVietnamese = {}, exactEnglish = {},
  exactVietnamese = {}, runtimeSource = '',
} = {}) {
  const trusted = runtimeSupportsTrustedExact(runtimeSource);
  const ordinary = Object.keys(normalEnglish);
  const exactKeys = Object.keys(exactEnglish);
  const normalHas = key => nonempty(normalVietnamese[key]);
  const exactHas = key => trusted && nonempty(exactVietnamese[key]);
  const hasAny = key => normalHas(key) || exactHas(key);
  const chosen = key => (exactHas(key) ? exactVietnamese[key] : normalVietnamese[key]);

  const rawNormalMissingKeys = ordinary.filter(key => !normalHas(key));
  const missingKeys = ordinary.filter(key => !hasAny(key));
  const exactBridgedNormal = rawNormalMissingKeys.filter(key => exactHas(key)).length;
  const unknownNormalKeys = Object.keys(normalVietnamese).filter(key => !Object.hasOwn(normalEnglish, key));
  const exactUnknownKeys = Object.keys(exactVietnamese).filter(
    key => !Object.hasOwn(normalEnglish, key) && !Object.hasOwn(exactEnglish, key));

  const exactDeferredKeys = exactKeys.filter(key =>
    !hasAny(key) && !Object.hasOwn(normalEnglish, key) &&
    Object.hasOwn(DEFERRED_EXACT_EN, key) && exactEnglish[key] === DEFERRED_EXACT_EN[key]);
  const deferred = new Set(exactDeferredKeys);
  const exactMissingKeys = exactKeys.filter(key => !hasAny(key) && !deferred.has(key));
  const exactTranslated = exactKeys.filter(hasAny).length;
  const allKeys = new Set([...ordinary, ...exactKeys]);
  const eligibleKeys = [...allKeys].filter(key => !deferred.has(key));
  const missingEligible = eligibleKeys.filter(key => !hasAny(key));

  const tokenMismatchKeys = [...allKeys].filter(key => {
    if (!hasAny(key)) return false;
    // Runtime exact keys override the older broad dictionary when present.
    const english = Object.hasOwn(exactEnglish, key)
      ? exactEnglish[key] : normalEnglish[key];
    return !sameTokens(english, chosen(key));
  });

  const total = ordinary.length;
  const translated = total - missingKeys.length;
  const unknown = unknownNormalKeys.length + exactUnknownKeys.length;
  const result = {
    total, translated, missing: missingKeys.length, unknown,
    tokenMismatches: tokenMismatchKeys.length,
    coverage: (total ? translated / total * 100 : 100).toFixed(2) + '%',
    missingKeys, tokenMismatchKeys, rawNormalMissing: rawNormalMissingKeys.length,
    rawNormalMissingKeys, exactRuntimeTrusted: trusted, exactBridgedNormal,
    exactTotal: exactKeys.length, exactVietnameseEntries: Object.keys(exactVietnamese).length,
    exactTranslated, exactMissing: exactMissingKeys.length,
    exactDeferred: exactDeferredKeys.length, exactMissingKeys, exactDeferredKeys,
    exactUnknown: exactUnknownKeys.length, exactUnknownKeys,
    exactDeferredReasons: exactDeferredKeys.map(key => ({
      key, reason: key.startsWith('/') ? 'CLI identifier; preserve literal command'
        : 'Sentence fragment; no safe standalone source provenance',
    })),
    eligibleTotal: eligibleKeys.length,
    eligibleTranslated: eligibleKeys.length - missingEligible.length,
    eligibleCoverage: (eligibleKeys.length ? (eligibleKeys.length - missingEligible.length) / eligibleKeys.length * 100 : 100).toFixed(2) + '%',
  };
  result.strictFailure = unknown > 0 || result.missing > 0 ||
    result.exactMissing > 0 || result.tokenMismatches > 0;
  return result;
}

// A normal import exposes pure audit logic to source-backed regression tests;
// executing the file keeps the existing no-network CLI.
if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  const context = vm.createContext({ window: {} });
  for (const f of ['i18n-en.js', 'i18n-vi.js']) {
    vm.runInContext(readFileSync(new URL('../../web/' + f, import.meta.url), 'utf8'), context, { filename: f });
  }
  const window = context.window;
  const result = auditCatalogs({
    normalEnglish: window.LF_I18N_EN,
    normalVietnamese: window.LF_I18N_VI,
    exactEnglish: window.LF_I18N_EXACT_EN,
    exactVietnamese: window.LF_I18N_EXACT_VI,
    runtimeSource: readFileSync(new URL('../../web/i18n.js', import.meta.url), 'utf8'),
  });
  console.log(JSON.stringify(result, null, 2));
  if (result.unknown || result.tokenMismatches || (process.argv.includes('--strict') && result.strictFailure)) {
    process.exitCode = 1;
  }
}
