import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { loadApp, settle } from '../lib/load-app.mjs';

test('SkillHub install/update titles and guidance localize without mutating user skill or project names', async t => {
  const labels = {
    vi: ['Cài đặt “需求技能” vào dự án này', 'Lưu ảnh chụp phiên bản vào “需求项目”. Sau khi cài đặt, có thể gắn kỹ năng tại “Định nghĩa vai trò”.', 'Cập nhật “需求技能”', 'Đã cài v1.0.0; chọn phiên bản để cập nhật.', 'Không tải được danh sách phiên bản; sẽ cài bản mới nhất: provider stderr: 需求/路径'],
    en: ['Install “需求技能” into this project', 'Save a snapshot of the selected version to “需求项目”. After installation, bind the skill under “Role definitions”.', 'Update “需求技能”', 'Installed v1.0.0; select a version to update to.', 'Could not load versions; the latest will be installed: provider stderr: 需求/路径'],
    zh: ['安装「需求技能」到本项目', '保存所选版本的快照到「需求项目」，安装后可在「角色定义」里绑定。', '更新「需求技能」', '当前已安装 v1.0.0，选择要更新到的版本。', '版本列表加载失败，将安装最新版本：provider stderr: 需求/路径'],
  };
  for (const lang of ['vi', 'en', 'zh']) {
    const app = await loadApp({ lang });
    t.after(app.close);
    app.evaluate("state.projectFilter='project-1';state.data.projects=[{id:'project-1',name:'需求项目'}];state.skillhubModal={mode:'install',item:{slug:'skill',name:'需求技能'},slug:'skill',name:'需求技能',id:'skill',version:'1.2.0',latest:'1.2.0',versions:[{version:'1.2.0'}],versionsError:'provider stderr: 需求/路径',focused:true,busy:false};renderSkillhubModal();");
    await settle(2);
    const modal=app.document.querySelector('#skillhubModal');
    assert.equal(modal.querySelector('#skillhubModalTitle')?.textContent,labels[lang][0],lang);
    assert.equal(modal.querySelector('.skillhub-msub')?.textContent,labels[lang][1],lang);
    assert.equal(modal.querySelector('.skillhub-field-help')?.textContent?.includes(labels[lang][4]),true,lang);
    assert.equal(modal.querySelector('#skillhubModalTitle')?.hasAttribute('data-i18n-skip'),true,'raw skill name is protected');
    assert.equal(modal.querySelector('.skillhub-msub')?.hasAttribute('data-i18n-skip'),true,'raw project name is protected');
    assert.equal(app.evaluate('state.skillhubModal.name'),'需求技能','source payload preserved');
    app.evaluate("state.skillhubModal={mode:'update',skill:{id:'skill',name:'需求技能',projectId:'project-1'},slug:'skill',installed:'1.0.0',latest:'1.2.0',version:'1.2.0',versions:[{version:'1.2.0'}],focused:true,busy:false};renderSkillhubModal();");
    await settle(2);
    assert.equal(modal.querySelector('#skillhubModalTitle')?.textContent,labels[lang][2],lang);
    assert.equal(modal.querySelector('.skillhub-msub')?.textContent,labels[lang][3],lang);
    app.evaluate("state.projectFilter='';document.querySelector('#skillhubModal').innerHTML=skillhubDrawerActionHTML({}, {state:'none'});");
    await settle(2);
    const install=modal.querySelector('[data-skillhub-drawer-install]');
    assert.equal(install?.disabled,true,'install stays unavailable without a selected project');
    assert.equal(install?.title,{vi:'Chọn dự án trước',en:'Select a project first',zh:'请先选择项目'}[lang],'disabled action title localizes');
  }
});

test('VS Code extension platform errors localize at UI boundary and preserve provider stderr', async () => {
  const source=readFileSync(new URL('../../web/extensions/agentflow-workspace/extension.js',import.meta.url),'utf8');
  const labels={
    vi:['Đăng nhập để mở workspace.','Hãy đọc tệp trước khi lưu.','Workspace không khả dụng.','Không thể kết nối terminal (HTTP 503).'],
    en:['Sign in to open the workspace.','Read the file before saving.','Workspace unavailable','Terminal connection failed (HTTP 503).'],
    zh:['请先登录平台后再打开工作区','请先读取文件后保存','工作区不可用','终端连接失败（HTTP 503）'],
  };
  for(const lang of ['vi','en','zh-CN']){
    const wanted=labels[lang==='zh-CN'?'zh':lang];
    let response;
    const vscode={workspace:{workspaceFolders:[{uri:{query:'lang='+lang}}]},FileSystemError:{Unavailable:message=>new Error(message),FileNotFound:()=>new Error('not found')},window:{setStatusBarMessage(){}}};
    const ctx=vm.createContext({require:()=>vscode,exports:{},URLSearchParams,self:{location:{origin:'http://example.test'}},fetch:async()=>response,result:null});
    vm.runInContext(source+'\nresult={fetchJSON,workspaceText};',ctx);
    response={status:401,ok:false,json:async()=>({error:'Unauthorized'})};
    await assert.rejects(ctx.result.fetchJSON('/api/workspace'),{message:wanted[0]});
    assert.equal(ctx.result.workspaceText('请先读取文件后保存','Read the file before saving.','Hãy đọc tệp trước khi lưu.'),wanted[1]);
    assert.equal(ctx.result.workspaceText('工作区不可用','Workspace unavailable','Workspace không khả dụng.'),wanted[2]);
    assert.equal(ctx.result.workspaceText('终端连接失败（HTTP 503）','Terminal connection failed (HTTP 503).','Không thể kết nối terminal (HTTP 503).'),wanted[3]);
    const terminalCall=source.split('\n').find(line=>line.includes('throw new Error(body.error||workspaceText('));
    assert.ok(terminalCall,'real terminal connection error branch is available');
    const begin=terminalCall.indexOf('throw new Error(')+'throw new Error('.length;
    const end=terminalCall.lastIndexOf(');');
    ctx.body={error:''};ctx.res={status:503};
    assert.equal(vm.runInContext(terminalCall.slice(begin,end),ctx),wanted[3],'actual HTTP terminal fallback must localize');
    const foreign='provider stderr: 需求/路径';
    response={status:503,ok:false,json:async()=>({error:foreign})};
    await assert.rejects(ctx.result.fetchJSON('/api/workspace'),{message:foreign});
  }
});
