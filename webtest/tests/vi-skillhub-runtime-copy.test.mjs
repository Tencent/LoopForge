import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const labels = {
  vi: {
    outside: 'Liên kết này trỏ ra ngoài gói kỹ năng nên không thể mở trong phần xem trước.',
    waiting: 'Danh sách tệp vẫn đang tải. Hãy thử lại sau.',
    duplicate: 'ID kỹ năng “skill-1” đã được dự án “需求项目” sử dụng. Hãy chọn ID khác.',
    trace: 'TRACE Đánh giá chất lượng',
    files: 'Không tải được danh sách tệp: provider stderr: 需求/路径',
    quality: 'Không tải được đánh giá chất lượng: provider stderr: 需求/路径',
  },
  en: {
    outside: 'This link points outside the skill package and cannot be opened in preview.',
    waiting: 'The file list is still loading. Try again shortly.',
    duplicate: 'Skill ID “skill-1” is already used by project “需求项目”. Choose another ID.',
    trace: 'TRACE Quality evaluation',
    files: 'Could not load file list: provider stderr: 需求/路径',
    quality: 'Could not load quality evaluation: provider stderr: 需求/路径',
  },
  zh: {
    outside: '这个链接指向技能包以外，无法在预览中打开',
    waiting: '文件列表还在加载，请稍后再试',
    duplicate: '技能标识「skill-1」已被项目「需求项目」使用，请换一个',
    trace: 'TRACE 质量评测',
    files: '文件列表加载失败：provider stderr: 需求/路径',
    quality: '质量评测加载失败：provider stderr: 需求/路径',
  },
};

test('SkillHub platform feedback localizes without rewriting project names or provider diagnostics', async t => {
  for (const lang of ['vi', 'en', 'zh']) {
    const app = await loadApp({ lang });
    t.after(app.close);
    const expected = labels[lang];

    app.evaluate("openSkillhubPackageLink({files:null},'')");
    await settle(2);
    assert.equal([...app.document.querySelectorAll('#toastContainer .toast-item-msg')].at(-1)?.textContent, expected.outside, lang);
    app.evaluate("openSkillhubPackageLink({files:null},'README.md')");
    await settle(2);
    assert.equal([...app.document.querySelectorAll('#toastContainer .toast-item-msg')].at(-1)?.textContent, expected.waiting, lang);

    app.evaluate("state.projectFilter='project-1';state.data.projects=[{id:'project-1',name:'Current'},{id:'project-2',name:'需求项目'}];state.data.skills=[{id:'skill-1',projectId:'project-2'}];state.skillhubModal={mode:'install',item:{slug:'skill-1',name:'需求技能'},slug:'skill-1',name:'需求技能',id:'skill-1',version:'1.0',versions:[{version:'1.0'}],focused:true,busy:false};renderSkillhubModal()");
    await settle(2);
    assert.equal(app.document.querySelector('#skillhubModal [data-skillhub-id-err] span')?.textContent, expected.duplicate, lang);
    assert.equal(app.evaluate('state.skillhubModal.id'), 'skill-1', 'validation does not change the skill identifier');

    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubTraceHTML({available:true,dimensions:{trust:{items:{}}}},'trust')");
    await settle(2);
    assert.equal(app.document.querySelector('#skillhubDrawer .skillhub-tl-head span')?.textContent, expected.trace, lang);

    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{files:'provider stderr: 需求/路径'},files:[]})");
    await settle(2);
    assert.equal(app.document.querySelector('#skillhubDrawer .skillhub-none')?.textContent, expected.files, lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubQualityHTML({errors:{evaluation:'provider stderr: 需求/路径'},versions:[]},{versions:[],latest:''})");
    await settle(2);
    assert.equal(app.document.querySelector('#skillhubDrawer .skillhub-none')?.textContent, expected.quality, lang);
  }
});

test('SkillHub drawer leaves publisher details raw while localizing its own labels and failures', async t => {
  const expected = {
    vi: {stats:['Điểm TRACE','Chứng nhận bảo mật','Lượt tải','Yêu thích'],tags:'Nhãn',dimension:'Độ tin cậy',item:'Quét bảo mật',empty:'Chưa có đánh giá chất lượng',missing:'Phiên bản này không có SKILL.md',versions:'Không tải được danh sách phiên bản: provider stderr: 安全扫描/路径'},
    en: {stats:['TRACE score','Security certifications','Downloads','Favorites'],tags:'Tags',dimension:'Trust',item:'Security scan',empty:'No quality evaluation',missing:'This version has no SKILL.md',versions:'Could not load versions: provider stderr: 安全扫描/路径'},
    zh: {stats:['TRACE 总分','安全认证','下载','收藏'],tags:'标签',dimension:'可信度',item:'安全扫描',empty:'暂无质量评测',missing:'该版本没有 SKILL.md',versions:'版本列表加载失败：provider stderr: 安全扫描/路径'},
  };
  for (const lang of ['vi','en','zh']) {
    const app=await loadApp({lang});
    t.after(app.close);
    const host=app.document.querySelector('#skillhubDrawer');
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubTraceHTML({available:false},null)");
    await settle(2);
    assert.equal(host.querySelector('.skillhub-none')?.textContent,expected[lang].empty,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubTraceHTML({available:true,userSummary:'安全扫描/路径',dimensions:{trust:{userReason:'安全扫描/路径',items:{scan:{score:4,userReason:'安全扫描/路径'},'未知自定义':{score:2,userReason:'安全扫描/路径'}}}}},'trust')");
    await settle(2);
    assert.equal(host.querySelector('.skillhub-tl-toggle strong')?.textContent,expected[lang].dimension,lang);
    assert.ok([...host.querySelectorAll('.skillhub-tl-items li')].some(li=>li.querySelector('span')?.textContent.startsWith(expected[lang].item)),lang);
    assert.equal(host.querySelector('.skillhub-tl-summary')?.textContent,'安全扫描/路径',lang);
    assert.equal(host.querySelector('.skillhub-tl-reason')?.textContent,'安全扫描/路径',lang);
    assert.ok([...host.querySelectorAll('.skillhub-tl-items li')].some(li=>li.querySelector('span')?.textContent.startsWith('未知自定义')),lang);
    assert.equal(host.querySelector('.skillhub-tl-items li p')?.textContent,'安全扫描/路径',lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubVersionsHTML({errors:{versions:'provider stderr: 安全扫描/路径'}},{versions:[],latest:''},'')");
    await settle(2);
    assert.equal(host.querySelector('.skillhub-none')?.textContent,expected[lang].versions,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubOverviewHTML({files:[{path:'README.md',size:12}],version:'1.0',evaluation:null,versions:[],detail:null},{versions:[],latest:'1.0',summary:'安全扫描/路径',category:'',subCategories:[{key:'unknown',name:'安全扫描/路径'}],labels:{},downloads:0,stars:0})");
    await settle(2);
    assert.equal(host.querySelector('.skillhub-none')?.textContent,expected[lang].missing,lang);
    assert.deepEqual([...host.querySelectorAll('.skillhub-stats small')].map(x=>x.textContent),expected[lang].stats,lang);
    assert.equal(host.querySelector('.skillhub-lead')?.textContent,'安全扫描/路径',lang);
    assert.equal(host.querySelector('.skillhub-lead')?.hasAttribute('data-i18n-skip'),true,lang);
    assert.ok([...host.querySelectorAll('.skillhub-sec-title')].at(-1)?.textContent.includes(expected[lang].tags),lang);
    assert.equal(host.querySelector('.skillhub-tags .hui-badge-label')?.textContent,'安全扫描/路径',lang);
    assert.equal(host.querySelector('.skillhub-tags .hui-badge-label')?.hasAttribute('data-i18n-skip'),true,lang);
  }
});

test('SkillHub install and update notifications keep publisher names raw in every locale', async t => {
  const messages={
    vi:['Đã cài đặt “需求技能”. Có thể xem trong “Dự án này” và gắn kỹ năng với vai trò.','Đã cập nhật lên v1.2.3; liên kết vai trò và trạng thái chia sẻ không đổi.'],
    en:['Installed “需求技能”. You can find it in “This project” and bind it to a role.','Updated to v1.2.3; role bindings and sharing status are unchanged.'],
    zh:['已安装「需求技能」，可在「本项目」中查看并绑定到角色','已更新到 v1.2.3，角色绑定与共享状态不变'],
  };
  for(const lang of ['vi','en','zh']){
    const saved={id:'skill-1',name:'需求技能',projectId:'project-1',source:{provider:'skillhub',slug:'skill',namespace:'',version:'1.2.3'}};
    const app=await loadApp({lang,routes:[
      {method:'POST',path:'/api/skillhub/install',body:saved},
      {method:'POST',path:'/api/skillhub/update',body:saved},
    ]});
    t.after(app.close);
    app.evaluate("state.projectFilter='project-1';state.data.projects=[{id:'project-1',name:'Current'}];state.data.skills=[];state.skillhubModal={mode:'install',item:{slug:'skill',name:'需求技能'},slug:'skill',name:'需求技能',id:'skill-1',version:'1.2.3',latest:'1.2.3',versions:[{version:'1.2.3'}],focused:true,busy:false};renderSkillhubModal()");
    await app.evaluate('submitSkillhubModal()');
    await settle(2);
    const container=app.document.querySelector('#toastContainer');
    const last=()=>[...container.querySelectorAll('.toast-item-msg')].at(-1);
    assert.equal(last()?.textContent,messages[lang][0],lang);
    assert.equal(last()?.hasAttribute('data-i18n-skip'),true,'localized user name remains untouched');
    app.evaluate("state.skillhubModal={mode:'update',skill:{id:'skill-1',name:'需求技能',projectId:'project-1'},slug:'skill',installed:'1.0.0',latest:'1.2.3',version:'1.2.3',versions:[{version:'1.2.3'}],focused:true,busy:false};renderSkillhubModal()");
    await app.evaluate('submitSkillhubModal()');
    await settle(2);
    assert.equal(last()?.textContent,messages[lang][1],lang);
    const fallback={vi:'Thao tác thất bại',en:'Operation failed',zh:'操作失败'}[lang];
    app.router.post('/api/skillhub/install',()=>{throw new Error('')});
    app.evaluate("state.skillhubModal={mode:'install',item:{slug:'skill',name:'需求技能'},slug:'skill',name:'需求技能',id:'skill-b',version:'1.2.3',latest:'1.2.3',versions:[{version:'1.2.3'}],focused:true,busy:false};renderSkillhubModal()");
    await app.evaluate('submitSkillhubModal()');
    await settle(2);
    assert.equal(last()?.textContent,fallback,lang);
    assert.ok(app.document.querySelector('#skillhubModal .skillhub-callout')?.textContent.includes(fallback),lang);
    app.router.post('/api/skillhub/install',()=>{throw new Error('provider stderr: 安全扫描/路径')});
    app.evaluate("state.skillhubModal={mode:'install',item:{slug:'skill',name:'需求技能'},slug:'skill',name:'需求技能',id:'skill-c',version:'1.2.3',latest:'1.2.3',versions:[{version:'1.2.3'}],focused:true,busy:false};renderSkillhubModal()");
    await app.evaluate('submitSkillhubModal()');
    await settle(2);
    assert.equal(last()?.textContent,'provider stderr: 安全扫描/路径',lang);
    assert.equal(last()?.hasAttribute('data-i18n-skip'),true,lang);
  }
});

test('SkillHub cards, security badges, and version metadata separate platform copy from publisher fields',async t=>{
  const expected={
    vi:{noDescription:'Chưa có mô tả',unknown:'Không rõ',card:'Có phiên bản mới v1.2',installed:'Đã cài đặt v1.0',requires:'Cần API Key',paid:'Trả phí',none:'Chưa có chứng nhận bảo mật',report:'Xem báo cáo',pass:'2 nhà cung cấp đạt',risk:'1 nhà cung cấp cảnh báo rủi ro',current:'Đã cài trong dự án',latest:'Mới nhất',noNotes:'Không có ghi chú cập nhật',noProject:'Chọn dự án trước'},
    en:{noDescription:'No description',unknown:'Unknown',card:'New version v1.2',installed:'Installed v1.0',requires:'Requires API key',paid:'Paid',none:'No security certifications',report:'View report',pass:'2 providers passed',risk:'1 provider flagged risks',current:'Installed in this project',latest:'Latest',noNotes:'No release notes',noProject:'Select a project first'},
    zh:{noDescription:'暂无说明',unknown:'未知',card:'有新版本 v1.2',installed:'已安装 v1.0',requires:'需要 API Key',paid:'付费',none:'暂无安全认证信息',report:'查看报告',pass:'2 家通过',risk:'1 家提示风险',current:'本项目已安装',latest:'最新',noNotes:'无更新说明',noProject:'请先选择项目'},
  };
  for(const lang of ['vi','en','zh']){
    const app=await loadApp({lang});t.after(app.close);
    const host=app.document.querySelector('#skillhubDrawer'),e=expected[lang];
    app.evaluate("state.projectFilter='project-1';state.data.skills=[{id:'skill-a',projectId:'project-1',source:{provider:'skillhub',namespace:'',slug:'a',version:'1.0'}}];document.querySelector('#skillhubDrawer').innerHTML=skillhubCardHTML({slug:'a',name:'安全扫描/Skill',version:'1.2',labels:{requires_api_key:true,paid:true},downloads:20,stars:5},0)");
    await settle(2);
    assert.ok(host.textContent.includes(e.card),lang);
    assert.ok(host.textContent.includes(e.requires),lang);
    assert.ok(host.textContent.includes(e.paid),lang);
    assert.equal(host.querySelector('.asset-card-name h3')?.textContent,'安全扫描/Skill',lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubCardHTML({slug:'a',name:'安全扫描/Skill',version:'1.0'},0)");
    await settle(2);
    assert.ok(host.textContent.includes(e.installed),lang);
    app.evaluate("state.projectFilter='';state.data.skills=[];document.querySelector('#skillhubDrawer').innerHTML=skillhubCardHTML({slug:'a',name:'安全扫描/Skill',version:'1.0'},0)");
    await settle(2);
    assert.equal(host.querySelector('[data-skillhub-install]')?.title,e.noProject,lang);
    assert.equal(host.querySelector('.asset-card-desc')?.textContent,e.noDescription,lang);

    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubSecurityHTML({})");
    await settle(2);
    assert.equal(host.querySelector('.skillhub-none')?.textContent,e.none,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubSecurityHTML({vendor:{safe:true,status:'safe',statusText:'安全扫描/路径',reportUrl:'https://example.test/report'}})");
    await settle(2);
    assert.equal(host.querySelector('.skillhub-sec-who')?.textContent,'vendor',lang);
    assert.equal(host.querySelector('.hui-badge-label')?.textContent,'安全扫描/路径',lang);
    assert.ok(host.querySelector('a')?.textContent.includes(e.report),lang);
    assert.equal(host.querySelector('a')?.getAttribute('href'),'https://example.test/report',lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubSecurityHTML({vendor:{safe:true}})");
    await settle(2);
    assert.equal(host.querySelector('.hui-badge-label')?.textContent,e.unknown,lang);
    assert.ok(app.evaluate("skillhubSecuritySummary({a:{safe:true},b:{safe:true}})").includes(e.pass),lang);
    assert.ok(app.evaluate("skillhubSecuritySummary({a:{safe:false},b:{safe:true}})").includes(e.risk),lang);

    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubVersionsHTML({errors:{},versions:[{version:'1.2',changelog:'安全扫描/路径'},{version:'1.0',changelog:''}],version:'1.2'},{versions:[{version:'1.2',changelog:'安全扫描/路径'},{version:'1.0',changelog:''}],latest:'1.2'},'1.0')");
    await settle(2);
    assert.ok(host.textContent.includes(e.current),lang);
    assert.ok(host.textContent.includes(e.latest),lang);
    assert.equal(host.querySelector('.skillhub-c')?.textContent.includes('安全扫描/路径'),true,lang);
    assert.ok(host.textContent.includes(e.noNotes),lang);
  }
});

test('SkillHub file and quality panel controls localize while opaque paths and errors remain raw',async t=>{
  const expected={
    vi:{failed:'Tải thất bại',bigReason:'Tệp lớn hơn 1 MB, không thể xem trước',big:'Tệp lớn hơn 1 MB, không hỗ trợ xem trước',loading:'Đang tải tệp…',empty:'Phiên bản này không có tệp',select:'Chọn tệp bên trái để xem nội dung',preview:'Xem trước',source:'Mã nguồn',quality:'Đang tải đánh giá chất lượng…',security:'Đang tải chứng nhận bảo mật…',securityHeader:'Chứng nhận bảo mật',securityError:'Không tải được chứng nhận bảo mật: provider stderr: 安全扫描/路径',versionsLoading:'Đang tải phiên bản…',versionsEmpty:'Chưa có thông tin phiên bản'},
    en:{failed:'Loading failed',bigReason:'File exceeds 1 MB; preview is unavailable',big:'File exceeds 1 MB; preview unavailable',loading:'Loading files…',empty:'This version has no files',select:'Select a file on the left to view it',preview:'Preview',source:'Source',quality:'Loading quality evaluation…',security:'Loading security certifications…',securityHeader:'Security certifications',securityError:'Could not load security certifications: provider stderr: 安全扫描/路径',versionsLoading:'Loading versions…',versionsEmpty:'No version information'},
    zh:{failed:'加载失败',bigReason:'文件超过 1MB，不支持预览',big:'超过 1MB，不支持预览',loading:'正在加载文件…',empty:'该版本没有文件',select:'选择左侧文件查看内容',preview:'预览',source:'源码',quality:'正在加载质量评测…',security:'正在加载安全认证…',securityHeader:'安全认证',securityError:'安全认证加载失败：provider stderr: 安全扫描/路径',versionsLoading:'正在加载版本…',versionsEmpty:'暂无版本信息'},
  };
  for(const lang of ['vi','en','zh']){
    const app=await loadApp({lang});t.after(app.close);
    const host=app.document.querySelector('#skillhubDrawer'),e=expected[lang];
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{},files:null})");
    await settle(2);assert.equal(host.querySelector('.skillhub-loading')?.textContent,e.loading,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{},files:[]})");
    await settle(2);assert.equal(host.querySelector('.skillhub-none')?.textContent,e.empty,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{},files:[{path:'docs/安全扫描.md',size:12}],fileData:null})");
    await settle(2);assert.equal(host.querySelector('.skillhub-none')?.textContent,e.select,lang);
    assert.ok(host.querySelector('[data-skillhub-file]')?.textContent.includes('安全扫描.md'),'file name is not rewritten');
    assert.equal(host.querySelector('[data-skillhub-file]')?.title,'docs/安全扫描.md',lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{},files:[{path:'docs/安全扫描.md',size:1048577}],fileData:null})");
    await settle(2);
    assert.equal(host.querySelector('[data-skillhub-file]')?.title,e.big,lang);
    assert.equal(host.querySelector('[data-skillhub-file]')?.getAttribute('data-skillhub-file'),'docs/安全扫描.md',lang);
    app.evaluate("state.projectFilter='project-1';state.data.skills=[];state.skillhubDrawer={item:{slug:'a',name:'安全扫描/Skill',version:'1.0'},slug:'a',namespace:'',version:'1.0',tab:'files',detail:null,versions:{versions:[]},evaluation:null,files:[{path:'docs/安全扫描.md',size:1048577}],filePath:'',fileData:null,skillMd:null,errors:{}};");
    await app.evaluate("openSkillhubFile(state.skillhubDrawer,'docs/安全扫描.md')");
    await settle(2);
    assert.equal(app.evaluate('state.skillhubDrawer.fileData.reason'),e.bigReason,lang);
    assert.equal(host.querySelector('.skillhub-none')?.textContent,e.bigReason,lang);
    app.router.get('/api/skillhub/skills/a/file',()=>{throw new Error('')});
    app.evaluate("state.skillhubDrawer.files=[{path:'docs/安全扫描.md',size:12}]");
    await app.evaluate("openSkillhubFile(state.skillhubDrawer,'docs/安全扫描.md')");
    assert.equal(app.evaluate('state.skillhubDrawer.fileData.reason'),e.failed,lang);
    app.router.get('/api/skillhub/skills/a/file',()=>{throw new Error('provider stderr: 安全扫描/路径')});
    await app.evaluate("openSkillhubFile(state.skillhubDrawer,'docs/安全扫描.md')");
    assert.equal(app.evaluate('state.skillhubDrawer.fileData.reason'),'provider stderr: 安全扫描/路径',lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{},files:[{path:'docs/安全扫描.md',size:12}],filePath:'docs/安全扫描.md',fileData:{path:'docs/安全扫描.md',loading:true}})");
    await settle(2);assert.equal(host.querySelector('.skillhub-loading')?.textContent,e.loading,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{},files:[{path:'docs/安全扫描.md',size:12}],filePath:'docs/安全扫描.md',fileData:{path:'docs/安全扫描.md',previewable:false,reason:'provider stderr: 安全扫描/路径'}})");
    await settle(2);assert.equal(host.querySelector('.skillhub-none')?.textContent,'provider stderr: 安全扫描/路径',lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubFilesHTML({errors:{},files:[{path:'docs/安全扫描.md',size:12}],filePath:'docs/安全扫描.md',fileMode:'source',fileData:{path:'docs/安全扫描.md',previewable:true,content:'# 安全扫描/路径'}})");
    await settle(2);
    assert.equal(host.querySelector('[data-skillhub-mode="preview"]')?.textContent,e.preview,lang);
    assert.equal(host.querySelector('[data-skillhub-mode="source"]')?.textContent,e.source,lang);
    assert.equal(host.querySelector('.skillhub-code')?.textContent,'# 安全扫描/路径',lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubQualityHTML({errors:{},versions:null,detail:null,evaluation:null},{versions:[],latest:''})");
    await settle(2);
    assert.ok(host.textContent.includes(e.quality),lang);
    assert.ok(host.textContent.includes(e.security),lang);
    assert.ok(host.textContent.includes(e.securityHeader),lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubQualityHTML({errors:{versions:'provider stderr: 安全扫描/路径'},versions:null,detail:null,evaluation:null},{versions:[],latest:''})");
    await settle(2);assert.equal(host.querySelector('.skillhub-none')?.textContent,e.securityError,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubVersionsHTML({errors:{},versions:null},{versions:[],latest:''},'')");
    await settle(2);assert.equal(host.querySelector('.skillhub-loading')?.textContent,e.versionsLoading,lang);
    app.evaluate("document.querySelector('#skillhubDrawer').innerHTML=skillhubVersionsHTML({errors:{},versions:[]},{versions:[],latest:''},'')");
    await settle(2);assert.equal(host.querySelector('.skillhub-none')?.textContent,e.versionsEmpty,lang);
  }
});

test('SkillHub detail drawer chrome localizes around raw skill owner and version data',async t=>{
  const expected={
    vi:{author:'Tác giả',open:'Mở trên SkillHub',close:'Đóng',version:'Phiên bản đang xem',details:'Chi tiết kỹ năng',latest:'Mới nhất',tabs:['Tổng quan','Tệp','Chất lượng & bảo mật','Phiên bản']},
    en:{author:'Author',open:'Open in SkillHub',close:'Close',version:'View version',details:'Skill details',latest:'Latest',tabs:['Overview','Files','Quality & security','Versions']},
    zh:{author:'作者',open:'在 SkillHub 打开',close:'关闭',version:'查看的版本',details:'技能详情',latest:'最新',tabs:['概览','文件','质量与安全','版本']},
  };
  for(const lang of ['vi','en','zh']){
    const app=await loadApp({lang});t.after(app.close);
    app.evaluate("state.projectFilter='';state.data.skills=[];state.skillhubDrawer={item:{slug:'a',name:'安全扫描/Skill',ownerName:'安全扫描/供应商',homepage:'https://example.test/skill',version:'1.0'},slug:'a',namespace:'',version:'1.0',tab:'files',detail:null,versions:{versions:[{version:'1.0'}]},evaluation:null,files:[],filesFor:'1.0',filePath:'',fileData:null,skillMd:null,errors:{}};renderSkillhubDrawer()");
    await settle(2);
    const host=app.document.querySelector('#skillhubDrawer'),e=expected[lang];
    assert.equal(host.querySelector('#skillhubDrawerTitle span')?.textContent,'安全扫描/Skill',lang);
    assert.equal(host.querySelector('.skillhub-dmeta b')?.textContent,'安全扫描/供应商',lang);
    assert.ok(host.querySelector('.skillhub-dmeta')?.textContent.includes(e.author),lang);
    assert.ok(host.querySelector('.skillhub-dmeta a')?.textContent.includes(e.open),lang);
    assert.equal(host.querySelector('[data-skillhub-close]')?.getAttribute('aria-label'),e.close,lang);
    assert.equal(host.querySelector('#skillhubDrawerVersion')?.getAttribute('aria-label'),e.version,lang);
    assert.ok(host.querySelector('#skillhubDrawerVersion')?.textContent.includes(e.latest),lang);
    assert.equal(host.querySelector('.skillhub-dtabs')?.getAttribute('aria-label'),e.details,lang);
    const tabs=[...host.querySelectorAll('[data-skillhub-tab]')].map(x=>x.textContent);
    e.tabs.forEach((label,index)=>assert.ok(tabs[index].startsWith(label),lang+' tab '+index));
  }
});

test('SkillHub asynchronous loader fallbacks localize without altering raw provider errors',async t=>{
  const expected={vi:'Tải thất bại',en:'Loading failed',zh:'加载失败'};
  const raw='provider stderr: 安全扫描/路径';
  const endpoints=slug=>[
    '/api/skillhub/skills/'+slug,
    '/api/skillhub/skills/'+slug+'/versions',
    '/api/skillhub/skills/'+slug+'/evaluation',
    '/api/skillhub/skills/'+slug+'/files',
  ];
  for(const lang of ['vi','en','zh']){
    const routes=[...endpoints('empty').map(path=>({path,body:()=>{throw new Error('')}})),
      ...endpoints('raw').map(path=>({path,body:()=>{throw new Error(raw)}}))];
    const app=await loadApp({lang,routes});t.after(app.close);
    await app.evaluate("openSkillhubDrawer({slug:'empty',name:'示例技能',version:'1.0'})");
    for(const key of ['detail','versions','evaluation','files'])
      assert.equal(app.evaluate('state.skillhubDrawer.errors.'+key),expected[lang],lang+' '+key);
    await app.evaluate("openSkillhubDrawer({slug:'raw',name:'示例技能',version:'1.0'})");
    for(const key of ['detail','versions','evaluation','files'])
      assert.equal(app.evaluate('state.skillhubDrawer.errors.'+key),raw,lang+' raw '+key);
    app.evaluate("state.skillhubDrawer.tab='versions';renderSkillhubDrawer()");
    await settle(2);
    const details=app.document.querySelector('#skillhubDrawer .skillhub-none');
    assert.ok(details?.textContent.endsWith(raw),lang);
    assert.equal(details?.querySelector('[data-i18n-skip]')?.textContent,raw,lang);
  }
});






