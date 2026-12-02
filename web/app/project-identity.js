// Project id/key rules shared by the project-settings wizard (web/app/project-wizard.js)
// and the chat quick-access wizard (chatbot/src/QuickAccessWizard.jsx), so both
// entries derive the same identity from a name and reject the same input.
(() => {
  const words = name => String(name || '')
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2')
    .match(/[A-Za-z0-9]+/g) || [];

  // Without a pinyin library a name with no latin letters falls back to proj-<seed> / PRJ.
  function generate(name, projects = [], seed = '') {
    const parts = words(name), alpha = parts.map(w => w.replace(/[^A-Za-z]/g, '')).filter(Boolean);
    const taken = new Set(['new', ...(projects || []).map(p => String(p?.id || '').toLowerCase())]);
    const keys = new Set((projects || []).map(p => String(p?.key || '').toUpperCase()));
    let id, key;
    if (alpha.length) {
      // Leave room under the 64-character id column for a -N suffix.
      id = parts.join('-').toLowerCase().slice(0, 56).replace(/-+$/, '');
      key = (alpha.length > 1 ? alpha.map(w => w[0]).join('') : alpha[0].length <= 6 ? alpha[0] : alpha[0].slice(0, 3)).toUpperCase().slice(0, 6);
    } else {
      const s = String(seed || '').toLowerCase().replace(/[^a-z0-9]/g, '').slice(0, 4) || Math.random().toString(36).slice(2, 6);
      id = 'proj-' + s; key = 'PRJ';
    }
    const baseId = id; for (let n = 2; taken.has(id); n++) id = `${baseId}-${n}`;
    const letter = i => String.fromCharCode(65 + i), baseKey = key.slice(0, 5), longKey = key.slice(0, 4);
    for (let i = 0; keys.has(key) && i < 26; i++) key = baseKey + letter(i);
    for (let i = 0; keys.has(key) && i < 676; i++) key = longKey + letter(Math.floor(i / 26)) + letter(i % 26);
    return { id, key };
  }

  // Returns {field, message} for the first problem with a new project's name, id or key, or null.
  function problem({ name, id, key } = {}, projects = []) {
    if (!String(name || '').trim()) return { field: 'name', message: '项目名称不能为空' };
    const value = String(id || '');
    if (!value) return { field: 'id', message: '项目标识不能为空' };
    if ([...value].length > 64) return { field: 'id', message: '项目标识不能超过 64 个字符' };
    if (/[\s\/\\?#%\u0000-\u001f\u007f]/.test(value)) return { field: 'id', message: '项目标识不能包含空格或 / \\ ? # % 字符' };
    if (value.toLowerCase() === 'new' || (projects || []).some(p => String(p?.id || '').toLowerCase() === value.toLowerCase()))
      return { field: 'id', message: `项目标识「${value}」已被占用，请换一个` };
    if (!String(key || '').trim()) return { field: 'key', message: '项目 Key 不能为空' };
    return null;
  }

  globalThis.LoopForgeProjectIdentity = { words, generate, problem };
})();
