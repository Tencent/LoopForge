import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

const languageRuntime = await readFile(path.join(WEB_ROOT, 'i18n.js'), 'utf8');
const parentName = 'SOP 运行';
const childStepName = '分支';
const rawProviderError = '上游错误 <script>alert(1)</script>';
const messages = {
  vi: {
    missingTitle: 'LOOP con trong “SOP 运行” đã thất bại',
    missingBody: 'Mở LOOP con để xem nguyên nhân lỗi và cách khôi phục. Sau khi khôi phục thành công, LOOP cha sẽ tiếp tục.',
    reviewTitle: 'LOOP con trong “SOP 运行” đang chờ phê duyệt thủ công',
    reviewBody: 'Bước “分支” trong LOOP con “SOP 运行” cần phê duyệt thủ công. Hãy xử lý trong lượt chạy LOOP con; LOOP cha sẽ tự động tiếp tục sau đó.',
    recoveryTitle: 'LOOP con trong “SOP 运行” cần khôi phục',
    recoveryBody: 'Bước “分支” trong LOOP con “SOP 运行” đã dừng. Lý do lỗi: ' + rawProviderError + ' Hãy mở LOOP con để xem cách khôi phục.',
    open: 'Xem lượt chạy LOOP con', review: 'Đi xác nhận',
  },
  en: {
    missingTitle: 'Child LOOP in “SOP 运行” failed',
    missingBody: 'Open the child LOOP to inspect the failure and recovery options. The parent continues after recovery succeeds.',
    reviewTitle: 'Child LOOP in “SOP 运行” needs approval',
    reviewBody: 'Step “分支” in child LOOP “SOP 运行” needs human approval. Review it in the child LOOP run; the parent continues automatically afterward.',
    recoveryTitle: 'Child LOOP in “SOP 运行” needs recovery',
    recoveryBody: 'Step “分支” in child LOOP “SOP 运行” stopped. Failure reason: ' + rawProviderError + ' Open the child LOOP to review recovery options.',
    open: 'View child LOOP run', review: 'Review',
  },
  zh: {
    missingTitle: '「SOP 运行」里的子 LOOP 失败了',
    missingBody: '请打开子 LOOP 查看失败原因和恢复入口。恢复成功后父流程会继续。',
    reviewTitle: '「SOP 运行」里的子 LOOP 待人工确认',
    reviewBody: '子 LOOP「SOP 运行」的节点「分支」需要人工判断，请在子 LOOP 运行里处理，处理完父流程会自动继续。',
    recoveryTitle: '「SOP 运行」里的子 LOOP 需要恢复执行',
    recoveryBody: '子 LOOP「SOP 运行」的节点「分支」停止执行。失败原因 ' + rawProviderError + ' 请打开子 LOOP 查看恢复入口。',
    open: '查看子 LOOP 运行', review: '去确认',
  },
};

function sourceFor(kind) {
  const missing = kind === 'missing';
  const failed = kind === 'recovery';
  return `(()=>{
    childRunState=()=>${missing ? 'null' : `({
      workflowSnapshot:{name:${JSON.stringify(parentName)}},
      nodes:{step:{status:${JSON.stringify(failed ? 'failed' : 'waiting_approval')},
        error:${JSON.stringify(failed ? rawProviderError : '')}}}
    })`};
    childRunFocus=()=>({node:{id:'step',name:${JSON.stringify(childStepName)}},
      status:${JSON.stringify(failed ? 'failed' : 'waiting_approval')}});
    runRecoveryGuidance=()=>null;
    return childSOPCalloutHTML({
      status:${JSON.stringify(missing ? 'failed' : 'running')},
      workflowSnapshot:{nodes:[{id:'parent',name:${JSON.stringify(parentName)}}]},
      nodes:{parent:{status:${JSON.stringify(missing ? 'failed' : 'running')},childRunId:'child-opaque'}}
    });
  })()`;
}

for (const lang of ['vi','en','zh']) {
  test(`child LOOP callout is fully localized in ${lang} while names and provider error stay opaque`, async t => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const host = app.document.createElement('section');
    app.document.body.appendChild(host);
    app.evaluate(languageRuntime);
    const expected = messages[lang];

    for (const [kind,title,body,button] of [
      ['missing', expected.missingTitle, expected.missingBody, expected.open],
      ['review', expected.reviewTitle, expected.reviewBody, expected.review],
      ['recovery', expected.recoveryTitle, expected.recoveryBody, expected.open],
    ]) {
      const generated = app.evaluate(sourceFor(kind));
      assert.match(generated, /child-sop-callout/);
      host.innerHTML = generated;
      await settle(3);
      assert.equal(host.querySelector('b')?.textContent, title, kind + ': authored heading');
      assert.equal(host.querySelector('p')?.textContent, body, kind + ': authored explanation and raw error');
      assert.equal(host.querySelector('button')?.textContent, button, kind + ': action label');
      assert.equal(host.querySelector('button')?.getAttribute('data-open-child-run'), 'child-opaque');
      assert.ok(host.textContent.includes(parentName), 'parent workflow name stays byte-exact');
      if (kind !== 'missing') assert.ok(host.textContent.includes(childStepName), 'child step name stays byte-exact');
      if (kind === 'recovery') assert.ok(host.textContent.includes(rawProviderError), 'provider stderr stays byte-exact');
      assert.equal(host.querySelector('script'), null, 'provider HTML is escaped, not executed');
    }
  });

  test(`child LOOP detail panel localizes in ${lang} without changing workflow, node names or stderr`, async t => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const host = app.document.createElement('section');
    app.document.body.appendChild(host);
    app.evaluate(languageRuntime);
    for (const missing of [true, false]) {
      const source = `(()=>{
        childRunState=()=>${missing ? 'null' : `({
          workflowSnapshot:{name:${JSON.stringify(parentName)},nodes:[{id:'step',name:${JSON.stringify(childStepName)}}]},
          nodes:{step:{status:'failed',error:${JSON.stringify(rawProviderError)}}}
        })`};
        runRecoveryGuidance=()=>null;
        runStepStatusText=()=>lfT('失败','Failed','Thất bại');
        runDisplayStatus=()=>lfT('运行失败','Run failed','Lượt chạy thất bại');
        runDisplayStatusClass=()=>'failed';
        return childSOPPanelHTML({nodes:{parent:{childRunId:'child-opaque'}}},'parent');
      })()`;
      host.innerHTML = app.evaluate(source);
      await settle(3);
      assert.equal(host.querySelector('.child-sop-head b')?.textContent, missing
        ? (lang === 'vi' ? 'Lượt chạy LOOP con' : lang === 'en' ? 'Child LOOP run' : '子 LOOP 运行')
        : (lang === 'vi' ? 'LOOP con: ' : lang === 'en' ? 'Child LOOP: ' : '子 LOOP：') + parentName);
      assert.equal(host.querySelector('.child-sop-head button')?.textContent,
        lang === 'vi' ? 'Mở lượt chạy LOOP con' : lang === 'en' ? 'Open child LOOP run' : '打开子 LOOP 运行');
      if (missing) {
        assert.equal(host.querySelector('.child-sop-panel p')?.textContent,
          lang === 'vi' ? 'Đang tải trạng thái LOOP con…' : lang === 'en' ? 'Loading child LOOP status…' : '正在加载子 LOOP 状态…');
      } else {
        assert.equal(host.querySelector('.child-sop-row span')?.textContent, childStepName);
        assert.equal(host.querySelector('.child-sop-row small')?.textContent, rawProviderError);
        assert.ok(host.textContent.includes(parentName));
        assert.equal(host.querySelector('script'), null);
      }
    }
  });
}
