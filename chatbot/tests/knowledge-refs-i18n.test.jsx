import {beforeEach, afterEach, describe, expect, it, vi} from 'vitest';

const originalLF = window.lfT;
const originalShow = HTMLDialogElement.prototype.showModal;
const originalClose = HTMLDialogElement.prototype.close;

beforeEach(async () => {
  localStorage.setItem('loopforge.lang', 'vi');
  document.documentElement.dataset.lang = 'vi';
  delete window.lfT; // Chat iframe does not guarantee the platform's observer.
  HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  HTMLDialogElement.prototype.close = function () { this.open = false; this.onclose?.(); };
  vi.stubGlobal('fetch', vi.fn(async url => {
    if (String(url).startsWith('/api/knowledge/reference-options')) return {ok: true, json: async () => []};
    return {ok: true, json: async () => []};
  }));
  await import('../../web/app/knowledge-refs.js');
});
afterEach(() => {
  document.querySelectorAll('.knowledge-ref-dialog').forEach(node => node.remove());
  if (originalLF === undefined) delete window.lfT; else window.lfT = originalLF;
  HTMLDialogElement.prototype.showModal = originalShow;
  HTMLDialogElement.prototype.close = originalClose;
  vi.unstubAllGlobals();
  delete document.documentElement.dataset.lang;
});

async function open(refs = []) {
  await window.editKnowledgeRefs('private-project', refs, async () => {});
  const dialog = document.querySelector('.knowledge-ref-dialog');
  expect(dialog).toBeTruthy();
  return dialog;
}

describe('knowledge connector dialog in embedded chat iframe', () => {
  it('renders Vietnamese in an iframe with no platform translation observer', async () => {
    const dialog = await open();
    expect(dialog.querySelector('h3').textContent).toBe('Liên kết kho tri thức của tôi');
    expect(dialog.textContent).toContain('Chọn connector kho tri thức cá nhân');
    expect(dialog.textContent).toContain('Bạn chưa có connector kho tri thức cá nhân khả dụng.');
    expect(dialog.textContent).toContain('Vào “Kho tri thức của tôi” để thêm connector');
    expect(dialog.textContent).toContain('Hủy');
    expect(dialog.textContent).toContain('Lưu');
    expect(dialog.textContent).not.toMatch(/[\u3400-\u9fff]/);
  });
  it('localizes dynamic selection, keeps original connector name, ID and source text', async () => {
    fetch.mockImplementation(async url => {
      if (String(url).includes('/sources')) return {ok:true,json:async()=>[{id:'repo-id-42',name:'[Team] 用户手册'}]};
      return {ok:true,json:async()=>[{id:'conn-42',name:'Tên connector 用户手册',typeName:'Notion 知识库',scoped:true}]};
    });
    const dialog = await open([{connectorId:'conn-42',mode:'allowlist',sources:['repo-id-42']}]);
    expect(dialog.textContent).toContain('Tên connector 用户手册');
    expect(dialog.textContent).toContain('conn-42');
    expect(dialog.querySelector('.kr-service-id').textContent).toBe('Kho tri thức Notion · conn-42');
    expect(dialog.textContent).toContain('Phạm vi truy xuất');
    const select = dialog.querySelector('select');
    expect([...select.options].map(x=>x.textContent)).toEqual(['Tất cả nguồn có thể đọc của connector này','Chỉ các kho tri thức con được chọn']);
    expect(dialog.textContent).toContain('Chọn kho tri thức con');
    expect(dialog.textContent).toContain('Đã chọn 1 kho tri thức con');
    expect(dialog.querySelector('.kr-advanced summary').textContent).toBe('Nâng cao: nhập hoặc xem ID nguồn');
    expect(dialog.querySelector('.kr-advanced input').placeholder).toBe('ID nguồn, phân cách bằng dấu phẩy');
    expect(dialog.querySelector('.kr-advanced input').value).toBe('repo-id-42');
  });
  it('renders direct English and Chinese labels when the console translator is not present', async () => {
    document.documentElement.dataset.lang = 'en';
    let dialog = await open();
    expect(dialog.querySelector('h3').textContent).toBe('Link my knowledge base');
    expect(dialog.textContent).toContain('You have no available personal knowledge connectors.');
    expect(dialog.textContent).not.toMatch(/[\u3400-\u9fff]/);
    dialog.close();
    document.documentElement.dataset.lang = 'zh';
    dialog = await open();
    expect(dialog.querySelector('h3').textContent).toBe('关联我的知识库');
  });
  it('protects user-provided connector names and source IDs even when they contain Chinese characters', async () => {
    fetch.mockImplementation(async url => {
      if (String(url).includes('/sources')) return {ok:true,json:async()=>[{id:'内部目录:id',name:'[Team] 用户原稿'}]};
      return {ok:true,json:async()=>[{id:'connector-internal',name:'客户资料 - 用户原稿',scoped:true}]};
    });
    const dialog = await open([{connectorId:'connector-internal',mode:'allowlist',sources:['内部目录:id']}]);
    await vi.waitFor(() => expect(dialog.textContent).toContain('用户原稿'));
    expect(dialog.textContent).toContain('客户资料 - 用户原稿');
    expect(dialog.querySelector('.kr-source-name').textContent).toBe('用户原稿');
    expect(dialog.querySelector('.kr-advanced input').value).toBe('内部目录:id');
  });
  it('localizes no-source and source-loading failure feedback', async () => {
    fetch.mockImplementation(async url => {
      if (String(url).includes('/sources')) return {ok:true,json:async()=>[]};
      return {ok:true,json:async()=>[{id:'conn-1',name:'Known',scoped:true}]};
    });
    const dialog = await open([{connectorId:'conn-1',mode:'allowlist',sources:[]}]);
    await vi.waitFor(() => expect(dialog.textContent).toContain('Connector không trả về danh sách kho tri thức con'));
    expect(dialog.textContent).not.toMatch(/[\u3400-\u9fff]/);
  });
  it('translates response errors without exposing raw Chinese server copy, preserving connector IDs', async () => {
    fetch.mockImplementation(async url => {
      if (String(url).includes('reference-options')) return {ok:true,json:async()=>[{id:'conn-1',name:'Source',scoped:false}]};
      return {ok:false,json:async()=>({error:'conn-1：知识库来源失效或未授权：repo-x'})};
    });
    const dialog = await open();
    dialog.querySelector('input[type="checkbox"]').click();
    const save = dialog.querySelector('button.primary');
    save.click();
    await vi.waitFor(() => expect(dialog.querySelector('.kr-status').textContent).toContain('conn-1'));
    expect(dialog.querySelector('.kr-status').textContent).toContain('Nguồn tri thức đã hết hiệu lực hoặc chưa được cấp quyền: repo-x');
    expect(dialog.querySelector('.kr-status').textContent).not.toMatch(/[\u3400-\u9fff]/);
  });
  it('preserves dictionary-key connector names and source IDs under the real platform translation observer', async () => {
    fetch.mockImplementation(async url => {
      if (String(url).includes('/sources')) return {ok:true,json:async()=>[{id:'规则',name:'规则'},{id:'custom',name:'[规则] ABC'}]};
      return {ok:true,json:async()=>[{id:'技能',name:'规则',scoped:true}]};
    });
    const dialog = await open([{connectorId:'技能',mode:'allowlist',sources:['规则']}]);
    await vi.waitFor(() => expect(dialog.querySelector('.kr-source-name')?.textContent).toBe('规则'));

    const fs = await import('node:fs');
    const path = await import('node:path');
    window.eval(fs.readFileSync(path.resolve(process.cwd(), '../web/i18n-vi.js'), 'utf8'));
    window.eval(fs.readFileSync(path.resolve(process.cwd(), '../web/i18n.js'), 'utf8'));
    await vi.waitFor(() => expect(typeof window.lfTranslate).toBe('function'));
    await new Promise(resolve => setTimeout(resolve, 10));

    expect(dialog.querySelector('.kr-service-title').textContent).toBe('规则');
    expect(dialog.querySelector('.kr-service-id').textContent).toBe('技能');
    expect(dialog.querySelector('.kr-source-name').textContent).toBe('规则');
    expect(dialog.querySelector('.kr-source-meta').textContent).toBe('规则');
    expect(dialog.querySelectorAll('.kr-source-meta')[1].textContent).toBe('Không gian: 规则');
    expect(dialog.querySelector('.kr-advanced input').value).toBe('规则');
    expect(dialog.querySelector('.kr-advanced input').getAttribute('aria-label')).toContain('规则');
  });
});
