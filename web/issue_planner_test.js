const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const ctx = vm.createContext({
  lfT: zh => zh,
  reqIcon: () => "",
  issueProjectWritable: () => true,
  conversationWorkspaceIssue: () => false,
  issueExecutionBlocked: () => "",
  clarificationNeedsConfirm: () => false,
  issueClarifying: () => false,
});
const read = name => fs.readFileSync(path.join(__dirname,name),"utf8");
const base=read("app.js"),drawer=read("app/issue-drawer.js");
vm.runInContext(base.slice(base.indexOf("function escapeHTML("),base.indexOf("function clarifyOptionLabel(")),ctx);
vm.runInContext(drawer.slice(drawer.indexOf("function nodesInExecutionOrder("),drawer.indexOf("function acceptancePane(")),ctx);
vm.runInContext(read("app/issue-planner.js"),ctx);
assert.match(ctx.issuePlannerEntry({},{}),/data-plan-issue/);
assert.equal(ctx.issuePlannerEntry({},{run:{status:"running"}}),"");
ctx.issueProjectWritable=()=>false;
assert.equal(ctx.issuePlannerEntry({},{}),"");
const plan={
  name:"Sample",request:{workflowId:"a",digest:"hash",repositoryIds:["write"]},
  check:{steps:[{id:"end",name:"Review",type:"approval"},{id:"first",name:"Build",type:"agent"}],edges:[{source:"first",target:"end"}]},
  assets:{roles:["<img>"],gates:["Test"],notifications:true},
  choices:[{id:"a",name:"<unsafe>",version:3,revision:4,runs:6,success:5}],
  roles:[{id:"qa",name:"QA"}],
  repositories:[{id:"write",name:"App"},{id:"read",name:"Docs",reference:true}]
};
const html=ctx.issuePlanReview(plan);
assert.ok(html.indexOf("Build")<html.indexOf("Review"));
assert.match(html,/5\/6/);
assert.match(html,/v3 \/ r4/);
assert.match(html,/&lt;unsafe&gt;/);
assert.match(html,/&lt;img&gt;/);
assert.match(html,/外部通知/);
assert.match(html,/data-agree/);
assert.match(html,/data-repository checked/);
assert.doesNotMatch(html,/value="read"/);
plan.request.generate=true;
plan.check.blocker="<blocked>";
const blocked=ctx.issuePlanReview(plan);
assert.match(blocked,/data-choice="buildRole"/);
assert.match(blocked,/data-choice="testRole"/);
assert.match(blocked,/&lt;blocked&gt;/);
assert.doesNotMatch(blocked,/data-agree/);
