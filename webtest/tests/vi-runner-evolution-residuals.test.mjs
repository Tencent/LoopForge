import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

test('runner labels and privilege help are Vietnamese without relying on DOM translation',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 assert.equal(app.evaluate('platformRunnerLabel()'),'Máy thực thi nền tảng (đám mây)');
 assert.match(app.evaluate('runnerLoadHTML({load:{runningRuns:1,occupiedRuns:2},runLimit:10})'),/Đang chạy 1 · Đang chiếm 2 \/ 10/);
 assert.match(app.evaluate('runnerPrivilegedSandboxHTML({id:"platform",allowPrivilegedSandbox:true},true,true)'),/Cho phép sandbox Docker đặc quyền/);
 assert.match(app.evaluate('runnerAuthDescription.local'),/tài khoản hệ điều hành/);
});
test('RSI preferences, budget, and status are localized; workflow names remain exact',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const title=app.evaluate('evoSOPPrefsTitle(["tokens","tools"])');
 assert.equal(title,'P1 Giảm token > P2 Giảm lượt gọi công cụ');
 assert.match(app.evaluate('evoSOPBudgetButtonHTML()'),/Ngân sách token/);
 assert.match(app.evaluate('evoSOPStageBadge("sleeping")'),/Tạm nghỉ/);
 const html=app.evaluate('evoSOPRowHTML({workflowId:"id",workflowName:"测试 LOOP",enabled:true,stage:"sleeping",preferences:["tokens","tools"]})');
 assert.match(html,/aria-label="Xem chi tiết 测试 LOOP"/);
 assert.match(html,/测试 LOOP/);
 assert.doesNotMatch(html,/详情|点击调整|休眠中/);
});
test('known Grok probe failure is localized; unknown provider diagnostics stay exact',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 app.router.post('/api/runners/runtimes/test',{status:502,body:{error:'Grok account/model check failed on the execution machine'}});
 await app.evaluate("probeGrokAccount('r','status')");
 const messages=()=>[...app.document.querySelectorAll('.toast-item-msg')].map(e=>e.textContent).join(' ');
 assert.match(messages(),/Không thể kiểm tra tài khoản\/mô hình Grok trên máy thực thi/);
 app.router.post('/api/runners/runtimes/test',{status:502,body:{error:'provider diagnostic X-42'}});
 await app.evaluate("probeGrokAccount('r','status')");
 assert.match(messages(),/provider diagnostic X-42/);
});

test('Vietnamese RSI dialogs localize static and dynamic controls without translating workflow names',async t=>{
 const app=await loadApp({lang:'vi'});t.after(app.close);
 const budget=app.evaluate('evoSOPBudgetDialogHTML()');
 assert.match(budget,/Giới hạn token mỗi ngày/);
 assert.doesNotMatch(budget,/自动批次优化|关闭弹窗|每日 Token 上限|保存预算/);
 const pref=app.evaluate('evoSOPPrefDialogHTML()');
 assert.match(pref,/Preset nhanh/);
 assert.doesNotMatch(pref,/快捷预设|每轮汇总运行次数|模型选择方式|单独指定/);
 const accept=app.evaluate('evoSOPAssertDialogHTML()');
 assert.match(accept,/Nghiệm thu kết quả/);
 assert.doesNotMatch(accept,/默认可不配|一句话结果验收描述|从历史产物猜几条|保存生效/);
 app.evaluate("document.body.insertAdjacentHTML('beforeend',evoSOPBudgetDialogHTML()+evoSOPPrefDialogHTML()); evo.overview={budget:{dailyUsedTokens:15,monthlyUsedTokens:40},sops:[{workflowId:'id',workflowName:'测试 LOOP',preferences:['tokens','tools'],enabled:true,batchSize:10}]}; evoSOPOpenBudgetDialog(); evoSOPOpenPrefDialog('id');");
 assert.equal(app.document.querySelector('#evoBudgetDailyUsed').textContent,'Hôm nay đã dùng 15');
 assert.equal(app.document.querySelector('#evoSopPrefTitle').textContent,'测试 LOOP · Ưu tiên tối ưu');
 assert.match(app.document.querySelector('#evoSopPrefOptions').innerHTML,/Tăng mức ưu tiên của Giảm token/);
 assert.doesNotMatch(app.document.querySelector('#evoSopPrefOptions').innerHTML,/提高|降低|拖拽调整|勾选后追加/);
});
