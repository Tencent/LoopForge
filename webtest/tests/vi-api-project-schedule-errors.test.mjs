import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
const get=(lang,exact=false)=>{const w={},c=vm.createContext({window:w});vm.runInContext(readFileSync(new URL('../../web/i18n-'+lang+'.js',import.meta.url),'utf8'),c);return w[`LF_I18N_${exact?'EXACT_':''}${lang.toUpperCase()}`];};
test('project, schedule, account and TAPD errors have exact Vietnamese copy',()=>{
 const dict=get('vi');
 for(const [source,want] of Object.entries({
  '项目不存在或已删除':'Không tìm thấy dự án hoặc dự án đã bị xóa.',
  'TAPD 同步未配置':'Chưa cấu hình đồng bộ TAPD.',
  'AI 定时任务必须填写提示词':'Tác vụ AI theo lịch phải có prompt.',
  '没有该项目的定时任务访问权限':'Bạn không có quyền truy cập tác vụ theo lịch của dự án này.',
  'syncTarget 只能是 local、gongfeng 或 tapd':'syncTarget chỉ được là local, gongfeng hoặc tapd.',
 })){assert.equal(dict[source],want)}
 // PR103 moved thirteen platform-only strings out of broad matching; the trusted
 // exact catalogue must bridge all English keys without rewriting user data.
 const exact=get('vi',true), en=get('en');
 const bridged=Object.keys(en).filter(key=>!Object.hasOwn(dict,key));
 assert.equal(bridged.length,13);
 for(const key of bridged)assert.ok(typeof exact[key]==='string'&&exact[key].trim(),`untranslated trusted exact platform key: ${key}`);
});
