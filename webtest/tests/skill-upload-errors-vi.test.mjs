import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, settle} from '../lib/load-app.mjs';

const cases = [
  ['上传中存在重复路径 scripts/échec.md', 'Duplicate upload path: scripts/échec.md', 'Đường dẫn tải lên bị trùng: scripts/échec.md'],
  ['zip 内含无效路径 "../secret.md"', 'ZIP contains an invalid path: "../secret.md"', 'ZIP chứa đường dẫn không hợp lệ: "../secret.md"'],
  ['zip 内文件 scripts/run.sh 超过 10MB 限制', 'File scripts/run.sh in ZIP exceeds the 10 MB limit.', 'Tệp scripts/run.sh trong ZIP vượt giới hạn 10 MB.'],
  ['解压后总量超过 64MB 限制', 'Total uncompressed size exceeds the 64 MB limit.', 'Tổng dung lượng sau giải nén vượt giới hạn 64 MB.'],
  ['zip 内含非常规文件条目 scripts/link', 'ZIP contains a non-regular entry: scripts/link', 'ZIP chứa mục không phải tệp thông thường: scripts/link'],
  ['bundle.zip 不是有效的 zip 文件', 'bundle.zip is not a valid ZIP file.', 'bundle.zip không phải tệp ZIP hợp lệ.'],
  ['路径 docs/README.md 与文本附加文件冲突', 'Path docs/README.md conflicts with an attached text file.', 'Đường dẫn docs/README.md xung đột với tệp văn bản đính kèm.'],
  ['无效文件路径 "../escape"', 'Invalid file path: "../escape"', 'Đường dẫn tệp không hợp lệ: "../escape"'],
  ['无法读取上传文件 scripts/readme.md', 'Could not read uploaded file: scripts/readme.md', 'Không đọc được tệp tải lên: scripts/readme.md'],
  ['无法读取 zip bundle.zip', 'Could not read ZIP: bundle.zip', 'Không đọc được ZIP: bundle.zip'],
  ['无法解压 scripts/a.txt', 'Could not extract: scripts/a.txt', 'Không giải nén được: scripts/a.txt'],
  ['文件 SKILL.md 超过 10MB 限制', 'File SKILL.md exceeds the 10 MB limit.', 'Tệp SKILL.md vượt giới hạn 10 MB.'],
  ['zip bundle.zip 中没有可用的文件', 'ZIP bundle.zip contains no usable files.', 'ZIP bundle.zip không có tệp sử dụng được.'],
  ['SkillHub 来源技能的文件只读，请使用更新', 'SkillHub skill files are read-only. Use Update.', 'Tệp kỹ năng từ SkillHub chỉ được đọc. Hãy dùng chức năng Cập nhật.'],
];

test('Skill folder/ZIP upload errors localize known platform messages without changing paths or unknown diagnostics', async (t) => {
  for (const lang of ['vi', 'en', 'zh']) {
    const app = await loadApp({lang});
    t.after(app.close);
    const translate = app.evaluate("typeof skillUploadErrorText === 'function' ? skillUploadErrorText : (text => text)");
    for (const [zh, en, vi] of cases) {
      const expected = lang === 'vi' ? vi : lang === 'en' ? en : zh;
      assert.equal(translate(zh), expected, lang + ': ' + zh);
    }
    const custom = 'provider raw: 上传中存在重复路径 docs/user.md';
    assert.equal(translate(custom), custom, lang + ': arbitrary diagnostics unchanged');
  }
});

test('failed ZIP upload shows localized error while HTML in user file path stays text-only', async (t) => {
  const attack = 'scripts/<img src=x onerror=alert(1)>.md';
  for (const [lang, heading] of [
    ['vi', 'Đường dẫn tải lên bị trùng: '],
    ['en', 'Duplicate upload path: '],
    ['zh', '上传中存在重复路径 '],
  ]) {
    const app = await loadApp({lang});
    t.after(app.close);
    app.evaluate("state.data.skills=[{id:'skill-zip',projectId:'project-1',name:'Skill ZIP',fileRefs:[]}];state.assetType='skills';state.selectedAsset='skill-zip';renderAssets();");
    app.router.post('/api/skills/skill-zip/files', {status: 400, body: {error: '上传中存在重复路径 ' + attack}});
    const file = {name: 'bundle.zip', size: 10, arrayBuffer: async () => new Uint8Array([80, 75, 3, 4]).buffer};
    await app.evaluate('uploadSkillFiles').call(null, {files: [file], value: 'selected'});
    await settle(3);
    const toast = app.document.querySelector('#toastContainer');
    assert.ok(toast, lang + ': toast exists');
    assert.ok(toast.textContent.includes(heading + attack), lang + ': localized error + original user path');
    assert.equal(toast.querySelector('img'), null, lang + ': no injected element');
    assert.ok(app.evaluate('state.skillUploadStatus').includes('&lt;img'), lang + ': stored status escapes HTML');
  }
});
