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
