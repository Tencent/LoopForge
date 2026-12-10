// 浏览器原生表单校验气泡跟随浏览器语言，中文界面里仍是英文（"Please fill out this field."）。
// 中文界面把 validationMessage 换成 lfT 中文并在提交该字段时展示；英文界面保留浏览器本地化文案。
// 错误文案按 validity 状态取，不逐条翻译英文原文，因此浏览器语言不同也不影响。
// 由 index.html 和 login.html 等带原生校验表单的页面共同加载（必须在 i18n.js 之后）。
let validationNoticeTimer = 0;
const validationNoticeMessages = () => ({
  valueMissing: lfT('请填写此项', 'Please fill out this field.'),
  badInput: lfT('请输入有效的值', 'Enter a valid value.'),
  typeMismatch: (el) => el.type === 'email' ? lfT('请填写有效的邮箱地址', 'Enter an email address.') : lfT('请填写有效的网址', 'Enter a URL.'),
  patternMismatch: lfT('请按提示的格式填写', 'Match the requested format.'),
  rangeUnderflow: (el) => lfT(`数值不能小于 ${el.min}`, `Value must be greater than or equal to ${el.min}.`),
  rangeOverflow: (el) => lfT(`数值不能大于 ${el.max}`, `Value must be less than or equal to ${el.max}.`),
  stepMismatch: lfT('请按有效的步长输入', 'Enter a valid value.'),
  tooLong: (el) => lfT(`最多 ${el.maxLength} 个字符`, `Use ${el.maxLength} characters or fewer.`),
  tooShort: (el) => lfT(`至少 ${el.minLength} 个字符`, `Use ${el.minLength} characters or more.`),
});
function validationMessageFor(el, nativeMessage = el?.validationMessage || ''){
  const v = el?.validity;
  if (!v || v.valid) return '';
  if (v.customError) return nativeMessage;
  const copy = validationNoticeMessages();
  for (const key of ['valueMissing','badInput','typeMismatch','patternMismatch','rangeUnderflow','rangeOverflow','stepMismatch','tooLong','tooShort']) {
    if (!v[key]) continue;
    const text = copy[key];
    return typeof text === 'function' ? text(el) : text;
  }
  return nativeMessage;
}
// 原生气泡弹出时不触发任何事件，所以接管 validationMessage，再在聚焦/输入时补一个可读的提示。
function showValidationNotice(el, message = el?.validationMessage){
  if (!message) return;
  const host = document.getElementById('validationNotice');
  if (!host) return;
  // 模态 <dialog> 在顶层渲染，会盖住普通层里的提示；把它放进打开的那层模态里。
  const modal = el?.closest?.('dialog[open]');
  if (modal && !modal.contains(host)) modal.appendChild(host);
  host.textContent = message;
  host.hidden = false;
  clearTimeout(validationNoticeTimer);
  validationNoticeTimer = setTimeout(() => { host.hidden = true; }, 3000);
}
function localizeNativeValidation(){
  if (typeof HTMLElement === 'undefined') return;
  // validationMessage 定义在 HTMLInputElement / HTMLTextAreaElement / HTMLSelectElement 上，不在 HTMLElement。
  const protos = ['HTMLInputElement','HTMLTextAreaElement','HTMLSelectElement'].map(name => globalThis[name]?.prototype).filter(Boolean);
  // 只在中文界面替换文案；英文界面交还给浏览器（Chrome/Edge 会按系统语言显示）。
  const active = () => document.documentElement.dataset.lang !== 'en';
  for (const proto of protos) {
    const descriptor = Object.getOwnPropertyDescriptor(proto, 'validationMessage');
    if (!descriptor?.get || descriptor.set) continue;
    const original = descriptor.get;
    Object.defineProperty(proto, 'validationMessage', {
      configurable: true,
      get() {
        const nativeMessage = original.call(this);
        if (!active() || !this.willValidate || this.validity.valid) return nativeMessage;
        return validationMessageFor(this, nativeMessage);
      },
    });
    const nativeReport = proto.reportValidity;
    if (nativeReport) proto.reportValidity = function(){ const ok = nativeReport.call(this); if (!ok && active()) showValidationNotice(this); return ok; };
  }
  if (!protos.length) return;
  // 提示与聚焦要等 invalid 派发结束：页面自己的 invalid 监听会展开隐藏的 Tab/面板、
  // 用 setCustomValidity 换掉通用文案（如「请填写名称」），在它之前读到的文案和位置都不对。
  let pendingValidationNotice = 0;
  function scheduleValidationNotice(el){
    clearTimeout(pendingValidationNotice);
    pendingValidationNotice = setTimeout(() => {
      if (!el?.isConnected) return;
      el.focus();
      showValidationNotice(el);
    }, 0);
  }
  // 原生提交的气泡由浏览器进程自己绘制，读不到替换后的文案（不会经过页面 JS），也不触发可靠的 submit 事件；
  // 中文界面改为在点击提交时先让浏览器跑一遍交互式校验，有字段未通过就拦下这次提交。
  const validityProto = globalThis.ValidityState?.prototype;
  const validityDescriptor = flag => validityProto && Object.getOwnPropertyDescriptor(validityProto, flag)?.get;
  const nativeFlags = ['customError','badInput','patternMismatch','rangeOverflow','rangeUnderflow','stepMismatch','tooLong','tooShort','typeMismatch','valueMissing'].map(validityDescriptor).filter(Boolean);
  const invalidField = form => [...form.elements].find(el => el.willValidate && nativeFlags.some(get => { try { return get.call(el.validity); } catch { return false; } }));
  document.addEventListener('click', event => {
    const button = event.target?.closest?.('button, input');
    if (!button || !active() || (button.type !== 'submit' && button.type !== 'image')) return;
    const form = button.form;
    if (!form || form.noValidate) return;
    // 按钮已经禁用（例如上次提交中）时浏览器不会提交，这里也不拦。
    if (button.disabled) return;
    const first = invalidField(form);
    if (!first) return;
    event.preventDefault();
    // 浏览器自己的交互式校验：派发 invalid（页面监听据此展开隐藏字段、改文案、标红），
    // 再由下面的 invalid 监听把原生气泡换成中文提示。
    form.reportValidity();
  }, true);
  // 输入框里按 Enter 的隐式提交不走 click，submit 事件又只在通过校验后才派发；
  // invalid 事件在每个未通过字段上触发（不冒泡，捕获可见），中文界面在这里压掉原生气泡并给出中文提示。
  document.addEventListener('invalid', event => {
    if (!active()) return;
    // invalid 在 Chromium 里 cancelable：preventDefault 压掉原生气泡（已实测），
    // 再对第一个未通过字段聚焦并给出中文提示（与点击路径的行为一致）。
    event.preventDefault();
    const el = event.target;
    if (!el?.willValidate || el.form?.noValidate || invalidField(el.form) !== el) return;
    scheduleValidationNotice(el);
  }, true);
  // 兜底：没有 invalid 事件（例如脚本直接 requestSubmit）时仍在提交时检查一次。
  document.addEventListener('submit', event => {
    const form = event.target;
    if (!active() || !form || !(form instanceof HTMLFormElement) || form.noValidate) return;
    const first = invalidField(form);
    if (!first) return;
    event.preventDefault();
    scheduleValidationNotice(first);
  }, true);
  // 气泡出现后会随第一次输入消失；有提示时也在输入后收起自己。
  document.addEventListener('input', () => { const host = document.getElementById('validationNotice'); if (host) host.hidden = true; }, true);
  // 模态关闭后把提示放回页面末尾，下次打开再挪进去。
  document.addEventListener('close', event => {
    const host = document.getElementById('validationNotice');
    if (host && event.target instanceof HTMLDialogElement && event.target.contains(host)) document.body.appendChild(host);
  }, true);
  // 切换界面语言（lfSetLang 派发 loopforge:lang-leave 后整页重载）时先收起提示：旧语言的文案在切换动画期间是噪音。
  window.addEventListener('loopforge:lang-leave', () => { const host = document.getElementById('validationNotice'); if (host) host.hidden = true; });
}
localizeNativeValidation();
