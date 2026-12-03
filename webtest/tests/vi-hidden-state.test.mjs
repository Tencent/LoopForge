import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';
import {readFileSync} from 'node:fs';
const read=path=>readFileSync(new URL('../../web/'+path,import.meta.url),'utf8');

test('bot write modes render Vietnamese while keeping canonical option values',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const html=app.evaluate('botWriteFieldHTML({channel:"wecom",writeApproval:"auto"})');
 const el=app.document.createElement('div');el.innerHTML=html;
 assert.match(el.textContent,/Quyền thực thi/);
 assert.match(el.textContent,/Truy vấn chỉ đọc/);
 assert.match(el.textContent,/Tự động thực thi/);
 assert.deepEqual([...el.querySelectorAll('option')].map(x=>x.value),['readonly','confirm','auto']);
 assert.equal(el.querySelector('select').value,'auto');
});
test('RSI pending proposal controls and default release status are Vietnamese',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const html=app.evaluate('evoSOPCalloutHTML({workflowId:"wf",enabled:true,stage:"optimize",activeProposal:{id:"p",status:"pending",summary:{passed:true,fixed:2},candidateContent:"raw",autoReleaseBlocked:"raw reason"}})');
 assert.match(html,/Cấu hình nghiệm thu bằng một câu/);
 assert.match(html,/Xem thay đổi lần này/);
 assert.match(html,/raw reason/);
 const disabled=app.evaluate('evoSOPCalloutHTML({enabled:false})');
 assert.match(disabled,/Đã tắt tiến hóa tự động của LOOP này/);
 assert.doesNotMatch(disabled,/[\u3400-\u9fff]/);
});
test('standalone Bot approval and knowledge authorization load existing locale before scripts',()=>{
 for(const [p,s] of [['bot-approve.html','/bot-approve.js'],['knowledge-oauth-done.html','/knowledge-oauth-done.js']]){
  const html=read(p);let previous=-1;
  for(const src of ['/boot.js','/i18n-en.js','/i18n-vi.js','/i18n.js',s]){const i=html.indexOf('src="'+src+'"');assert.ok(i>previous,p+' '+src);previous=i;}
 }
});

test('RSI known API reasons are translated without modifying rule names and provider details',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const html=app.evaluate('evoSOPCalloutHTML({workflowId:"wf",enabled:true,stage:"monitor",pendingRuns:10,batchSize:10,autoBlockReason:"项目今日 RSI Token 预算已用尽（15 / 10）"})');
 assert.match(html,/Đã dùng hết ngân sách token RSI của dự án hôm nay/);
 const reason=value=>app.evaluate('evoSOPReasonCopy('+JSON.stringify(value)+')');
 assert.equal(reason('项目今日 RSI Token 预算已用尽（15 / 10）'),'Đã dùng hết ngân sách token RSI của dự án hôm nay (15 / 10)');
 assert.match(reason('该 SOP 未配置结果验收规则，按安全策略仅限人工发布'),/chỉ cho phép phát hành thủ công/);
 const rule='查看完整提案 <custom>';
 const value='结果验收规则「'+rule+'」在最近 3 次历史成功运行上均未通过（0/3），已暂停后台自动优化，请先调整结果验收规则';
 assert.match(reason(value),/Quy tắc nghiệm thu “查看完整提案 <custom>”/);
 assert.match(reason(value),/0\/3/);
 assert.equal(reason('未知诊断：原文'),'未知诊断：原文');
 const sleeping=reason('连续 3 次优化未产生有效收益，已自动休眠 7 天（可随时手动重新开启）：未知诊断');
 assert.match(sleeping,/tạm nghỉ 7 ngày/);assert.match(sleeping,/未知诊断$/);
});

test('hidden Bot field and RSI trace accessibility labels are Vietnamese',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const el=app.document.createElement('div');el.innerHTML=app.evaluate('botCorpFieldHTML({channel:"dingtalk",tenantState:"locked",tenantExpected:"ding-custom"})');
 assert.match(el.querySelector('[name="tenantKey"]').placeholder,/CorpId trong Thông tin doanh nghiệp/);
 assert.equal(el.querySelector('[name="tenantKey"]').value,'ding-custom');
 el.innerHTML=app.evaluate('evoSOPScoreTraceHTML([], {})');
 assert.equal(el.querySelector('section').getAttribute('aria-label'),'Truy vết sự kiện tính điểm quy trình');
});

test('RSI budget, guard and score metrics localize dynamic product copy while preserving raw diagnostics',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const el=app.document.createElement('div');
 app.evaluate('evo.overview={budget:{exceeded:true,reason:"项目今日 RSI Token 预算已用尽（15 / 10）"},autoEnabled:true,sops:[{enabled:true,autoReleaseAllowed:false,assertionCount:0}]}');
 el.innerHTML=app.evaluate('evoSOPBudgetBannerHTML()+evoSOPAutoGuardNoticeHTML()');
 assert.match(el.textContent,/Đã dùng hết ngân sách token RSI của dự án hôm nay \(15 \/ 10\)/);
 assert.match(el.textContent,/1 LOOP/);
 assert.doesNotMatch(el.textContent,/[\u3400-\u9fff]/);
 app.evaluate('evo.overview.budget.reason="未知诊断 <raw>"');
 el.innerHTML=app.evaluate('evoSOPBudgetBannerHTML()');
 assert.match(el.querySelector('p[data-i18n-skip]').textContent,/未知诊断 <raw>/);
 el.innerHTML=app.evaluate('evoSOPScoreTraceHTML([{delta:-2,reason:"raw diagnostic",eventRef:"event-1"}],{baselineReady:true,baselineScore:80,scorerVersion:"v1.0"})');
 assert.match(el.textContent,/v1\.0.*80 điểm/s);assert.match(el.textContent,/-2 điểm/);
 assert.match(el.textContent,/raw diagnostic/);assert.doesNotMatch(el.textContent,/[\u3400-\u9fff]/);
 el.innerHTML=app.evaluate('evoSOPMetricsGridHTML({runs:4,score:80,scoreSource:"process_v1",baselineReady:true,baselineScore:80,scorerVersion:"v1.0",totalTokens:40,totalTools:12,avgTools:3,avgDuration:10,cleanCount:3,cleanRate:.75},{}, "score")');
 assert.match(el.textContent,/v1\.0.*80/s);assert.match(el.textContent,/3\/4/);assert.doesNotMatch(el.textContent,/[\u3400-\u9fff]/);
});

test('RSI score deductions translate deterministic backend reasons, not embedded user diagnostics',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const el=app.document.createElement('div');
 const reasons=[
  ['运行失败','运行终态为 failed，扣 21 分','failed'],
  ['返工','节点「自定义节点 <test>」返工 2 次，扣 16 分','自定义节点 <test>'],
  ['重试','节点「步骤」重试 1 次，扣 5 分','步骤'],
  ['提速','耗时 2.1s（较基线 4.0s 降 48%），加 3 分','48%'],
  ['变慢','耗时 4.0s（较基线 2.1s 增 90%），扣 3 分','90%'],
  ['少工具','工具调用 2 次（较基线 4.0 次降 50%），加 3 分','50%'],
  ['多工具','工具调用 4 次（较基线 2.0 次增 100%），扣 3 分','100%'],
  ['重复调用','重复工具调用 2 次，扣 4 分','2 lần'],
  ['重复调用','重复工具调用（工具 <raw>），扣 4 分','工具 <raw>'],
  ['工具报错','工具调用失败 2 次，扣 6 分','2 lần'],
  ['工具报错','工具失败（错误 <raw>），扣 6 分','错误 <raw>'],
  ['省 Token','Token 2.0k（较基线 4.0k 降 50%），加 3 分','2.0k'],
  ['耗 Token','Token 4.0k（较基线 2.0k 增 100%），扣 3 分','4.0k'],
  ['门禁未过','节点「自定义门禁」门禁结论为 fail，扣 3 分','自定义门禁'],
  ['重复错误','相同错误重复 2 次（原始错误），扣 3 分','原始错误'],
  ['缺产物','缺少声明产物 path/产物.txt、other.md，扣 5 分','path/产物.txt、other.md'],
 ];
 for(const [label,reason,embedded] of reasons){
  el.innerHTML=app.evaluate('evoSOPScoreTraceHTML('+JSON.stringify([{delta:-3,label,reason}])+', {})');
  const shown=el.querySelector('.evo-sop-trace-chip span').textContent;
  assert.ok(shown.includes(embedded),shown);assert.notEqual(shown,reason);assert.doesNotMatch(shown.replace(embedded,''),/[\u3400-\u9fff]/);
  assert.equal(el.querySelector('.evo-sop-trace-chip span').getAttribute('data-i18n-skip'),'');
 }
 el.innerHTML=app.evaluate('evoSOPScoreTraceHTML([{delta:-3,label:"未知",reason:"未知诊断 <raw>",eventRef:"渠道"}], {})');
 assert.equal(el.querySelector('.evo-sop-trace-chip span').textContent,'未知诊断 <raw>');
 assert.equal(el.querySelector('.evo-sop-trace-chip').title,'渠道');
 assert.ok(el.querySelector('.evo-sop-trace-chip').hasAttribute('data-i18n-skip'));
});
