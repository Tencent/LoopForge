#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc của gói hoặc https://www.gnu.org/licenses/.
"""
build_graph.py — Công cụ xây dựng/truy vấn đồ thị tri thức dự án (dev-expert).

Trích xuất bằng regex, ghi kết quả ra đĩa tại {root}/.ai-memory/knowledge-graph/{graph.json,meta.json,symbols.json,graph.md} (không đưa vào ngữ cảnh LLM).
Loại cạnh: include/use/autoload/extends/template/tpimport/import/cssimport/asset/calls (đa ngôn ngữ qua PHP/JS/TS/Java/Py/CSS/HTML).
Truy vấn: --query <file|symbol> [--direction up|down|both] [--depth N] cắt tỉa đồ thị con (mặc định 2 bước nhảy, MAX_NODES=80).
Điểm vào --query trước tiên đối chiếu mtime + hàm băm nội dung để kiểm tra độ mới; nếu cũ sẽ dựng lại toàn bộ (tăng dần v1 = trích xuất lại toàn bộ).
Ràng buộc: graph.md chỉ dùng dự phòng cho con người (agent không tải); phát hiện symbol mồ côi mới chỉ giữ chỗ chưa triển khai (để ngỏ); LSP chỉ ghi nhận tính khả dụng, việc trích xuất vẫn dùng regex (để ngỏ); thuần regex v1, không dùng AST/tree-sitter.
"""
import argparse
import hashlib
import json
import os
import re
import sys
import time

# ---------- Thư mục loại trừ mặc định (quy ước thư mục loại trừ của đồ thị) ----------
DEFAULT_EXCLUDE_DIRS = {
    # Phụ thuộc / sản phẩm build
    'vendor', 'node_modules', 'dist', 'build', '__pycache__', '.cache',
    # Quản lý phiên bản (tránh trích xuất tệp nội bộ .git/.hg/.svn)
    '.git', '.hg', '.svn',
    # Bản thân sản phẩm của đồ thị (tránh tự tham chiếu và duyệt lại)
    '.ai-memory',
    # Thư mục siêu dữ liệu cấp dự án của các IDE / trình soạn thảo
    '.codebuddy',   # CodeBuddy
    '.vscode',      # VS Code
    '.idea',        # JetBrains
    '.claude',      # Claude Code
    '.cursor',      # Cursor
    '.zed',         # Zed
    '.fleet',       # JetBrains Fleet
    '.sublime',     # Sublime Text
    # AI IDE nội địa (Trung Quốc)
    '.trae',        # Trae
    '.qoder',       # Qoder / Tongyi Lingma
    # Các IDE phổ biến khác
    '.windsurf',    # Windsurf
    '.codeium',     # Codeium
    '.atom',        # Atom
    '.brackets',    # Brackets
    '.vs',          # Visual Studio
    '.metadata',    # Eclipse
    '.settings',    # Eclipse
    '.gradle',      # Gradle
    'nbproject',    # NetBeans
    'target',       # Sản phẩm build của Maven / Eclipse
}

# Tập loại trừ lúc chạy (được khởi tạo bởi init_exclude_dirs ở đầu main, gộp mặc định + .graphignore + --exclude)
_EXCLUDE_DIRS = set(DEFAULT_EXCLUDE_DIRS)


def load_exclude_dirs(root, extra=None):
    """Gộp loại trừ mặc định + .graphignore + CLI --exclude.

    Định dạng .graphignore: mỗi dòng một tên thư mục (không chứa dấu phân cách đường dẫn), dòng bắt đầu bằng # là chú thích, dòng trống bị bỏ qua.
    """
    dirs = set(DEFAULT_EXCLUDE_DIRS)
    gi = os.path.join(root, '.graphignore')
    if os.path.isfile(gi):
        try:
            with open(gi, encoding='utf-8', errors='ignore') as f:
                for line in f:
                    line = line.strip()
                    if line and not line.startswith('#'):
                        dirs.add(line.rstrip('/\\'))
        except Exception:
            pass
    if extra:
        dirs.update(x.strip().rstrip('/\\') for x in extra.split(',') if x.strip())
    return dirs

# ---------- Phần mở rộng mã nguồn đưa vào đồ thị (duyệt và kiểm tra độ mới phải nhất quán) ----------
# .inc/.phtml/.php3~5 bắt buộc phải đưa vào đồ thị: nếu không thành nút thì cạnh include sẽ trỏ tới nút không tồn tại (bất nhất giữa cạnh và nút),
# và CODE_EXT của bên tiêu thụ graph_impact có chứa các phần mở rộng này ⇒ sau khi sửa tệp mẫu CMS thì --query luôn trả về rỗng.
SRC_EXTS = ('.php', '.phtml', '.php3', '.php4', '.php5', '.inc',
            '.js', '.jsx', '.mjs', '.cjs', '.ts', '.tsx',
            '.py', '.java', '.htm', '.html', '.css', '.scss', '.less')

# ---------- Regex trích xuất (PHP/JS, hỗ trợ hạng nhất ở v1) ----------
# Ranh giới từ: chuỗi con của `preinclude(`/blade `@include(` không được bị coi là câu lệnh include
RE_REQ_STMT = re.compile(r"(?<![\w$@])(?:require|include)(?:_once)?\s*\(?\s*(.+?)\s*\)?\s*;",
                         re.I | re.S)
# Hỗ trợ dấu ngoặc kép/dấu gạch chéo ngược được thoát: regex cũ với `"D:\\web\\inc.php"` chỉ lấy được đoạn `D:\` → sai đường dẫn
RE_STR = re.compile(r"['\"]((?:[^'\"\\]|\\.)+)['\"]")
RE_DYNAMIC_MARK = re.compile(r"\$\w+")  # Ghép đường dẫn bằng biến (như $base . '/x') → không trích xuất được
RE_CLASS = [
    re.compile(r"(?:class|interface|trait|enum)\s+(\w+)(?:\s+extends\s+(\w+))?(?:\s+implements\s+([\w\s,]+))?"),
    re.compile(r"(?:public\s+|private\s+|protected\s+)?function\s+(\w+)\s*\("),
]
# ---------- Điểm neo quyết định @decision (phương án A hoàn thiện bộ nhớ: chú thích ngay tại mã, tự động trích xuất với 0 token) ----------
RE_DECISION = re.compile(r"@decision\s+([A-Za-z0-9_\-]+)\s+(.+?)(?=\n|$)", re.M)
# ---------- Namespace / use (bao phủ các framework composer PSR-4: ThinkPHP/EyouCMS/XunRuiCMS/FastAdmin/Laravel) ----------
RE_NAMESPACE = re.compile(r"^\s*namespace\s+([\w\\]+)\s*;", re.M)
RE_USE = re.compile(r"^\s*use\s+([\w\\]+)(?:\s+as\s+(\w+))?\s*;", re.M)
RE_NEW_FQN = re.compile(r"new\s+\\?([\w\\]+)\s*\(")            # new \App\X hoặc new App\X
# ---------- Import mô-đun ngôn ngữ ngoài PHP (bao phủ Django/Flask/Spring/Express/NestJS/Next/React/Vue/Angular/Strapi) ----------
RE_PY_IMPORT = re.compile(r"^\s*(?:from\s+([\w.]+)\s+import\s+\w+|import\s+([\w.]+))", re.M)
RE_JS_REQUIRE = re.compile(r"require\s*\(\s*['\"]([^'\"]+)['\"]\s*\)")
RE_JS_IMPORT = re.compile(r"import\s+(?:[^'\"(]*?\s+from\s+)?['\"]([^'\"]+)['\"]")
RE_JS_DYNAMIC_IMPORT = re.compile(r"import\s*\(\s*['\"]([^'\"]+)['\"]\s*\)")
RE_JAVA_IMPORT = re.compile(r"^\s*import\s+(?:static\s+)?([\w.]+)\s*;", re.M)
RE_JAVA_PKG = re.compile(r"^\s*package\s+([\w.]+)\s*;", re.M)
# Định nghĩa kiểu Java và extends/implements (chuỗi thượng nguồn: khi sửa lớp cha/interface có thể tra ngược lớp con/lớp triển khai)
# Đều neo theo đầu dòng + danh sách trắng bổ từ (modifier), giảm trích xuất nhầm `class` trong chú thích/chuỗi (cùng phong cách với RE_JAVA_IMPORT).
_JV_MOD = r"(?:public\s+|protected\s+|private\s+|abstract\s+|final\s+|sealed\s+|non-sealed\s+|static\s+)*"
RE_JAVA_TYPE = re.compile(r"^\s*" + _JV_MOD + r"(?:class|interface|enum|record)\s+(\w+)", re.M)
RE_JAVA_EXTENDS = re.compile(
    r"^\s*" + _JV_MOD + r"(?:class|interface)\s+\w+\s+extends\s+([\w.$]+(?:\s*,\s*[\w.$]+)*)", re.M)
RE_JAVA_IMPLEMENTS = re.compile(
    r"^\s*" + _JV_MOD + r"(?:class|enum|record)\s+\w+(?:\s+extends\s+[\w.$]+)?\s+implements\s+([\w.$,\s]+)", re.M)
# ---------- Import thư viện lớp tường minh của ThinkPHP (cơ chế chính thức TP3/TP5, thinkphp.cn/info/126) ----------
RE_TP_IMPORT = re.compile(r"(import|vendor|Loader::import)\s*\(\s*['\"]([^'\"]+)['\"]")


RE_TPL_INCLUDE = re.compile(
    r"\{\s*[a-z]*:?include\b[^}]*?\bfile\s*=\s*['\"]([^'\"]+)['\"]", re.I)
RE_TPL_REQUIRE = re.compile(r"template\s*\(\s*['\"]([^'\"]+)['\"]\s*\)")  # template('x')
# ---------- Phụ thuộc tài nguyên CSS / HTML (phụ thuộc style và script frontend) ----------
RE_CSS_IMPORT = re.compile(r"@import\s+(?:url\()?\s*['\"]?([^'\"()\s;]+)['\"]?\s*\)?\s*;", re.I)
RE_HTML_LINK = re.compile(r"<link\b[^>]*\bhref\s*=\s*['\"]([^'\"]+)['\"]", re.I)
RE_HTML_SCRIPT = re.compile(r"<script\b[^>]*\bsrc\s*=\s*['\"]([^'\"]+)['\"]", re.I)




def _resolve_const_include(head, lit, rel, const_table, root):
    """Phân giải phép nối tiền tố hằng số trong biểu thức require: CONST . 'lit' / CONST.CONST . 'lit' / CONST thuần.

    Gọi resolve_const theo từng token để phân giải giá trị hằng số, ghép đoạn đường dẫn bằng dấu gạch chéo + chuẩn hóa tuyệt đối/tương đối; trả về rel tương đối so với root.
    Hằng số chưa định nghĩa/vòng lặp/chứa biến → None (nhường bên gọi fallback về literal).
    """
    lit = lit or ''
    base = ''
    ok = True
    if re.match(r"^[A-Z_][A-Z0-9_]*$", head):
        base = resolve_const(head, const_table, root) if head in const_table else None
        if base is None:
            ok = False
    else:  # Chuỗi hằng số CONST . CONST . ...
        for tok in re.split(r"\s*\.\s*", head):
            rb = resolve_const(tok, const_table, root) if tok in const_table else None
            if rb is None:
                ok = False
                break
            base = (base.rstrip('/') + '/' + rb.lstrip('/')) if base else rb
    if not ok:
        return None
    base = os.path.normpath(base) if base else ''
    if lit:
        lit2 = lit.lstrip('/')
        if base and (base.startswith('/') or re.match(r'^[A-Za-z]:', base) or os.path.isabs(base)):
            target = os.path.normpath(base.rstrip('/') + '/' + lit2)
        else:
            target = os.path.normpath(os.path.join(base, lit2)) if base else os.path.normpath(lit2)
    else:
        target = base
    if base and not (target.startswith('/') or re.match(r'^[A-Za-z]:', target) or os.path.isabs(target)):
        target = os.path.normpath(os.path.join(root, target))
    return target


def read_text(path):
    """Đọc tệp văn bản: tự động loại bỏ UTF-8 BOM + fallback sang GBK khi giải mã UTF-8 thất bại.

    Khắc phục lỗi bỏ sót khi trích xuất đường dẫn/comment tiếng Trung ở tệp mã hóa GBK như EmpireCMS (errors='ignore' làm mất byte dẫn đến cắt cụt đường dẫn).
    """
    with open(path, 'rb') as f:
        raw = f.read()
    if raw.startswith(b'\xef\xbb\xbf'):
        raw = raw[3:]
    try:
        return raw.decode('utf-8')
    except UnicodeDecodeError:
        try:
            return raw.decode('gbk')
        except UnicodeDecodeError:
            return raw.decode('utf-8', errors='ignore')


def strip_php_comments(text):
    """B2: Loại bỏ comment PHP trước khi trích xuất include, tránh nhận nhầm comment/dead code thành cạnh thật.

    Heuristic (không phải parser):
    - Block comment: loại bỏ bằng máy trạng thái nhận biết chuỗi, bỏ qua /* */ bên trong chuỗi (cải tiến 4c, tránh xóa nhầm $sql="/* x */")
    - heredoc/nowdoc: bỏ qua # // bên trong heredoc (cải tiến 4b, tránh xóa nhầm # trong SQL)
    - Line comment: // và #, chỉ coi là comment khi phía trước ký hiệu comment là khoảng trắng đầu dòng hoặc ký tự kết thúc câu lệnh
    Hạn chế đã biết: trạng thái chuỗi nhiều dòng có thể nhận định sai (hiếm gặp).
    """
    # 1) Block comment: máy trạng thái nhận biết chuỗi, bỏ qua /* */ bên trong chuỗi
    out_chars = []
    in_str = False
    quote = ''
    i = 0
    n = len(text)
    while i < n:
        ch = text[i]
        if in_str:
            if ch == '\\' and i + 1 < n:
                out_chars.append(text[i:i + 2])
                i += 2
                continue
            out_chars.append(ch)
            if ch == quote:
                in_str = False
            i += 1
        else:
            if ch in ('"', "'"):
                in_str = True
                quote = ch
                out_chars.append(ch)
                i += 1
            elif ch == '/' and i + 1 < n and text[i + 1] == '*':
                end = text.find('*/', i + 2)
                if end == -1:
                    nl = text.find('\n', i)
                    if nl == -1:
                        nl = n
                    out_chars.append('\n' * text[i:nl].count('\n'))
                    i = nl
                else:
                    out_chars.append('\n' * text[i:end + 2].count('\n'))
                    i = end + 2
            else:
                out_chars.append(ch)
                i += 1
    text = ''.join(out_chars)
    # 2) Line comment: bỏ qua # // trong heredoc, chỉ coi là comment khi phía trước là khoảng trắng đầu dòng hoặc ký tự kết thúc câu lệnh
    out = []
    in_heredoc = False
    heredoc_tag = ''
    for line in text.split('\n'):
        if in_heredoc:
            out.append(line)
            if line.strip().rstrip(';,').rstrip() == heredoc_tag:
                in_heredoc = False
            continue
        m = re.match(r'^\s*<<<?\s*([\'"]?)(\w+)\1', line)
        if m:
            in_heredoc = True
            heredoc_tag = m.group(2)
            out.append(line)
            continue
        # Tìm điểm bắt đầu line comment: duyệt ký tự, bỏ qua // # nằm trong chuỗi chưa đóng ngoặc
        in_s = False
        quote = ''
        i = 0
        n = len(line)
        cut = -1
        while i < n:
            ch = line[i]
            if in_s:
                if ch == '\\':
                    i += 2
                    continue
                if ch == quote:
                    in_s = False
            else:
                if ch in ('"', "'"):
                    in_s = True
                    quote = ch
                elif ch == '#':
                    cut = i
                    break
                elif ch == '/' and i + 1 < n and line[i + 1] == '/':
                    cut = i
                    break
            i += 1
        if cut >= 0:
            # Phía trước ký hiệu line comment phải là khoảng trắng đầu dòng hoặc ký tự kết thúc câu lệnh; ký tự kết thúc gồm `, [ ] = ( :` —
            # Phần đầu trước comment trong mảng nhiều dòng kết thúc bằng `,`, nếu bỏ sót sẽ khiến ký hiệu giả trong comment thành cạnh giả.
            head = line[:cut].rstrip()
            if head == '' or head.endswith(
                    (';', '}', '{', ')', '?', ',', '[', ']', '=', '(', ':')):
                out.append(line[:cut])
                continue
        out.append(line)
    return '\n'.join(out)


def extract_includes(text, rel, root, const_table=None):
    """Trích xuất đích include/require (bao phủ các CMS như EmpireCMS/EyouCMS/XunRuiCMS/ThinkPHP).

    Hỗ trợ: literal/đường dẫn tương đối, nối __DIR__/dirname, chuỗi hằng số define() (giải đệ quy RHS), nối đường dẫn bằng biến (động, không trích xuất được nên bỏ qua).
    Hằng số không thể phân giải tĩnh (chưa định nghĩa/vòng lặp/chứa biến) → fallback về literal, không bỏ qua (tránh cạnh sai).
    B2: Tệp PHP được loại bỏ comment trước khi trích xuất (xem strip_php_comments).
    """
    text = strip_php_comments(text)
    const_table = const_table or {}
    includes = []
    for m in RE_REQ_STMT.finditer(text):
        expr = m.group(1).strip()
        # 1) Phép nối __DIR__ / dirname(...) (giữ nguyên hành vi cũ)
        if '__DIR__' in expr or 'dirname(' in expr:
            sm = RE_STR.search(expr)
            if sm:
                raw = sm.group(1)
                target = os.path.normpath(os.path.join(os.path.dirname(rel), raw.lstrip('/')))
                includes.append(target)
            continue
        # 2) Phép nối tiền tố hằng số define(): CONST . 'lit' / chuỗi / CONST thuần (tách từ _resolve_const_include, giữ nguyên ngữ nghĩa 1:1).
        # Cố ý không dùng lại _resolve_const_rhs: phép nối đoạn đường dẫn của nó không thêm dấu gạch chéo, chuỗi nhiều hằng số (A.B) sẽ tạo đường dẫn sai e/asubx.php.
        cm = re.match(
            r"^((?:[A-Z_][A-Z0-9_]*)(?:\s*\.\s*[A-Z_][A-Z0-9_]*)*)"
            r"\s*\.\s*['\"]([^'\"]*)['\"]$", expr) or \
            re.match(r"^([A-Z_][A-Z0-9_]*)$", expr)
        if cm:
            target = _resolve_const_include(cm.group(1),
                                            cm.group(2) if len(cm.groups()) >= 2 else '',
                                            rel, const_table, root)
            if target is not None:
                includes.append(target)
                continue
            # Hằng số chưa định nghĩa hoặc không thể phân giải tĩnh → fallback xuống nhánh literal bên dưới (hành vi cũ), không bỏ qua
        # 3) Literal / đường dẫn tương đối (logic cũ)
        sm = RE_STR.search(expr)
        if not sm:
            continue
        raw = sm.group(1)
        # Nối đường dẫn bằng biến (như $base . '/x') → động, regex không trích xuất được, bỏ qua (giới hạn bỏ sót đã dự trù)
        if RE_DYNAMIC_MARK.search(expr):
            continue
        if raw.startswith('/') or re.match(r'^[A-Za-z]:', raw):
            target = os.path.normpath(raw)
        elif raw.startswith('./') or raw.startswith('../'):
            target = os.path.normpath(os.path.join(os.path.dirname(rel), raw))
        else:
            # Kiểu include_path không tiền tố, fallback về root
            target = os.path.normpath(os.path.join(os.path.dirname(rel), raw))
            if not os.path.exists(target):
                target = os.path.normpath(os.path.join(root, raw))
        includes.append(target)
    return includes


def file_hash(path):
    'Trả về md5 của tệp; trả về None khi có ngoại lệ như không có quyền đọc/không tồn tại (B4: tránh need_rebuild/build bị crash toàn bộ chỉ vì một tệp không đọc được).'
    try:
        h = hashlib.md5()
        with open(path, 'rb') as f:
            for chunk in iter(lambda: f.read(8192), b''):
                h.update(chunk)
        return h.hexdigest()
    except Exception:
        return None


def _safe_mtime(path):
    'Trả về mtime của tệp; trả về None khi có ngoại lệ (dùng để tiền lọc độ mới chi phí thấp cho need_rebuild).'
    try:
        return os.path.getmtime(path)
    except Exception:
        return None


def detect_lsp(root):
    'Dò tìm LSP lúc runtime (chỉ ghi nhận tính khả dụng, bản v1 vẫn trích xuất bằng regex).'
    import shutil
    avail = {}
    # D-2: Thống nhất dò bằng shutil.which (gỡ bỏ os.system chặn đồng bộ kém ổn định đa nền tảng); không tìm thấy → False (chỉ ghi nhận tính khả dụng).
    try:
        avail['php'] = bool(shutil.which('intelephense') or shutil.which('phpactor'))
    except Exception:
        avail['php'] = False
    # Ngôn ngữ khác mặc định False (kiểm chứng thực tế trên máy cục bộ)
    for lang in ('js', 'python', 'java', 'go'):
        avail[lang] = False
    return avail


# ---------- Phân giải tiền tố hằng số define() (bao phủ các CMS/framework nội địa) ----------
RE_DEFINE = re.compile(
    r"define\s*\(\s*['\"]([A-Za-z_][A-Za-z0-9_]*)['\"]\s*,\s*(.+?)\s*\)\s*;",
    re.I | re.S)
RE_CONST_DECL = re.compile(
    r"(?:public\s+|private\s+|protected\s+|final\s+|static\s+)*"
    r"const\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*([^;]+?)\s*;", re.I)


def extract_defines(text, rel):
    'Trích xuất hằng số define()/const của tệp hiện tại -> {NAME: (raw_rhs, defining_rel)}.'
    out = {}
    for m in RE_DEFINE.finditer(text):
        out[m.group(1)] = (m.group(2).strip(), rel)
    for m in RE_CONST_DECL.finditer(text):
        out[m.group(1)] = (m.group(2).strip(), rel)
    return out


def _resolve_segment(seg, const_table, root, seen):
    'Phân giải từng đoạn nối đơn lẻ: literal / dirname() / tên hằng số trần. Trả về None nếu không thể phân giải tĩnh.'
    seg = seg.strip()
    if not seg:
        return ''
    sm = re.match(r"^['\"]([^'\"]*)['\"]$", seg)
    if sm:
        return sm.group(1)
    dm = re.match(r"^dirname\(\s*(.*?)\s*\)$", seg)
    if dm:
        inner = _resolve_segment(dm.group(1), const_table, root, seen)
        if inner is None:
            return None
        return os.path.dirname(inner)
    if re.match(r"^[A-Z_][A-Z0-9_]*$", seg):
        return resolve_const(seg, const_table, root, seen)
    return None  # Chứa $ / lời gọi hàm, v.v. không thể phân giải tĩnh


def _resolve_const_rhs(raw, defining_rel, const_table, root, seen):
    'Phân giải RHS của hằng số: literal / chuỗi nối .; thay thế __DIR__/__FILE__ bằng defining_rel.'
    raw = raw.strip()
    sm = re.match(r"^['\"]([^'\"]*)['\"]$", raw)
    if sm:
        return sm.group(1)
    work = raw
    if '__DIR__' in work:
        work = work.replace('__DIR__',
                            "'" + os.path.normpath(os.path.join(root,
                                os.path.dirname(defining_rel))).replace(os.sep, '/') + "'")
    if '__FILE__' in work:
        work = work.replace('__FILE__',
                            "'" + os.path.normpath(os.path.join(root,
                                defining_rel)).replace(os.sep, '/') + "'")
    # Tách theo ` . ` (toán tử nối có khoảng trắng), tránh cắt nhầm dấu chấm trong chuỗi (như .php)
    parts = re.split(r"\s+\.\s+", work)
    res = ''
    for p in parts:
        if p.strip() == '':
            continue
        seg = _resolve_segment(p, const_table, root, seen)
        if seg is None:
            return None
        res += seg
    if res:
        res = os.path.normpath(res)
        # Nếu kết quả phân giải nằm trong root (tuyệt đối), chuyển lại thành đường dẫn tương đối để giữ đồ thị khả chuyển
        if os.path.isabs(res) and res.startswith(os.path.abspath(root)):
            res = os.path.relpath(res, os.path.abspath(root)).replace(os.sep, '/')
            if res == '.':
                res = ''  # Nếu kết quả phân giải đúng bằng thư mục gốc dự án → chuỗi rỗng, tránh ghép ra đường dẫn lỗi như '.extend'
        return res
    return None


def resolve_const(name, const_table, root, seen=None):
    'Phân giải đệ quy giá trị của một hằng số define thành đoạn đường dẫn thực tế; trả về None nếu lặp vòng/chưa định nghĩa/chứa biến.'
    if seen is None:
        seen = set()
    if name in seen:
        return None
    entry = const_table.get(name)
    if not entry:
        return None
    raw, drel = entry
    seen.add(name)
    return _resolve_const_rhs(raw, drel, const_table, root, seen)


def parse_composer(root):
    """Phân giải autoload của composer.json (psr-4 / psr-0 / files / classmap).

    Trả về {psr4: {prefix: dir}, psr0: {prefix: dir}, files: [rel...], classmap: [dir...]}.
    Các framework như ThinkPHP/EyouCMS/XunRui/FastAdmin/Laravel dựa vào đây để ánh xạ namespace tới tệp.
    """
    out = {'psr4': {}, 'psr0': {}, 'files': [], 'classmap': []}
    cj = os.path.join(root, 'composer.json')
    if not os.path.isfile(cj):
        return out
    try:
        data = json.load(open(cj, encoding='utf-8', errors='ignore'))
    except Exception:
        return out
    al = data.get('autoload', {})
    for kind, key in (('psr4', 'psr-4'), ('psr0', 'psr-0')):
        for pref, d in (al.get(key) or {}).items():
            pref = pref.rstrip('/').rstrip('\\')  # A-1: Cắt bỏ dấu gạch chéo ngược ở cuối, nếu không phép nối pref+'\\' trong fqn_to_file sẽ dư một dấu khiến startswith luôn False
            if isinstance(d, list):
                for x in d:
                    out[kind][pref] = x.rstrip('/').rstrip('\\')
            else:
                out[kind][pref] = d.rstrip('/').rstrip('\\')
    for f in (al.get('files') or []):
        out['files'].append(f)
    for cm in (al.get('classmap') or []):
        out['classmap'].append(cm)
    return out


def fqn_to_file(fqn, composer, root):
    """Ánh xạ tên lớp đầy đủ (FQN) sang đường dẫn tệp theo PSR-4 / PSR-0; trả về None nếu không tìm thấy.

    Trả về None khi tệp không tồn tại (cấm trả về "đường dẫn dự kiến"): bản cài đặt cũ trả về đường dẫn dự kiến,
    `add_edge_if_exists` sẽ ghi một mục dangling cho mỗi tệp phân giải được nhưng bị thiếu——
    dự án framework có rất nhiều khai báo use/new, làm meta.dangling_edges phình to thành hàng trăm nhiễu,
    làm loãng tín hiệu treo (dangling) thực sự (lỗi treo dạng include vẫn ghi bình thường).
    Tiền tố rỗng (`"": "src/"`) được xử lý như ánh xạ gốc (xét riêng `pref == ''`),
    nếu không `startswith('' + '\\')` luôn False và ánh xạ gốc không bao giờ có hiệu lực.
    """
    fqn = fqn.lstrip('\\')
    # PSR-4: Khớp tiền tố dài nhất
    for pref in sorted(composer['psr4'], key=len, reverse=True):
        if pref == '' or fqn == pref or fqn.startswith(pref + '\\'):
            rest = fqn[len(pref):].lstrip('\\').split('\\')
            d = composer['psr4'][pref]
            rel = os.path.normpath(os.path.join(d, *rest)) + '.php'
            if os.path.isfile(os.path.join(root, rel)):
                return rel.replace(os.sep, '/')
            return None  # Khớp tiền tố nhưng thiếu tệp: không tạo cạnh, không ghi dangling
    # PSR-0: Ánh xạ từng đoạn (cả \ và _ đều chuyển thành dấu phân cách thư mục theo chuẩn PSR-0)
    for pref in sorted(composer['psr0'], key=len, reverse=True):
        if pref == '' or fqn == pref or fqn.startswith(pref + '\\'):
            rest = fqn[len(pref):].lstrip('\\').replace('\\', '/').replace('_', '/')
            rest_parts = [p for p in rest.split('/') if p]
            d = composer['psr0'][pref]
            rel = os.path.normpath(os.path.join(d, *rest_parts)) + '.php'
            if os.path.isfile(os.path.join(root, rel)):
                return rel.replace(os.sep, '/')
            return None
    return None


def resolve_module(spec, lang, rel, root):
    """Phân giải specifier của import theo từng ngôn ngữ thành tệp trong dự án rel (hoặc None): Python/JS(ts)/Java.
    Đường dẫn tương đối ưu tiên tính theo tệp nguồn; bare specifier quay về heuristic node_modules / gốc package.
    """
    spec = spec.strip()
    if not spec:
        return None
    # rel trên Windows dùng dấu phân cách '/', os.path.dirname không nhận '/', cần chuyển sang dấu phân cách cục bộ
    rel_native = rel.replace('/', os.sep)
    src_dir = os.path.dirname(rel_native)
    src_full = os.path.join(root, src_dir) if src_dir else root
    if lang == 'py':
        # Import tương đối: số dấu chấm đầu = số cấp đi lên (`.`=cùng thư mục, `..`=cấp cha);
        # Nếu chỉ cắt một đoạn rỗng sẽ phân giải `from ..pkg.models` thành cùng thư mục và bị sót cạnh.
        lead = len(spec) - len(spec.lstrip('.'))
        parts = [p for p in spec.split('.') if p]
        bases = [src_full, root]
        if lead:
            up = src_full
            for _ in range(max(0, lead - 1)):
                up = os.path.dirname(up)
            bases = [up, root]
        cands = []
        for base in bases:
            if not parts:
                continue
            cands.append(os.path.join(base, *parts) + '.py')
            cands.append(os.path.join(base, *parts, '__init__.py'))
        for c in cands:
            if os.path.isfile(c):
                return os.path.relpath(c, root).replace(os.sep, '/')
        return None
    if lang in ('js', 'ts'):
        if spec.startswith('./') or spec.startswith('../'):
            base = os.path.normpath(os.path.join(src_full, spec))
            # Nếu bản thân specifier đã có phần mở rộng (./styles.css), ưu tiên thử nguyên trạng trước
            if os.path.splitext(spec)[1]:
                if os.path.isfile(base):
                    return os.path.relpath(base, root).replace(os.sep, '/')
            for ext in ('.js', '.ts', '.jsx', '.tsx', '.mjs', '.cjs', '.json', '.css', '.scss', '.less'):
                c = base + ext
                if os.path.isfile(c):
                    return os.path.relpath(c, root).replace(os.sep, '/')
            for idx in ('index.js', 'index.ts', 'index.jsx', 'index.tsx'):
                c = os.path.join(base, idx)
                if os.path.isfile(c):
                    return os.path.relpath(c, root).replace(os.sep, '/')
            return None
        # Bare specifier: heuristic node_modules
        nm_dirs = [os.path.join(root, 'node_modules')]
        if src_dir:
            nm_dirs.append(os.path.join(root, src_dir, 'node_modules'))
        for nm in (spec, spec.lstrip('@')):
            for top in nm_dirs:
                c = os.path.join(top, nm)
                for entry in ('index.js', 'index.ts', 'index.jsx', 'index.tsx', 'src/index.js', 'src/index.ts'):
                    if os.path.isfile(os.path.join(c, entry)):
                        return os.path.relpath(os.path.join(c, entry), root).replace(os.sep, '/')
        return None
    if lang == 'java':
        parts = spec.split('.')
        rest = parts[:-1] if spec.endswith('.*') else parts
        relp = os.path.normpath(os.path.join(*rest)) + '.java'
        c = os.path.join(root, relp)
        if os.path.isfile(c):
            return os.path.relpath(c, root).replace(os.sep, '/')
        # Đường dẫn package tương đối với gốc mã nguồn: tra bộ đệm chỉ mục package (tạo lười một lần), cấm gọi os.walk toàn bộ cho mỗi import
        # (O(imports×files) chậm đi rõ rệt khi build các dự án Java lớn)
        for rel in _java_pkg_index(root):
            if rel == relp or rel.endswith('/' + relp):
                return rel
        return None
    return None


# root -> [rel, ...] (toàn bộ tệp .java dưới root, tạo bộ đệm lười một lần để tra cứu khi phân giải import)
_JAVA_PKG_INDEX = {}


def _java_pkg_index(root):
    """Danh sách rel của toàn bộ tệp .java dưới root (tạo bộ đệm lười).

    Loại trừ bằng **khớp chính xác đoạn đường dẫn** (cấm so khớp chuỗi con: `build ⊂ rebuild/builder`,
    `dist ⊂ distinct`, `.git ⊂ .github` sẽ làm sót các tệp Java trong thư mục hợp lệ).
    """
    idx = _JAVA_PKG_INDEX.get(root)
    if idx is not None:
        return idx
    idx = []
    for dp, dns, fns in os.walk(root):
        dns[:] = [d for d in dns if d not in _EXCLUDE_DIRS and not d.startswith('.')]
        for fn in fns:
            if fn.endswith('.java'):
                idx.append(os.path.relpath(os.path.join(dp, fn), root).replace(os.sep, '/'))
    _JAVA_PKG_INDEX[root] = idx
    return idx


def resolve_tp_import(spec, root, const_table):
    """Phân giải ThinkPHP import()/vendor()/Loader::import() (quy tắc chính thức thinkphp.cn/info/126).

    Chuyển dấu chấm thành thư mục; ánh xạ tiền tố thư viện nền (phụ thuộc hằng số dự án định nghĩa, phân giải qua resolve_const):
      Think.*   -> THINK_PATH/Lib/*           (bỏ tiền tố Think, hậu tố .class.php)
      ORG.*     -> EXTEND_PATH/Library/ORG/*  (giữ đoạn ORG, hậu tố .class.php)
      Com.*     -> EXTEND_PATH/Library/Com/*  (giữ đoạn Com, hậu tố .class.php)
      Vendor.*  -> VENDOR_PATH/*              (bỏ tiền tố Vendor; lời gọi vendor() đã bổ sung Vendor.)
      @.*       -> APP_PATH/*                 (bỏ tiền tố @, hậu tố .class.php)
      Khác (thư viện lớp của dự án, như Common.Tool/MyApp.Action.User) -> APP_PATH/* đầy đủ đường dẫn dấu chấm (ưu tiên .class.php, thiếu thì quay về .php)
    Import bằng bí danh (một đoạn không dấu chấm, như import('rbac')) cần ánh xạ từ alias.php, khó liệt kê tĩnh nên trả về None.
    """
    spec = spec.strip()
    if not spec or '.' not in spec:
        return None  # Chừa nhánh cho dạng bí danh / nhiều tham số chỉ có tham số đầu chứa dấu chấm
    parts = spec.split('.')
    head = parts[0]
    if spec.startswith('@'):
        base = resolve_const('APP_PATH', const_table, root) or 'application'
        parts = parts[1:]                      # Bỏ đoạn bí danh @
        suffix = '.class.php'
    elif head == 'Think':
        tp = resolve_const('THINK_PATH', const_table, root) or \
            resolve_const('LIB_PATH', const_table, root) or 'ThinkPHP'
        base = (tp.rstrip('/') + '/Lib') if tp else 'ThinkPHP/Lib'
        parts = parts[1:]                      # Bỏ tiền tố Think
        suffix = '.class.php'
    elif head in ('ORG', 'Com'):
        ep = resolve_const('EXTEND_PATH', const_table, root) or 'Extend/Library'
        base = (ep.rstrip('/') + '/Library') if ep else 'Extend/Library'
        # Giữ đoạn ORG/Com (EXTEND_PATH/Library/ORG/...); dùng khớp chính xác đoạn đầu để tránh Common khớp nhầm thành Com
        suffix = '.class.php'
    elif head == 'Vendor':
        vp = resolve_const('VENDOR_PATH', const_table, root) or 'Vendor'
        base = vp.rstrip('/') if vp else 'Vendor'
        parts = parts[1:]                      # Bỏ tiền tố Vendor (base đã là VENDOR_PATH)
        suffix = '.class.php'
    else:  # Thư viện lớp dự án/ứng dụng: ánh xạ đầy đủ đường dẫn dấu chấm thành thư mục (Common.Tool sẽ không khớp nhầm tiền tố Com)
        base = resolve_const('APP_PATH', const_table, root) or 'application'
        suffix = '.class.php'
    if not base or not parts:
        return None
    relp = os.path.normpath(os.path.join(base, *parts)) + suffix
    c = os.path.join(root, relp)
    if os.path.isfile(c):
        return os.path.relpath(c, root).replace(os.sep, '/')
    # Hậu tố không chuẩn của thư viện lớp dự án quay về .php (dạng import('X', APP_PATH, '.php'))
    if suffix == '.class.php':
        c2 = os.path.join(root, os.path.normpath(os.path.join(base, *parts)) + '.php')
        if os.path.isfile(c2):
            return os.path.relpath(c2, root).replace(os.sep, '/')
    return None


def extract_decisions(text, rel):
    """Trích xuất điểm neo chú thích @decision trong mã (phương án A hoàn thiện bộ nhớ quyết định). Trích từ text gốc (không qua strip_php_comments ở :644, nếu không chú thích sẽ bị lột bỏ).
    Trả về [{'id','text','line'}]; bao phủ mọi dạng // @decision / * @decision * / # @decision / <!-- @decision -->."""
    out = []
    for m in RE_DECISION.finditer(text):
        out.append({'id': m.group(1), 'text': m.group(2).strip(),
                    'line': text[:m.start()].count('\n') + 1})
    return out


def extract_file(path, root, const_table=None):
    'Trích xuất tệp đơn: trả về {includes, classes, calls, namespace, uses, tpl_includes}.'
    text = ''
    try:
        text = read_text(path)
    except Exception:
        return {'includes': [], 'classes': [], 'calls': [], 'namespace': None,
                'uses': [], 'tpl_includes': []}
    rel = os.path.relpath(path, root).replace(os.sep, '/')
    # include/require là cú pháp riêng của PHP; các ngôn ngữ khác dùng cơ chế import module riêng, cấm trích xuất nhầm bằng regex PHP (nếu không `src:` của JS v.v. sẽ thành cạnh nhiễu).
    PHP_EXTS = ('.php', '.inc', '.phtml', '.php3', '.php4', '.php5')
    # B-?: Việc trích xuất ký hiệu phải thực hiện sau khi loại bỏ chú thích PHP (tránh `// class X` trong chú thích/mã chết bị coi là ký hiệu thật và tạo cạnh giả).
    # Bên trong extract_includes đã tự loại bỏ; tại đây loại bỏ trước đồng bộ cho tầng ký hiệu không phải include (chỉ tệp PHP, tệp không phải PHP vẫn dùng nguyên văn).
    code = strip_php_comments(text) if rel.endswith(PHP_EXTS) else text
    includes = extract_includes(text, rel, root, const_table) if rel.endswith(PHP_EXTS) else []
    # Trích xuất ký hiệu riêng của PHP (namespace/use/class/function/calls/new/::/FQN/tpimport) chỉ chạy cho PHP;
    # Với tệp không phải PHP thì để trống các trường này, cấm .py/.js/.ts/.java bị regex PHP trích xuất nhầm làm nhiễu bảng ký hiệu (cùng nhóm ERR-006).
    if rel.endswith(PHP_EXTS):
        ns_m = RE_NAMESPACE.search(code)
        namespace = ns_m.group(1) if ns_m else None
        uses = [{'fqn': m.group(1), 'alias': m.group(2)} for m in RE_USE.finditer(code)]
        classes = []
        for m in RE_CLASS[0].finditer(code):
            cls = m.group(1)
            ext = m.group(2)
            impl = m.group(3)
            classes.append({'name': cls, 'line': code[:m.start()].count('\n') + 1,
                            'extends': ext, 'implements': impl})
        funcs = []
        for m in RE_CLASS[1].finditer(code):
            funcs.append(m.group(1))
        # calls: new X() / X::const (chỉ ghi khi xuyên tệp, ràng buộc cạnh nhạy cảm)
        # Lưu ý: $obj->method() không trích xuất được tên lớp (biến không phải kiểu, giới hạn của phân tích tĩnh), thuộc trường hợp bỏ sót lời gọi động,
        # được G2' grep kiểm tra lại để dự phòng; giữ lại hai loại lời gọi có thể phân giải tĩnh tên lớp là new và ::.
        calls = []
        for m in re.finditer(r"new\s+(\w+)\s*\(", code):
            calls.append(m.group(1))
        for m in re.finditer(r"(\w+)::\w+", code):
            calls.append(m.group(1))
        # new \Ns\Class (khởi tạo lớp framework, composer tự động nạp)
        new_fqns = [m.group(1) for m in RE_NEW_FQN.finditer(code)]
        # Import thư viện lớp tường minh của ThinkPHP: import()/vendor()/Loader::import() (cơ chế chính thức của TP3/TP5)
        tp_imports = [(m.group(1), m.group(2)) for m in RE_TP_IMPORT.finditer(code)]
    else:
        namespace = None
        uses = []
        classes = []
        funcs = []
        calls = []
        new_fqns = []
        tp_imports = []
    # Thẻ include mẫu (phụ thuộc mẫu Empire/Dede/Discuz/Eyou; thẻ mẫu CMS không phải cú pháp PHP, giữ nguyên text quét gốc)
    tpl_includes = []
    for m in RE_TPL_INCLUDE.finditer(text):
        tpl_includes.append(m.group(1))
    for m in RE_TPL_REQUIRE.finditer(text):
        tpl_includes.append(m.group(1))
    # Import module của ngôn ngữ không phải PHP (Django/Flask/Spring/React/Vue/...)
    lang = None
    if rel.endswith('.py'):
        lang = 'py'
    elif rel.endswith(('.js', '.jsx', '.mjs', '.cjs')):
        lang = 'js'
    elif rel.endswith(('.ts', '.tsx')):
        lang = 'ts'
    elif rel.endswith('.java'):
        lang = 'java'
    module_imports = []
    java_types = []   # Tên kiểu được định nghĩa trong tệp này (class/interface/enum/record), để nơi khác tra cứu ngược extends/implements
    java_refs = []    # Tên ngắn được tham chiếu của extends/implements — chuỗi thượng nguồn (sửa lớp cha/interface → tra cứu ngược lớp con)
    if lang == 'py':
        for m in RE_PY_IMPORT.finditer(text):
            module_imports.append(m.group(1) or m.group(2))
    elif lang in ('js', 'ts'):
        for m in RE_JS_REQUIRE.finditer(text):
            module_imports.append(m.group(1))
        for m in RE_JS_IMPORT.finditer(text):
            module_imports.append(m.group(1))
        for m in RE_JS_DYNAMIC_IMPORT.finditer(text):
            module_imports.append(m.group(1))
    elif lang == 'java':
        # Khai báo package không tạo cạnh riêng (quyền sở hữu module được biểu diễn qua cạnh import), ở đây chỉ ghi lại để tham khảo phân giải tên ngắn FQN
        java_pkg = RE_JAVA_PKG.search(text)
        for m in RE_JAVA_IMPORT.finditer(text):
            module_imports.append(m.group(1))
        java_types = [m.group(1) for m in RE_JAVA_TYPE.finditer(text)]
        for rx in (RE_JAVA_EXTENDS, RE_JAVA_IMPLEMENTS):
            for m in rx.finditer(text):
                for part in m.group(1).split(','):
                    # Loại bỏ tiền tố FQN và tham số generic, chỉ giữ lại tên ngắn (ví dụ a.b.Base<T> → Base)
                    name = part.strip().split('.')[-1].split('<')[0].strip()
                    if name and name not in java_refs:
                        java_refs.append(name)
    # Phụ thuộc CSS @import (trỏ tới tệp style khác, phụ thuộc tầng style thực sự)
    css_imports = []
    if rel.endswith(('.css', '.scss', '.less')):
        for m in RE_CSS_IMPORT.finditer(text):
            css_imports.append(m.group(1))
    # Phụ thuộc tài nguyên HTML <link href> / <script src> (stylesheet và script, loại trừ nhiễu như hình ảnh)
    # .php cũng xuất HTML (mẫu CMS thường viết trực tiếp <link>/<script> trong .php)
    html_assets = []
    if rel.endswith(('.php', '.htm', '.html')):
        for m in RE_HTML_LINK.finditer(text):
            if m.group(1).endswith(('.css', '.scss', '.less', '.js', '.jsx',
                                     '.ts', '.tsx', '.mjs', '.cjs')):
                html_assets.append(m.group(1))
        for m in RE_HTML_SCRIPT.finditer(text):
            if m.group(1).endswith(('.js', '.jsx', '.ts', '.tsx', '.mjs', '.cjs')):
                html_assets.append(m.group(1))
    return {'rel': rel, 'includes': includes, 'classes': classes,
            'funcs': funcs, 'calls': calls, 'namespace': namespace,
            'uses': uses, 'tpl_includes': tpl_includes, 'new_fqns': new_fqns,
            'lang': lang, 'module_imports': module_imports, 'tp_imports': tp_imports,
            'css_imports': css_imports, 'html_assets': html_assets,
            'java_types': java_types, 'java_refs': java_refs,
            'decisions': extract_decisions(text, rel)}


def _acquire_lock(root, max_wait=10, stale_timeout=60):
    """Lấy khóa dựng (build lock) để tránh nhiều tiến trình dựng đồng thời.

    Sau khi chờ max_wait giây mà **vẫn chưa lấy được ⇒ trả về False** (bên gọi phải hủy dựng hoặc hạ cấp xuống truy vấn chỉ đọc):
    Cách cài đặt cũ sau khi ngủ đủ max_wait vẫn cưỡng chế ghi tệp khóa ⇒ quá trình dựng >10s chắc chắn xảy ra giữ khóa kép, hai tiến trình
    ghi xen kẽ vào cùng một tmp rồi os.replace nạp nội dung ghi dở, làm hỏng graph.json.
    Khóa quá stale_timeout bị coi là khóa zombie và bị cưỡng chế tiếp quản.
    """
    lock_path = os.path.join(root, '.ai-memory', 'knowledge-graph', '.lock')
    for _ in range(max_wait):
        if os.path.isfile(lock_path):
            try:
                age = time.time() - os.path.getmtime(lock_path)
                if age > stale_timeout:
                    try:
                        os.remove(lock_path)  # Khóa zombie: xóa trước rồi giữ chỗ bằng O_EXCL
                    except OSError:
                        pass
                    break  # Cưỡng chế tiếp quản
            except Exception:
                break
            time.sleep(1)
        else:
            break
    else:
        return False  # Hết thời gian chờ mà khóa vẫn đang bị giữ: cấm ghi cưỡng chế (giữ khóa kép tức là tệp bị ghi dở)
    try:
        os.makedirs(os.path.dirname(lock_path), exist_ok=True)
        # Giữ chỗ nguyên tử O_EXCL: không để lại cửa sổ TOCTOU giữa check-then-write
        fd = os.open(lock_path, os.O_CREAT | os.O_EXCL | os.O_WRONLY)
        with os.fdopen(fd, 'w', encoding='utf-8') as f:
            f.write(str(os.getpid()))
        return True
    except FileExistsError:
        return False
    except Exception:
        return False


def _release_lock(root):
    'Giải phóng khóa dựng (chỉ xóa khóa do chính mình giữ: chỉ xóa khi pid trong nội dung khóa khớp với tiến trình hiện tại).'
    lock_path = os.path.join(root, '.ai-memory', 'knowledge-graph', '.lock')
    try:
        if os.path.isfile(lock_path):
            with open(lock_path, encoding='utf-8') as f:
                holder = f.read().strip()
            if holder == str(os.getpid()):
                os.remove(lock_path)
    except Exception:
        pass


def build(root):
    """Dựng toàn bộ. Trả về (graph, meta, symbols).

    Lấy khóa thất bại (đang bị tiến trình khác giữ) ⇒ ném RuntimeError (bên gọi hạ cấp xuống truy vấn chỉ đọc),
    cấm bỏ qua khóa để tiếp tục ghi (giữ khóa kép ⇒ tệp bị ghi dở). finally đảm bảo giải phóng khóa (không rò rỉ khóa khi có ngoại lệ).
    """
    out_dir = os.path.join(root, '.ai-memory', 'knowledge-graph')
    if not _acquire_lock(root):  # Khóa đồng thời: tránh nhiều tiến trình dựng cùng lúc (khóa zombie quá 60s sẽ bị cưỡng chế tiếp quản)
        raise RuntimeError('knowledge-graph 构建锁被其它进程持有，放弃本次构建')
    try:
        return _build_locked(root, out_dir)
    finally:
        _release_lock(root)


def _build_locked(root, out_dir):
    'Phần thân build có giữ khóa (vòng đời khóa do build() bao bọc).'
    os.makedirs(out_dir, exist_ok=True)
    files = []
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in _EXCLUDE_DIRS
                       and not d.startswith('.')]
        for fn in filenames:
            if fn.endswith(SRC_EXTS):
                files.append(os.path.join(dirpath, fn))
    file_list = [os.path.relpath(p, root).replace(os.sep, '/') for p in files]
    lsp = detect_lsp(root)
    # Quét trước hằng số (hỗ trợ các CMS/framework nội địa ghép đường dẫn bằng tiền tố define()/const)
    CONST_TABLE = {}
    for f, p in sorted(zip(file_list, files)):  # Quét trước hằng số sắp xếp theo rel để tránh kết quả phân giải bị trôi theo thứ tự duyệt khi cùng một hằng có nhiều định nghĩa (B-1)
        try:
            txt = read_text(p)
        except Exception:
            continue
        for nm, val in extract_defines(txt, f).items():
            CONST_TABLE[nm] = val  # Định nghĩa sau ghi đè định nghĩa trước
    extracted = {f: extract_file(p, root, CONST_TABLE) for f, p in zip(file_list, files)}
    COMPOSER = parse_composer(root)

    nodes = {}      # rel -> {type, classes, funcs}
    edges = []      # {from, to, kind}
    edge_keys = set()  # Tập khóa khử trùng cạnh (B-4): khử trùng chính xác theo (from, to, kind) để tránh require lặp lại tạo ra cạnh trùng
    decisions = {}  # Khóa phức hợp "rel::id" -> {id, text, file, line} (phương án A ghi nhớ quyết định: neo @decision)
    symbols = {}    # name -> {file, line} (định nghĩa đầu tiên; nhiều định nghĩa trùng tên xem symbol_dupes)
    symbol_dupes = {}  # name -> [file, ...] (lớp trùng tên định nghĩa ở nhiều tệp: phổ biến trong CMS đa mô-đun, cấm định nghĩa sau ghi đè)
    fqn_symbols = {}  # FQN -> file (lớp có namespace, bao phủ các framework composer)
    dangling = []
    orphan_symbols = []
    include_total = 0
    include_valid = 0

    # Lượt 1: xây dựng bảng ký hiệu (gồm cả FQN có namespace)
    for rel, ex in extracted.items():
        ns = ex['namespace']
        for c in ex['classes']:
            prev = symbols.get(c['name'])
            if prev and prev['file'] != rel:
                symbol_dupes.setdefault(c['name'], [prev['file']]).append(rel)
            elif not prev:
                symbols[c['name']] = {'file': rel, 'line': c['line']}
            if ns:
                fqn_symbols[(ns + '\\' + c['name']).lower()] = rel
        nodes[rel] = {'file': rel, 'classes': [c['name'] for c in ex['classes']],
                      'funcs': ex['funcs']}
        # Neo quyết định (phương án A): trích xuất chú thích @decision, tự động tích lũy theo mã nguồn và tra cứu được xuyên phiên
        for d in ex.get('decisions') or []:
            decisions['%s::%s' % (rel, d['id'])] = {'id': d['id'],
                                                   'text': d['text'], 'file': rel, 'line': d['line']}

    def add_edge_if_exists(rel, target_rel, kind, symbol=None):
        'Nếu đã tồn tại thì thêm cạnh include; nếu không thì ghi nhận treo (không đưa vào đồ thị).'
        nonlocal include_total, include_valid, edge_keys
        # Phân giải chuỗi hằng define() có thể sinh ra đường dẫn tuyệt đối trong dự án → chuẩn hóa về rel tương đối (đảm bảo đồ thị có tính di động và query duyệt được)
        if os.path.isabs(target_rel):
            normed = os.path.normpath(target_rel)  # Thống nhất ký tự phân tách rồi mới kiểm tra thuộc dự án (dấu gạch chéo xuôi/ngược trên Windows)
            if normed.startswith(os.path.abspath(root)):
                target_rel = os.path.relpath(normed, os.path.abspath(root)).replace(os.sep, '/')
            else:
                return  # Đường dẫn tuyệt đối ngoài dự án, không đưa vào đồ thị
        if kind == 'include':
            include_total += 1
        # Đích phải **đã vào đồ thị** (nằm trong nodes): chỉ tồn tại trên đĩa là chưa đủ — .inc/.phtml từng bị
        # SRC_EXTS bỏ sót ⇒ cạnh trỏ tới nút không tồn tại (cạnh-nút không nhất quán, đồ thị con query cũng không nhất quán)
        if (target_rel and target_rel in nodes
                and os.path.exists(os.path.join(root, target_rel))):
            if any(d in target_rel.split('/') for d in _EXCLUDE_DIRS):
                return
            if kind == 'include':
                include_valid += 1
            key = (rel, target_rel, kind)
            if key in edge_keys:
                return
            edge_keys.add(key)
            e = {'from': rel, 'to': target_rel, 'kind': kind}
            if symbol:
                e['symbol'] = symbol
            edges.append(e)
        else:
            dangling.append({'from': rel, 'raw': target_rel, 'resolved': target_rel,
                             'base': 'ns' if kind != 'include' else 'src'})

    # Chỉ mục kiểu Java (chỉ quét tệp Java; **độc lập với bảng ký hiệu PHP `symbols`** để tránh làm nhiễm ngữ nghĩa "chuyên biệt cho PHP")
    # Công dụng: `class A extends Base implements Foo` → tra ngược tệp chứa Base/Foo để tạo cạnh extends (chuỗi thượng nguồn)
    java_type_index = {}
    java_dupes = 0
    for _rel, _ex in extracted.items():
        if _ex.get('lang') != 'java':
            continue
        for _t in _ex.get('java_types') or []:
            if _t in java_type_index and java_type_index[_t] != _rel:
                java_dupes += 1     # Xung đột tên ngắn: giữ mục gặp trước, thà thiếu còn hơn sai (không tạo cạnh mơ hồ)
                continue
            java_type_index[_t] = _rel

    for rel, ex in extracted.items():
        for c in ex['classes']:
            # Cả extends và implements đều tạo cạnh thượng nguồn dạng lớp "extends" (cùng ngữ nghĩa với nhánh Java):
            # implements trước đây đã được trích xuất nhưng không bao giờ tạo cạnh ⇒ "sửa interface tra ngược lớp triển khai" hoàn toàn vô hiệu với PHP
            for kw in ('extends', 'implements'):
                ref = c.get(kw)
                if not ref:
                    continue
                for one in re.split(r'\s*,\s*', ref):
                    one = one.strip()  # Nhóm bắt regex có chứa khoảng trắng ở cuối (`BaseI `), cấm tra cứu trực tiếp bảng ký hiệu
                    if not one:
                        continue
                    tgt = None
                    if '\\' in one:
                        tgt = fqn_symbols.get(one.lower()) or fqn_to_file(one, COMPOSER, root)
                    elif one in symbols and one not in symbol_dupes:
                        tgt = symbols[one]['file']  # Cấm đoán mò khi trùng tên nhiều định nghĩa (thà thiếu còn hơn sai)
                    if tgt:
                        add_edge_if_exists(rel, tgt, 'extends')
        for inc in ex['includes']:
            add_edge_if_exists(rel, inc.replace(os.sep, '/'), 'include')
        # Phân giải import bằng use (cơ chế cốt lõi của framework composer PSR-4)
        for u in ex['uses']:
            fqn = u['fqn']
            tgt = fqn_symbols.get(fqn.lower()) or fqn_to_file(fqn, COMPOSER, root)
            if tgt:
                add_edge_if_exists(rel, tgt, 'use', symbol=fqn)
        # new \Ns\Class / \Ns\Class:: (khởi tạo đối tượng / gọi phương thức tĩnh của lớp framework)
        for fqn in ex['new_fqns']:
            tgt = fqn_symbols.get(fqn.lower()) or fqn_to_file(fqn, COMPOSER, root)
            if tgt and tgt != rel:
                add_edge_if_exists(rel, tgt, 'autoload', symbol=fqn)
        # Import thư viện lớp tường minh qua import()/vendor() của ThinkPHP (TP3/TP5, tài liệu chính thức thinkphp.cn/info/126)
        for func, spec in ex['tp_imports']:
            if func == 'vendor':
                spec = 'Vendor.' + spec  # Bộ định danh vendor() ngầm chứa tiền tố Vendor.
            tgt = resolve_tp_import(spec, root, CONST_TABLE)
            if tgt and tgt != rel:
                add_edge_if_exists(rel, tgt, 'tpimport', symbol=spec)
        # Import module cho các ngôn ngữ ngoài PHP (Django/Flask/Spring/React/Vue/Angular/Next/Nest/Strapi)
        if ex['lang']:
            for spec in ex['module_imports']:
                tgt = resolve_module(spec, ex['lang'], rel, root)
                if tgt and tgt != rel:
                    add_edge_if_exists(rel, tgt, 'import', symbol=spec)
        # Cạnh kế thừa/triển khai trong Java (`class A extends Base implements Foo`) — **cốt lõi của chuỗi thượng nguồn**:
        # Khi sửa lớp cha/interface, `--direction up` có thể truy ngược tất cả lớp con/lớp triển khai (trước đây chỉ có cạnh import, quan hệ kế thừa hoàn toàn không nằm trong đồ thị).
        # Đích phải khớp chỉ mục tích hợp (việc tệp thực sự tồn tại do add_edge_if_exists kiểm tra lại lần hai); thà thiếu còn hơn sai.
        if ex.get('lang') == 'java':
            for ref in ex.get('java_refs') or []:
                tgt = java_type_index.get(ref)
                if tgt and tgt != rel:
                    add_edge_if_exists(rel, tgt, 'extends', symbol=ref)
        # Template {include file=} (phụ thuộc template của EmpireCMS/DedeCMS/Discuz/EyouCMS)
        for tpl in ex['tpl_includes']:
            trel = os.path.normpath(tpl.lstrip('/'))
            if not (trel.startswith('/') or re.match(r'^[A-Za-z]:', trel)):
                trel = os.path.normpath(os.path.join(os.path.dirname(rel), trel))
            add_edge_if_exists(rel, trel.replace(os.sep, '/'), 'template')
        # Phụ thuộc CSS @import (xếp tầng style, trỏ tới tệp stylesheet khác)
        for imp in ex['css_imports']:
            trel = os.path.normpath(os.path.join(os.path.dirname(rel), imp.lstrip('/')))
            add_edge_if_exists(rel, trel.replace(os.sep, '/'), 'cssimport')
        # Phụ thuộc tài nguyên HTML <link href> / <script src> (stylesheet và script)
        for a in ex['html_assets']:
            if a.startswith(('/', 'http://', 'https://', '//', '#', 'data:')):
                continue  # Đường dẫn tuyệt đối/liên kết ngoài không đưa vào đồ thị dự án
            trel = os.path.normpath(os.path.join(os.path.dirname(rel), a))
            add_edge_if_exists(rel, trel.replace(os.sep, '/'), 'asset')
        for call in ex['calls']:
            # Cạnh gọi xuyên tệp (chỉ tạo khi ký hiệu đích được định nghĩa ở nơi khác; cấm đoán nếu có nhiều định nghĩa trùng tên)
            if (call in symbols and call not in symbol_dupes
                    and symbols[call]['file'] != rel):
                key = (rel, symbols[call]['file'], 'calls')
                if key not in edge_keys:
                    edge_keys.add(key)
                    edges.append({'from': rel, 'to': symbols[call]['file'],
                                  'kind': 'calls', 'symbol': call})
        # Cạnh neo quyết định (dùng để hiển thị trong graph.md; query chuyển sang lọc decisions từ tập tệp đồ thị con, không duyệt cạnh này).
        # Khử trùng lặp qua edge_keys: các @decision trùng id trước đây từng tạo cạnh trùng và làm nhiễu đồ thị con.
        for d in ex.get('decisions') or []:
            key = (rel, 'decision:%s::%s' % (rel, d['id']), 'decision')
            if key in edge_keys:
                continue
            edge_keys.add(key)
            edges.append({'from': rel, 'to': key[1], 'kind': 'decision'})

    # Phát hiện ký hiệu mồ côi (chỉ cảnh báo, không phán quyết): ký hiệu đã định nghĩa nhưng không được extends/use/calls nào tham chiếu
    referenced = set()
    for ex in extracted.values():
        for c in ex['classes']:
            if c.get('extends'):
                referenced.add(c['extends'].lstrip('\\').split('\\')[-1].lower())
        for u in ex['uses']:
            referenced.add(u.split('\\')[-1].lower())
        for call in ex['calls']:
            referenced.add(call.lower())
    seen_orphan = set()
    for name, loc in symbols.items():
        short = name.split('\\')[-1].lower()
        if short not in referenced:
            key = (loc['file'], loc.get('line', 0), short)
            if key not in seen_orphan:
                seen_orphan.add(key)
                orphan_symbols.append({'name': name, 'file': loc['file'], 'line': loc.get('line', 0)})

    graph = {'nodes': nodes, 'edges': edges, 'decisions': decisions}
    meta = {
        'built_at': __import__('datetime').datetime.now().isoformat(),
        'tool_version': '1.0.0',
        'root': root,
        'file_hashes': {f: file_hash(os.path.join(root, f)) for f in file_list},
        'file_mtimes': {f: _safe_mtime(os.path.join(root, f)) for f in file_list},
        'lsp_available': lsp,
        'accuracy_report': {
            'edges_total': len(edges),
            # Cạnh decision trỏ tới nút giả `decision:` (không phải tệp trên đĩa), cấm tính vào tiêu chí hợp lệ
            # (cài đặt cũ coi chúng là cạnh không hợp lệ ⇒ edges_valid luôn nhỏ hơn total, chỉ số thấp giả gây hiểu lầm)
            'edges_valid': len([e for e in edges
                                if e['kind'] != 'decision' and os.path.exists(
                                    os.path.join(root, e['to']))]) if edges else 0,
            'edges_dangling': len(dangling),
            'symbols_total': len(symbols),
            'symbols_resolved': len(symbols),
            'java_types_indexed': len(java_type_index),
            'java_type_dupes': java_dupes,
            'symbols_orphan': len(orphan_symbols),
            'decisions_total': len(decisions),
            'static_coverage': round(include_valid / include_total, 3) if include_total else 1.0,
            'include_total': include_total,
            'include_valid': include_valid,
            'lsp_available': lsp,
        },
        'dangling_edges': dangling,
        'orphan_symbols': orphan_symbols,
        # Nhiều định nghĩa trùng tên ký hiệu (phân giải extends/calls đã bỏ qua khi gặp nhập nhằng; truy vấn vẫn trả về định nghĩa đầu tiên —
        # truy vấn nhiều ứng viên là cải tiến về sau, ở đây trước hết đảm bảo khả năng quan sát)
        'symbol_conflicts': symbol_dupes,
        'script_hash': file_hash(os.path.abspath(__file__)),
        # Hash của composer.json: nếu ánh xạ autoload thay đổi thì bắt buộc phải xây dựng lại (cạnh extends/use phụ thuộc vào ánh xạ PSR-4)
        'composer_hash': file_hash(os.path.join(root, 'composer.json'))
            if os.path.isfile(os.path.join(root, 'composer.json')) else None,
    }
    # Ghi nguyên tử (quy ước ghi nguyên tử)
    _atomic_write(os.path.join(out_dir, 'graph.json'), graph)
    _atomic_write(os.path.join(out_dir, 'meta.json'), meta)
    _atomic_write(os.path.join(out_dir, 'symbols.json'), symbols)
    _write_markdown(os.path.join(out_dir, 'graph.md'), graph, root)
    print(f"[GRAPH-ACCURACY] 有效边 {meta['accuracy_report']['edges_valid']} / "
          f"悬空 {meta['accuracy_report']['edges_dangling']}（已剔除）/ "
          f"include解析率 {meta['accuracy_report']['static_coverage']} / LSP: "
          f"{','.join(k for k, v in lsp.items() if v) or 'none'}")
    _release_lock(root)
    return graph, meta, symbols


def _atomic_write(path, obj):
    # Tên tmp kèm pid: dùng tên cố định `x.json.tmp` sẽ khiến hai tiến trình ghi xen kẽ vào cùng một tmp,
    # sau os.replace sẽ nạp nội dung ghi dở ⇒ hỏng graph.json (lớp bảo vệ thứ hai ngoài lock)
    tmp = '%s.%d.tmp' % (path, os.getpid())
    payload = json.dumps(obj, ensure_ascii=False, indent=2)
    with open(tmp, 'w', encoding='utf-8') as f:
        f.write(payload)
    try:
        os.replace(tmp, path)
    except OSError:
        # Khi đích bị chiếm dụng tức thời (đánh chỉ mục/quét), lùi về ghi đè trực tiếp và dọn dẹp tệp tạm
        with open(path, 'w', encoding='utf-8') as f:
            f.write(payload)
        try:
            os.remove(tmp)
        except OSError:
            pass


def _write_markdown(path, graph, root):
    'Chế độ dự phòng cho người dùng của graph.md (agent không nạp, chỉ là khung xem dự phòng cho người).'
    lines = ['# 项目结构图谱（人类可读兜底，agent 不加载）', '']
    for rel, n in graph['nodes'].items():
        lines.append(f"- {rel}  [classes: {', '.join(n['classes']) or '-'}]")
    lines.append('')
    lines.append('## 边')
    for e in graph['edges']:
        lines.append(f"- {e['from']} --{e['kind']}--> {e['to']}")
    decisions = graph.get('decisions', {})
    if decisions:
        lines.append('')
        lines.append('## 决策')
        for _dk, _dv in decisions.items():
            lines.append(f"- {_dv['file']}:{_dv.get('line', 0)} @decision {_dv['id']}: {_dv['text']}")
    with open(path, 'w', encoding='utf-8') as f:
        f.write('\n'.join(lines))


def query(graph, meta, symbols, root, q, direction='both', depth=2, all_cycles=False, max_nodes=80):
    """Giao diện truy vấn + phát hiện chu trình, trả về đồ thị con đã cắt tỉa.

    all_cycles: False=chỉ phát hiện chu trình trong bao đóng khả đạt theo direction (nhất quán với "chỉ cảnh báo đồ thị con đã duyệt",
    down=bao đóng phụ thuộc / up=bao đóng bị phụ thuộc không vượt ranh giới của nhau); True=chạy DFS có hướng phát hiện chu trình trên toàn đồ thị, cảnh báo toàn cục phụ thuộc vòng ở mọi truy vấn
    (--direction down cũng báo được chu trình giữa các phần phụ thuộc). Hành vi mặc định không đổi, không làm hỏng E2E-8.
    """
    # Điểm vào phân giải
    entry = None
    if q in graph['nodes']:
        entry = q
    elif q in symbols:
        entry = symbols[q]['file']
        # Nhiều định nghĩa trùng tên: symbols.json chỉ chứa định nghĩa đầu tiên, phải báo liệt kê các ứng viên còn lại (cấm âm thầm chỉ trả về một)
        for _f in (meta or {}).get('symbol_conflicts', {}).get(q, []):
            print(f"[GRAPH-QUERY] 符号 {q} 同名多定义，另一定义在: {_f}（边解析已跳过歧义名）")
    else:
        # Thử khớp theo tên tệp
        for rel in graph['nodes']:
            if rel.endswith('/' + q) or rel == q:
                entry = rel
                break
    if not entry:
        print(f"[GRAPH-QUERY] 符号索引缺失：{q}（返回空子图，未做全图扫描）")
        return {'nodes': {}, 'edges': [], 'cycle': 0}

    # Xây dựng danh sách kề (theo direction) + gom nhóm kind của cạnh song song (giữ nguyên mọi kind có cùng from→to), khử trùng lặp (from,to) để tránh duyệt lặp.
    adj = {'up': {}, 'down': {}}
    edge_kind_map = {}  # (from,to) -> danh sách toàn bộ kind của cạnh có hướng này (gom nhóm cạnh song song)
    seen_pair = set()
    for e in graph['edges']:
        # Cạnh decision trỏ tới nút giả `decision:`: cấm đưa vào danh sách kề (duyệt sẽ ghi các nút không tồn tại trong nodes
        # vào đồ thị con, gây lệch cạnh-nút); chuyển sang lọc trực tiếp decisions từ tập tệp đồ thị con
        if e['kind'] == 'decision':
            continue
        key = (e['from'], e['to'])
        if key not in seen_pair:
            seen_pair.add(key)
            if e['to'] not in adj['down'].setdefault(e['from'], []):
                adj['down'][e['from']].append(e['to'])
            if e['from'] not in adj['up'].setdefault(e['to'], []):
                adj['up'][e['to']].append(e['from'])
        edge_kind_map.setdefault(key, [])
        if e['kind'] not in edge_kind_map[key]:
            edge_kind_map[key].append(e['kind'])

    MAX_NODES = max_nodes  # Giới hạn cứng ngân sách nút (tiết kiệm token: tránh bùng nổ 2 bước nhảy ở mô-đun trung tâm)
    visited = set()    # Tập nút đã đưa vào đồ thị con (dùng để lọc khi hợp nhất decisions)
    subgraph_nodes = {}
    subgraph_edges = []
    cycles = [0]
    seen_cycle = set()  # Khử trùng lặp cạnh chu trình theo (from,to), chỉ giữ một cạnh («mỗi chu trình chỉ giữ một cạnh»)
    # Phát hiện chu trình: đếm cạnh ngược bằng DFS độc lập trên đồ thị có hướng (down), tách khỏi hướng truy vấn, đảm bảo bất biến ②③①:
    # ② Cạnh ngược phải khép kín theo hướng authored (down), cấm cạnh ngược giả do both/up đi ngược trúng tổ tiên (dương tính giả ở DAG hình thoi);
    # ① Tự khuyên A→A trong DFS có hướng chỉ đếm 1 lần (chế độ both cũ có A ở cả kề up/down nên đếm thành 2).
    # Phạm vi = bao đóng khả đạt theo direction (không chỉ tập down của entry), nếu không up/both sẽ bỏ sót chu trình thuần thượng nguồn của entry.
    def _reachable(entry, direction):
        dirs = []
        if direction in ('up', 'both'):
            dirs.append('up')
        if direction in ('down', 'both'):
            dirs.append('down')
        seen = {entry}
        stack = [entry]
        while stack:
            u = stack.pop()
            for dr in dirs:
                for v in adj[dr].get(u, []):
                    if v not in seen:
                        seen.add(v)
                        stack.append(v)
        return seen

    def detect_cycles(starts, allowed):
        vis = set(); st = set(); pairs = []
        def dfs(u):
            vis.add(u); st.add(u)
            for v in adj['down'].get(u, []):
                if v not in allowed:      # Không vượt ra ngoài phạm vi duyệt truy vấn, tránh tính cả chu trình hạ nguồn ngoài phạm vi
                    continue
                if v in st:
                    pairs.append((u, v))   # u→v khép chu trình theo hướng authored
                elif v not in vis:
                    dfs(v)
            st.discard(u)
        for s in starts:
            if s not in vis:
                dfs(s)
        return pairs
    # Chế độ phát hiện chu trình toàn cục: điểm xuất phát/phạm vi = toàn bộ nút đồ thị (không bị giới hạn bởi bao đóng direction); mặc định = bao đóng duyệt
    if all_cycles:
        cyc_scope = set(graph['nodes'])
    else:
        cyc_scope = _reachable(entry, direction)
    # Sắp xếp điểm xuất phát: thứ tự lặp set thay đổi theo PYTHONHASHSEED, số cạnh ngược của đồ thị có hướng không bất biến theo thứ tự DFS
    # ⇒ Hai lần truy vấn cùng dự án có thể cho số đếm cycle khác nhau (tất định sau khi sắp xếp)
    cyc_pairs = detect_cycles(sorted(cyc_scope), cyc_scope)
    cyc_set = set(cyc_pairs)
    cycles[0] = len(cyc_pairs)

    # BFS mở rộng theo số bước nhảy tối thiểu: DFS cũ + visited toàn cục sẽ đóng băng nút đi tới trước qua đường dài,
    # khiến láng giềng khả đạt qua đường ngắn hơn không được mở rộng tiếp ⇒ depth=N không còn là bao đóng N bước nhảy (số chu trình do detect_cycles xuất độc lập).
    expanded_at = {}  # node -> độ sâu nhỏ nhất đã mở rộng (chỉ mở rộng lại khi tới bằng đường ngắn hơn, tránh bùng nổ đưa vào hàng đợi lặp)
    import collections as _collections
    queue = _collections.deque([(entry, 0, None, None)])
    while queue:
        node, d, came_from, came_dir = queue.popleft()
        if d >= expanded_at.get(node, depth + 1):
            continue  # Không phải đường tới ngắn hơn: không mở rộng lại
        expanded_at[node] = d
        visited.add(node)
        if node in graph['nodes']:
            subgraph_nodes[node] = graph['nodes'][node]
        if d >= depth or len(subgraph_nodes) >= MAX_NODES:
            continue
        dirs = []
        if direction in ('up', 'both'):
            dirs.append('up')
        if direction in ('down', 'both'):
            dirs.append('down')
        for dr in dirs:
            for nxt in adj[dr].get(node, []):
                # Trong chế độ both, "duyệt ngược lại chính cạnh vừa đi qua" là chu trình giả (A→B rồi up quay lại A);
                # chỉ bỏ qua khi nxt==came_from và dr!=came_dir. Chu trình 2 nút thật có hai hướng giống nhau (dr==came_dir), không phải chu trình giả.
                if nxt == came_from and dr != came_dir:
                    continue
                # Chỉ «cạnh ngược thật của DFS đồ thị có hướng» (node,nxt)∈cyc_set mới tính là chu trình; đích của cạnh hình thoi/lặp
                # dù đã visited nhưng không phải cạnh ngược down → không tính.
                if dr == 'down' and (node, nxt) in cyc_set:
                    # Bổ sung nút tổ tiên được cạnh chu trình tham chiếu vào đồ thị con (chịu ràng buộc ngân sách, tránh vượt giới hạn cứng MAX_NODES)
                    if nxt in graph['nodes'] and len(subgraph_nodes) < MAX_NODES:
                        subgraph_nodes.setdefault(nxt, graph['nodes'][nxt])
                        visited.add(nxt)
                    if (node, nxt) not in seen_cycle:
                        seen_cycle.add((node, nxt))
                        subgraph_edges.append({'from': node, 'to': nxt,
                                               'kind': 'cycle'})
                    continue
                # Cạnh song song: lấy toàn bộ kind của (node,nxt) hoặc (nxt,node), xuất từng cạnh một (không ghi đè)
                kinds = edge_kind_map.get((node, nxt)) or edge_kind_map.get(
                    (nxt, node)) or ['include']
                for k in kinds:
                    subgraph_edges.append({'from': node, 'to': nxt, 'kind': k})
                if nxt in graph['nodes'] and len(subgraph_nodes) < MAX_NODES:
                    subgraph_nodes.setdefault(nxt, graph['nodes'][nxt])
                    visited.add(nxt)
                queue.append((nxt, d + 1, node, dr))
    if cycles[0]:
        print(f"[GRAPH-CYCLE] 检测到 {cycles[0]} 个环（已在子图中折叠）")
    # Hợp nhất bộ nhớ quyết định (phương án A): trả về kèm các neo @decision liên kết với tập tệp đồ thị con (visited),
    # truy vấn đồ thị liên phiên sẽ thấy ngay «mã trông ra sao + vì sao viết vậy». query không phụ thuộc vào duyệt cạnh decision (tránh bùng nổ).
    subgraph_decisions = []
    for _dk, _dv in graph.get('decisions', {}).items():
        if _dv.get('file') in visited:
            subgraph_decisions.append(_dv)
    return {'nodes': subgraph_nodes, 'edges': subgraph_edges, 'cycle': cycles[0],
            'decisions': subgraph_decisions,
            # Tập cặp cạnh chu trình (dùng để lấy hợp khi gộp nhiều điểm vào; khi một điểm vào thì len == cycle)
            'cycle_pairs': [list(p) for p in sorted(cyc_set)]}


def _graph_files_present(root):
    'B1: Kiểm tra bộ ba đồ thị (graph/meta/symbols) có đầy đủ không. Nếu thiếu bất kỳ thành phần nào → điểm vào query phải dựng lại để tránh lỗi khi open.'
    kg = os.path.join(root, '.ai-memory', 'knowledge-graph')
    return all(os.path.isfile(os.path.join(kg, f))
               for f in ('graph.json', 'meta.json', 'symbols.json'))


def need_rebuild(root):
    """Độ mới: so sánh mtime + hash nội dung.

    Trả về (stale, changed_files):
    - changed_files: tập hợp đường dẫn tương đối của các tệp đã thay đổi (gợi ý tăng dần), None nghĩa là cần build lại toàn bộ
      (trường hợp không thể xử lý tăng dần như nâng cấp script/thay đổi composer.json/xóa tệp/thiếu artifact).
    Lưu ý: ngay cả khi trả về changed_files, build vẫn extract toàn bộ — do phụ thuộc toàn cục vào CONST_TABLE
    (sửa define trong A.php sẽ ảnh hưởng đến việc phân giải include trong B.php), extract tăng dần rủi ro quá cao, để dành cho v2.
    """
    meta_path = os.path.join(root, '.ai-memory', 'knowledge-graph', 'meta.json')
    if not os.path.exists(meta_path):
        return True, None
    try:
        with open(meta_path, encoding='utf-8') as f:
            meta = json.load(f)
    except Exception:
        return True, None
    changed_files = set()
    current_rels = set()  # B3: Ghi lại các tệp nguồn hiện có, phát hiện "xóa"
    mtimes = meta.get('file_mtimes', {})  # Lọc trước bằng mtime chi phí thấp: nếu mtime không đổi thì nội dung chắc chắn không đổi
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in _EXCLUDE_DIRS
                       and not d.startswith('.')]
        for fn in filenames:
            if fn.endswith(SRC_EXTS):
                p = os.path.join(dirpath, fn)
                rel = os.path.relpath(p, root).replace(os.sep, '/')
                current_rels.add(rel)
                # mtime khớp (khi bản cũ không có file_mtimes thì mtimes={} → fallback sang md5 toàn bộ)
                if rel in mtimes and mtimes[rel] == _safe_mtime(p):
                    continue
                h = file_hash(p)
                if rel not in meta.get('file_hashes', {}) or meta['file_hashes'][rel] != h:
                    changed_files.add(rel)
    # B3: Tệp được ghi trong meta không còn trong cây hiện tại (đã bị xóa) → không thể xử lý tăng dần, trả về None
    if set(meta.get('file_hashes', {})) - current_rels:
        return True, None
    # Phiên bản script/composer.json thay đổi: không thể xử lý tăng dần, trả về None
    if meta.get('script_hash') != file_hash(os.path.abspath(__file__)):
        return True, None
    cj = os.path.join(root, 'composer.json')
    if os.path.isfile(cj):
        if file_hash(cj) != meta.get('composer_hash'):
            return True, None
    elif meta.get('composer_hash') is not None:
        return True, None
    return len(changed_files) > 0, changed_files


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--root', default=os.getcwd())
    ap.add_argument('--query', help='File hoặc symbol điểm vào, phân tách nhiều giá trị bằng dấu phẩy để hợp nhất đồ thị con')
    ap.add_argument('--direction', default='both', choices=['up', 'down', 'both'])
    ap.add_argument('--depth', type=int, default=2)
    ap.add_argument('--rebuild', action='store_true', help='Bắt buộc build lại toàn bộ')
    ap.add_argument('--no-rebuild', action='store_true',
                    help='Bỏ qua kiểm tra độ mới, tái sử dụng trực tiếp đồ thị đã cache (chỉ dùng khi truy vấn liên tiếp và chắc chắn đồ thị còn mới)')
    ap.add_argument('--all-cycles', action='store_true',
                    help='Phát hiện chu trình toàn cục: chạy DFS toàn đồ thị cho mọi truy vấn để cảnh báo phụ thuộc vòng (không bị giới hạn bởi bao đóng --direction), mặc định tắt')
    ap.add_argument('--exclude', default=None,
                    help='Bổ sung thư mục loại trừ (phân tách bằng dấu phẩy), gộp vào danh sách loại trừ mặc định + .graphignore')
    ap.add_argument('--max-nodes', type=int, default=80,
                    help='Giới hạn cứng số node cho đồ thị con truy vấn (mặc định 80, tránh bùng nổ ở module trung tâm)')
    ap.add_argument('--selftest', action='store_true',
                    help='运行内置 E2E 自检（删文件无悬挂边 + 改文件过期判定），不改交付物；'
                         '退出码 0=全过 / 1=断言失败 / 2=跳过(INCOMPLETE) / 3=-O 剥离断言')
    args = ap.parse_args()
    root = os.path.abspath(args.root)
    # Khởi tạo tập loại trừ khi chạy (gộp mặc định + .graphignore + --exclude)
    _EXCLUDE_DIRS.clear()
    _EXCLUDE_DIRS.update(load_exclude_dirs(root, args.exclude))
    if args.selftest:
        import tempfile as _tf
        import shutil as _shutil
        if not __debug__:
            # -O sẽ loại bỏ toàn bộ assert: tự kiểm tra suy biến thành chỉ in log và luôn thoát mã 0, cấm cho qua
            print('[SELFTEST][INCOMPLETE] Đang chạy với python -O (assert đã bị loại bỏ), tự kiểm tra không đáng tin cậy: từ chối thông qua')
            sys.exit(3)
        # B-3: Chạy trên bản sao để tránh đụng vào sản phẩm gốc của người dùng (bản cũ sẽ rename/ghi đè tệp gốc)
        work = _tf.mkdtemp(prefix='kg_selftest_')
        try:
            if os.path.abspath(work).lower().startswith(os.path.abspath(root).lower() + os.sep):
                print('[SELFTEST][INCOMPLETE] 临时目录落在项目内（TEMP/TMP 指向项目目录），'
                      '为避免递归复制已跳过；请把 TEMP/TMP 指到项目外后重跑')
                sys.exit(2)
            _shutil.copytree(root, work, dirs_exist_ok=True,
                             ignore=_shutil.ignore_patterns(
                                 '.ai-memory', '.codebuddy', '.git',
                                 # Phải loại trừ các thư mục phụ thuộc/artifact lớn: nếu chỉ bỏ qua 3 mục thì với Laravel/Node
                                 # vendor/node_modules sẽ bị sao chép toàn bộ, khiến selftest vượt quá giới hạn
                                 '*vendor*', 'node_modules', 'dist', 'build',
                                 'target', '__pycache__', '.cache', 'runtime'))
            kg = os.path.join(work, '.ai-memory', 'knowledge-graph')
            def load():
                return (json.load(open(os.path.join(kg, 'graph.json'), encoding='utf-8')),
                        json.load(open(os.path.join(kg, 'meta.json'), encoding='utf-8')),
                        json.load(open(os.path.join(kg, 'symbols.json'), encoding='utf-8')))
            build(work)
            g, m, s = load()
            # E2E-5: Kiểm thử hồi quy symbol giả trong chú thích (phòng lỗi chú thích của build_graph, ERR-006).
            # Tạo PHP fixture tối thiểu: symbol thật + symbol giả trong chú thích/mã chết, assert sau khi build
            # symbols.json không chứa symbol giả, edges không chứa cạnh extends/calls giả trỏ tới symbol giả.
            # Phải đặt trước điểm trả về sớm của victim (dự án không dùng include sẽ thoát sớm), đảm bảo mọi dự án đều chạy assert này.
            fx_dir = os.path.join(work, '__kg_phantom_fixture__')
            os.makedirs(fx_dir, exist_ok=True)
            fx = os.path.join(fx_dir, 'phantom.php')
            with open(fx, 'w', encoding='utf-8') as _f:
                _f.write(
                    "<?php\n"
                    "// class KgTestPhantomCls extends RealClass\n"   # Lớp giả trong chú thích dòng
                    "// KgTestPhantomHelper::go();\n"                 # Lời gọi tĩnh giả trong chú thích dòng
                    "/* class KgTestPhantomDead {} */\n"              # Lớp giả trong chú thích khối
                    "class RealClass {}\n"                        # Lớp thật
                    "function realFunc() {}\n"                    # Hàm thật
                    "$o = new RealClass();\n"                     # Khởi tạo đối tượng thật
                    "RealClass::const();\n"                       # Lời gọi tĩnh thực tế
                )
            build(work)
            g5, _, s5 = load()
            phantom_names = ('KgTestPhantomCls', 'KgTestPhantomDead', 'KgTestPhantomHelper')
            # Chỉ kiểm chứng các symbols của chính tệp fixture: build() sẽ quét chính build_graph.py,
            # chuỗi literal fixture nhúng trong mã nguồn của nó chứa `class Xxx` sẽ bị RE_CLASS trích xuất nhầm,
            # nên phải lọc theo tệp sở hữu để tránh dương tính giả do tự quét gây ra (không phải lỗi mã nguồn).
            fx_rel = '__kg_phantom_fixture__/phantom.php'
            fx_syms = [n for n, loc in s5.items()
                       if isinstance(loc, dict) and loc.get('file') == fx_rel]
            phantom_syms = [n for n in phantom_names if n in fx_syms]
            print('[E2E-5] Ký hiệu giả khớp:', phantom_syms, '(kỳ vọng [])')
            assert not phantom_syms, '[E2E-5] 注释伪符号未过滤: %s' % phantom_syms
            # Ký hiệu thật phải được giữ lại (tránh strip cắt nhầm mã hợp lệ). Phải kiểm chứng fx_syms của chính tệp fixture thay vì s5 toàn cục:
            # build() sẽ tự quét chính nó (.py), `class RealClass` trong chuỗi fixture nhúng từng bị RE_CLASS trích xuất nhầm vào s5 làm dự phòng,
            # dùng s5 toàn cục sẽ khiến assertion này "pass giả" — ngay cả khi ký hiệu thật của fixture bị tước nhầm, s5 vẫn còn ký hiệu trùng tên.
            assert 'RealClass' in fx_syms, '[E2E-5] fixture 真实符号 RealClass 被误剥（fx_syms 缺失）'
            # edges không được chứa symbol trỏ tới ký hiệu giả (extends/calls/autoload đều khớp qua symbols, nếu ký hiệu giả không có trong bảng thì sẽ không có cạnh giả)
            phantom_edges = [e for e in g5['edges']
                             if e.get('symbol') in phantom_names]
            print('[E2E-5] Cạnh giả trỏ tới ký hiệu giả:', len(phantom_edges), '(kỳ vọng 0)')
            assert not phantom_edges, '[E2E-5] 存在指向注释伪符号的假边'
            print('[E2E-5] Đạt: đã lọc ký hiệu giả trong comment, giữ lại ký hiệu thật')
            # E2E-6: strip_php_comments phải giữ nguyên ký tự xuống dòng (cùng nhóm ERR-006), nếu không số dòng của ký hiệu thật sẽ bị đẩy lên và định vị thay đổi bị sai lệch.
            _s6_in = (
                "<?php\n"
                "class A {}\n"        # line 2
                "/* multi\n"          # line 3
                "   line comment\n"    # line 4
                "*/\n"                # line 5
                "class B {}\n"        # line 6 (sau khi strip vẫn phải nằm ở dòng 6)
            )
            _s6_out = strip_php_comments(_s6_in)
            _s6_nl_in = _s6_in.count('\n')
            _s6_nl_out = _s6_out.count('\n')
            print('[E2E-6] Số dòng xuống dòng đầu vào/đầu ra:', _s6_nl_in, '/', _s6_nl_out, '(kỳ vọng bằng nhau)')
            assert _s6_nl_out == _s6_nl_in, \
                '[E2E-6] 块注释删除内部换行致行号位移：去 %d 行' % (_s6_nl_in - _s6_nl_out)
            assert 'class B' in _s6_out, '[E2E-6] 真实符号 B 被块注释误吞'
            print('[E2E-6] Đạt: đã giữ nguyên xuống dòng bên trong block comment, số dòng không bị dịch chuyển')
            # E2E-7: Cô lập ngôn ngữ khi trích xuất ký hiệu (issue-2). Tệp không phải PHP không được bị regex PHP trích xuất nhầm; tệp PHP vẫn phải trích xuất bình thường.
            _py_f = os.path.join(work, '__kg_lang_iso__.py')
            with open(_py_f, 'w', encoding='utf-8') as _f:
                _f.write("class FakeCls:\n    x = new RealCls()\n")
            _js_f = os.path.join(work, '__kg_lang_iso__.js')
            with open(_js_f, 'w', encoding='utf-8') as _f:
                _f.write("class KgTestPhantomCls { go() { this.helper() } }\n")
            _php_f = os.path.join(work, '__kg_lang_iso__.php')
            with open(_php_f, 'w', encoding='utf-8') as _f:
                _f.write("<?php\nclass RealPhpCls {}\n")
            _ex_py = extract_file(_py_f, work)
            _ex_js = extract_file(_js_f, work)
            _ex_php = extract_file(_php_f, work)
            _py_classes = [c['name'] for c in _ex_py['classes']]
            _js_classes = [c['name'] for c in _ex_js['classes']]
            print('[E2E-7] .py trích xuất nhầm class:', _py_classes, '(kỳ vọng [])')
            print('[E2E-7] .js trích xuất nhầm class:', _js_classes, '(kỳ vọng [])')
            assert not _py_classes, '[E2E-7] .py 被误抽 PHP 符号: %s' % _py_classes
            assert not _js_classes, '[E2E-7] .js 被误抽 PHP 符号: %s' % _js_classes
            # Trích xuất PHP không bị vô hiệu hóa lây (hồi quy: cổng chặn non-PHP không được làm ảnh hưởng nhầm PHP)
            _php_classes = [c['name'] for c in _ex_php['classes']]
            assert 'RealPhpCls' in _php_classes, \
                '[E2E-7] PHP 真实类未被抽取（门禁误伤）: %s' % _php_classes
            print('[E2E-7] Đạt: không trích xuất nhầm non-PHP, vẫn giữ trích xuất PHP')
            # E2E-8: Kiểm thử hồi quy ba bảo toàn cho phát hiện chu trình (hay sai nhất trong lịch sử, bảo toàn karpathy + ERR-004):
            # ① Đếm không trùng không sót ② Hướng duyệt khớp với tính có hướng của cạnh ③ Cạnh song song không bị nhân đôi.
            # Dựng trực tiếp dict đồ thị rồi gọi query() (không cần tạo tệp), bao phủ 7 trường hợp (DAG hình thoi/chu trình 3/chu trình đôi 2/tự khuyên/cạnh song song/chu trình 3(up)/chu trình ngược dòng(up)).
            def _mk_g(nodes, edges):
                return {'nodes': {n: {} for n in nodes},
                        'edges': [{'from': a, 'to': b, 'kind': 'include'} for a, b in edges]}
            _cyc_cases = [
                # (name, nodes, edges, direction, expect_cycle)  — xem kỳ vọng tại bất biến karpathy
                ('菱形DAG(both)', ['A', 'B', 'C', 'D'],
                 [('A', 'B'), ('A', 'C'), ('B', 'D'), ('C', 'D')], 'both', 0),   # Bất biến ②: duyệt ngược gặp tổ tiên không được tính là chu trình
                ('真实3环(both)', ['A', 'B', 'C'],
                 [('A', 'B'), ('B', 'C'), ('C', 'A')], 'both', 1),                # Bất biến ①②
                ('互环2(both)', ['A', 'B'],
                 [('A', 'B'), ('B', 'A')], 'both', 1),                            # Bất biến ①②
                ('自环(both)', ['A'], [('A', 'A')], 'both', 1),                   # Bất biến ①: bản triển khai cũ đếm 2, phải là 1
                ('平行边(both)', ['A', 'B'],
                 [('A', 'B'), ('A', 'B')], 'both', 0),                            # Bất biến ③: cạnh song song không nhân đôi
                ('真实3环(up)', ['A', 'B', 'C'],
                 [('A', 'B'), ('B', 'C'), ('C', 'A')], 'up', 1),                  # Bất biến ②: chế độ up vẫn phải phát hiện được chu trình thực
                ('上游环(up)', ['X', 'Y', 'Z'],
                 [('Y', 'X'), ('Y', 'Z'), ('Z', 'Y')], 'up', 1),                  # Bất biến ②: chu trình Y↔Z thuần thượng nguồn của entry phải được phát hiện (entry không nằm trên chu trình)
            ]
            for _cn, _nd, _ed, _dir, _exp in _cyc_cases:
                _gr = _mk_g(_nd, _ed)
                _r = query(_gr, {}, {}, work, _nd[0], direction=_dir, depth=5)
                print('[E2E-8] %s số chu trình: %s (kỳ vọng %s)' % (_cn, _r['cycle'], _exp))
                assert _r['cycle'] == _exp, \
                    '[E2E-8] %s 环数=%s 期望 %s（守恒违反）' % (_cn, _r['cycle'], _exp)
            print('[E2E-8] Đạt: cả ba bất biến phát hiện chu trình (không trùng không sót/nhất quán hướng/cạnh song song không nhân đôi) đều thỏa mãn')
            # E2E-9: Cờ bật/tắt phát hiện chu trình toàn cục (cải tiến 1). Đồ thị A↔B tạo chu trình, A→X (X là nút đích hạ nguồn);
            # entry=X --direction down mặc định chỉ duyệt bao đóng {X} → 0 chu trình; --all-cycles chạy DFS toàn đồ thị → trúng A↔B → 1 chu trình.
            _g9 = _mk_g(['A', 'B', 'X'], [('A', 'B'), ('B', 'A'), ('A', 'X')])
            _r9_def = query(_g9, {}, {}, work, 'X', direction='down', depth=5, all_cycles=False)
            print('[E2E-9] Mặc định(down,entry=X) số chu trình: %s (kỳ vọng 0)' % _r9_def['cycle'])
            assert _r9_def['cycle'] == 0, '[E2E-9] 默认模式误报闭包外环: %s' % _r9_def['cycle']
            _r9_all = query(_g9, {}, {}, work, 'X', direction='down', depth=5, all_cycles=True)
            print('[E2E-9] Toàn cục(--all-cycles,down,entry=X) số chu trình: %s (kỳ vọng 1)' % _r9_all['cycle'])
            assert _r9_all['cycle'] == 1, '[E2E-9] 全局模式漏报全图环: %s' % _r9_all['cycle']
            print('[E2E-9] Đạt: cờ phát hiện chu trình toàn cục có hiệu lực và không làm hỏng hành vi bao đóng mặc định')
            # E2E-10: Chuỗi thượng nguồn Java (cạnh extends/implements) — sửa lớp cha/interface có thể truy ngược ra lớp con/lớp triển khai.
            # Ba bước khẳng định: ① trích xuất kiểu và tham chiếu kế thừa ② dựng đồ thị thực tế sinh cạnh extends ③ truy ngược ngữ nghĩa query up.
            _jdir = os.path.join(work, '__kg_java_fixture__')
            os.makedirs(_jdir, exist_ok=True)
            _jfx = (
                ('Base.java', "package p;\npublic class Base {}\n"),
                ('Foo.java', "package p;\npublic interface Foo {}\n"),
                ('A.java', "package p;\npublic class A extends Base implements Foo {}\n"),
            )
            for _n, _src in _jfx:
                with open(os.path.join(_jdir, _n), 'w', encoding='utf-8') as _f:
                    _f.write(_src)
            _ex_a = extract_file(os.path.join(_jdir, 'A.java'), work)
            _ex_base = extract_file(os.path.join(_jdir, 'Base.java'), work)
            print('[E2E-10] Trích xuất kiểu A.java:', _ex_a['java_types'], '(kỳ vọng [A])')
            print('[E2E-10] Tham chiếu kế thừa A.java:', _ex_a['java_refs'], '(kỳ vọng chứa Base/Foo)')
            assert _ex_a['java_types'] == ['A'], '[E2E-10] Java 类型未抽取: %s' % _ex_a['java_types']
            assert 'Base' in _ex_a['java_refs'] and 'Foo' in _ex_a['java_refs'], \
                '[E2E-10] extends/implements 未抽取: %s' % _ex_a['java_refs']
            assert _ex_base['java_types'] == ['Base'], '[E2E-10] Base 类型未抽取'
            _g10, _m10, _s10 = build(work)
            _e10 = [e for e in _g10['edges']
                    if e.get('kind') == 'extends' and e['from'].endswith('__kg_java_fixture__/A.java')]
            print('[E2E-10] Cạnh extends Java sinh ra khi dựng đồ thị:', _e10, '(kỳ vọng 2 cạnh)')
            assert len(_e10) == 2, '[E2E-10] Java 继承边未进图: %s' % _e10
            _g10q = {'nodes': {'x/A.java': {}, 'x/Base.java': {}, 'x/Foo.java': {}},
                     'edges': [{'from': 'x/A.java', 'to': 'x/Base.java', 'kind': 'extends'},
                               {'from': 'x/A.java', 'to': 'x/Foo.java', 'kind': 'extends'}]}
            _r10 = query(_g10q, {}, {}, work, 'x/Base.java', direction='up', depth=2)
            print('[E2E-10] Truy vấn thượng nguồn Base:', sorted(_r10['nodes'].keys()), '(kỳ vọng chứa x/A.java)')
            assert 'x/A.java' in _r10['nodes'], '[E2E-10] 改父类反查不到子类（上游链断裂）'
            print('[E2E-10] Đạt: trích xuất, tạo cạnh Java extends/implements và truy ngược thượng nguồn đều bình thường')
            # E2E-11: Trích xuất chú thích @decision (phương án A hoàn thiện bộ nhớ quyết định). Tạo PHP fixture chứa @decision,
            # sau khi build khẳng định graph['decisions'] chứa quyết định đó, edges chứa cạnh decision, và query(fixture) trả về decisions chứa mục đó.
            # Lưu ý: chuỗi fixture dùng phép nối để tránh mã nguồn build_graph.py chứa trực tiếp chuỗi con "@decision" liên tiếp (nếu không quá trình tự quét sẽ trích xuất nhầm nhiễu).
            _dec_marker = "@" + "decision"
            _dfx_dir = os.path.join(work, '__kg_decision_fixture__')
            os.makedirs(_dfx_dir, exist_ok=True)
            _dfx = os.path.join(_dfx_dir, 'decision.php')
            with open(_dfx, 'w', encoding='utf-8') as _f:
                _f.write("<?php\n" + "// " + _dec_marker +
                          " DEC-T1 为何选A：兼容性约束放弃B\n" + "class R1 {}\n")
            build(work)
            _g11, _, _ = load()
            _dfx_rel = '__kg_decision_fixture__/decision.php'
            _d11 = _g11.get('decisions', {})
            _d11_hits = [k for k, v in _d11.items()
                         if v.get('file') == _dfx_rel and v.get('id') == 'DEC-T1']
            print('[E2E-11] Trích xuất khớp quyết định:', _d11_hits, '(kỳ vọng khác rỗng)')
            assert _d11_hits, "[E2E-11] @decision 未抽取进 graph['decisions']"
            _d11_edges = [e for e in _g11['edges']
                          if e.get('kind') == 'decision' and e['from'] == _dfx_rel]
            print('[E2E-11] Cạnh decision:', len(_d11_edges), '(kỳ vọng 1)')
            assert len(_d11_edges) == 1, '[E2E-11] decision 边未进图: %s' % _d11_edges
            _r11 = query(_g11, {}, {}, work, _dfx_rel, direction='both', depth=2)
            print('[E2E-11] query trả về decisions:', _r11.get('decisions'), '(kỳ vọng chứa DEC-T1)')
            assert any(d.get('id') == 'DEC-T1' for d in _r11.get('decisions', [])), \
                '[E2E-11] query 未合并返回决策'
            print('[E2E-11] Đạt: trích xuất @decision + cạnh quyết định + hợp nhất query đều bình thường')
            # E2E-12: Quyết định được lưu giữ theo mã qua các phiên (không phụ thuộc vào việc agent ghi). Sau khi xóa artifact đồ thị và dựng lại, quyết định vẫn còn.
            _kg_path = os.path.join(work, '.ai-memory', 'knowledge-graph')
            assert os.path.isdir(_kg_path), '[E2E-12] 图谱目录缺失'
            _ok12 = False
            for _i12 in range(3):
                try:
                    _shutil.rmtree(_kg_path)
                    _ok12 = True
                    break
                except OSError:
                    time.sleep(0.3)
            if not _ok12:
                print('[E2E-12][INCOMPLETE] Artifact đồ thị đang bị chiếm dụng nên không thể xóa, bỏ qua kiểm tra tính lưu giữ khi dựng lại (sản phẩm bàn giao gốc không bị sửa đổi)')
                sys.exit(2)
            build(work)
            _g12, _, _ = load()
            _d12 = _g12.get('decisions', {})
            _d12_hits = [k for k, v in _d12.items()
                         if v.get('file') == _dfx_rel and v.get('id') == 'DEC-T1']
            print('[E2E-12] Quyết định khớp sau khi dựng lại:', _d12_hits, '(kỳ vọng khác rỗng == lưu giữ xuyên phiên)')
            assert _d12_hits, '[E2E-12] 重建后决策丢失（未随代码保留）'
            print('[E2E-12] Đạt: quyết định tự động được lưu giữ theo mã qua các phiên')
            # E2E-3: Chọn một tệp nguồn thực tế đang được phụ thuộc, xóa đi, sau khi dựng lại thì các cạnh phụ thuộc của nó không được còn sót lại (cạnh treo đã bị loại bỏ)
            victim = None
            for e in g['edges']:
                if e['kind'] == 'include' and os.path.exists(os.path.join(work, e['to'])):
                    victim = e['to']
                    break
            if not victim:
                # Dự án không dùng include PHP/JS (thuần import/use, đồ thị rỗng, v.v.) không có victim khả dụng:
                # Ghi nhận INCOMPLETE và kết thúc với mã thoát 2 (cấm return để báo đạt giả).
                print('[SELFTEST][INCOMPLETE] 跳过 E2E-3/4：当前目录图谱无 include 边'
                      '（非 PHP/JS include 项目），无法构造 victim')
                sys.exit(2)
            dependents = [e['from'] for e in g['edges'] if e['to'] == victim]
            print('[E2E-3] Phụ thuộc vào', victim, '— số tệp:', len(dependents))
            bak = os.path.join(work, victim) + '.baktest'
            os.rename(os.path.join(work, victim), bak)
            build(work)
            g2, _, _ = load()
            hanging = [e for e in g2['edges'] if e['to'] == victim]
            print('[E2E-3] Cạnh treo sau khi xóa:', len(hanging), '(kỳ vọng 0)')
            assert not hanging, '[E2E-3] 删除后残留悬挂边: %s' % hanging
            os.rename(bak, os.path.join(work, victim))
            # E2E-4: Sửa một tệp thực tế, need_rebuild phải báo stale
            orig = open(os.path.join(work, victim), encoding='utf-8', errors='ignore').read()
            open(os.path.join(work, victim), 'a', encoding='utf-8').write('\n// e2e touch\n')
            stale, changed_info = need_rebuild(work)
            cnt = len(changed_info) if changed_info else '全量'
            print('[E2E-4] Lỗi thời sau khi chỉnh sửa:', stale, 'Số tệp thay đổi:', cnt, '(kỳ vọng True/>0)')
            assert stale and changed_info, \
                '[E2E-4] 编辑后 need_rebuild 未报过期（stale=%s changed=%s）' % (stale, changed_info)
            open(os.path.join(work, victim), 'w', encoding='utf-8').write(orig)
            print('[SELFTEST] Hoàn tất (sản phẩm bàn giao gốc không bị sửa đổi; bản sao được dọn dẹp bởi finally)')
            sys.exit(0)
        finally:
            # Tranh chấp giải phóng handle trên Windows: một lần gọi rmtree(ignore_errors=True) có thể âm thầm bỏ sót tệp,
            # thử lại 3 lần để dự phòng (cấm âm thầm để sót bản sao toàn dự án gây tốn dung lượng đĩa)
            for _try in range(3):
                _shutil.rmtree(work, ignore_errors=True)
                if not os.path.isdir(work):
                    break
                time.sleep(0.3)
        sys.exit(0)
    kg_dir = os.path.join(root, '.ai-memory', 'knowledge-graph')

    # Khởi động lạnh / Độ mới (độ mới)
    if args.rebuild:
        build(root)
        # `--rebuild --query x` hành vi cũ chỉ rebuild và âm thầm bỏ qua truy vấn ⇒ bên gọi hiểu nhầm là đã nhận được kết quả;
        # Chỉ kết thúc tại đây nếu không có --query; nếu có thì tiếp tục theo nhánh truy vấn
        if not args.query:
            return
    if args.query:
        if args.no_rebuild and _graph_files_present(root):
            print('[GRAPH-USED-CACHE] Bỏ qua kiểm tra độ mới, dùng lại đồ thị đã cache')
        else:
            stale, changed_info = need_rebuild(root)
            # B1: meta.json còn nhưng thiếu graph.json/symbols.json (bị xóa nhầm/hỏng) → dù mã nguồn không đổi vẫn phải rebuild,
            # nếu không bên dưới gọi trực tiếp open(graph.json) sẽ ném FileNotFoundError và crash.
            if stale or not _graph_files_present(root):
                if changed_info:
                    preview = ', '.join(sorted(changed_info)[:5])
                    suffix = '…' if len(changed_info) > 5 else ''
                    print(f"[GRAPH-STALE] {len(changed_info)} 个文件变更：{preview}{suffix}，正在重建…")
                else:
                    print('[GRAPH-STALE] Đồ thị đã cũ (thiếu artifact/nâng cấp script/thay đổi composer.json), đang rebuild toàn bộ…')
                build(root)  # Trích xuất lại toàn bộ để đảm bảo độ chính xác (extract tăng dần để lại cho v2 do rủi ro phụ thuộc CONST_TABLE)
            else:
                print('[GRAPH-FRESH] Đồ thị còn mới')
        with open(os.path.join(kg_dir, 'graph.json'), encoding='utf-8') as f:
            graph = json.load(f)
        with open(os.path.join(kg_dir, 'meta.json'), encoding='utf-8') as f:
            meta = json.load(f)
        with open(os.path.join(kg_dir, 'symbols.json'), encoding='utf-8') as f:
            symbols = json.load(f)
        # P1: Gộp đồ thị con từ nhiều điểm vào (phân tách bằng dấu phẩy). Gộp decisions có khử trùng lặp theo (file,id) (bản cũ bỏ qua toàn bộ);
        # edges khử trùng lặp theo (from,to,kind); cycle lấy hợp các cặp cạnh tạo chu trình (cấm cộng dồn giữa các điểm vào gây tính trùng).
        merged = {'nodes': {}, 'edges': [], 'cycle': 0, 'decisions': []}
        seen_edges = set()
        seen_decisions = set()
        cycle_pairs = set()
        for q in args.query.split(','):
            q = q.strip()
            if not q:
                continue
            sub = query(graph, meta, symbols, root, q, args.direction, args.depth,
                        args.all_cycles, args.max_nodes)
            merged['nodes'].update(sub['nodes'])
            for e in sub['edges']:
                k = (e['from'], e['to'], e['kind'])
                if k in seen_edges:
                    continue
                seen_edges.add(k)
                merged['edges'].append(e)
            for d in sub.get('decisions', []):
                dk = (d.get('file'), d.get('id'))
                if dk in seen_decisions:
                    continue
                seen_decisions.add(dk)
                merged['decisions'].append(d)
            # Số chu trình lấy **hợp** các cặp cạnh chu trình của từng điểm vào (cấm cộng tổng giữa các điểm vào: đồ thị con dùng chung sẽ bị cộng trùng)
            for p in sub.get('cycle_pairs', []):
                cycle_pairs.add((p[0], p[1]))
        merged['cycle'] = len(cycle_pairs)
        print(json.dumps(merged, ensure_ascii=False))
        return
    # Mặc định: build toàn bộ
    build(root)


if __name__ == '__main__':
    main()
