import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';

const langCopy = {
  vi: {
    enabled: 'Đã bật “需求任务”',
    disabled: 'Đã tắt “需求任务”; lượt chạy đang diễn ra không bị ảnh hưởng.',
    imported: 'Đã nhập công việc TAPD: 需求任务',
    created: 'Đã tạo yêu cầu TAPD 需求-123',
    gongfeng: 'Đã tạo Issue #需求-77 trên Gongfeng',
  },
  en: {
    enabled: 'Enabled “需求任务”',
    disabled: 'Disabled “需求任务”; currently running executions are unaffected.',
    imported: 'Imported TAPD work item: 需求任务',
    created: 'Created TAPD requirement 需求-123',
    gongfeng: 'Created Gongfeng Issue #需求-77',
  },
  zh: {
    enabled: '已启用「需求任务」',
    disabled: '已停用「需求任务」，正在运行的这次不受影响',
    imported: '已导入 TAPD 工作项：需求任务',
    created: '已在 TAPD 创建需求 需求-123',
    gongfeng: '已在工蜂创建 Issue #需求-77',
  },
};
function lastToast(app) {
  return [...app.document.querySelectorAll('#toastContainer .toast-item:last-child .toast-item-msg')].at(-1);
}

test('schedule toggle localizes platform status without changing an opaque schedule name or API payload',async t=>{
  for (const lang of ['vi','en','zh']) {
    const app=await loadApp({lang});
    t.after(app.close);
    const path='/api/schedule-jobs/job-1/enabled';
    app.router.post(path, call=>({id:'job-1',name:'需求任务',enabled:call.body.enabled,projectId:'project-1',kind:'ai',cron:'0 0 * * *'}));
    app.evaluate("state.projectFilter='project-1';state.data.scheduleJobs=[{id:'job-1',name:'需求任务',enabled:false,projectId:'project-1',kind:'ai',cron:'0 0 * * *'}];");
    for (const [enabled,key] of [[true,'enabled'],[false,'disabled']]) {
      await app.evaluate(`(()=>{const input=document.createElement('input');input.checked=${enabled};input.dataset.toggleSchedule='job-1';return toggleScheduleJobEnabled(input)})()`);
      await settle(2);
      assert.equal(lastToast(app)?.textContent,langCopy[lang][key],lang+' '+key);
      assert.equal(lastToast(app)?.hasAttribute('data-i18n-skip'),true,'raw schedule name protected from dictionary mutation');
      assert.equal(app.router.calls.filter(c=>c.path===path).at(-1)?.body.enabled,enabled,'actual schedule POST enabled flag unchanged');
      assert.equal(app.evaluate('state.data.scheduleJobs[0].name'),'需求任务','stored schedule name not rewritten');
    }
  }
});

test('TAPD import localizes platform prefix and preserves the provider work-item title', async t=>{
  for(const lang of ['vi','en','zh']){
    const app=await loadApp({lang});
    t.after(app.close);
    app.router.post('/api/issues/import-tapd',{id:'issue-1',title:'需求任务',projectId:'project-1',repositoryIds:['repo-1'],status:'open'});
    app.evaluate("state.projectFilter='project-1';state.data.issues=[];selectedImportTAPDRepositoryIds=()=>['repo-1'];selectedIssueRepositoryBranches=()=>({});document.querySelector('#importTAPDURL').value='https://tapd.example/需求/1';");
    await app.evaluate("importTAPDStory({preventDefault(){}})");await settle(2);
    assert.equal(lastToast(app)?.textContent,langCopy[lang].imported,lang);
    assert.equal(lastToast(app)?.hasAttribute('data-i18n-skip'),true,'raw TAPD title protected');
    assert.equal(app.evaluate('state.data.issues[0].title'),'需求任务','opaque source title unchanged');
    assert.equal(app.router.calls.find(c=>c.path==='/api/issues/import-tapd')?.body.url,'https://tapd.example/需求/1');
  }
});

test('create/sync issue to TAPD or Gongfeng preserves external IDs while localizing success',async t=>{
  for(const lang of ['vi','en','zh']){
    const app=await loadApp({lang});
    t.after(app.close);
    app.router.post('/api/sync/create',call=>({
      id:'issue-1',title:'需求任务',projectId:'project-1',
      externalRef:call.body.target==='tapd'?{externalId:'需求-123'}:{externalIid:'需求-77'},
    }));
    app.evaluate("state.projectFilter='project-1';state.data.issues=[{id:'issue-1',title:'需求任务',projectId:'project-1'}];state.data.projects=[{id:'project-1',name:'需求项目'}];state.drawerOpen=false;projectTAPDReady=()=>true;document.querySelector('#syncPushIssue').innerHTML='<option value=issue-1>issue</option>';");
    await app.evaluate("pushIssue('tapd')");await settle(2);
    assert.equal(lastToast(app)?.textContent,langCopy[lang].created,lang+' sync TAPD');
    assert.equal(lastToast(app)?.hasAttribute('data-i18n-skip'),true,'raw TAPD ID protected');
    assert.equal(app.router.calls.filter(c=>c.path==='/api/sync/create').at(-1)?.body.issueId,'issue-1');
    await app.evaluate("pushIssue('gongfeng')");await settle(2);
    assert.equal(lastToast(app)?.textContent,langCopy[lang].gongfeng,lang+' sync Gongfeng');
    assert.equal(lastToast(app)?.hasAttribute('data-i18n-skip'),true,'raw Gongfeng ID protected');
    assert.equal(app.router.calls.filter(c=>c.path==='/api/sync/create').at(-1)?.body.target,'gongfeng');
  }
});

test('composer TAPD create success is localized in English and retains the server-assigned external ID',async t=>{
  for(const lang of ['vi','en','zh']){
    const app=await loadApp({lang});
    t.after(app.close);
    app.router.post('/api/sync/create',{id:'issue-1',projectId:'project-1',title:'需求任务',externalRef:{externalId:'需求-123'}});
    app.evaluate("state.projectFilter='project-1';state.data.issues=[{id:'issue-1',projectId:'project-1',title:'需求任务'}];state.data.projects=[{id:'project-1',name:'需求项目'}];state.drawerOpen=false;projectTAPDReady=()=>true;");
    await app.evaluate("pushIssueToTAPDFromDetail('issue-1')");await settle(2);
    assert.equal(lastToast(app)?.textContent,langCopy[lang].created,lang+' composer TAPD');
    assert.equal(lastToast(app)?.hasAttribute('data-i18n-skip'),true,'external ID must not be translated');
    assert.equal(app.router.calls.find(c=>c.path==='/api/sync/create')?.body.issueId,'issue-1');
  }
});
