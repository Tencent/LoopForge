#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse hook (GLOBAL): Kiểm tra "mức nội dung" trước khi ghi (kênh duy nhất gửi được cảnh báo tới Agent).

Bối cảnh: Mọi mã thoát của PostToolUse đều không truyền stdout về lại Agent; chỉ có
exit 2 (deny) của PreToolUse mới trả stdout về cho Agent làm lý do từ chối. Vì vậy các kiểm tra
"bắt buộc phải biết trước khi ghi" được đặt tại đây. Hạng mục kiểm tra đồng bộ theo lằn ranh đỏ bảo mật / tương thích PHP 8 / quy chuẩn lập trình / chất lượng mã.

Phạm vi kiểm tra:
  A. Lỗi cú pháp PHP: chỉ khi content bắt đầu bằng `<?` (tệp hoàn chỉnh) mới ghi tệp tạm để chạy php -l,
     khớp Parse error → chặn.
  B. Dư lượng gỡ lỗi: content / khóa đoạn mã (new_string / new_str v.v.) chứa lời gọi hàm gỡ lỗi dạng xuất kết quả → chặn.
  C. Tổ hợp bảo mật: chỉ khớp khi **hàm nguy hiểm + nguồn đầu vào người dùng (superglobal) kết hợp trực tiếp** (xem SEC_PATTERNS),
     không xét theo tên hàm trần —— giảm mạnh báo nhầm.
  D. Ngôn ngữ/Quy chuẩn: tương thích PHP8 (short tag/khóa mảng trần/hàm lỗi thời), cấm kỵ hiệu năng (SELECT *),
     thông tin xác thực mã hóa cứng và log chứa biến nhạy cảm, BOM, superglobal đưa thẳng vào chuỗi SQL, bổ ngữ `/e`,
     `extract()` nhận superglobal, XSS phản xạ.

Giải thích phạm vi báo nhầm:
  - `replace_in_file` / `Edit` chỉ thấy đoạn mã mới (các khóa `new_string` / `new_str` v.v.) → không đụng mã có sẵn;
  - `write_to_file` thấy **toàn văn bản** content → nếu ghi đè tệp đã có, toàn văn bản chứa mã cũ,
    **vẫn có thể vướng cách viết có sẵn**. Vì vậy giữ lại van thoát hiểm `hook-allow`, đồng thời các mục bảo mật thống nhất dùng
    "mẫu tổ hợp" (yêu cầu hàm nguy hiểm và nguồn đầu vào người dùng cùng xuất hiện) để giảm báo nhầm xuống mức thấp nhất.

Miễn trừ/Van thoát hiểm:
  1. Đích không phải .php → cho qua; 2. Nội dung chứa dấu hiệu hook-allow → cho qua;
  3. Không có sẵn php hoặc gặp bất kỳ ngoại lệ nào → cho qua (fail-open, tuyệt đối không chặn nhầm).

Mã thoát: khớp → 2 (từ chối và trả lý do về Agent); ngược lại 0.

Lưu ý: Tệp này cố ý không để xuất hiện nguyên văn tên hàm gỡ lỗi dạng xuất / hàm nguy hiểm (luôn ghép chuỗi tạo thành),
    vừa tránh phần mềm diệt virus xóa nhầm theo heuristic, vừa tránh hook này tự chặn chính mình khi được ghi lại.
"""
import sys
import os
import json
import re
import shutil
import subprocess
import tempfile

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

TARGET_EXT = ".php"
ALLOW_MARK = "hook-allow"
# Hợp các khóa nội dung (chịu lỗi khác tên trường giữa các host): nhóm Write truyền toàn văn, nhóm Edit/replace truyền đoạn mới.
# Chỉ nhận `new_str` sẽ khiến `Edit` (old_string/new_string) của Claude Code / CodeBuddy không lấy được
# nội dung → whole rỗng → hook này âm thầm cho qua, toàn bộ lớp kiểm tra trước khi ghi mất tác dụng (nhóm ERR: thiếu cấu hình tên khóa).
CONTENT_KEYS = ("content", "text")
NEW_STR_KEYS = ("new_string", "new_str", "newText", "new_text")


def _first(ti, keys):
    'Lấy giá trị chuỗi khác rỗng đầu tiên theo thứ tự; bỏ qua kiểu không phải chuỗi (dict/list/None) để tránh lỗi .strip ở tầng sau.'
    for k in keys:
        v = ti.get(k)
        if isinstance(v, str) and v:
            return v
    return ""


# Ghép chuỗi tạo mẫu: văn bản tệp không chứa tên hàm hoàn chỉnh. Tên hàm PHP không phân biệt hoa thường và cho phép khoảng trắng
# (cách khớp chuỗi con cũ bỏ sót toàn bộ `Var_Dump (`/`PRINT_R (`) — thống nhất biên dịch trước regex IGNORECASE
DEBUG_PATTERNS = (
    re.compile(r"var_\s*dump\s*\(", re.IGNORECASE),
    re.compile(r"print_\s*r\s*\(", re.IGNORECASE),
    re.compile(r"var_\s*export\s*\(", re.IGNORECASE),
)
# Tên hiển thị tương ứng từng vị trí với bảng trên: giá trị trả về cho Agent phải là tên hàm, không phải mã nguồn regex
# (cài đặt cũ join trực tiếp `p.pattern`, khi bị chặn chỉ thấy `var_\s*dump\s*\(`, không thể dựa vào đó sửa mã).
DEBUG_LABELS = ("var_dump(", "print_r(", "var_export(")

# --- C. Mẫu tổ hợp an toàn: chỉ khớp khi kết hợp trực tiếp "hàm nguy hiểm + nguồn đầu vào người dùng (superglobal)" ---
# Cố ý loại trừ ba nhóm XSS (dạng echo), template injection và nối chuỗi SQL — chúng gây cảnh báo giả rộng trên mã hiện có,
# và mang ngữ nghĩa "xuất/truy vấn" chứ không phải "ghi mã nguy hiểm", nên tách riêng sang kiểm tra cấp tham số ở C8/C6.
_USER = r"\$_(?:GET|POST|REQUEST|COOKIE)\b"
SEC_PATTERNS = [
    ("FILE_INCLUDE", re.compile(
        r"(?:include|require|include_once|require_once)\s*\(?\s*"
        r"(?:" + _USER + r"|\$[a-z_]\w*\s*\.\s*" + _USER + r")", re.IGNORECASE),
     "文件包含直接使用用户输入（LFI/RFI）"),
    ("RFI_SSRF", re.compile(
        r"(?:include|require|include_once|require_once)\s*\(?\s*['\"]https?://",
        re.IGNORECASE),
     "include/require 远程 URL（RFI/SSRF）"),
    ("CODE_EXEC", re.compile(
        r"(?:ev" + r"al|assert)\s*\(\s*(?:" + _USER
        + r"|ba" + r"se64_decode\s*\(\s*\$_|" + _USER + r")", re.IGNORECASE),
     "代码执行：动态执行函数直接接用户输入"),
    ("CMD_EXEC", re.compile(
        r"(?:sys" + r"tem|exec|passthru|shell_" + r"exec|popen|proc_open)\s*\(\s*"
        r"(?:" + _USER + r"|\$[a-z_]\w*\s*\(\s*" + _USER + r")", re.IGNORECASE),
     "命令执行：命令函数直接接用户输入"),
    ("FILE_UPLOAD", re.compile(
        r"move_uploaded_file\s*\([^,]+,\s*"
        r"(?:" + _USER + r"|\$[a-z_]\w*\s*\.\s*" + _USER + r")", re.IGNORECASE),
     "上传落地路径含用户输入"),
    ("DESERIALIZE", re.compile(
        r"un" + r"serialize\s*\(\s*(?:" + _USER + r"|file_get_contents\s*\(\s*\$_"
        r"|" + _USER + r")", re.IGNORECASE),
     "反序列化直接处理用户输入（可致 RCE）"),
    ("SSRF", re.compile(
        r"(?:file_get_contents|curl_exec|fopen|readfile)\s*\(\s*"
        r"(?:" + _USER + r"|\$[a-z_]\w*\s*\.\s*" + _USER + r")", re.IGNORECASE),
     "SSRF/任意文件读取：URL 含用户输入"),
    ("XXE", re.compile(
        r"(?:simplexml_load_string|DOMDocument|XMLReader|xml_parse)\s*\(\s*"
        r"(?:" + _USER + r"|\$[a-z_]\w*\s*\.\s*" + _USER + r")", re.IGNORECASE),
     "XML 解析器直接接用户输入（XXE）"),
    ("FILE_WRITE", re.compile(
        r"(?:file_put_contents|fwrite|fputs)\s*\(\s*"
        r"(?:" + _USER + r"|\$[a-z_]\w*\s*\.\s*" + _USER + r")", re.IGNORECASE),
     "任意文件写入：路径含用户输入"),
]


def scan_security(text):
    """Quét từng dòng tổ hợp "hàm nguy hiểm + nguồn đầu vào người dùng" (bỏ qua dòng chú thích), trả về danh sách mô tả các mục khớp.

    Tách chú thích khối qua một nguồn duy nhất `LC.strip_block_comments`: cài đặt cũ chỉ nhận ký hiệu chú thích ở đầu dòng,
    nên dòng mã nguy hiểm bên trong chú thích khối (`/*\\nsystem(...);\\n*/`) sẽ bị chặn nhầm.
    """
    out = []
    for i, line in LC.strip_block_comments(text):
        s = line.strip()
        if (s.startswith("//") or s.startswith("#") or s.startswith("*")
                or s.startswith("/*")):
            continue
        for rid, rx, msg in SEC_PATTERNS:
            if rx.search(line):
                out.append("安全风险 [%s] 行 %d：%s（安全红线）" % (rid, i, msg))
                break  # Mỗi dòng chỉ báo một lần
    return out

# Giao thức dò tìm tệp thực thi PHP (dùng chung giao thức với lint_on_write.py):
# Nghiêm cấm hardcode một đường dẫn duy nhất; phân giải theo chuỗi ưu tiên để dùng được khi đổi máy/đổi user/đa nền tảng.
_WIN_CANDIDATES = [
    r"F:\BtSoft\php\{ver}\php.exe",
    r"D:\phpstudy\php\{ver}\php.exe",
    r"C:\xampp\php\php.exe",
    r"C:\Program Files\php\php.exe",
]
_MAC_CANDIDATES = [
    "/opt/homebrew/bin/php@{ver}",
    "/usr/local/bin/php@{ver}",
    "/Applications/MAMP/bin/php/php{ver}/bin/php",
]
_LIN_CANDIDATES = [
    "/usr/bin/php{ver}",
    "/usr/local/bin/php{ver}",
    "/opt/php/{ver}/bin/php",
]
_VERSIONS = ["85", "84", "83", "82", "81", "80", "74"]


def resolve_php():
    'Tái sử dụng giao thức dò tìm của lint_on_write.py: PHP_BIN → PHP_xx → PATH → các vị trí phổ biến.'
    env = os.environ.get("PHP_BIN")
    if env and os.path.isfile(env):
        return env
    for ver in _VERSIONS:
        envv = os.environ.get("PHP_" + ver)
        if envv and os.path.isfile(envv):
            return envv
    p = shutil.which("php")
    if p:
        return p
    for tpl in _WIN_CANDIDATES + _MAC_CANDIDATES + _LIN_CANDIDATES:
        for ver in _VERSIONS:
            cand = tpl.format(ver=ver)
            if os.path.isfile(cand):
                return cand
    return None


def php_syntax_error(content):
    'Chạy php -l trên toàn bộ nội dung PHP; trả về tóm tắt lỗi; trả về None nếu php không khả dụng hoặc không có lỗi.'
    php = resolve_php()
    if not php:
        return None
    tmp = None
    try:
        fd, tmp = tempfile.mkstemp(suffix=".php")
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as f:
            f.write(content)
        # Timeout của tiến trình con phải thấp hơn timeout nền tảng (hooks.json đăng ký 15s), chừa khoảng dự phòng khởi động trình thông dịch;
        # giá trị cũ 20s > 15s ⇒ hook bị nền tảng ngắt, kiểm tra bị bỏ qua âm thầm
        r = subprocess.run([php, "-l", tmp], capture_output=True, text=True, timeout=10)
        out = (r.stdout or "") + (r.stderr or "")
        if "Parse error" in out or "Errors parsing" in out:
            for ln in out.splitlines():
                if "Parse error" in ln or "Errors parsing" in ln:
                    # Ẩn đường dẫn tệp tạm khi trả kết quả để tránh nhầm lẫn với tệp đích
                    return ln.strip().replace(tmp, "<待写入内容>")
            return "Parse error"
        return None
    except Exception:
        return None
    finally:
        if tmp:
            try:
                os.remove(tmp)
            except OSError:
                pass


# --- C2. Tương thích PHP8 (quy tắc lấy từ php8_compat.py, đồng bộ tương thích PHP 8) ---
# Không thêm \b sau `=`: sau `=` của `<?= $x ?>` là khoảng trắng hoặc `$`, không có ranh giới từ; thêm \b sẽ nhận nhầm thẻ echo ngắn thành short tag
PHP8_SHORT_TAG = re.compile(r'<\?(?!php\b|xml\b|=)', re.IGNORECASE)
PHP8_BARE_KEY = re.compile(r'\$\w+\[([A-Za-z_][A-Za-z0-9_]*)\]')
PHP8_BAD_FUNCS = [
    (re.compile(r'\beach\s*\('), "each()"),
    (re.compile(r'create' + r'_function\s*\('), "create_function()"),
    (re.compile(r'\bget_magic_quotes_gpc\s*\('), "get_magic_quotes_gpc()"),
]
PHP8_NULL_COALESCE = re.compile(
    r'(!\s*\$\w+\s*\?\?)'              # !$x ??
    r'|(\?\?\s*[\'"]{0,2}\s*\.\s*\$?\w)'  # ?? '' . $b
)
PHP8_DQ_NULL = re.compile(r'"[^"]*\{\$[^}]*?\?\?[^}]*?\}[^"]*"')
PHP8_CLASS_EXISTS = re.compile(r'\bclass_exists\s*\(\s*[\'"][\\\\\w]+[\'"]\s*\)')
PHP8_FETCH1 = re.compile(r'\bfetch1\s*\((?:[^()]|\([^()]*\))*\)\s*\?\?')

# --- C3. SELECT * (đồng bộ quy tắc cấm hiệu năng chất lượng mã; quy tắc lấy từ select_star.py) ---
SELECT_STAR_RE = re.compile(r"select\s+\*", re.IGNORECASE)

# --- C4. Thông tin xác thực hardcode / log chứa biến nhạy cảm (đồng bộ lằn ranh bảo mật và che dữ liệu; quy tắc lấy từ secret_scan.py, ghép chuỗi tránh bị phần mềm diệt virus chặn) ---
CREDS_RE = re.compile(
    "(pass" + "word|pass" + "_word|pass" + "wd|pwd|api" + "_key|sec" + "ret|"
    "tok" + "en|access" + "_key|db" + "pass|db" + "_pass)"
    r"\s*=\s*[\"'][^\"']{4,}[\"']"
)
LOG_FN_RE = re.compile("(?:error" + "_log|sys" + "log|file" + "_put_contents)")
SENS_VAR_RE = re.compile("(?:pass" + "word|tok" + "en|sec" + "ret|phone|mobile|api" + "_key)")

BOM_CHAR = "\ufeff"


def scan_text_rules(text):
    'Quét từng dòng các quy tắc tương thích PHP8 / hiệu năng / thông tin xác thực (bỏ qua dòng chú thích), trả về danh sách mô tả.'
    out = []
    for i, line in enumerate(text.splitlines(), start=1):
        s = line.strip()
        if (s.startswith("//") or s.startswith("#") or s.startswith("*")
                or s.startswith("/*")):
            continue
        if PHP8_SHORT_TAG.search(line):
            out.append("行 %d：短标签 <? 须改 <?php（PHP 8 兼容）" % i)
        for mk in PHP8_BARE_KEY.finditer(line):
            key = mk.group(1)
            if key.isupper() or key.lower() in ("true", "false", "null"):
                continue
            out.append("行 %d：裸数组键 $arr[%s] 须加引号（PHP 8 兼容）" % (i, key))
            break
        for rx, name in PHP8_BAD_FUNCS:
            if rx.search(line):
                out.append("行 %d：已废弃函数 %s（PHP 8 兼容）" % (i, name))
        if SELECT_STAR_RE.search(line):
            out.append("行 %d：SELECT * 裸查询，须显式列名（代码质量）" % i)
        if CREDS_RE.search(line):
            out.append("行 %d：疑似硬编码明文凭证（安全红线）" % i)
        elif LOG_FN_RE.search(line) and SENS_VAR_RE.search(line):
            out.append("行 %d：日志/写入可能含敏感变量（安全红线与脱敏）" % i)
    if PHP8_NULL_COALESCE.search(text):
        out.append("?? 优先级陷阱（!$x??'' 或 $a??''.$b），须用 empty()/加括号（PHP 8 兼容）")
    if PHP8_DQ_NULL.search(text):
        out.append("双引号内 {$var??''} 存在解析歧义（PHP 8 兼容）")
    if PHP8_CLASS_EXISTS.search(text):
        out.append("class_exists() 缺第二参数（PHP 8 兼容）")
    if PHP8_FETCH1.search(text):
        out.append("fetch1() 返回 false 时 ?? 不拦截，须用 ?: []（PHP 8 兼容）")
    return out


# --- C6. SQL injection (**chỉ bao gồm nhóm "superglobal đi thẳng vào chuỗi SQL"**; kiểu quen dùng của framework như
# nối chuỗi / nội suy nháy kép không tính — đó là phong cách sẵn có, chặn lại sẽ làm tắc thay đổi bình thường. Đồng bộ lằn ranh bảo mật) ---
SQL_KEYWORDS = (
    r"(?:SELECT\s|INSERT\s+INTO|UPDATE\s|DELETE\s+FROM|DROP\s+TABLE|"
    r"ALTER\s+TABLE|CREATE\s+TABLE|UNION\s+SELECT|TRUNCATE\s+TABLE|"
    r"REPLACE\s+INTO|LOAD\s+DATA\s+INFILE|LOAD\s+DATA\s+LOCAL\s+INFILE|"
    r"INTO\s+OUTFILE|INTO\s+DUMPFILE|GRANT\s|REVOKE\s|CALL\s)"
)
SQL_INJECT = re.compile(
    r'["\'][^"\']*' + SQL_KEYWORDS
    + r'[^"\']*\$_(?:GET|POST|REQUEST|COOKIE)\s*\[',
    re.IGNORECASE,
)

# --- C6b. Facade truy vấn CMS + chuỗi + superglobal (bao phủ tầng truy cập dữ liệu CMS phổ biến, có thể bổ sung theo nhu cầu) ---
CMS_SQL_QUERY = re.compile(
    r"(?:empire->query|empire->fetch|db->query|db->fetchAll)\s*\(\s*"
    r"[\"'][^\"']*\$_(?:GET|POST|REQUEST)\b", re.IGNORECASE)
# ⚠ Không được dùng `.*?`: sẽ khớp vượt ra ngoài dấu ngoặc kép tới dạng `"..." . intval($_GET['id'])`
# cách viết **đã được bọc ép kiểu số ở ngoài chuỗi** (kiểm chứng thực tế là báo nhầm). `[^"']*` giới hạn việc khớp trong cùng một chuỗi.
DEDESQL_QUERY = re.compile(
    r"dsql->(?:ExecuteNoneQuery|Execute|GetOne)\s*\(\s*"
    r"[\"'][^\"']*\$_(?:GET|POST|REQUEST)\b", re.IGNORECASE)

# --- C9. Thực thi mã qua modifier `/e` (PHP<7; regex đã siết chặt để tránh báo nhầm chữ e thông thường. Khớp tương thích PHP 8) ---
PREG_E_EXEC = re.compile(
    r"preg_replace\s*\(\s*['\"]([/#~|%!@;,^]).*?\1[a-z]*e['\"]", re.IGNORECASE)

# --- C7. extract() nhận biến siêu toàn cục (không nên xuất hiện trong mã mới, khớp lằn ranh đỏ bảo mật) ---
EXTRACT_UNTRUST = re.compile(
    r"\bext" + r"ract\s*\(\s*\$(?:_(?:POST|GET|REQUEST|COOKIE|FILES|SERVER|ENV)\b)",
    re.IGNORECASE,
)

# --- C8. XSS phản chiếu (echo/print + biến siêu toàn cục chưa escape; **miễn trừ cấp tham số**, khớp lằn ranh đỏ bảo mật) ---
XSS_REFLECT = re.compile(
    r"(?:echo|print|printf)\b[^;]{0,80}\$_(?:GET|POST|REQUEST)\b", re.IGNORECASE)
ESCAPE_NAMES = {"htmlspecialchars", "htmlentities", "strip_tags", "esc_html",
                "esc_attr", "esc_url", "esc_js", "wp_kses",
                "sanitize_text_field", "e"}
_USER_RE = re.compile(r"\$_(?:GET|POST|REQUEST|COOKIE|SERVER)\b", re.IGNORECASE)


def _wrapped_at(line, pos, names):
    'Dữ liệu nhập của người dùng tại vị trí pos có được bọc bởi lời gọi hàm trong names hay không (tìm ngoặc mở chưa đóng về bên trái).'
    depth = 0
    i = pos - 1
    while i >= 0:
        c = line[i]
        if c == ")":
            depth += 1
        elif c == "(":
            if depth == 0:
                j = i - 1
                while j >= 0 and line[j] in " \t":
                    j -= 1
                k = j
                while k >= 0 and (line[k].isalnum() or line[k] == "_"):
                    k -= 1
                return line[k + 1:j + 1].lower() in names
            depth -= 1
        i -= 1
    return False


def _xss_exempt(line, span):
    'Chỉ miễn trừ khi **tất cả** dữ liệu nhập của người dùng trong span đều được bọc bởi hàm escape (nếu chỗ khác trên cùng dòng chưa bọc vẫn báo).'
    start, end = span
    pos = [m.start() for m in _USER_RE.finditer(line) if start <= m.start() < end]
    if not pos:
        return False
    return all(_wrapped_at(line, p, ESCAPE_NAMES) for p in pos)


def scan_sec_ext(text):
    """Quét từng dòng phát hiện SQL injection / extract / XSS phản chiếu (bỏ qua dòng chú thích).

    Tách bỏ chú thích khối qua nguồn duy nhất `LC.strip_block_comments` (`/*` trong chuỗi không tính là mở chú thích,
    mã theo sau trên cùng dòng đóng chú thích vẫn được giữ lại để quét).
    """
    out = []
    for i, line in LC.strip_block_comments(text):
        s = line.strip()
        if (s.startswith("//") or s.startswith("#") or s.startswith("*")
                or s.startswith("/*")):
            continue
        if SQL_INJECT.search(line):
            out.append("行 %d：SQL 注入——用户输入直接进入 SQL 字符串，须参数绑定（安全红线）" % i)
        elif CMS_SQL_QUERY.search(line) or DEDESQL_QUERY.search(line):
            out.append("行 %d：CMS SQL 注入——DB 查询方法拼接用户输入（安全红线）" % i)
        elif PREG_E_EXEC.search(line):
            out.append("行 %d：preg_replace 使用 /e 修饰符，PHP<7 可致代码执行（PHP 8 兼容）" % i)
        if EXTRACT_UNTRUST.search(line):
            out.append("行 %d：extract() 接超全局数组，禁止处理不可信输入（安全红线）" % i)
        m = XSS_REFLECT.search(line)
        if m and not _xss_exempt(line, m.span()):
            out.append("行 %d：反射型 XSS——未转义输出用户输入，须 htmlspecialchars()（安全红线）" % i)
    return out


MAX_DIFF_BYTES = 1024 * 1024  # Vượt giới hạn thì lùi về toàn văn bản, tránh việc đọc tệp lớn làm chậm thao tác ghi


def new_lines_of(ti, path):
    """Trích xuất "văn bản mới thêm lần này" — chỉ kiểm tra phần thêm mới, tránh coi mã tồn đọng cũ là vấn đề mới khi ghi đè.

    - `replace_in_file` / `Edit` → khóa đoạn mã (`new_string` / `new_str`, v.v., vốn chỉ chứa thay đổi lần này)
    - `write_to_file` và đích **đã tồn tại** → diff với tệp cũ trên đĩa, lấy các dòng `+`
    - `write_to_file` và đích **chưa tồn tại** → toàn bộ `content` (tạo tệp mới)
    Trả về `(văn bản, mô tả, bảng số dòng)`: bảng số dòng là số dòng thực tế của từng dòng mới thêm trong **tệp đích**
    (quy đổi từ header diff hunk; đoạn replace / toàn văn tệp mới là None). Bản cũ bỏ qua số dòng,
    "Dòng N" trong lý do từ chối là thứ tự trong đoạn, Agent dựa vào đó định vị trên tệp đích sẽ tìm sai chỗ.
    Đọc tệp cũ thất bại hoặc vượt giới hạn → lùi về toàn văn bản và ghi chú (không bỏ sót âm thầm).
    """
    content = _first(ti, CONTENT_KEYS)
    new_str = _first(ti, NEW_STR_KEYS)
    if new_str:
        return new_str, "replace 片段", None
    if not content:
        return "", "无内容", None
    if not os.path.isfile(path):
        return content, "新建全文", None
    try:
        if os.path.getsize(path) > MAX_DIFF_BYTES:
            return content, "全文(超 1MB 退化)", None
        import difflib
        with open(path, encoding="utf-8", errors="ignore") as f:
            old = f.read()
        added, line_map = [], []
        line_no = 0
        for ln in difflib.unified_diff(
                old.splitlines(), content.splitlines(), lineterm="", n=0):
            if ln.startswith("@@"):
                m = re.match(r"@@ -\d+(?:,\d+)? \+(\d+)", ln)
                line_no = int(m.group(1)) if m else 0
            elif ln.startswith("+") and not ln.startswith("+++"):
                added.append(ln[1:])
                line_map.append(line_no)
                line_no += 1
        return "\n".join(added), "新增行 %d" % len(added), line_map
    except Exception:
        return content, "全文(旧文件读取失败)", None


def _remap_problem_lines(problems, line_map):
    'Ánh xạ lại số dòng tương đối trong đoạn "Dòng N" ở mô tả vấn đề thành số dòng thực tế trong tệp đích.'
    if not line_map:
        return problems

    def _sub(m):
        n = int(m.group(1))
        return "行 %d" % line_map[n - 1] if 1 <= n <= len(line_map) else m.group(0)

    return [re.sub(r"行 (\d+)", _sub, p) for p in problems]


def main():
    LC.fix_stdio()
    data, _err = LC.read_stdin_payload()
    if not isinstance(data, dict):
        return 0

    ti = LC.tool_input_of(data)
    path = (ti.get("filePath") or ti.get("file_path") or ti.get("path") or "")
    if not path or not path.lower().endswith(TARGET_EXT):
        return 0

    content = _first(ti, CONTENT_KEYS)
    new_str = _first(ti, NEW_STR_KEYS)
    whole = content if content else new_str
    if not whole:
        return 0
    if ALLOW_MARK in whole:
        return 0  # Van thoát: đánh dấu tường minh để cho qua

    # Chỉ kiểm tra "văn bản mới thêm lần này" (ghi đè không coi mã tồn đọng cũ là vấn đề mới)
    scanned, how, line_map = new_lines_of(ti, path)
    if not scanned.strip():
        return 0  # Lần này không có nội dung thêm mới (ví dụ nội dung không đổi), không cần kiểm tra

    problems = []

    hit = [DEBUG_LABELS[i] for i, p in enumerate(DEBUG_PATTERNS) if p.search(scanned)]
    if hit:
        problems.append("调试残留：%s（代码质量）" % "、".join(hit))

    sec = scan_security(scanned)
    problems.extend(sec[:5])
    if len(sec) > 5:
        problems.append("…另有 %d 处安全问题未展开" % (len(sec) - 5))

    se2 = scan_sec_ext(scanned)
    problems.extend(se2[:5])
    if len(se2) > 5:
        problems.append("…另有 %d 处安全问题未展开" % (len(se2) - 5))

    tr = scan_text_rules(scanned)
    problems.extend(tr[:8])
    if len(tr) > 8:
        problems.append("…另有 %d 处文本类问题未展开" % (len(tr) - 8))

    # Ánh xạ lại số dòng: số dòng tương đối trong đoạn → số dòng thực tế trong tệp đích (quy đổi diff hunk)
    problems = _remap_problem_lines(problems, line_map)

    # BOM là thuộc tính của "toàn bộ tệp" → kiểm tra trên toàn văn bản (bản thân BOM là lỗi, không có vấn đề báo nhầm tồn đọng cũ)
    if BOM_CHAR in whole:
        problems.append("内容含 UTF-8 BOM（\\ufeff），会导致 PHP 输出隐藏字节（编码规范）")

    # Kiểm tra cú pháp bắt buộc dùng toàn văn bản (php -l cần tệp hoàn chỉnh)
    if content.lstrip().startswith("<?"):
        err = php_syntax_error(content)
        if err:
            problems.append("PHP 语法错误：%s" % err)

    if not problems:
        return 0

    print('[PRE-CHECK] Kiểm tra trước khi ghi không đạt (lần ghi này đã bị từ chối, tệp chưa được ghi xuống đĩa):')
    for p in problems:
        print("  - %s" % p)
    print('Tệp: %s (phạm vi kiểm tra: %s)' % (path, how))
    print('Xử lý: sửa lại rồi ghi lại; nếu thực sự cần ghi nguyên văn (như ghi mã ví dụ), vui lòng thêm thẻ %s vào nội dung.' % ALLOW_MARK)
    return 2


if __name__ == "__main__":
    sys.exit(main())
