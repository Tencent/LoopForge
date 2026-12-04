import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const labels = {
  vi: {
    platform: 'Đây là vai trò nền tảng, chỉ quản trị viên nền tảng mới có thể chỉnh sửa. Hãy sao chép vào dự án này trước.',
    verified: 'Gửi thử thành công. Giờ có thể dùng tin nhắn riêng chủ động.',
    received: 'Đã ghi nhận là đã nhận.',
    same: 'Đang sử dụng tỷ lệ này.',
    adjusted: 'Đã điều chỉnh lưu lượng thử nghiệm.',
    reject: 'Chỉ có thể chuyển lỗi về bước phía trước.',
    route: 'SOP con hoặc script chạy theo từng kho mã không thể cấu hình nhãn định tuyến.',
    artifact: 'SOP con hoặc script chạy theo từng kho mã không thể định tuyến theo kết quả JSON.',
    json: 'Giá trị so sánh phải là JSON hợp lệ, ví dụ "small".',
    scope: 'Đã xóa điều kiện nhánh của bước này: script theo từng kho mã không hỗ trợ định tuyến.',
    revoked: 'Đã thu hồi. Nguồn dữ liệu này sẽ không nhận báo cáo nữa.',
  },
  en: {
    platform: 'This is a platform role. Only platform administrators can edit it; copy it into this project first.',
    verified: 'Test message sent successfully. You can now send a proactive direct message.',
    received: 'Marked as received.',
    same: 'This percentage is already in use.',
    adjusted: 'Canary traffic adjusted.',
    reject: 'Failures can only be routed back to an upstream node.',
    route: 'Sub-SOPs and repository-scoped scripts cannot set route labels.',
    artifact: 'Sub-SOPs and repository-scoped scripts cannot route by JSON artifacts.',
    json: 'Comparison value must be valid JSON, for example "small".',
    scope: "Cleared this node's branch conditions: repository-scoped scripts cannot route.",
    revoked: 'Revoked. This data source will no longer accept reports.',
  },
  zh: {
    platform: '这是平台角色，只有平台管理员可以修改，请先复制到本项目再改',
    verified: '试发成功，现在可以改用主动单聊发送',
    received: '已记录为收到',
    same: '当前已使用该比例',
    adjusted: '已调整灰度流量',
    reject: '失败只能打回到上游节点',
    route: '子 SOP 或仓库级脚本不能配置路由标签',
    artifact: '子 SOP 或仓库级脚本不能配置 JSON 产物选路',
    json: '比较值需要是有效 JSON，例如 "small"',
    scope: '已清除该节点的分支条件：仓库级脚本不能选路',
    revoked: '已撤销，该数据源将不再接受上报',
  },
};

function lastToast(app) {
  return [...app.document.querySelectorAll('#toastContainer .toast-item-msg')].at(-1)?.textContent;
}

test('public VI seed role displays localized canonical name without rewriting custom names or stored name', async t => {
  const expected = {
    vi: 'Tác tử đồng bộ baseline', en: 'Baseline alignment executor', zh: '基线对齐执行员',
  };
  for (const lang of ['vi', 'en', 'zh']) {
    const app = await loadApp({ lang });
    t.after(app.close);
    app.evaluate("state.data.agents=[{id:'baseline-align-resolver',name:'Tác tử đồng bộ baseline',projectId:''}]");
    assert.equal(app.evaluate('agentPublicRoleDisplayName(state.data.agents[0])'), expected[lang], lang);
    assert.equal(app.evaluate('state.data.agents[0].name'), 'Tác tử đồng bộ baseline', 'stored seed name stays unchanged');
    app.evaluate("state.data.agents.push({id:'baseline-align-resolver',name:'需求自定义',projectId:''},{id:'different-role',name:'Tác tử đồng bộ baseline',projectId:''},{id:'baseline-align-resolver',name:'Tác tử đồng bộ baseline',projectId:'project-1'})");
    for (const index of [1, 2, 3]) {
      const value = app.evaluate(`agentPublicRoleDisplayName(state.data.agents[${index}])`);
      assert.equal(value, index===1?'需求自定义':'Tác tử đồng bộ baseline', `${lang} custom role ${index}`);
    }
  }
});

test('platform-role and Bot action handlers emit localized toasts with raw sender and provider diagnostics intact', async t => {
  for (const lang of ['vi', 'en', 'zh']) {
    const app = await loadApp({ lang });
    t.after(app.close);
    const want = labels[lang];
    app.evaluate("state.workflow=null;state.projectFilter='project-1';state.currentUser={id:2,isPlatformAdmin:false};state.data.agents=[{id:'baseline-align-resolver',name:'Tác tử đồng bộ baseline',projectId:''}];globalThis._roleForm={elements:{id:{value:'baseline-align-resolver'}}};");
    await app.evaluate('persistAgentRequest(_roleForm,false)');
    assert.equal(lastToast(app),want.platform, `${lang} platform edit denial`);
    app.evaluate("botUI.items=[{id:'bot-1',name:'需求 Bot',projectId:'project-1',createdBy:2}];botUI.interactionBotId='bot-1';botUI.deliveries=[];");
    await app.evaluate("botVerifySender('需求/user-1',document.createElement('button'))");
    assert.equal(lastToast(app),want.verified, `${lang} verify sender`);
    assert.equal(app.router.calls.find(c=>c.path.endsWith('/targets/verify'))?.body?.targetId,'需求/user-1','raw sender preserved');
    await app.evaluate("botConfirmDelivery('delivery-1',document.createElement('button'))");
    assert.equal(lastToast(app),want.received, `${lang} confirm delivery`);
    app.router.post('/api/notification-bots/bot-1/targets/verify', {status:503,body:{error:'provider stderr: 需求/路径'}});
    await app.evaluate("botVerifySender('需求/user-1',document.createElement('button'))");
    assert.equal(lastToast(app),'provider stderr: 需求/路径',`${lang} provider error stays raw`);
  }
});

test('Canary traffic and Flow route validation handlers localize without altering workflow IDs or conditions', async t => {
  for (const lang of ['vi', 'en', 'zh']) {
    const app=await loadApp({ lang });
    t.after(app.close);
    const want=labels[lang];
    app.evaluate("state.projectFilter='project-1';evo.projectId='project-1';evo.modal={proposal:{id:'proposal-需求',status:'canary',canary:{status:'running',percent:10}}};document.body.insertAdjacentHTML('beforeend','<input id=evoTrafficPercent value=10>');");
    await app.evaluate("evoAdjustTraffic('proposal-需求',document.createElement('button'))");
    assert.equal(lastToast(app),want.same,`${lang} already applied percentage`);
    app.evaluate("document.querySelector('#evoTrafficPercent').value='25';afConfirm=async()=>true;evoAfterChange=async()=>{};");
    await app.evaluate("evoAdjustTraffic('proposal-需求',document.createElement('button'))");
    assert.equal(lastToast(app),want.adjusted,`${lang} traffic changed`);
    assert.deepEqual(app.router.calls.filter(c=>c.path.includes('/canary/traffic')).map(c=>c.body?.percent),[25],'percentage sent unchanged');
    app.evaluate("state.workflow={id:'wf-需求',nodes:[{id:'n',type:'sop'},{id:'b',type:'agent'}],edges:[{source:'n',target:'b'}]};setRejectTo('n','b');");
    assert.equal(lastToast(app),want.reject,`${lang} reject target validation`);
    app.evaluate("window._flowHost=document.createElement('div');_flowHost.innerHTML='<div data-route-edge data-route-edge-index=0><select data-route-field=type><option value=route>route</option><option value=artifact>artifact</option></select><input data-route-field=equals value=not-json></div>';bindNodeProperties(_flowHost,state.workflow.nodes[0]);_flowHost.querySelector('select').onchange();");
    assert.equal(lastToast(app),want.route,`${lang} invalid sub-SOP route`);
    app.evaluate("_flowHost.querySelector('select').value='artifact';_flowHost.querySelector('select').onchange()");
    assert.equal(lastToast(app),want.artifact,`${lang} invalid sub-SOP JSON routing`);
    app.evaluate("state.workflow.nodes[0].type='agent';state.workflow.edges[0].condition={type:'artifact',equals:null};_flowHost.querySelector('input').onchange()");
    assert.equal(lastToast(app),want.json,`${lang} invalid comparison JSON`);
    app.evaluate("state.workflow.nodes[0].type='script';state.workflow.edges[0].condition={type:'route',values:['需求']};_flowHost.innerHTML='<input data-p=executionScope value=repositories>';bindNodeProperties(_flowHost,state.workflow.nodes[0]);");
    await app.evaluate("_flowHost.querySelector('input').oninput()");
    assert.equal(lastToast(app),want.scope,`${lang} repository routing cleared`);
    assert.equal(app.evaluate('state.workflow.edges[0].condition'),undefined,'obsolete condition removed');
    assert.equal(app.evaluate('state.workflow.id'),'wf-需求','workflow ID unchanged');
  }
});

test('external source revoke handler localizes platform status while preserving source name and DELETE target', async t => {
  for(const lang of ['vi','en','zh']){
    const app=await loadApp({lang});
    t.after(app.close);
    app.router.get('/api/insights/v1/sources', [{id:'source-1',name:'需求源',tokenPrefix:'需求token',expiresAt:'2099-01-01T00:00:00Z'}]);
    app.evaluate("state.projectFilter='project-1';state.data.projects.push({id:'project-1',name:'需求项目',ownerId:1})");
    await app.evaluate('openObsSources()');await settle(2);
    const dialog=app.document.querySelector('.obs-source-dialog');
    assert.ok(dialog?.textContent?.includes('需求源'),'raw provider source name remains');
    dialog.querySelector('[data-revoke]').click();
    dialog.querySelector('[data-revoke-confirm]').click();
    await settle(3);
    assert.equal(lastToast(app),labels[lang].revoked,`${lang} revoke result`);
    assert.ok(app.router.calls.some(c=>c.method==='DELETE'&&c.path==='/api/insights/v1/sources/source-1'),'correct source revoked');
  }
});
