import { readFileSync } from "node:fs";
import { URL as NodeURL } from "node:url";
import { JSDOM } from "jsdom";
import { expect, test } from "vitest";

const web = new NodeURL("../../web/", import.meta.url);
const source = (name) => readFileSync(new NodeURL(name, web), "utf8");

function shell(lang) {
  const dom = new JSDOM(source("index.html"), { url: "https://example.test", runScripts: "outside-only" });
  const { window } = dom;
  window.document.documentElement.dataset.lang = lang;
  window.matchMedia = () => ({ matches: true });
  window.eval(source("i18n-en.js"));
  window.eval(source("i18n.js"));
  return dom;
}

test("shell static labels follow language without translating matching user text", async () => {
  const en = shell("en");
  const zh = shell("zh");
  try {
    expect(en.window.document.querySelector("#dashboardView h1").textContent).toBe("Work overview");
    expect(zh.window.document.querySelector("#dashboardView h1").textContent).toBe("工作总览");
    const options = [...en.window.document.querySelectorAll("#skillhubSort option")];
    expect(options.map((option) => [option.value, option.textContent])).toEqual([
      ["downloads", "By downloads"], ["score", "By overall score"], ["updated_at", "Recently updated"],
    ]);
    expect(zh.window.document.querySelector('#skillhubSort option[value="downloads"]').textContent).toBe("按下载量");
    expect(en.window.document.querySelector("#skillhubMarket a").textContent).toBe("skillhub.cn");
    const user = en.window.document.createElement("span");
    user.textContent = "工作总览";
    en.window.document.body.append(user);
    await new Promise((resolve) => en.window.setTimeout(resolve, 0));
    expect(user.textContent).toBe("Work overview");
    const data = en.window.document.createElement("span");
    data.setAttribute("data-i18n-data", "");
    data.setAttribute("title", "保存");
    data.textContent = "保存";
    en.window.document.body.append(data);
    const labelled = en.window.document.createElement("button");
    labelled.setAttribute("data-i18n-data-attrs", "aria-label");
    labelled.setAttribute("aria-label", "保存");
    en.window.document.body.append(labelled);
    await new Promise((resolve) => en.window.setTimeout(resolve, 0));
    expect(data.textContent).toBe("Save");
    expect(data.title).toBe("保存");
    expect(labelled.getAttribute("aria-label")).toBe("保存");
    const title = en.window.document.querySelector('#flowCommandTitle');
    expect(title.textContent).toBe('Select or create a LOOP');
    title.textContent = '用户命名';
    await new Promise((resolve) => en.window.setTimeout(resolve, 0));
    expect(title.textContent).toBe('用户命名');
    title.textContent = '选择或新建 LOOP';
    await new Promise((resolve) => en.window.setTimeout(resolve, 0));
    expect(title.textContent).toBe('Select or create a LOOP');
    expect(en.window.document.querySelector('.as-top-copy').textContent).toContain('Only a name and model are required');
    expect(zh.window.document.querySelector('.as-top-copy').textContent).toContain('只需名称和模型');
    const source = en.window.document.querySelector('#scheduleJobForm select[name="source"]');
    expect([...source.options].map((option) => option.value)).toEqual(['', 'github', 'gongfeng', 'tapd']);
    expect(source.options[0].textContent).toBe('Sync all configured sources');
    expect(zh.window.document.querySelector('#scheduleJobForm select[name="source"]').options[0].textContent).toBe('同步所有已配置来源');
    const input = en.window.document.querySelector('#chatInput');
    expect(input.getAttribute('aria-label')).toBe('Issue description');
    expect(input.placeholder).toContain('What needs to be done?');
    expect(zh.window.document.querySelector('#chatInput').getAttribute('aria-label')).toBe('需求描述');
    expect(en.window.document.querySelector('#reqMarkdownPreview').getAttribute('aria-label')).toBe('Issue description preview');
    const repo = en.window.document.querySelector('#reqBaseBranch');
    repo.placeholder = '用户的仓库';
    await new Promise((resolve) => en.window.setTimeout(resolve, 0));
    expect(repo.placeholder).toBe('用户的仓库');
  } finally {
    en.window.close();
    zh.window.close();
  }
});

test('requirement character count follows language without changing input', () => {
  const code = source('app/composer.js');
  const fn = code.slice(code.indexOf('function updateReqCharCount('), code.indexOf('function onReqDescriptionInput('));
  for (const [language, expected] of [['en', '3 characters'], ['zh', '3 字']]) {
    const dom = shell(language);
    try {
      const { window } = dom;
      window.$ = (selector) => window.document.querySelector(selector);
      window.document.querySelector('#chatInput').value = '你好!';
      window.eval(`${fn}\nupdateReqCharCount();`);
      expect(window.document.querySelector('#reqCharCount').textContent).toBe(expected);
      expect(window.document.querySelector('#chatInput').value).toBe('你好!');
    } finally { dom.window.close(); }
  }
});
