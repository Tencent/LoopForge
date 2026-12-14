const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const ctx = {
  lfT: zh => zh,
  escapeHTML: text => String(text).replaceAll('<','&lt;').replaceAll('"','&quot;'),
  evoRunLink: id => id
};
vm.runInNewContext(fs.readFileSync(__dirname + '/app/evolution-benchmark.js', 'utf8'),ctx);
assert.equal(ctx.evoBenchDuration(0),'0 ms');
assert.equal(ctx.evoBenchDuration(null),'—');
const index = {runs:[{runId:'a" data-live="yes',version:2,title:'<img onerror="oops">',status:'failed'}]};
assert.equal(ctx.evoBenchBuilder(index,false),'');
const builder = ctx.evoBenchBuilder(index,true);
assert.match(builder,/尚无验收规则/);
assert.doesNotMatch(builder,/ data-live="yes"|<img/);
const ref = {runs:2,succeeded:1,checked:0,accepted:0,firstPass:0,reworks:0,rejections:1,decisions:2,priced:1,estimated:0,artifacts:1,findings:2};
const outcome = {status:'failed',checks:0,artifacts:2,rejections:0,reworks:0,evidence:['<script>oops</script>']};
const sample = {issueId:'ABC',runId:'ref',workflowVersion:2,outcome};
const report = {version:1,name:'Jan <bad>',policyHash:'abcdef123456',scorer:'v1',examples:[sample,{...sample,issueId:'DEF',runId:'no'}],checks:0,baseline:ref};
const history = ctx.evoBenchReport(report);
assert.match(history,/50% \(1\/2\)/);
assert.match(history,/无适用规则/);
assert.doesNotMatch(history,/undefined|NaN|<script>|<bad>|\$0|0\/0/);
const comparison = ctx.evoBenchReport({...report,proposalId:'p',assessment:'1/2',pairs:[{sourceId:'ref',candidateId:'candidate',outcome},{sourceId:'no',reason:'缺少唯一对应的回放'}],
  before:{...ref,runs:1,succeeded:0},after:{...ref,runs:1,costPerSuccess:0.1,estimated:1}});
assert.match(comparison,/仅完整配对/);
assert.match(comparison,/≈ \$0.1000/);
assert.match(comparison,/缺少唯一对应的回放/);
assert.doesNotMatch(comparison,/50%|NaN|undefined/);
assert.equal(ctx.evoBenchTable({proposalId:'empty',before:{runs:0},after:{runs:0}}),'');
