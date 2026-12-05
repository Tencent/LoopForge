#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (Chuyên gia lập trình.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm theo bất kỳ bảo đảm nào; xem toàn bộ điều khoản tại tệp LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""**Module tiêu chí dùng chung** cho hai sổ ghi nhận lỗi và thành công (một triển khai duy nhất; hooks và scripts dùng chung, cấm sao chép bản thứ hai ở phía tiêu thụ).

Nguồn hợp nhất (trước đây có ba bản triển khai phân tán phía skill, nhóm ERR-226 — hai bản triển khai cho cùng một tiêu chí chắc chắn sẽ lệch nhau khi phát triển):
  - `resolve_index_path`/`parse_row`/`load_triggers`/`tokenize` của `errors_recall_guard.py`
  - Bản sao đồng cấu của `errors_dup_guard.py`
  - Các tiêu chí của lớp cơ học hiện có (hợp nhất mã số/từ kích hoạt/ngày tháng/miền giá trị/xác thực tham chiếu) — module này triển khai theo **quy ước riêng của skill**:
    thư mục gốc bộ nhớ `.ai-memory/` (có thể ghi đè qua `AI_MEMORY_DIR`), tên chỉ mục
    `error_index.md`/`success_index.md` (hỗ trợ nhận diện tên chỉ mục số nhiều `errors_index.md`
    để kết nối với hệ thống bộ nhớ hiện có).

API công khai (nhóm theo bên tiêu thụ):
  Đường dẫn và mã số:
    memory_root() / err_index_path() / success_index_path()
    ids_files(book) / ids_index(book) / ids_used(book) / ids_next(book)
  Phân tích chỉ mục:
    parse_row(line) / load_triggers(index_path)
  Tiêu chí từ kích hoạt:
    tokenize(keyword) -> (strong, boundary) / code_tokens(keyword) -> [str]
  Trường ngày tháng:
    date_parse(text, name) / date_field_ok(text, name) / date_canonical(text, name)
  Xác thực số dòng tham chiếu:
    check_refs(text, root) -> (hard, unver)
  Phân loại nguyên nhân gốc / miền giá trị loại của sổ thành công:
    load_categories() / load_success_types() / strip_paren(v) / FALLBACK_CAT
  Phân biệt đường dẫn phía ghi:
    ledger_target(path) -> 'err'|'suc'|'err_index'|'suc_index'|None
  IO payload của hook (stdin đơn nguồn; hooks và scripts dùng chung):
    read_stdin_payload() -> (payload, err) / tool_input_of(payload) -> dict
    emit_context(lines, event='PostToolUse') -> None
    fix_stdio() -> None (stdout/stderr cố định UTF-8; đã tự động gọi bên trong emit_context)

Kỷ luật thiết kế:
  - Phân tích thất bại/thiếu giá trị miền ⇒ trả về tập rỗng hoặc None, để bên gọi **cảnh báo tường minh và hạ cấp**, cấm bỏ qua im lặng;
  - Module này không ghi đĩa (việc ghi sổ nằm ở `bump` của `errors_recall_guard.py`, cấm chuyển vào đây);
  - Chỉ phụ thuộc vào thư viện chuẩn.
"""
import io
import json
import os
import re
import sys

# ---------------------------------------------------------------- Đường dẫn và mã số

_BOOKS = {
    'err': {'prefix': 'ERR', 'dir': 'errors',
            'indexes': ('error_index.md', 'errors_index.md')},
    'suc': {'prefix': 'SUC', 'dir': 'success',
            'indexes': ('success_index.md',)},
}
_ID_RE = {'err': re.compile(r'^ERR-(\d+)\.md$', re.I),
          'suc': re.compile(r'^SUC-(\d+)\.md$', re.I)}
_ROW_ID_RE = {'err': re.compile(r'^(?:\d{4}/\d{2}/)?ERR-\d+\b'),
              'suc': re.compile(r'^(?:\d{4}/\d{2}/)?SUC-\d+\b')}
# Dạng đầu dòng của template chính 3 cột (trình sinh ghi tiền tố `năm/tháng/` một cách tất định) — dùng để phân biệt với template cũ
_MAIN_ID_RE = re.compile(r'^\d{4}/\d{2}/(?:ERR|SUC)-\d+\b')


def memory_root():
    """Thư mục gốc bộ nhớ; trả về None nếu không xác định được (bên gọi im lặng hoặc cảnh báo, cấm suy đoán).

    Thứ tự phân giải (nhất quán với cơ chế bảo vệ truy hồi hiện có của kỹ năng): `AI_MEMORY_DIR` → `PROJECT_ROOT/.ai-memory`
    → duyệt ngược từng cấp từ cwd → duyệt ngược từng cấp từ thư mục chứa tệp này (tìm `.ai-memory/` có chứa `error_index.md`).
    """
    env = os.environ.get('AI_MEMORY_DIR', '')
    if env:
        return os.path.abspath(env)
    roots = []
    proj = os.environ.get('PROJECT_ROOT', '')
    if proj:
        roots.append(os.path.abspath(proj))
    starts = [os.getcwd(), os.path.dirname(os.path.abspath(__file__))]
    for start in starts:
        d = os.path.abspath(start)
        while True:
            roots.append(d)
            nd = os.path.dirname(d)
            if nd == d:
                break
            d = nd
    seen = set()
    for r in roots:
        if r in seen:
            continue
        seen.add(r)
        # Tiêu chí dò tìm đồng bộ với `_index_path`: toàn bộ tên chỉ mục ứng viên × hai vị trí (thư mục gốc, thư mục sổ),
        # cấm chỉ nhận một tên duy nhất (từng gây suy giảm toàn chuỗi trong bố cục số nhiều `errors_index.md`)
        for book in _BOOKS.values():
            for n in book['indexes']:
                for base in (os.path.join(r, '.ai-memory'),
                             os.path.join(r, '.ai-memory', book['dir'])):
                    if os.path.isfile(os.path.join(base, n)):
                        return os.path.join(r, '.ai-memory')
    return None


def _index_path(book):
    """Đường dẫn chỉ mục sổ: tìm tệp tồn tại đầu tiên theo danh sách tên chỉ mục ứng viên trong thư mục gốc bộ nhớ/thư mục sổ; nếu đều không tồn tại thì trả về đường dẫn tên mặc định
    (dùng cho trình sinh ghi dữ liệu và nhánh từ chối của bộ bảo vệ — tên mặc định = quy ước kỹ năng `error_index.md`)."""
    cfg = _BOOKS[book]
    root = memory_root()
    if not root:
        return None
    cands = [os.path.join(root, n) for n in cfg['indexes']]
    cands += [os.path.join(root, cfg['dir'], n) for n in cfg['indexes']]
    for c in cands:
        if os.path.isfile(c):
            return c
    return cands[0]


def err_index_path():
    return _index_path('err')


def success_index_path():
    return _index_path('suc')


def _book_dir(book):
    root = memory_root()
    return os.path.join(root, _BOOKS[book]['dir']) if root else None


def ids_files(book):
    'Tập hợp mã mục đơn trên đĩa (theo tên tệp, không đọc nội dung).'
    d = _book_dir(book)
    out = set()
    if d and os.path.isdir(d):
        for _dp, _dn, fn in os.walk(d):
            for f in fn:
                m = _ID_RE[book].match(f)
                if m:
                    out.add(int(m.group(1)))
    return out


def ids_index(book, index_path=None):
    """Tập hợp mã mục ở các dòng chỉ mục (đầu dòng `[năm/tháng/]<tiền tố>-<mã số>`).

    Neo đầu dòng cho phép ký tự `|` đứng trước (dạng ô bảng của dòng chỉ mục cũ): bản cài đặt cũ chỉ nhận đầu dòng,
    khiến mã số trong bảng cũ bị bỏ sót khỏi phép hợp ⇒ cấp trùng mã. Dùng chung một lõi trích xuất dòng (bỏ `|`)
    với `index_rows`/`parse_row`.
    """
    idx = index_path or _index_path(book)
    if not idx or not os.path.isfile(idx):
        return set()
    try:
        with io.open(idx, encoding='utf-8', errors='ignore') as fh:
            text = fh.read()
    except OSError:
        return set()
    out = set()
    for line in text.splitlines():
        s = line.strip().lstrip('|').strip()
        m = re.match(r'(?:\d{4}/\d{2}/)?%s-(\d+)\b' % _BOOKS[book]['prefix'], s)
        if m:
            out.add(int(m.group(1)))
    return out


def ids_used(book, index_path=None):
    'Tiêu chí duy nhất xác định đã chiếm chỗ = chỉ mục ∪ đĩa (nhất quán với cấp phát mã; bài học từ nhóm ERR-226).'
    return ids_index(book, index_path) | ids_files(book)


_MD_INDEX_CACHE = {}


def ledger_md_index(book_dir):
    """book_dir 下全部单条的 {文件名: 路径}（懒建缓存）。

    升格/归档扫描需要「编号 → 单条路径」：索引行前缀是 `年/月/`，
    但单条可能落在扁平布局（`errors/ERR-XXX.md`，error-ledger §0 称受支持）
    或与索引前缀不一致的层级——按前缀拼接会恒不命中并**静默跳过**条目。
    """
    idx = _MD_INDEX_CACHE.get(book_dir)
    if idx is None:
        idx = {}
        if os.path.isdir(book_dir):
            for dp, _dn, fn in os.walk(book_dir):
                for f in fn:
                    if f.endswith('.md'):
                        idx.setdefault(f, os.path.join(dp, f))
        _MD_INDEX_CACHE[book_dir] = idx
    return idx


def ledger_md_path(book_dir, eid):
    'Phân giải đường dẫn mục đơn: tra bảng cache chỉ mục, nếu không trúng thì trả về đường dẫn ghép chuẩn (bên gọi dùng isfile để kiểm tra tồn tại).'
    return ledger_md_index(book_dir).get(eid + '.md') or os.path.join(
        book_dir, eid + '.md')


def ids_next(book, index_path=None):
    u = ids_used(book, index_path)
    return (max(u) + 1) if u else 1


# ---------------------------------------------------------------- Phân tích chỉ mục

SEP_RE = re.compile(r"[/，、,；;・]")

# Bộ đếm số dòng dữ liệu bị bỏ qua trong lần gọi `index_rows` gần nhất (dòng trống từ khóa sẽ vô hình với bên tiêu thụ, cấm bỏ qua âm thầm)
_SKIP_STATS = {'empty_keyword': 0}


def index_skip_stats():
    'Thống kê số dòng bị bỏ qua trong lần gọi index_rows gần nhất; bên tiêu thụ phải cảnh báo tường minh khi phát hiện >0.'
    return dict(_SKIP_STATS)


def _looks_like_keyword(s):
    return bool(SEP_RE.search(s)) or len(s) > 16


def parse_row(line):
    """Phân tích một dòng chỉ mục → (entry_id, keyword, desc); trả về None nếu không phải dòng dữ liệu.

    Tương thích thứ tự cột (đồng bộ với mã hooks thực tế của kỹ năng này và chỉ mục hiện có):
    - Mẫu chính 3 phần `năm/tháng/ERR-XXX | từ khóa kích hoạt | tiêu đề` (nếu mô tả chứa `|` thì ghép lại, cấm cắt cột);
    - Mẫu cũ ≥6 cột `ERR-ID | mô tả | phân loại nguyên nhân gốc | từ khóa kích hoạt | ngày | RC` (cố định cột từ bên phải để lấy từ khóa kích hoạt);
    - Cách viết cũ 4~5 phần (phần thứ hai là mô tả) dịch toàn bộ sang phải một cột.
    """
    cells = [c.strip() for c in line.strip().strip('|').split('|')]
    if len(cells) < 2 or not cells[0]:
        return None
    # Mẫu chính 3 cột (đầu dòng `năm/tháng/<tiền tố>-<mã số>`, trình sinh ghi tất định) ⇒ ô thứ 2 chính là từ khóa kích hoạt,
    # phần còn lại ghép nguyên thành mô tả (giá trị mô tả có thể chứa `|`, không được cắt cột).
    if _MAIN_ID_RE.match(cells[0]):
        return cells[0], cells[1], "|".join(cells[2:]).strip()
    if len(cells) >= 6:
        return cells[0], cells[-3], "|".join(cells[1:-4]).strip()
    err_id, second = cells[0], cells[1]
    third = "|".join(cells[2:]) if len(cells) > 2 else ""
    if third and "|" in third:
        rest = cells[2:]
        keyword = rest[1] if len(rest) > 1 else ""
        if keyword and _looks_like_keyword(keyword):
            return err_id, keyword, second
    if len(cells) >= 4:
        # Cố định cột cho mẫu cũ 4~5 cột: `ID | mô tả | (phân loại) | từ khóa kích hoạt (| ngày)` — lấy từ khóa kích hoạt ở ô thứ 4.
        # Cấm fallback đoán cột kiểu looks-like: thực nghiệm cho thấy dòng 4 cột cũ sẽ nhận nhầm "mô tả" làm từ khóa kích hoạt và bỏ sót từ khóa thật.
        return err_id, cells[3], second
    return err_id, second, third


def index_rows(index_path, prefix=None):
    """Phân tích vùng hoạt động của chỉ mục sổ → [{id, prefix, keyword, desc, date}]; dừng khi gặp "## 归档区".

    Dùng chung một lõi phân tích với `load_triggers` (`parse_row`), cấm viết thêm bản thứ hai (nhóm ERR-226:
    hai bản cài đặt cho cùng một định dạng ⇒ lệch tiêu chí). `prefix` nhận `'ERR'`/`'SUC'`/None (None = nhận cả hai sổ,
    giữ nguyên hành vi hiện có của `load_triggers`); `date` lấy ô đầu tiên trong dòng có dạng `YYYY-MM-DD`
    (dùng cho cửa sổ thăng cấp/tiêu chí lưu trữ ở tầng quản trị; không có thì là chuỗi rỗng).

    Dòng dữ liệu có từ khóa rỗng **cấm bỏ qua âm thầm**: cộng vào `index_skip_stats()`, để bên tiêu thụ cảnh báo tường minh
    (các dòng này đều vô hình với truy hồi/kiểm tra trùng lặp/thăng cấp/metrics, bỏ qua âm thầm sẽ gây xanh giả).
    """
    if not index_path or not os.path.isfile(index_path):
        _SKIP_STATS['empty_keyword'] = 0
        return []
    id_res = []
    if prefix is None or prefix.upper() == 'ERR':
        id_res.append(_ROW_ID_RE['err'])
    if prefix is None or prefix.upper() == 'SUC':
        id_res.append(_ROW_ID_RE['suc'])
    out = []
    _SKIP_STATS['empty_keyword'] = 0
    try:
        with open(index_path, encoding='utf-8', errors='ignore') as f:
            for line in f:
                s = line.strip()
                if not s:
                    continue
                if s.startswith('##'):
                    if '归档' in s:
                        break
                    continue
                if s.startswith('#') or s.startswith('>'):
                    continue
                if s.startswith('|') and ('ERR-ID' in s or 'SUC-XXX' in s
                                          or set(s) <= set('|-: ')):
                    continue
                row = parse_row(s.lstrip('|'))
                if not row or not row[1]:
                    if row:  # Phân tích thành công nhưng từ khóa rỗng = dòng dữ liệu, phải đếm và cảnh báo
                        _SKIP_STATS['empty_keyword'] += 1
                    continue
                if not any(r.match(row[0]) for r in id_res):
                    continue
                m = re.match(r'^(\d{4}/\d{2}/)?', row[0])
                date = ''
                for c in row[0].split('|') + s.strip('|').split('|'):
                    dm = re.match(r'^\s*(\d{4}-\d{2}-\d{2})', c)
                    if dm:
                        date = dm.group(1)
                        break
                out.append({'id': row[0], 'eid': row[0][len(m.group(1) or ''):],
                            'prefix': m.group(1) or '',
                            'keyword': row[1], 'desc': row[2], 'date': date})
    except OSError:
        return []
    return out


def load_triggers(index_path):
    """Phân tích chỉ mục sổ → [(entry_id, keyword, desc)]; dừng khi gặp "## 归档区" (các mục đã lưu trữ không tham gia truy hồi).

    Hợp đồng = danh sách tuple (các bên tiêu thụ hiện có giải nén theo tuple, cấm đổi kiểu trả về); phân tích dòng đầy đủ thông tin đi qua `index_rows`.
    """
    return [(r['id'], r['keyword'], r['desc'])
            for r in index_rows(index_path) if r['keyword']]


# ---------------------------------------------------------------- Tiêu chí từ khóa kích hoạt

WORD_ASCII_RE = re.compile(r"^[0-9a-z_]+$")
MIN_ASCII_BOUNDARY_LEN = 4  # Từ thuần 4~5 chữ cái khớp theo ranh giới từ (form/table/special…)

# Từ dừng: các từ xuất hiện tần suất cao trong nội dung ghi chung, không tương ứng với ngữ nghĩa của mục (nguồn gây báo nhầm chính qua thực nghiệm).
# Tiêu chí = "xuất hiện đơn lẻ không cấu thành ngữ cảnh kích hoạt của mục đó"; cấm đưa các từ mã nguồn đặc thù của mục vào danh sách.
STOPWORDS = frozenset((
    "class", "data", "html", "null", "eval", "exec", "popen", "crlf",
    "grep", "glob", "emit", "python", "encoding",
    "create", "select", "insert", "update", "delete", "table", "where",
    "index", "value", "string", "array", "object", "return",
    "true", "false", "function", "public", "private", "static", "echo", "print",
    "error", "warning", "allowed", "unexpected", "cannot", "identifier",
    "触发词", "边界", "新增", "tokenize", "markdown",
    "path", "code", "exit",
))
WRAP_CHARS = "`*「」『』《》\"'"
CODE_SEG_RE = re.compile(r"[A-Za-z_][A-Za-z0-9_.$\-]{4,}")
_WRAP_PAIR_RE = re.compile(r"([`*「」『』《》\"'])([^`*「」『』《》\"']*)\1")
_WRAP_PLAIN_RE = re.compile(r"[A-Za-z0-9_.$>\- ]+")
_WRAP_PLAIN_NOSP_RE = re.compile(r"[A-Za-z0-9_.$>\-]+")


def is_codeish(seg):
    'Tiêu chí trích xuất phân đoạn từ câu dài: phải thỏa một trong các điều kiện có ký tự tín hiệu mã (_ . $ chữ số) / chữ hoa / độ dài >= 10.'
    core = seg.strip("_.-$")
    if len(core) < 6 or not core.isascii():
        return None
    if re.search(r"[_.$\d]", core):
        return core
    if any(ch.isupper() for ch in core):
        return core
    return core if len(core) >= 10 else None


def tokenize(keyword):
    """Trả về (strong, boundary): strong khớp theo chuỗi con, boundary khớp theo ranh giới từ.

    - Chỉ tách từ theo dấu phân tách, **không tách theo khoảng trắng** (cụm nhiều từ phải giữ nguyên khối, tránh báo nhầm chuỗi con);
    - ASCII ≥6 khớp chuỗi con; chuỗi thuần chữ-số 4~5 ký tự khớp theo ranh giới từ (cứu lại các từ tần suất cao như form/table);
    - Nguồn ứng viên: ứng viên nguyên khối (bỏ ký tự bọc WRAP_CHARS) / đi thẳng khi bọc theo cặp / phân đoạn mã trích từ câu dài
      (siết tiêu chí để chặn từ tiếng Anh thông dụng); tất cả đều lọc qua STOPWORDS;
    - Tiếng Trung ≥2 chữ được giữ lại (tỷ lệ báo nhầm chuỗi con cực thấp).
    """
    strong, boundary = [], []
    for t in SEP_RE.split(keyword or ''):
        t = t.strip()
        if not t:
            continue
        cands = []
        u = t.strip(WRAP_CHARS)
        if u and ' ' not in u:
            cands.append(u)
        elif u and ' ' in u and len(u) >= 6 and _WRAP_PLAIN_RE.fullmatch(u):
            cands.append(u)
            cands.extend(u.split())
        for m in _WRAP_PAIR_RE.finditer(t):
            inner = m.group(2).strip()
            if not inner or _WRAP_PAIR_RE.search(inner):
                continue
            if not inner.isascii():
                continue
            if ' ' in inner:
                if _WRAP_PLAIN_RE.fullmatch(inner):
                    cands.append(inner)
                    cands.extend(inner.split())
                continue
            plain = inner.strip("()[]{}:;,.!?，。；：、")
            if plain and _WRAP_PLAIN_NOSP_RE.fullmatch(plain):
                cands.append(plain)
        if ' ' in t:
            for seg in CODE_SEG_RE.findall(t):
                c = is_codeish(seg)
                if c:
                    cands.append(c)
        for c in cands:
            low = c.lower()
            if low in STOPWORDS:
                continue
            if c.isascii():
                if len(c) >= 6:
                    strong.append(low)
                elif len(c) >= MIN_ASCII_BOUNDARY_LEN and WORD_ASCII_RE.match(low):
                    boundary.append(low)
            else:
                # Ký tự không thuộc ASCII cũng lấy dạng chữ thường: hay (nội dung ghi) được chuyển toàn bộ sang chữ thường, token hỗn hợp
                # (như "内联JS字符串拼接") nếu giữ nguyên chữ hoa/thường gốc sẽ không bao giờ khớp được.
                if len(c) >= 2:
                    strong.append(low)
    return list(dict.fromkeys(strong)), list(dict.fromkeys(boundary))


def code_tokens(keyword):
    """**Các chuỗi mã ASCII khớp tự động được** chứa trong từ kích hoạt (tiêu chí khả dụng, cùng nguồn với đối khớp truy hồi).

    Các dạng thức (thiếu một sẽ nhận diện sai): một dòng `a/b/c`, phân tách bằng xuống dòng sau khi phân tích YAML dạng khối, phân tách bằng dấu câu full-width.
    """
    out = []
    for t in SEP_RE.split((keyword or '').replace('\r', '').replace('\n', '/')):
        t = t.strip()
        if not t:
            continue
        cands = []
        u = t.strip(WRAP_CHARS)
        if u and ' ' not in u:
            cands.append(u)
        if ' ' in t:
            for seg in CODE_SEG_RE.findall(t):
                c = is_codeish(seg)
                if c:
                    cands.append(c)
        for c in cands:
            if c.isascii() and c.lower() not in STOPWORDS and is_codeish(c):
                out.append(c.lower())
    return list(dict.fromkeys(out))


# ---------------------------------------------------------------- Trường ngày tháng

_DATE = r'\d{4}-\d{2}-\d{2}'
_FORMS = {'首见': ('首见', 'First-Seen'), '末核': ('末核', 'Last-Seen')}
_ALIAS = {'First-Seen': '首见', 'Last-Seen': '末核'}
_PRE = r'(?m)^[ \t>*\-]{0,4}\**[ \t]*'
_PAREN = r'(?:[（(][^）)\n]{0,60}?[）)])?'
_PLACEHOLDER = re.compile(r'占位')
_DATE_ANY = re.compile(_DATE)


def _date_names(name):
    key = _ALIAS.get(name, name)
    return '|'.join(re.escape(x) for x in _FORMS.get(key, (key,)))


def _date_line_of(text, pos):
    start = text.rfind('\n', 0, pos) + 1
    end = text.find('\n', pos)
    return text[start:end if end != -1 else len(text)]


def _date_pack(date, raw, form):
    return {'date': date or '', 'raw': raw.strip()[:120], 'form': form,
            'placeholder': bool(date) and bool(_PLACEHOLDER.search(raw))}


def date_parse(text, name):
    """Phân tích trường "gặp lần đầu / kiểm tra lần cuối"; thứ tự xác định dạng: nội dòng có dấu hai chấm → ghi chú ngoặc chứa ngày → dạng tiêu đề → dự phòng lồng bên trong.

    Dạng chuẩn (duy nhất được phép khi tạo mới) = dạng nội dòng và không phải placeholder (kiểm tra bằng `date_canonical`).
    """
    pat_inline = re.compile(_PRE + r'(?:' + _date_names(name) + r')' + _PAREN
                            + r'[ \t]*[:：][ \t]*\**[ \t]*(' + _DATE + r')')
    m = pat_inline.search(text)
    if m:
        return _date_pack(m.group(1), _date_line_of(text, m.start()), 'inline')
    pat_paren = re.compile(_PRE + r'(?:' + _date_names(name) + r')[ \t]*[（(][ \t]*(' + _DATE + r')')
    m = pat_paren.search(text)
    if m:
        return _date_pack(m.group(1), _date_line_of(text, m.start()), 'paren')
    pat_head = re.compile(r'(?m)^#{1,4}[ \t]*(?:' + _date_names(name) + r')[ \t]*' + _PAREN + r'[ \t]*$')
    h = pat_head.search(text)
    if h:
        for line in text[h.end():].splitlines():
            s = line.strip()
            if not s:
                continue
            d = _DATE_ANY.search(s)
            return _date_pack(d.group(0) if d else '', s, 'head')
        return _date_pack('', '', 'head')
    m = re.compile(r'(?:' + _date_names(name) + r')[ \t]+(' + _DATE + r')').search(text)
    if m:
        return _date_pack(m.group(1), _date_line_of(text, m.start()), 'embedded')
    return _date_pack('', '', '')


def date_field_ok(text, name):
    return bool(date_parse(text, name)['date'])


def date_canonical(text, name):
    d = date_parse(text, name)
    return d['form'] == 'inline' and bool(d['date']) and not d['placeholder']


# ---------------------------------------------------------------- Xác thực số dòng tham chiếu

_URL_RE = re.compile(r'[A-Za-z][A-Za-z0-9+.\-]*://\S+')
_REF_RE = re.compile(
    r'([^\s，。；、（）()\[\]"\'`]{2,150}?\.[A-Za-z0-9_]{1,10})\s*[:：]\s*(\d{1,7})(?!\d)')
# Tiêu chí thư mục tài nguyên tạm (có thể bị xóa sạch, cấm dùng làm căn cứ dài hạn; chỉ nhận tên chung tmp/)
_TEMP_DIRS = ('tmp/',)


def _strip_dotslash(p):
    while p.startswith('./'):
        p = p[2:]
    return p


def check_refs(text, root):
    """Trả về (hard, unver): hard = số dòng vượt giới hạn / tham chiếu tài nguyên tạm (kết luận không hợp lệ);
    unver = ngoài workspace hoặc đã bị xóa (chỉ thống kê — "chưa xác minh được" ≠ "xác minh thất bại").

    Quy ước: tên tệp trần (không chứa dấu phân cách thư mục) không thuộc phạm vi xét; loại bỏ URL trước.
    """
    hard, unver = [], []
    scanned = _URL_RE.sub(' ', text)
    for m in _REF_RE.finditer(scanned):
        raw, ln = m.group(1), int(m.group(2))
        if '/' not in raw and '\\' not in raw:
            continue
        p = raw.replace('\\', '/')
        if _strip_dotslash(p).startswith(_TEMP_DIRS):
            hard.append('%s:%d (临时资产引用，临时脚本区可被清空)' % (raw, ln))
            continue
        ap = p if os.path.isabs(p) else os.path.join(root, p)
        if not os.path.isfile(ap):
            unver.append('%s:%d (工作区外或已删除，无法验证)' % (raw, ln))
            continue
        try:
            with open(ap, encoding='utf-8', errors='ignore') as fh:
                total = sum(1 for _ in fh)
        except Exception:
            unver.append('%s:%d (读取失败，无法验证)' % (raw, ln))
            continue
        if ln > total:
            hard.append('%s:%d (行号越界，该文件共 %d 行)' % (raw, ln, total))
    return hard, unver


# ---------------------------------------------------------------- Miền giá trị (phân loại nguyên nhân gốc / loại sổ chính)

# Tên lớp dự phòng (cùng nguồn với dòng cuối "Khác" trong bảng phân loại nguyên nhân gốc error-ledger.md §2.6).
# Lý do khai báo trong mã thay vì bảng: phân tích bảng chỉ lấy **cột đầu làm tập giá trị**, không thể biểu thị "dòng nào là dự phòng"
# hay các đánh dấu thuộc tính tương tự. Do đó đây là **điểm ghép nối thủ công duy nhất**: sửa tên lớp dòng đó trong bảng phải sửa đồng bộ hằng này,
# nếu không quy tắc chặn "chọn lớp dự phòng phải ghi chú trong ngoặc" và thống kê tỷ lệ sẽ áp lên tên ngoài miền giá trị (vô hiệu âm thầm).
FALLBACK_CAT = "其他"


def strip_paren(v):
    'Tách bỏ phần định ngữ trong ngoặc: `业务逻辑（无长度保护）` → `业务逻辑` (tương thích cả ngoặc tiếng Trung và tiếng Anh).'
    return re.split(r'\s*[（(]', (v or '').strip(), 1)[0].strip()


def _domain_paths():
    """Đường dẫn bảng miền giá trị (theo độ ưu tiên, **một nguồn duy nhất, cấm hai bản**):

    1. Biến môi trường `ERR_CATEGORY_RULES` (ghi đè bằng bảng miền giá trị riêng của dự án, để bên tích hợp dùng bảng quy tắc riêng);
    2. `references/error-ledger.md` của kỹ năng này (nguồn chân lý; chỉ truy cập được trong cây kỹ năng).

    Sau khi triển khai hook theo dự án, references nằm ngoài phạm vi truy cập ⇒ trả về rỗng ⇒ bên gọi **cảnh báo hạ cấp tường minh**
    (cấm cho qua âm thầm); dự án cần kiểm tra đầy đủ miền giá trị dùng `ERR_CATEGORY_RULES` trỏ tới bảng của mình.
    Cấm đặt thêm bản triển khai trong thư mục hook — hai nguồn chân lý tất yếu bị lệch pha (nhóm ERR-226).
    """
    out = []
    env = os.environ.get('ERR_CATEGORY_RULES', '')
    if env:
        out.append(env)
    here = os.path.dirname(os.path.abspath(__file__))
    out.append(os.path.join(os.path.dirname(here), 'references', 'error-ledger.md'))
    return out


def _table_first_column(path, section, head_prefix):
    """Lấy tập hợp cột đầu tiên từ bảng markdown trong mục `<section>` có tiêu đề bảng bắt đầu bằng `head_prefix`.

    Dung sai khớp tên mục: cả H2/H3 đều được, có thể kèm tiền tố số thứ tự (`### 2.6 根因分类（值域纪律）` cũng khớp);
    bỏ qua dòng trích dẫn khối (`>`) và dòng trống trong mục, không coi là kết thúc bảng.
    """
    if not path or not os.path.isfile(path):
        return set()
    sec_re = re.compile(r'^#{2,3}\s*(?:\d+(?:\.\d+)*[\.、]?\s*)?' + re.escape(section))
    try:
        with io.open(path, encoding='utf-8') as fh:
            rows = fh.read().splitlines()
    except OSError:
        return set()
    vals, in_sec, seen_head = [], False, False
    for line in rows:
        if sec_re.match(line):
            in_sec = True
            continue
        if in_sec and line.startswith('#'):
            break
        if not in_sec:
            continue
        s = line.strip()
        if not s or s.startswith('>'):
            continue
        if not (s.startswith('|') and s.endswith('|')):
            # Bỏ qua đoạn dẫn trước tiêu đề bảng (bullet/văn bản) — trong tài liệu gốc, bảng thường có bullet giải thích đứng trước;
            # Dòng không phải bảng sau tiêu đề bảng = bảng đã kết thúc, dừng.
            if seen_head:
                break
            continue
        cells = [c.strip().strip('`') for c in s.strip('|').split('|')]
        if not seen_head:
            if cells and cells[0].startswith(head_prefix):
                seen_head = True
            continue
        if cells and all(set(c) <= set('-: ') for c in cells):
            continue
        if cells and cells[0] and not cells[0].startswith('**'):
            vals.append(cells[0])
    return set(vals)


def _resolve_domain(section, head_prefix):
    'Lấy miền giá trị khác rỗng đầu tiên theo danh sách đường dẫn ứng viên (ưu tiên ghi đè qua env; phân giải một nguồn, cấm hai bản).'
    for p in _domain_paths():
        v = _table_first_column(p, section, head_prefix)
        if v:
            return v
    return set()


def load_categories():
    'Miền giá trị phân loại nguyên nhân gốc (nguồn chân lý = cột đầu bảng phân loại nguyên nhân gốc trong error-ledger.md §2.6).'
    return _resolve_domain('根因分类', '类别')


def load_success_types():
    'Ba giá trị loại sổ chính (nguồn chân lý = cột đầu bảng xác định loại trong error-ledger.md §3.2).'
    return _resolve_domain('准入与类型判定', '类型')


# ---------------------------------------------------------------- Xác định đường dẫn phía ghi

_ERR_FILE_RE = re.compile(r'[\\/]ERR-\d+\.md$', re.I)
_SUC_FILE_RE = re.compile(r'[\\/]SUC-\d+\.md$', re.I)
_ERR_IDX_RE = re.compile(r'(?:^|[\\/])(?:error|errors)_index\.md$', re.I)
_SUC_IDX_RE = re.compile(r'(?:^|[\\/])success_index\.md$', re.I)


def ledger_target(path):
    'Xác định đích ghi thuộc loại nào của sổ thuận/nghịch: mục đơn err/suc, chỉ mục err_index/suc_index, hoặc None.'
    low = (path or '').replace('\\', '/')
    if _ERR_IDX_RE.search(low):
        return 'err_index'
    if _SUC_IDX_RE.search(low):
        return 'suc_index'
    if _ERR_FILE_RE.search(low):
        return 'err'
    if _SUC_FILE_RE.search(low):
        return 'suc'
    return None


# ---------------------------------------------------------------- Phân tích trường (nội dung mục đơn / front-matter)

_BOM = '﻿'
FM_KEY_RE = re.compile(r'^([A-Za-z_][A-Za-z0-9_]*):\s*(.*)$')
FM_BLOCK_RE = re.compile(r'^---\s*\n(.*?)\n---\s*\n', re.S)
PAREN = r'\s*(?:[（(][^）)]*[）)]?)?'


def fm_block(text):
    """Phân tích front-matter → dict; **hỗ trợ block scalar `key: |-`** (giá trị nhiều dòng).

    Không có front-matter trả về None. Nếu bỏ sót block scalar sẽ đọc nhầm `keywords` thành chuỗi nguyên văn `|-`
    ⇒ mất toàn bộ đoạn 2 của chỉ mục mà trình kiểm tra vẫn báo PASS (xanh giả).
    """
    m = FM_BLOCK_RE.match((text or '').lstrip(_BOM).lstrip())
    if not m:
        return None
    out, cur, block = {}, None, False
    for line in m.group(1).splitlines():
        kv = FM_KEY_RE.match(line)
        if kv:
            cur = kv.group(1)
            val = kv.group(2).strip()
            block = val in ('|', '|-', '>', '>-')
            out[cur] = '' if block else val
        elif block and cur and line.startswith((' ', '\t')):
            out[cur] = (out[cur] + ' ' + line.strip()).strip()
        elif block and cur and not line.strip():
            continue
        else:
            block = False
    return out


def inline_match(text, name):
    'Trường dạng nội dòng trong phần thân (đầu dòng hoặc ngay sau `|`; tiền tố có thể là `>`/`-`/`*`/không có; tên trường có thể kèm chú thích trong ngoặc).'
    pat = r'(?:^|\|)\s*(?:[>\-*]\s*)?' + re.escape(name) + PAREN + r'[:：](.*)$'
    return re.search(pat, text, re.M)


def head_match(text, name):
    return re.search(r'^#{1,4}\s*' + re.escape(name) + PAREN + r'\s*$', text, re.M)


def present(text, name):
    return bool(inline_match(text, name) or head_match(text, name))


def value(text, name):
    m = inline_match(text, name)
    if m:
        return m.group(1).strip()
    h = head_match(text, name)
    if h:
        for line in text[h.end():].splitlines():
            s = line.strip()
            if s:
                return s
    return ''


def fm_value(text, key):
    """Lấy giá trị khóa front-matter (dạng đơn trị; block scalar lấy giá trị đã ghép).

    Thống nhất nguồn phán định: khi các khóa như `type` được lưu ở cả front-matter và phần thân (ghi kép),
    luôn lấy front-matter làm chuẩn, phần thân chỉ làm phương án dự phòng khi thiếu front-matter,
    tránh trường hợp "sửa một nơi không đồng bộ" khiến bộ bảo vệ và trình kiểm tra cho kết luận trái ngược.
    """
    fm = fm_block(text)
    if fm is None:
        return ''
    return (fm.get(key) or '').strip()


def int_value(text, name):
    'Lấy chữ số đầu tiên của trường này (giá trị đa dạng: `1`, `1 | Tasks: 1（说明）`, `1（说明）`).'
    raw = value(text, name)
    m = re.match(r'\d+', raw)
    return int(m.group(0)) if m else None


# --------------------------------------------- IO payload của hook (một nguồn stdin)

def fix_stdio():
    """Cố định stdout/stderr sang UTF-8: locale mặc định trên Windows (cp936) sẽ ghi thông báo tiếng Trung thành
    byte GBK, khiến bên tiêu thụ giải mã theo UTF-8 bị lỗi font."""
    for name in ('stdout', 'stderr'):
        stream = getattr(sys, name, None)
        if stream is None or not hasattr(stream, 'reconfigure'):
            continue
        try:
            stream.reconfigure(encoding='utf-8', errors='replace')
        except (ValueError, OSError):
            pass


def note_failopen(exc):
    """Ghi vết một dòng khi payload không khả dụng: fail-open nhưng không im lặng (chưa kiểm tra ≠ kiểm tra đạt).

    Chỉ ghi vào stderr — stdout là kênh trả về của host, nếu lẫn log sẽ bị hiểu nhầm là đầu ra của hook; mọi ngoại lệ phát sinh
    đều bị nuốt, cấm để việc ghi vết thất bại quay lại chặn hook.
    """
    try:
        hook = os.path.basename(sys.argv[0] or '') or 'hook'
        sys.stderr.write('[%s] Payload không khả dụng (fail-open, lần này chưa kiểm tra): %s\n' % (hook, exc))
        sys.stderr.flush()
    except Exception:
        pass


MAX_SOURCE_BYTES = 2 * 1024 * 1024  # 2MB: không quét mã nguồn quá lớn (một lần ghi đĩa sẽ kéo dài tới mức quá thời gian chờ của nền tảng)


def note_skip(reason):
    'Ghi vết một dòng khi bỏ qua quét/đọc: chưa quét ≠ không có lỗi (cùng nguyên tắc với note_failopen).'
    try:
        hook = os.path.basename(sys.argv[0] or '') or 'hook'
        sys.stderr.write('[%s] Bỏ qua: %s\n' % (hook, reason))
        sys.stderr.flush()
    except Exception:
        pass


def read_source_text(path, max_bytes=None):
    'Đọc văn bản mã nguồn; trả về None và ghi vết nếu quá lớn hoặc không đọc được (bên gọi dựa vào đó thoát sớm, cấm coi bỏ qua là đạt).'
    limit = MAX_SOURCE_BYTES if max_bytes is None else max_bytes
    try:
        if os.path.getsize(path) > limit:
            note_skip("%s 超过 %d KB，未扫描" % (path, limit // 1024))
            return None
        with open(path, encoding='utf-8', errors='ignore') as f:
            return f.read()
    except Exception as exc:
        note_skip("%s 读取失败: %r" % (path, exc))
        return None


MAX_BACKUP_BYTES = 10 * 1024 * 1024  # 10MB: tệp lớn hơn không tự động sao lưu (xoay vòng 10 phiên bản sẽ làm đầy đĩa)


def acquire_lock(key, timeout=2.0):
    """Khóa loại trừ lẫn nhau liên tiến trình (sidecar lock trong thư mục tạm hệ thống, tạo nguyên tử với O_CREAT|O_EXCL).

    Nếu không lấy được khóa (hết thời gian chờ / không khả dụng) trả về None, bên gọi hạ cấp thành "tiếp tục không khóa" — khóa là lớp bảo vệ,
    không được quay lại chặn ghi đĩa. Khóa cũ quá 60 giây được thu hồi như tàn dư do sập tiến trình.
    """
    try:
        import hashlib
        import tempfile
        import time
        name = "devexpert_%s.lock" % hashlib.sha1(
            key.encode('utf-8', 'ignore')).hexdigest()[:16]
        path = os.path.join(tempfile.gettempdir(), name)
    except Exception as exc:
        note_skip("锁不可用，按不加锁继续: %r" % (exc,))
        return None
    deadline = time.time() + timeout
    while True:
        try:
            fd = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY)
            return (fd, path)
        except FileExistsError:
            try:
                if time.time() - os.path.getmtime(path) > 60:
                    os.remove(path)          # Khóa cũ còn sót lại do sập tiến trình
                    continue
            except OSError:
                pass
            if time.time() >= deadline:
                note_skip("锁等待超时，按不加锁继续: %s" % key)
                return None
            time.sleep(0.05)
        except Exception as exc:
            note_skip("锁不可用，按不加锁继续: %r" % (exc,))
            return None


def release_lock(handle):
    'Giải phóng handle của acquire_lock; an toàn với None, không ném ngoại lệ ra ngoài.'
    if not handle:
        return
    try:
        fd, path = handle
        os.close(fd)
        os.remove(path)
    except Exception:
        pass


def read_stdin_payload():
    """Đọc payload gắn vào hook (JSON từ stdin), trả về `(payload, err)`.

    `payload` là dict hoặc None (payload rỗng / phân tích cú pháp thất bại); `err` là ngoại lệ hoặc None
    (khi phân tích thất bại, hàm này đã ghi vết vào stderr, bên gọi có thể fail-open cho qua ngay).
    Giải mã UTF-8 tường minh: giải mã stdin mặc định theo locale (Windows tiếng Trung=GBK) sẽ biến luồng byte UTF-8
    thành ký tự lỗi và nuốt mất dấu gạch chéo ngược thoát của `\\n` trong JSON như byte cuối GBK — cấu trúc
    front-matter của payload tiếng Trung bị hỏng theo, khiến bộ bảo vệ phía ghi từ chối nhầm các mục hợp lệ.
    """
    try:
        raw = sys.stdin.buffer.read().decode('utf-8', errors='replace')
    except Exception:
        try:
            raw = sys.stdin.read()
        except Exception as exc2:
            note_failopen(exc2)
            return None, exc2
    raw = raw.lstrip(_BOM)
    if not raw.strip():
        return None, None
    try:
        return json.loads(raw), None
    except Exception as exc:
        note_failopen(exc)
        return None, exc


SHELL_CMD_KEYS = ("command", "cmd", "script")
# Động từ ghi/xóa: chỉ trích xuất đích từ chuỗi lệnh khi khớp một trong số này; lệnh chỉ đọc vừa không sao lưu vừa không kích hoạt chặn thư mục
SHELL_WRITE_HINTS = (
    "set-content", "add-content", "out-file", "new-item", "remove-item",
    "rename-item", "move-item", "copy-item", "clear-content", "tee-object",
    "sed -i", "truncate", "icacls", "attrib", "mklink",
    "rm ", "del ", "mv ", "cp ", "touch ",
)
_TOKEN_RE = re.compile(r'"([^"]*)"|\'([^\']*)\'|(\S+)')
# Các token là ký hiệu cú pháp trong chuỗi lệnh (không phải đường dẫn)
_SHELL_NOISE = {"|", "||", "&&", ";", ">", ">>", "2>", "2>>", "&"}


def shell_command(tool_input):
    'Lấy chuỗi lệnh của công cụ dạng lệnh (hợp nhất ba khóa `command`/`cmd`/`script`, đa host).'
    for key in SHELL_CMD_KEYS:
        val = tool_input.get(key)
        if isinstance(val, str) and val.strip():
            return val
    return ""


def is_shell_write(command):
    'Kiểm tra lệnh có thuộc nhóm ghi/xóa hay không (chuyển hướng hoặc động từ ghi/xóa). Lệnh chỉ đọc luôn trả về False.'
    if not command:
        return False
    # Các dạng như `2>&1` là chuyển hướng pipe chứ không phải ghi đĩa, loại bỏ trước rồi mới xét `>`
    cleaned = re.sub(r'\d?>&\d', '', command)
    if ">" in cleaned:
        return True
    low = command.lower()
    return any(hint in low for hint in SHELL_WRITE_HINTS)


def shell_write_targets(tool_input):
    """Trích xuất các đích nghi ngờ bị ghi từ chuỗi lệnh (nguyên tắc thận trọng: chỉ áp dụng cho lệnh ghi/xóa).

    Thu nhận token có dấu phân tách đường dẫn và tên tệp trần có phần mở rộng; bỏ qua token trong dấu ngoặc kép không có dấu phân tách
    (đa phần là dữ liệu kiểu `-Value "backup"`). Trả về nguyên trạng giá trị, việc có sao lưu hay không do bên gọi xét theo phần mở rộng.
    """
    command = shell_command(tool_input)
    if not is_shell_write(command):
        return []
    out, seen = [], set()
    for match in _TOKEN_RE.finditer(command):
        quoted = match.group(1) is not None or match.group(2) is not None
        token = (match.group(1) or match.group(2) or match.group(3) or "").strip()
        if not token or token in _SHELL_NOISE:
            continue
        if token.startswith("-") or token.startswith("$") or "://" in token:
            continue
        has_sep = ("/" in token) or ("\\" in token)
        if not has_sep and (quoted or "." not in token):
            continue
        if token.lower() in seen:
            continue
        seen.add(token.lower())
        out.append(token)
    return out


def shell_write_hit(tool_input, names):
    'Trả về tên thư mục được bảo vệ nếu chuỗi lệnh khớp tên đó (chỉ lệnh ghi/xóa), ngược lại trả về None.'
    command = shell_command(tool_input)
    if not is_shell_write(command):
        return None
    low = command.replace("\\", "/").lower()
    for name in names:
        if re.search(r'(^|[^a-z0-9_-])%s([^a-z0-9_-]|$)' % re.escape(name.lower()), low):
            return name
    return None


def tool_input_of(payload):
    """Lấy `payload['tool_input']` và giới hạn kiểu dict; nếu không phải dict trả về `{}` (tránh payload dị dạng gọi `.get` ném lỗi).

    **Chuẩn hóa trường đa host (thích ứng tại một điểm, cấm mỗi hook tự viết một kiểu)**:
    - Đường dẫn: `target_file` / `notebook_path` / `file` → bổ sung `filePath`
    - Nội dung: `code_edit` của `edit_file` → bổ sung `new_string`;
      `edits[]` của `MultiEdit` (từng đoạn `new_string`) → gộp thành `new_string`
    """
    ti = payload.get('tool_input') if isinstance(payload, dict) else None
    if not isinstance(ti, dict):
        return {}
    out = dict(ti)
    text_keys = ('content', 'new_string', 'new_str', 'newText', 'new_text',
                 'text', 'fileText')
    if not any(isinstance(out.get(k), str) and out.get(k) for k in
               ('filePath', 'file_path', 'path')):
        for k in ('target_file', 'notebook_path', 'file'):
            v = out.get(k)
            if isinstance(v, str) and v:
                out['filePath'] = v
                break
    if not any(isinstance(out.get(k), str) and out.get(k) for k in text_keys):
        edits = out.get('edits')
        if isinstance(edits, list):
            parts = []
            for e in edits:
                if not isinstance(e, dict):
                    continue
                for k in ('new_string', 'new_str', 'newText', 'new_text', 'text'):
                    v = e.get(k)
                    if isinstance(v, str) and v:
                        parts.append(v)
                        break
            if parts:
                out['new_string'] = '\n'.join(parts)
    if (out.get('code_edit') and not out.get('new_string')
            and not out.get('new_str')):
        out['new_string'] = out['code_edit']
    return out


def emit_context(lines, event='PostToolUse'):
    """Giao ước truyền đạt của PostToolUse: stdout chỉ xuất duy nhất JSON này, cấm trộn lẫn với print trần.

    `hookSpecificOutput.additionalContext` trong PostToolUse có thể truyền tới Agent;
    stdout từ print trần không truyền về Agent (PreToolUse exit 2 mới là kênh trả về khi từ chối).
    Cấu trúc khớp từng ký tự với hàm emit() hiện có trong `step_ref_guard.py`/`graph_impact.py`.
    """
    fix_stdio()
    msg = '\n'.join(lines)
    print(json.dumps({
        'systemMessage': msg,
        'hookSpecificOutput': {'hookEventName': event, 'additionalContext': msg},
    }, ensure_ascii=False))


# --------------------------------------------- Trạng thái chú thích mã nguồn (nguồn chung cho các bộ quét)

def _block_open_pos(line):
    """Vị trí `/*` đầu tiên nằm ngoài chuỗi/template literal; trả về -1 nếu không có.

    `/*` bên trong chuỗi (`$glob = "/*";`, ký tự đại diện đường dẫn, regex literal trong JS) không phải dấu mở chú thích —
    cách cài đặt cũ chỉ cần khớp chuỗi con là chuyển sang trạng thái chú thích khối, làm nuốt trọn cả đoạn mã thật phía sau (bỏ sót âm thầm).
    """
    quote = None
    i = 0
    n = len(line)
    while i < n:
        ch = line[i]
        if quote:
            if ch == '\\':
                i += 2
                continue
            if ch == quote:
                quote = None
        elif ch in ('"', "'", '`'):
            quote = ch
        elif ch == '/' and i + 1 < n and line[i + 1] == '*':
            return i
        i += 1
    return -1


def strip_block_comments(text):
    """Tách bỏ chú thích khối theo từng dòng, trả về [(số dòng, dòng mã)].

    - `/*` phải nằm ngoài chuỗi/template literal mới tính là mở chú thích (xem `_block_open_pos`);
    - **Giữ lại phần mã phía sau** trên cùng dòng đóng (`/* c */ SELECT ...` phần sau vẫn phải đưa vào quét);
    - Chú thích một dòng (`//`, `#`) và dòng nối tiếp bên trong chú thích khối (đầu dòng `*`) do bên gọi xét tiếp theo quy tắc riêng.
    """
    out = []
    in_block = False
    for i, raw in enumerate(text.splitlines(), 1):
        line = raw
        if in_block:
            end = line.find('*/')
            if end < 0:
                continue
            in_block = False
            line = line[end + 2:]
        while True:
            pos = _block_open_pos(line)
            if pos < 0:
                break
            end = line.find('*/', pos + 2)
            if end < 0:
                line = line[:pos]
                in_block = True
                break
            line = line[:pos] + line[end + 2:]
        out.append((i, line))
    return out
