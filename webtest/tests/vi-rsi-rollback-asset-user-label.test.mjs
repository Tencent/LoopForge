import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const source=readFileSync(new URL('../../web/app/evolution-sop.js',import.meta.url),'utf8');
const start=source.indexOf('function evoSOPVersionsTableHTML(');
const end=source.indexOf('\nfunction evoSOPGrayTableHTML(',start);
assert.ok(start>=0&&end>start,'rollback table renderer exists');
const escapeHTML=value=>String(value??'').replace(/[&<>"']/g,ch=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]));

for(const [lang,staticLabel] of [
  ['vi','Khôi phục'],['en','Roll back'],['zh','回滚']
]){
  test('RSI rollback keeps custom asset labels exact in '+lang+' while translating button copy',()=>{
    const versions=[{version:'v2',rollbackVersion:1,assetKind:'role',assetId:'role-1',assetName:'规则 <script>',metrics:{runs:1}}];
    const assets=[{id:'role-1',kind:'role',name:'规则 <script>',readOnly:false}];
    const before=JSON.stringify({versions,assets});
    const context={versions,assets,result:'',
      lfT:(zh,en,vi)=>lang==='vi'?(vi??en??zh):lang==='en'?en:zh,
      escapeHTML,evoSOPSourceBadge:()=>'',evoSOPFormatTokens:String,evoSOPNum:String,evoSOPFormatSec:String,kbBadge:()=>''};
    runInNewContext(source.slice(start,end)+'\nresult=evoSOPVersionsTableHTML(versions,assets);',context);
    const html=context.result;
    assert.match(html,/data-evo-rollback="1"[^>]*data-i18n-data-attrs="title"/);
    assert.match(html,/<span data-i18n-skip>规则 &lt;script&gt;<\/span>/,'user asset label is protected from DOM translation');
    assert.ok(html.includes(staticLabel),'surrounding button action is localized');
    assert.doesNotMatch(html,/<script>/,'user label is HTML-escaped');
    assert.equal(JSON.stringify({versions,assets}),before,'rendering does not mutate source data');
  });
}
