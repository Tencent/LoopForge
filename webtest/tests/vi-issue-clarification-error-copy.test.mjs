import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, settle} from '../lib/load-app.mjs';

const providerError = 'provider 需求<script>';
const failureCopy = {
  vi: 'Làm rõ yêu cầu thất bại: ' + providerError,
  en: 'Clarification failed: ' + providerError,
  zh: '澄清失败：' + providerError,
};
const writebackCopy = {
  vi: 'Ghi kết quả về nguồn vẫn thất bại: ' + providerError,
  en: 'Write-back still failed: ' + providerError,
  zh: '写回仍未成功：' + providerError,
};

function lastToast(app) {
  return [...app.document.querySelectorAll('#toastContainer .toast-item-msg')].at(-1);
}
function assertRawToast(app, expected, label) {
  const node = lastToast(app);
  assert.equal(node?.textContent, expected, label);
  assert.equal(node?.hasAttribute('data-i18n-skip'), true, 'provider stderr must not be passed through UI translation');
  assert.equal(node?.querySelector('script'), null, 'provider stderr remains escaped text');
}

test('clarification stream attach and answer errors localize platform copy while preserving provider stderr', async t => {
  for (const lang of ['vi','en','zh']) {
    const app = await loadApp({lang});
    t.after(app.close);
    app.evaluate(`{
      const issue=state.data.issues[0];
      issue.clarification={status:'ready',questions:[],history:[]};
      state.issueDetailData={issue,comments:[],run:null,task:null,requirement:null};
      state.issueDetailTab='clarify';state.drawerOpen=true;
      renderIssueDetailTab();
    }`);
    app.router.get('/api/issues/issue-1/chat-clarify', {status:422, body:{error:providerError}});
    await app.evaluate(`attachIssueClarifyStream('issue-1')`);
    await settle(2);
    assertRawToast(app, failureCopy[lang], lang+' attach');
    assert.equal(app.router.calls.filter(call=>call.path==='/api/issues/issue-1/chat-clarify').at(-1)?.method, 'GET');

    app.router.post('/api/issues/issue-1/chat-clarify', {status:422, body:{error:providerError}});
    await app.evaluate(`sendIssueClarification('User 需求 message')`);
    await settle(2);
    assertRawToast(app, failureCopy[lang], lang+' send');
    const posted = app.router.calls.filter(call=>call.path==='/api/issues/issue-1/chat-clarify').at(-1);
    assert.equal(posted.method, 'POST');
    assert.equal(posted.body.message, 'User 需求 message', 'user clarification text remains byte-exact');
  }
});

test('failed clarification write-back localizes only platform prefix, preserving provider diagnostic', async t => {
  for (const lang of ['vi','en','zh']) {
    const app = await loadApp({lang});
    t.after(app.close);
    const issue = app.evaluate('structuredClone(state.data.issues[0])');
    issue.clarification = {status:'ready',writeBackStatus:'failed',writeBackError:providerError};
    app.router.post('/api/issues/issue-1/clarification', issue);
    app.evaluate(`{
      state.data.issues[0].clarification={status:'ready',writeBackStatus:'pending'};
      state.issueDetailData={issue:state.data.issues[0],comments:[],run:null,task:null,requirement:null};
      state.issueDetailTab='clarify';state.drawerOpen=true;renderIssueDetailTab();
    }`);
    await app.evaluate('retryIssueClarificationWriteBack()');
    await settle(2);
    assertRawToast(app, writebackCopy[lang], lang+' write-back');
    assert.equal(app.router.calls.find(call=>call.path==='/api/issues/issue-1/clarification')?.body.retry,true);
    assert.equal(app.evaluate('state.issueDetailData.issue.clarification.writeBackError'),providerError);
  }
});
