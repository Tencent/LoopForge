#!/usr/bin/env node
// Source-only localization inventory. Does not send text to a translation service.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";
import { parseArgs } from "node:util";

const repo = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const require = createRequire(path.join(repo, "chatbot/package.json"));
const { parse } = require("@babel/parser");
const { JSDOM } = require("jsdom");
const parse5 = require("parse5");
const normalize = text => text.trim().replace(/\s+/gu, " ");
const markers = text => [...text.matchAll(/__LF(\d+)__/gu)].map(m => m[1]).sort().join(",");
const attributes = new Set(["title","placeholder","aria-label","data-tip","data-tooltip","data-meta","alt"]);
const ignoredTags = new Set(["script","style","pre","code"]);

export function inventory(source, filename) {
  const records = [];
  function add(text, line, kind) {
    if (typeof text !== "string" || !normalize(text)) return;
    records.push({ text: normalize(text), file: filename, line, kind });
  }
  function html(text, line, kind) {
    const fragment = parse5.parseFragment(text, { sourceCodeLocationInfo: true });
    function walk(node) {
      if (ignoredTags.has(node.tagName)) return;
      const at = line + (node.sourceCodeLocation?.startLine ?? 1) - 1;
      if (node.nodeName === "#text") add(node.value, at, kind);
      for (const attr of node.attrs || []) {
        if (attributes.has(attr.name)) add(attr.value, at, kind);
      }
      for (const child of node.childNodes || []) walk(child);
      if (node.content) walk(node.content);
    }
    walk(fragment);
  }
  function literal(text, line, kind) {
    if (/<\/?[a-z][^>]*>/iu.test(text)) html(text, line, kind);
    else add(text, line, kind);
  }
  if (filename.endsWith(".html")) html(source, 1, "html");
  else {
    const ast = parse(source, { sourceType: "unambiguous", plugins: ["jsx"] });
    function walk(node) {
      if (!node || typeof node !== "object") return;
      const line = node.loc?.start.line ?? 1;
      if (node.type === "JSXText") add(node.value, line, "jsx");
      if (node.type === "StringLiteral") literal(node.value, line, "literal");
      if (node.type === "TemplateLiteral") {
        literal(node.quasis.map((q,i) => (i ? "__LF"+(i-1)+"__" : "") + (q.value.cooked ?? q.value.raw)).join(""), line, "template");
        for (const expr of node.expressions) walk(expr);
        return;
      }
      for (const [key,value] of Object.entries(node)) {
        if (["loc","extra","comments","leadingComments","trailingComments","innerComments","tokens","errors"].includes(key)) continue;
        if (Array.isArray(value)) value.forEach(walk);
        else if (value?.type) walk(value);
      }
    }
    walk(ast);
  }
  return records;
}

export function classify(records, { sourcePattern, targetLocale, catalog = {}, translate, residualPattern }) {
  const groups = new Map();
  for (const record of records) {
    if (!sourcePattern.test(record.text)) continue;
    const key = record.text;
    const entry = groups.get(key) || { text: key, locations: [] };
    entry.locations.push({ file: record.file, line: record.line, kind: record.kind });
    groups.set(key, entry);
  }
  const candidates = [...groups.values()].sort((a,b) => a.text.localeCompare(b.text,"en"));
  for (const entry of candidates) {
    const exact = Object.hasOwn(catalog, entry.text);
    const value = exact ? catalog[entry.text] : translate?.(entry.text);
    entry.targetLocale = targetLocale;
    entry.translation = typeof value === "string" ? value : null;
    entry.status = !value || typeof value !== "string" || value === entry.text ? "missing"
      : markers(value) !== markers(entry.text) ? "placeholder-mismatch"
      : residualPattern?.test(value) ? "residual-source"
      : "candidate-translated";
    entry.match = exact ? "catalog" : translate ? "runtime" : "none";
  }
  return candidates;
}

function readCatalog(filename) {
  const data = JSON.parse(fs.readFileSync(filename, "utf8"));
  if (!data || Array.isArray(data) || typeof data !== "object" || Object.values(data).some(v => typeof v !== "string")) {
    throw new Error("Catalog must be a JSON object mapping source strings to translations");
  }
  const entries = Object.entries(data).map(([k,v]) => [normalize(k), v]);
  if (new Set(entries.map(([k])=>k)).size !== entries.length) throw new Error("Duplicate normalized catalog keys");
  return Object.fromEntries(entries);
}

function main() {
  const { values } = parseArgs({ options: {
    "source-locale": { type:"string", default:"zh" },
    "target-locale": { type:"string", default:"en" },
    "source-pattern": { type:"string", default:"\\p{Script=Han}" },
    "residual-pattern": { type:"string" },
    catalog: { type:"string" },
    output: { type:"string", default:".local/i18n-audit.json" },
    "english-runtime": { type:"boolean", default:false },
    "fail-on-missing": { type:"boolean", default:false },
    help: { type:"boolean", default:false },
  } });
  if (values.help) {
    console.log("Usage: node scripts/audit-localization.mjs [--source-locale zh] [--target-locale en] [--source-pattern REGEX] [--catalog FILE.json | --english-runtime] [--residual-pattern REGEX] [--output FILE.json] [--fail-on-missing]");
    return;
  }
  const sourceLocale = Intl.getCanonicalLocales(values["source-locale"])[0];
  const targetLocale = Intl.getCanonicalLocales(values["target-locale"])[0];
  const sourcePattern = new RegExp(values["source-pattern"],"u");
  const residualPattern = values["residual-pattern"] ? new RegExp(values["residual-pattern"],"u") : undefined;
  if (values.catalog && values["english-runtime"]) throw new Error("Select either a JSON catalog or the existing English runtime");
  let catalog = values.catalog ? readCatalog(values.catalog) : {};
  let dom, translate;
  if (values["english-runtime"]) {
    if (targetLocale !== "en" || !sourceLocale.startsWith("zh")) throw new Error("The built-in runtime only supports Chinese to English");
    dom = new JSDOM("<!doctype html><html data-lang='en'><body></body></html>", {url:"http://localhost/chatbot/", runScripts:"outside-only"});
    dom.window.matchMedia = () => ({ matches:true });
    for (const file of ["i18n-en.js","i18n.js"]) dom.window.eval(fs.readFileSync(path.join(repo,"web",file),"utf8"));
    catalog = dom.window.LF_I18N_EN;
    translate = dom.window.lfTranslate;
    if (typeof translate !== "function") throw new Error("English runtime did not expose lfTranslate");
  }
  try {
    const files = execFileSync("git",["ls-files","-z"],{cwd:repo,encoding:"utf8"}).split("\0").filter(file =>
      (/^web\/(?:[^/]+\.(?:js|html)|app\/.*\.(?:js|html))$/u.test(file) ||
       /^chatbot\/src\/.*\.(?:jsx?|html)$/u.test(file) || file === "chatbot/index.html") &&
      !/(?:^|[\/_-])(?:test|fixtures?|i18n-en|i18n)(?:[\/_\.-]|$)/iu.test(file));
    const records = [], parseFailures = [];
    for (const file of files) {
      try { records.push(...inventory(fs.readFileSync(path.join(repo,file),"utf8"),file)); }
      catch (error) { parseFailures.push({file,error:error.message}); }
    }
    const candidates = classify(records,{sourcePattern,targetLocale,catalog,translate,residualPattern});
    const counts = {};
    for (const row of candidates) counts[row.status] = (counts[row.status] || 0) + 1;
    const report = { schemaVersion:1, sourceLocale,targetLocale,sourcePattern:values["source-pattern"], files:files.length, counts, parseFailures, candidates };
    const output = path.resolve(repo,values.output);
    fs.mkdirSync(path.dirname(output),{recursive:true});
    fs.writeFileSync(output,JSON.stringify(report,null,2)+"\n");
    console.log(JSON.stringify({sourceLocale,targetLocale,files:files.length,counts,parseFailures,output},null,2));
    if (parseFailures.length || (values["fail-on-missing"] && candidates.some(row=>row.status!=="candidate-translated"))) process.exitCode = 1;
  } finally { dom?.window.close(); }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
