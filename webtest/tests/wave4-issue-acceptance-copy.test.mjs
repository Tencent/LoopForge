import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';

const source = readFileSync(new URL('../../web/app/issue-drawer.js', import.meta.url), 'utf8');
const userTitle = '分支（仓库：用户自己的仓库）';
const userDescription = '用户描述 <script>alert("raw")</script> · 分类';

const cases = [
  { branch: 'merge-request', status: 'in_review', mr: true,
    zh: '在 MR 里评审，合入默认分支后需求自动完成。',
    en: 'Review the MR; the requirement completes automatically after merging into the default branch.',
    vi: 'Đánh giá MR; yêu cầu sẽ tự hoàn thành sau khi merge vào nhánh mặc định.' },
  { branch: 'shared-branch', status: 'in_review', mr: false,
    zh: '改动已直推到共享分支，确认没问题后关闭需求即完成验收。',
    en: 'Changes were pushed directly to the shared branch. Once verified, close the requirement to complete acceptance.',
    vi: 'Thay đổi đã được đẩy trực tiếp lên nhánh chia sẻ. Sau khi xác nhận ổn, đóng yêu cầu để hoàn tất nghiệm thu.' },
  { branch: 'conversation-merge', status: 'open', mr: false,
    zh: '在对话里提交 MR 后，评审合入即完成验收。',
    en: 'Submit an MR from the conversation. Acceptance completes after review and merge.',
    vi: 'Gửi MR trong hội thoại. Nghiệm thu hoàn tất sau khi đánh giá và merge.' },
];
const escapeHTML = value => String(value).replace(/[&<>"']/g, char => ({
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
})[char]);

function renderAcceptance(lang, branch) {
  const issue = { id: 'opaque-issue-id', title: userTitle, description: userDescription, status: branch.status };
  const linkLabel = 'MR · 用户的分支';
  const context = vm.createContext({
    window: { lfLang: () => lang },
    lfT: (zh, en, vi) => lang === 'en' ? en : lang === 'vi' ? vi : zh,
    escapeHTML,
    state: { data: { workflows: [], agents: [] } },
  });
  vm.runInContext(source, context, { filename: 'web/app/issue-drawer.js' });
  context.conversationWorkspaceIssue = () => true;
  context.deliveryMRButtons = () => branch.mr
    ? `<a data-i18n-skip href="/safe-mr">${escapeHTML(linkLabel)}</a>` : '';
  context.issue = issue;
  const html = vm.runInContext('acceptancePane(issue, {run:null})', context);
  const dom = new JSDOM(html);
  return { dom, issue, linkLabel };
}

for (const branch of cases) for (const lang of ['vi', 'en', 'zh']) {
  test(`acceptance ${branch.branch} renders platform caption in ${lang} without modifying issue data`, () => {
    const { dom, issue, linkLabel } = renderAcceptance(lang, branch);
    try {
      const caption = dom.window.document.querySelector('.detail-desc');
      assert.equal(caption.textContent, branch[lang], 'trusted acceptance guidance is explicitly localized');
      assert.equal(issue.title, userTitle, 'user-owned issue title stays raw');
      assert.equal(issue.description, userDescription, 'user-owned Markdown description stays raw');
      assert.equal(dom.window.document.querySelector('script'), null, 'no user data is interpreted as markup');
      if (branch.mr) assert.equal(dom.window.document.querySelector('[data-i18n-skip]').textContent, linkLabel);
    } finally { dom.window.close(); }
  });
}
