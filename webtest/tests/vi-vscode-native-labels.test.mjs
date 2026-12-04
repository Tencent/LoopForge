import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";

const source = readFileSync(new URL("../../web/vscode.js", import.meta.url), "utf8");
const begin = source.indexOf("windowIndicator: {");
const end = source.indexOf("\n      });", begin);
assert.ok(begin >= 0 && end > begin, "VS Code options are present");
const nativeOptions = source.slice(begin, end);
const translator = lang => (zh, en, vi) => lang === "vi" ? vi : lang === "en" ? en : zh;

function options(lang, readOnly) {
  const actions = [];
  const context = {
    window: { lfT: translator(lang) },
    runId: "run-123456789012",
    embedded: true,
    workspaceReadOnly: readOnly,
    postParent: action => actions.push(action),
    openVSCodeWindow: () => true,
  };
  return { options: vm.runInNewContext("({" + nativeOptions + "})", context), actions };
}

test("VS Code internal tooltips and registered commands use Vietnamese, not DOM translation", () => {
  const { options: ui, actions } = options("vi", true);
  assert.equal(ui.windowIndicator.tooltip, "Không gian làm việc tác vụ · chỉ đọc");
  assert.equal(ui.windowIndicator.label, "$(remote) LOOP 123456789012");
  assert.deepEqual(Array.from(ui.commands, command => command.id), ["agentflow.popout", "agentflow.maximize"]);
  assert.deepEqual(Array.from(ui.commands, command => command.label), ["Mở VS Code trong cửa sổ mới", "Chế độ tập trung"]);
  ui.commands[0].handler();
  ui.commands[1].handler();
  assert.deepEqual(actions, ["popout", "maximize"]);
  assert.equal(options("vi", false).options.windowIndicator.tooltip, "Không gian làm việc tác vụ · đọc/ghi và terminal tương tác");
});

test("VS Code internal copy preserves English and Chinese modes", () => {
  assert.equal(options("en", false).options.windowIndicator.tooltip, "Task workspace · read/write and interactive terminal");
  assert.equal(options("en", true).options.commands[0].label, "Open VS Code in a new window");
  assert.equal(options("zh", true).options.commands[1].label, "沉浸模式");
  assert.equal(options("zh", true).options.windowIndicator.tooltip, "任务工作区 · 只读");
});

test("dynamic loader error localizes the prefix without altering its script URL", async () => {
  const first = source.indexOf("function loadScript(src)");
  const last = source.indexOf("let browserRequest =", first);
  assert.ok(first >= 0 && last > first, "loader code is present");
  const sourceFunction = source.slice(first, last);
  const resource = "/vscode-web/out/vs/workbench/workbench.web.main.js?v=local-1";
  for (const [lang, prefix] of [["vi", "Không tải được: "], ["en", "Failed to load: "], ["zh", "加载失败: "]]) {
    const context = {
      window: { lfT: translator(lang) },
      document: {
        createElement: () => ({}),
        head: { appendChild: element => element.onerror() },
      },
    };
    const promise = vm.runInNewContext(sourceFunction + "\nloadScript(" + JSON.stringify(resource) + ")", context);
    await assert.rejects(promise, { message: prefix + resource });
  }
});

test("VS Code chrome follows the active language, including Vietnamese", () => {
  const first = source.indexOf("  let language = 'zh';");
  const last = source.indexOf("  const workspaceURL =", first);
  assert.ok(first >= 0 && last > first, "locale initialization is present");
  const script = source.slice(first, last) + "\nresult={lang:document.documentElement.lang,copy:t('项目','Project')};";
  for (const [lang, htmlLang, copy] of [
    ["zh", "zh-CN", "项目"],
    ["en", "en", "Project"],
    ["vi", "vi", "Dự án"],
  ]) {
    const context = {
      window: { lfLang: () => lang, lfT: (zh,en) => lang === "vi" ? "Dự án" : lang === "en" ? en : zh },
      document: { documentElement: {} },
      localStorage: { getItem: () => "zh" },
      result: null,
    };
    vm.runInNewContext(script, context);
    assert.equal(context.result.lang, htmlLang);
    assert.equal(context.result.copy, copy);
  }
});

test("VS Code passes the active locale to the workspace extension", () => {
  const begin=source.indexOf("query: (() => {",source.indexOf("function createWorkbench("));
  const end=source.indexOf("})()",begin)+4;
  assert.ok(begin>=0&&end>begin);
  const script=source.slice(begin+"query: ".length,end);
  for (const [language,expected] of [["vi","vi"],["en","en"],["zh","zh-CN"]]) {
    const query=vm.runInNewContext(script,{URLSearchParams,language,english:language==="en",workspaceReadOnly:true,repositories:[],workspaceChanges:[]});
    assert.equal(new URLSearchParams(query).get("lang"),expected);
  }
});

test("workspace extension localizes exact Git warnings in filesystem errors and status bar", async () => {
  const extension=readFileSync(new URL("../../web/extensions/agentflow-workspace/extension.js",import.meta.url),"utf8");
  const cases = [
    ["当前无法读取 Git 变更和历史，工作区文件仍可浏览。","Hiện không thể đọc các thay đổi và lịch sử Git, nhưng vẫn có thể duyệt tệp workspace.","Git changes and history cannot be read right now, but workspace files remain browsable."],
    ["legacy runner workspace Git is unavailable; start a shared-workspace run on an updated Runner","Không thể đọc Git trong workspace của Runner cũ; hãy bắt đầu lượt chạy dùng workspace chung trên Runner đã cập nhật.","legacy runner workspace Git is unavailable; start a shared-workspace run on an updated Runner"],
    ["workspace Git reads require Runner 0.13.6 or later; upgrade the execution machine","Đọc Git trong workspace yêu cầu Runner 0.13.6 trở lên; hãy nâng cấp máy thực thi.","workspace Git reads require Runner 0.13.6 or later; upgrade the execution machine"],
  ];
  for (const lang of ["vi","en","zh-CN"]) {
    const status=[];
    let response;
    const vscode={
      workspace:{workspaceFolders:[{uri:{query:"lang="+lang}}]},
      FileSystemError:{Unavailable:message=>new Error(message), FileNotFound:()=>new Error("not found")},
      window:{setStatusBarMessage:message=>status.push(message)}
    };
    const context=vm.createContext({require:()=>vscode,exports:{},URLSearchParams,result:null,self:{location:{origin:"http://example.test"}},fetch:async()=>response});
    vm.runInContext(extension+"\nresult={fetchJSON,refreshWorkspace,workspaceText};",context);
    const {fetchJSON,refreshWorkspace,workspaceText}=context.result;
    for (const [raw,vi,en] of cases) {
      const translated=lang==="vi"?vi:lang==="en"?en:raw;
      response={ok:false,status:503,json:async()=>({error:raw})};
      await assert.rejects(fetchJSON("/api/runs/r/workspace/blob"),{message:translated});
      response={ok:true,status:200,json:async()=>({available:true,gitUnavailable:true,warning:raw,changes:[]})};
      await refreshWorkspace("r",{invalidate(){}},null,[],{fire(){}},{force:true});
      assert.equal(status.at(-1),translated);
      const foreign="git stderr: "+raw;
      response={ok:false,status:503,json:async()=>({error:foreign})};
      await assert.rejects(fetchJSON("/api/runs/r/workspace/blob"),{message:foreign});
    }
    assert.equal(workspaceText("原文","Source"),lang==="en"?"Source":"原文","legacy unspecified VI fallback unchanged");
  }
});
