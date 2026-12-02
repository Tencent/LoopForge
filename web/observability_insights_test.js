'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ctx = {
  URL, window: {location: {origin: 'https://example.com'}},
  lfT: zh => zh,
  formatTokens: x => String(x),
  state: {obsScope:'project',obsTrendGrain:'all',obsOriginFilter:'external',data:{users:[]}},
  projectQuery:()=>'?projectId=p',currentProject:()=>({id:'p',ownerId:7,members:[{userId:8,role:'maintainer'}]}),
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync('app/usage-format.js','utf8'),ctx,{filename:path.resolve('app/usage-format.js')});
vm.runInContext(fs.readFileSync('app/obs-charts.js','utf8'),ctx,{filename:path.resolve('app/obs-charts.js')});
vm.runInContext(fs.readFileSync('app/observability.js','utf8'),ctx,{filename:path.resolve('app/observability.js')});
assert.match(ctx.analyticsQuery({overview:true}),/origin=external/);
assert.match(ctx.analyticsQuery({overview:true}),/projectId=p/);
assert.doesNotMatch(ctx.analyticsQuery({crossProject:true}),/projectId=/);
ctx.state.currentUser={id:7};assert.equal(ctx.obsCanManageSources(),true);
ctx.state.currentUser={id:8};assert.equal(ctx.obsCanManageSources(),true);
ctx.state.currentUser={id:9};assert.equal(ctx.obsCanManageSources(),false);
ctx.state.analytics={userUsage:[
  {userId:'7',runs:1,tokens:100,costKnown:true,costCny:0.5},
  {userId:'7',runs:1,tokens:20,costKnown:false,costCny:0},
]};
assert.equal(ctx.obsUserTotals()[0].costKnown,false);
assert.equal(ctx.obsUserTotals()[0].tokens,120);
assert.match(ctx.costLabel(0,false),/未识别/);
assert.equal(ctx.costLabel(0,true),'¥0.00');
assert.equal(ctx.costLabel(.007,true),'¥0.00700');
assert.equal(ctx.obsFormatTrendValue(12.5,'cost'),'¥12.50');
assert.match(ctx.costLabel(0.5,false),/部分未识别/);
ctx.state.obsTrendGrain='day';ctx.state.obsPeriodKey='2026-10-08';
ctx.state.analytics={runTraces:[
  {origin:'external',status:'succeeded',tokens:100,durationMs:5000,costKnown:false,finishedAt:'2026-10-08T01:00:00Z'},
  {status:'succeeded',tokens:20,durationMs:1000,humanInterventions:1,finishedAt:'2026-10-08T01:00:00Z'},
]};
const scoped=ctx.obsScopedView();
assert.equal(scoped.total,2);assert.equal(scoped.tokens,120);assert.equal(scoped.succeeded,2);
assert.equal(scoped.demo.coveredRuns,1);assert.equal(scoped.demo.coveredSucceededRuns,1);
assert.equal(scoped.demo.automatedSucceededRuns,0);assert.equal(scoped.demo.averageHumanInterventions,1);
assert.equal(scoped.p95,1000,'unknown external active duration must not become wall-clock duration');
ctx.state.analytics.runTraces[0].executionDurationMs=2000;
assert.equal(ctx.obsScopedView().p95,2000,'reported active duration should participate in period statistics');
console.log('external usage frontend checks passed');
// Conversation metrics have their own creation-time buckets, including periods
// with no Run/token usage, and remain available on the lightweight overview.
ctx.escapeHTML=x=>String(x);
ctx.state.obsTrendGrain='all';
ctx.state.analytics={activity:{sessions:3,collaborativeSessions:2,requirements:4,sopRuns:5},activityTrend:[{date:'2026-10-08',sessions:2,collaborativeSessions:1,requirements:1,sopRuns:0}]};
assert.equal(ctx.obsActivityView().sessions,3);
assert.match(ctx.obsActivityKpis(),/66\.7%/);
assert.match(ctx.obsActivityKpis(),/需求 LOOP/);
ctx.state.obsTrendGrain='day';ctx.state.obsPeriodKey='2026-10-08';
assert.equal(ctx.obsActivityView().sessions,2);
assert.match(ctx.obsActivityKpis(),/50\.0%/);
ctx.state.obsPeriodKey='2026-10-09';
assert.equal(ctx.obsActivityView().sessions,0);
assert.match(ctx.obsActivityKpis(),/暂无会话/);
assert.doesNotMatch(ctx.obsActivityKpis(),/NaN|Infinity/);
ctx.state.obsTrendGrain='month';ctx.state.obsPeriodKey='2026-10';
ctx.state.analytics.activityTrend=[{date:'2026-10',sessions:3,collaborativeSessions:2,requirements:4,sopRuns:5}];
assert.equal(ctx.obsActivityView().sopRuns,5);
ctx.state.analytics={};
assert.match(ctx.obsActivityKpis(),/暂无统计数据/);
ctx.state.obsTrendGrain='day';ctx.state.obsPeriodKey='';
ctx.state.analytics={activity:{sessions:1},trend:[],activityTrend:[{date:'2026-10-08',sessions:1}]};
assert.equal(ctx.obsPeriodKey(),'2026-10-08');
assert.ok(ctx.obsPeriodChoices().includes('2026-10-08'));
const usage={sessionUsage:{tokens:123,reportedReplies:1,missingReplies:2},collaborativeUsage:{tokens:50,reportedReplies:1}};
assert.equal(ctx.obsActivityUsageCard(usage,false).value,'123');
assert.equal(ctx.obsActivityUsageCard(usage,true).value,'50');
assert.match(ctx.obsActivityUsageCard(usage,false).foot,/2 条回复未采集/);
assert.equal(ctx.obsActivityUsageCard({sessionUsage:{missingReplies:1}},false).value,'未采集');
assert.equal(ctx.obsActivityUsageCard({sessionUsage:{}},false).value,'0');
assert.equal(ctx.obsActivityUsageCard(null,false).value,'—');

ctx.lfT = (_zh, en) => en;
assert.match(ctx.obsActivityKpis(), /Counts by creation time, tokens by reply time/);
assert.equal(ctx.obsActivityUsageCard(usage,false).foot,'2 replies missing usage · reported usage only');
ctx.state.obsTrendGrain='month';
ctx.state.obsPeriodKey='2026-10';
ctx.state.analytics={
  summary:{conversationWorkspaces:1},
  activity:{sessionUsage:{},collaborativeUsage:{}},
  activityTrend:[{date:'2026-10',sessionUsage:{},collaborativeUsage:{}}],
};
assert.equal(ctx.obsPeriodRange('2026-10').label,'Oct 2026');
assert.equal(ctx.obsActivityKpis().match(/Input 0 \/ Output 0/g).length,2);
const monthlyUsage=ctx.obsUsageKpis({period:true});
assert.match(monthlyUsage,/Oct 2026 runs/);
assert.match(monthlyUsage,/Oct 2026 requirements/);
assert.match(monthlyUsage,/Oct 2026 cost/);
assert.match(monthlyUsage,/Oct 2026 workspaces/);
assert.match(monthlyUsage,/0 this month/);
ctx.lfT = zh => zh;
assert.equal(ctx.obsPeriodRange('2026-10').label,'2026年10月');
assert.match(ctx.obsActivityKpis(),/输入 0 \/ 输出 0/);
assert.match(ctx.obsUsageKpis({period:true}),/10月运行/);
// Kiro CLI credits are never priced: they get their own card only when the
// analytics report some, and the token card and UI stay unchanged otherwise.
ctx.formatTokens=n=>String(Number(n||0));ctx.percent=n=>`${n}%`;ctx.duration=ms=>`${ms}ms`;
ctx.state.obsTrendGrain='all';
const usageKpis=summary=>{ctx.state.analytics={summary};return ctx.obsUsageKpis(ctx.obsScopedView())};
const kiro=usageKpis({totalTokens:0,totalCredits:1.5,costUnknownRuns:0});
assert.match(kiro,/累计 Credits/);
assert.match(kiro,/1\.50/);
assert.match(kiro,/订阅计量 · 不折算金额/);
assert.match(kiro,/入 0 \/ 出 0/);
assert.doesNotMatch(kiro,/入 0 \/ 出 0 · 1\.50 credits/,'credits no longer ride on the token footnote');
assert.doesNotMatch(kiro,/¥1\.50/,'credits must not be priced');
const tokensOnly=usageKpis({totalTokens:0,costUnknownRuns:0});
assert.doesNotMatch(tokensOnly,/credits|Credits/);
console.log('kiro credits card checks passed');

// Unknown conversation costs must remain partial in totals and period views.
ctx.state.obsTrendGrain='all';
ctx.state.analytics={summary:{costUnknownRuns:0,conversationWorkspaces:1,conversationCostUnknownWorkspaces:1,totalCostCny:0}};
assert.equal(ctx.obsScopedView().costKnown,false);
assert.equal(ctx.obsScopedView().conversationCostKnown,false);
assert.match(ctx.costLabel(0,ctx.obsScopedView().costKnown),/未识别/);
ctx.state.obsTrendGrain='day';ctx.state.obsPeriodKey='2026-10-08';
ctx.state.analytics={runTraces:[],trend:[{date:'2026-10-08',costUnknownRuns:0,conversationWorkspaces:1,conversationCostUnknownWorkspaces:1}]};
assert.equal(ctx.obsScopedView().costKnown,false);
assert.equal(ctx.obsScopedView().conversationCostKnown,false);

// English UI: CSV / report must not mix Chinese status, cost or headers into English copy.
ctx.state.data={workflows:[]};
ctx.state.analytics={summary:{},delivery:{}};
ctx.lfT=(_zh,en)=>en;
ctx.runStatus=s=>({succeeded:'已完成',failed:'失败'}[s]||s);
assert.equal(ctx.obsDeliveryStatusText({runStatus:'succeeded'}),'Succeeded');
assert.equal(ctx.obsDeliveryStatusText({runStatus:'failed'}),'Failed');
assert.equal(ctx.obsPlain(ctx.costLabel(0,false)),'Unknown');
assert.equal(ctx.obsPlain(ctx.costLabel(.5,false)),'¥0.50 (partially unrecognized)');
assert.equal(ctx.obsPlain(ctx.costLabel(0,true)),'¥0.00');
const enReport=ctx.buildObsReportHTML();
assert.match(enReport,/<html lang="en">/);
assert.match(enReport,/Usage report/);
assert.doesNotMatch(enReport,/成功率|返工率|各模型用量|交付明细|已交付|暂无数据|未识别/);
assert.doesNotMatch(enReport,/[一-龥]/);
ctx.lfT=zh=>zh;
assert.equal(ctx.obsDeliveryStatusText({runStatus:'succeeded'}),'已完成');
assert.match(ctx.costLabel(0,false),/未识别/);
const zhReport=ctx.buildObsReportHTML();
assert.match(zhReport,/<html lang="zh-CN">/);
assert.match(zhReport,/用量分析报告/);
assert.match(zhReport,/交付明细/);

// GitHub uses /pull/<n>; Gongfeng and GitLab MRs end in /-/merge_requests/<n> even when
// the path contains a pull segment, so they must stay "!" references.
assert.equal(ctx.obsMRIsPR({project:'github:o/r',iid:3,url:'https://github.com/o/r/pull/3'}),true);
assert.equal(ctx.obsMRIsPR({project:'g',iid:9,url:'https://git.example.com/g/pull/3/-/merge_requests/9'}),false);
assert.equal(ctx.obsMRIsPR({project:'g',iid:9,url:'https://gitlab.com/o/pull-requests/repo/-/merge_requests/9'}),false);
assert.equal(ctx.obsMRIsPR({project:'g',iid:9,url:'https://git.example.com/g/repo/merge_requests/9'}),false);
assert.equal(ctx.obsMRIsPR({url:'https://github.com/o/r/pull/3/files'}),true);
assert.equal(ctx.obsMRRefText({project:'g',iid:9,url:'https://git.example.com/g/pull/3/-/merge_requests/9'}),'g !9');
assert.equal(ctx.obsMRRefText({project:'github:o/r',iid:3,url:'https://github.com/o/r/pull/3'}),'o/r #3');
