import test from "node:test";
import assert from "node:assert/strict";
import { inventory, classify } from "./audit-localization.mjs";

test("extracts JSX, HTML attributes and templates without reading comments or code", () => {
  const rows = inventory('/* 中文注释 */ const x = <button title="执行">开始</button>; const y = `任务 ${id}`;', "fixture.jsx");
  assert.deepEqual(rows.map(r=>r.text), ["执行","开始","任务 __LF0__"]);
  const html = inventory('<p title="标题">正文</p><pre>代码</pre><script>秘密</script>',"fixture.html");
  assert.deepEqual(html.map(r=>r.text),["标题","正文"]);
});

test("supports a new locale, missing entries, placeholders and source locations", () => {
  const rows = inventory('const a="开始"; const b=`任务 ${id}`; const c="停止"; const d="错误";', "fixture.js");
  const result = classify(rows,{sourcePattern:/\p{Script=Han}/u,targetLocale:"de",catalog:{"开始":"Starten","任务 __LF0__":"Aufgabe","错误":"错误 Error"},residualPattern:/\p{Script=Han}/u});
  const by = Object.fromEntries(result.map(r=>[r.text,r]));
  assert.equal(by["开始"].status,"candidate-translated");
  assert.equal(by["任务 __LF0__"].status,"placeholder-mismatch");
  assert.equal(by["停止"].status,"missing");
  assert.equal(by["错误"].status,"residual-source");
  assert.equal(by["开始"].locations[0].file,"fixture.js");
});

test("source matching and target locale are independent of Chinese and English",()=>{
  const result=classify(inventory('const x="Настройки";',"fixture.js"),{sourcePattern:/\p{Script=Cyrillic}/u,targetLocale:"fr",catalog:{"Настройки":"Paramètres"}});
  assert.equal(result[0].status,"candidate-translated");
  assert.equal(result[0].targetLocale,"fr");
});
