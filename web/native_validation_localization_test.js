// 中文界面的表单校验文案：原生气泡跟随浏览器语言，界面语言是中文时也要给中文提示。
// 接管逻辑在 native-validation.js，由主界面（index.html）和登录页（login.html）共同加载。
const fs = require('node:fs');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const bundle = fs.readFileSync(process.argv[2], 'utf8');

const start = bundle.indexOf('let validationNoticeTimer = 0;');
assert(start >= 0, 'validation helpers missing from native-validation.js');
const source = bundle.slice(start).replace(/^localizeNativeValidation\(\);\n/m, '');
assert(!source.includes('localizeNativeValidation();'), 'the self-invoking call must stay the last line');
// boot.js 定义的界面语言字典：中文界面取第一条，英文界面取第二条。
const context = { document: { documentElement: { dataset: { lang: 'zh' } } }, lfT: (zh, en) => (context.document.documentElement.dataset.lang === 'en' && en !== undefined ? en : zh) };
vm.createContext(context);
vm.runInContext(source + '\nthis.api = { validationMessageFor, validationNoticeMessages };', context);
const { validationMessageFor } = context.api;

const field = (validity, extra = {}) => ({ validity: { valid: false, ...validity }, type: 'text', min: '', max: '', maxLength: 80, minLength: 0, validationMessage: 'Please fill out this field.', ...extra });

// 没有任何 validity 位时退回浏览器原文，不臆造文案。
assert.equal(validationMessageFor(field({})), 'Please fill out this field.');
assert.equal(validationMessageFor({ validity: { valid: true }, validationMessage: '' }), '');
assert.equal(validationMessageFor(field({ valueMissing: true })), '请填写此项');
assert.equal(validationMessageFor(field({ typeMismatch: true }, { type: 'url' })), '请填写有效的网址');
assert.equal(validationMessageFor(field({ typeMismatch: true }, { type: 'email' })), '请填写有效的邮箱地址');
assert.equal(validationMessageFor(field({ rangeOverflow: true }, { type: 'number', max: '600' })), '数值不能大于 600');
assert.equal(validationMessageFor(field({ rangeUnderflow: true }, { type: 'number', min: '1' })), '数值不能小于 1');
assert.equal(validationMessageFor(field({ tooLong: true }, { maxLength: 80 })), '最多 80 个字符');
assert.equal(validationMessageFor(field({ patternMismatch: true })), '请按提示的格式填写');
assert.equal(validationMessageFor(field({ badInput: true })), '请输入有效的值');
assert.equal(validationMessageFor({ validity: { valid: false }, type: 'text', validationMessage: 'Custom message' }), 'Custom message');
// 接管后的 getter 会调用 validationMessageFor；没有注入原始 getter 时不能回头读 validationMessage（会无限递归）。
// setCustomValidity 设置的自定义错误优先，保留原文。
assert.equal(validationMessageFor(field({})), 'Please fill out this field.');
assert.equal(validationMessageFor(field({ valueMissing: true, customError: true }, { validationMessage: '请使用其他密钥名称' })), '请使用其他密钥名称');

// 英文界面使用同一份字典的英文分支。
context.document.documentElement.dataset.lang = 'en';
const en = context.api.validationNoticeMessages();
assert.equal(en.valueMissing, 'Please fill out this field.');
assert.equal(en.rangeOverflow({ max: '600' }), 'Value must be less than or equal to 600.');

// 两个带原生校验表单的页面都必须在 i18n.js 之后加载 native-validation.js，并放置 #validationNotice 容器。
for (const page of ['index.html', 'login.html']) {
  const html = fs.readFileSync(page, 'utf8');
  const at = html.indexOf('/native-validation.js');
  assert(at >= 0, `${page} loads native-validation.js`);
  assert(at > html.indexOf('/i18n.js'), `${page} loads native-validation.js after i18n.js`);
  assert(html.includes('id="validationNotice"'), `${page} has the #validationNotice host`);
}
console.log('native validation localization ok');
