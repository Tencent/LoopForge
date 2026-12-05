#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): tự kiểm tra cú pháp sau khi ghi mã nguồn (điều phối theo phần mở rộng, đa ngôn ngữ).

Bảng điều phối:
- .php  → php -l (trên môi trường này mã thoát với lỗi cú pháp vẫn là 0, nên xét theo stdout có chứa "Parse error"/"Errors parsing")
- .java → biên dịch javac một tệp ở **mức cú pháp**: chỉ tính các lỗi cú pháp trong whitelist;
          bỏ qua mọi lỗi thiếu phụ thuộc như cannot find symbol / package ... does not exist để tránh báo nhầm
- .py   → phân tích cú pháp bằng compile() (không tạo tệp thừa, không ghi __pycache__)
- Không xử lý các phần mở rộng khác.
Không chặn: khi phát hiện lỗi cú pháp sẽ phản hồi lại AI qua giao ước JSON của PostToolUse (exit 0), không chặn thao tác ghi đã hoàn tất.
Hạ cấp khi lỗi: thoát im lặng exit 0 nếu không phân giải được trình thông dịch/biên dịch, tránh báo nhầm làm kẹt công việc.
"""
import sys
import os
import shutil
import subprocess

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Giao thức dò tìm tệp thực thi PHP (đồng bộ với references/cms-development.md "Giao thức dò tìm tệp thực thi PHP"):
# Cấm hardcode một đường dẫn duy nhất; phân giải theo chuỗi ưu tiên để dùng được khi đổi máy/đổi người dùng/đa nền tảng.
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
# Dò phiên bản từ cao xuống thấp (đường dẫn mặc định của Baota Panel có dạng F:\BtSoft\php\{ver})
_VERSIONS = ["85", "84", "83", "82", "81", "80", "74"]


def resolve_php():
    'Phân giải đường dẫn tệp thực thi PHP theo giao thức dò tìm; trả về None nếu không khớp mục nào (bên gọi sẽ bỏ qua im lặng).'
    env = os.environ.get("PHP_BIN")
    if env and os.path.isfile(env):
        return env
    # Biến môi trường đa phiên bản (PHP_85 / PHP_82 ...)
    for ver in _VERSIONS:
        envv = os.environ.get("PHP_" + ver)
        if envv and os.path.isfile(envv):
            return envv
    # PATH hệ thống
    p = shutil.which("php")
    if p:
        return p
    # Tự động quét các vị trí cài đặt phổ biến
    for tpl in _WIN_CANDIDATES + _MAC_CANDIDATES + _LIN_CANDIDATES:
        for ver in _VERSIONS:
            cand = tpl.format(ver=ver)
            if os.path.isfile(cand):
                return cand
    return None


# ---------------------------------------------------------------- Java / Python
# Giao thức phân giải tương tự PHP: biến môi trường → PATH → vị trí phổ biến; cấm gán cứng một đường dẫn duy nhất, dùng được trên nhiều máy/đa nền tảng.
def resolve_javac():
    env = os.environ.get("JAVAC_BIN")
    if env and os.path.isfile(env):
        return env
    home = os.environ.get("JAVA_HOME")
    if home:
        for name in ("javac", "javac.exe"):
            cand = os.path.join(home, "bin", name)
            if os.path.isfile(cand):
                return cand
    return shutil.which("javac")


def resolve_python():
    env = os.environ.get("PYTHON_BIN")
    if env and os.path.isfile(env):
        return env
    return shutil.which("python") or shutil.which("python3") or sys.executable


# Danh sách trắng lỗi cú pháp Java: chỉ các dạng này mới bị coi là "lỗi cú pháp".
# Các lỗi **thuộc nhóm phụ thuộc** như cannot find symbol / package ... does not exist / cannot access đều không tính,
# nếu không việc biên dịch đơn tệp chắc chắn sẽ báo sai do thiếu classpath, khiến hook trở thành nguồn gây nhiễu.
_JAVA_SYNTAX_MARKS = (
    "';' expected",
    "')' expected",
    "'}' expected",
    "']' expected",
    "illegal start of expression",
    "illegal start of type",
    "reached end of file while parsing",
    "class, interface, enum, or record expected",
    "not a statement",
    "unclosed string literal",
    "unclosed character literal",
    "unclosed comment",
    "invalid method declaration",
    "<identifier> expected",
)


def filter_java_syntax_errors(text):
    """Lọc ra các dòng lỗi cú pháp nằm trong danh sách trắng từ đầu ra của javac (bỏ qua toàn bộ lỗi phụ thuộc).

    Tách thành hàm thuần để tiện viết unit test: khi thiếu classpath, javac chắc chắn báo cannot find symbol /
    package ... does not exist; nếu báo luôn lỗi này, hook sẽ trở thành nguồn gây nhiễu.
    """
    return [
        ln.strip()
        for ln in text.splitlines()
        if any(mark in ln for mark in _JAVA_SYNTAX_MARKS)
    ]


def check_java(javac_bin, path):
    """Kiểm tra mức cú pháp đơn tệp bằng javac: chỉ trả về các dòng lỗi cú pháp khớp danh sách trắng (không tính lỗi phụ thuộc).

    Phải chỉ định rõ `-encoding UTF-8`: javac mặc định đọc tệp nguồn theo bảng mã nền tảng (Windows tiếng Trung = GBK),
    tệp .java mã hóa UTF-8 không BOM bị đọc thành GBK ⇒ dạng lỗi cú pháp bị biến dạng, danh sách trắng bỏ sót lỗi thật.
    Dọn dẹp thư mục tạm trong finally: bản cũ không bao giờ xóa, mỗi lần kiểm tra làm rò rỉ một thư mục chứa .class.
    """
    import shutil
    import tempfile
    out_dir = tempfile.mkdtemp(prefix="dev-expert-javac-")
    try:
        try:
            r = subprocess.run(
                [javac_bin, "-proc:none", "-nowarn", "-encoding", "UTF-8",
                 "-d", out_dir, path],
                capture_output=True, text=True, timeout=25,  # timeout nền tảng = 30, chừa lại 5s dự phòng
            )
        except Exception:
            return []
        return filter_java_syntax_errors((r.stdout or "") + (r.stderr or ""))
    finally:
        shutil.rmtree(out_dir, ignore_errors=True)


def check_py(python_bin, path):
    'Kiểm tra cú pháp: phân tích bằng compile() (không tạo tệp phụ, không ghi __pycache__); chỉ tính khi có lỗi cú pháp.'
    if not python_bin:
        return []
    code = ("import sys;compile(open(sys.argv[1],encoding='utf-8',errors='replace').read(),"
            "sys.argv[1],'exec')")
    try:
        r = subprocess.run(
            [python_bin, "-c", code, path],
            capture_output=True, text=True, timeout=25,  # timeout nền tảng = 30, chừa lại 5s dự phòng
        )
    except Exception:
        return []
    if r.returncode == 0:
        return []
    text = ((r.stderr or "") + (r.stdout or "")).strip()
    if not any(m in text for m in ("SyntaxError", "IndentationError", "TabError")):
        return []                      # Nguyên nhân không phải cú pháp (mã hóa/IO/quyền) không bị tính là lỗi cú pháp
    lines = [ln for ln in text.splitlines() if ln.strip()]
    return lines[-3:]


def main():
    data, _err = LC.read_stdin_payload()
    if not isinstance(data, dict):
        return 0

    tool_input = LC.tool_input_of(data)
    path = (
        tool_input.get("filePath")
        or tool_input.get("file_path")
        or tool_input.get("path")
        or ""
    )
    if not path:
        return 0
    path = os.path.abspath(path)
    if not os.path.isfile(path):
        return 0
    ext = os.path.splitext(path)[1].lower()

    # ---- .php ----
    if ext == ".php":
        php_bin = resolve_php()
        if not php_bin:
            # Không phân giải được PHP (chưa cấu hình PHP_BIN và không có trong PATH/vị trí phổ biến): bỏ qua im lặng để tránh báo sai làm kẹt luồng làm việc
            return 0
        try:
            r = subprocess.run(
                [php_bin, "-l", path],
                capture_output=True, text=True, timeout=25,  # timeout nền tảng = 30, chừa lại 5s dự phòng
            )
        except Exception:
            return 0
        out = (r.stdout or "") + (r.stderr or "")
        # Trên môi trường này, php -l vẫn trả về mã thoát 0 khi có lỗi cú pháp (bất thường), nhưng stdout chứa Parse error là đáng tin cậy.
        # Thông báo thành công "No syntax errors detected" không chứa "Parse error", sẽ không nhận diện nhầm.
        if "Parse error" in out or "Errors parsing" in out:
            LC.emit_context(["[LINT-FAIL] php -l 发现语法错误：", out.strip()])
        return 0

    # ---- .java ----
    if ext == ".java":
        javac_bin = resolve_javac()
        if not javac_bin:
            return 0  # Không có môi trường javac: bỏ qua im lặng
        hits = check_java(javac_bin, path)
        if hits:
            lines = ["[LINT-FAIL] javac 发现 Java 语法错误（已忽略依赖缺失类错误）："]
            lines += ["  " + h for h in hits]
            LC.emit_context(lines)
        return 0

    # ---- .py ----
    if ext == ".py":
        hits = check_py(resolve_python(), path)
        if hits:
            lines = ["[LINT-FAIL] Python 语法错误："]
            lines += ["  " + h for h in hits]
            LC.emit_context(lines)
        return 0

    return 0


if __name__ == "__main__":
    sys.exit(main())
