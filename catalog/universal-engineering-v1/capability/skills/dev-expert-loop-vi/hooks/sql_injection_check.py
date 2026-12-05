#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (Chuyên gia lập trình.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): Kiểm tra rủi ro SQL injection.

Phát hiện các mẫu có nguy cơ SQL injection trong tệp đã sửa đổi, bao phủ PHP / Python / JS / Java / Go:

Mẫu rủi ro (khớp là cảnh báo):
  1. Dữ liệu người dùng PHP đưa thẳng vào SQL: $_GET/$_POST/$_REQUEST/$_COOKIE xuất hiện trong chuỗi SQL
  2. Nối chuỗi SQL trong PHP: "SELECT ..." . $var
  3. Nội suy biến SQL trong PHP (nháy kép): "SELECT ... $var" / "SELECT ... {$var}"
  4. f-string SQL trong Python: f"SELECT ... {var}"
  5. Định dạng % SQL trong Python: "SELECT ... %s" % var (chỉ khi có dấu hiệu dữ liệu nhập từ người dùng)
  6. Template string SQL trong JS: `SELECT ... ${var}`
  7. Nối chuỗi SQL trong Java: "SELECT ..." + var

Từ khóa SQL được bao phủ:
  - Chuẩn SQL: SELECT / INSERT INTO / UPDATE / DELETE FROM / DROP TABLE /
    ALTER TABLE / CREATE TABLE / UNION SELECT / TRUNCATE TABLE
  - Đặc thù MySQL/MariaDB: REPLACE INTO / LOAD DATA INFILE / LOAD DATA LOCAL INFILE /
    INTO OUTFILE / INTO DUMPFILE / GRANT / REVOKE / CALL

Mẫu an toàn (nếu xuất hiện cùng dòng sẽ bỏ qua, không báo nhầm):
  - Câu lệnh chuẩn bị sẵn (prepared statement): prepare( / prepare "
  - Gắn tham số: bindParam / bindValue / bind_param
  - ORM query builder: ->where( / ->table( / ::table( / .where(
  - Thực thi hàng loạt: executemany

Không chặn: khi khớp sẽ phản hồi lại AI qua giao ước JSON của PostToolUse (hookSpecificOutput.additionalContext), exit 0 (nhất quán với select_star.py).
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Các phần mở rộng tệp được kiểm tra
TEXT_EXT = {".php", ".phtml", ".php3", ".php5", ".py", ".js", ".jsx",
            ".ts", ".tsx", ".java", ".go", ".rb", ".sql", ".inc"}

# Tiền tố từ khóa SQL (khớp phần đầu câu lệnh SQL)
# Bao phủ chuẩn SQL + cú pháp rủi ro cao đặc thù của MySQL/MariaDB/PostgreSQL
SQL_KEYWORDS = (
    r"(?:SELECT\s|INSERT\s+INTO|UPDATE\s|DELETE\s+FROM|DROP\s+TABLE|"
    r"ALTER\s+TABLE|CREATE\s+TABLE|UNION\s+SELECT|TRUNCATE\s+TABLE|"
    r"REPLACE\s+INTO|"
    r"LOAD\s+DATA\s+INFILE|LOAD\s+DATA\s+LOCAL\s+INFILE|"  # Đọc tệp trong MySQL/MariaDB
    r"INTO\s+OUTFILE|INTO\s+DUMPFILE|"                      # Ghi tệp trong MySQL/MariaDB
    r"GRANT\s|REVOKE\s|"                                    # Thao túng quyền hạn
    r"CALL\s)"                                              # Gọi stored procedure
)

# Mẫu rủi ro: (regex, mô tả)
RISK_PATTERNS = [
    # PHP: $_GET/$_POST/$_REQUEST/$_COOKIE xuất hiện trực tiếp trong chuỗi SQL
    (re.compile(
        r'["\'][^"\']*' + SQL_KEYWORDS + r'[^"\']*\$_(?:GET|POST|REQUEST|COOKIE|SERVER)\s*\[',
        re.IGNORECASE),
     "PHP 用户输入直接入 SQL（$_GET/$_POST/$_REQUEST）"),

    # PHP: Nối chuỗi SQL "SELECT ..." . $var hoặc "SELECT ..." . $obj->prop
    (re.compile(
        r'["\']\s*' + SQL_KEYWORDS + r'.*?["\']\s*\.\s*\$',
        re.IGNORECASE),
     "PHP 字符串拼接 SQL"),

    # PHP: Nội suy biến trong nháy kép cho SQL "SELECT ... $var" hoặc "SELECT ... {$var}"
    (re.compile(
        r'"[^"]*' + SQL_KEYWORDS + r'[^"]*\$(?:[a-zA-Z_]|\{)',
        re.IGNORECASE),
     "PHP 变量插值 SQL（双引号内 $var）"),

    # Python: f-string SQL f"SELECT ... {var}" hoặc f'SELECT ... {var}'
    (re.compile(
        r'f["\']\s*' + SQL_KEYWORDS + r'[^"\']*\{',
        re.IGNORECASE),
     "Python f-string SQL（变量插值）"),

    # Python: định dạng SQL bằng % "SELECT ... %s" % var (chỉ khi var liên quan đến đầu vào người dùng;
    # Bao phủ cả hai cách viết tuple có ngoặc và giá trị đơn không ngoặc: % uid và % (uid,))
    (re.compile(
        r'["\']\s*' + SQL_KEYWORDS + r'[^"\']*%s[^"\']*["\']\s*%\s*\(?',
        re.IGNORECASE),
     "Python % 格式化 SQL（疑似拼接）"),

    # JS: template string SQL `SELECT ... ${var}`
    (re.compile(
        r'`\s*' + SQL_KEYWORDS + r'[^`]*\$\{',
        re.IGNORECASE),
     "JS 模板字符串 SQL（变量插值）"),

    # Java: nối chuỗi SQL "SELECT ..." + var
    (re.compile(
        r'"\s*' + SQL_KEYWORDS + r'[^"]*"\s*\+\s*\w',
        re.IGNORECASE),
     "Java 字符串拼接 SQL"),
]

# Mẫu an toàn (bỏ qua nếu xuất hiện trên cùng một dòng)
SAFE_PATTERNS = [
    re.compile(r'\bprepare\s*\(', re.IGNORECASE),      # PDO/MySQLi prepare
    re.compile(r'\bprepare\s+"', re.IGNORECASE),        # Python DB-API prepare
    re.compile(r'\bbindParam\b', re.IGNORECASE),        # PDO bindParam
    re.compile(r'\bbindValue\b', re.IGNORECASE),        # PDO bindValue
    re.compile(r'\bbind_param\b', re.IGNORECASE),       # MySQLi bind_param
    re.compile(r'->where\s*\(', re.IGNORECASE),         # ORM where
    re.compile(r'->table\s*\(', re.IGNORECASE),         # ORM table
    re.compile(r'::table\s*\(', re.IGNORECASE),         # ORM static table
    re.compile(r'\.where\s*\(', re.IGNORECASE),         # JS ORM where
    re.compile(r'\bexecutemany\b', re.IGNORECASE),      # Python executemany
]

# Logic bỏ qua dòng chú thích (nhất quán với select_star.py)
def _is_comment(s):
    return (s.startswith("//") or s.startswith("#") or
            s.startswith("*") or s.startswith("/*"))


def find_sql_injection_risks(text):
    """Quét từng dòng, bỏ qua chú thích, trả về danh sách (số dòng, mô tả, nội dung dòng).

    Với mỗi dòng:
    1. Tách chú thích khối qua nguồn duy nhất `LC.strip_block_comments` (`/*` trong chuỗi không tính là mở đầu chú thích)
    2. Bỏ qua dòng chú thích đơn
    3. Kiểm tra xem có chứa mẫu rủi ro không
    4. Nếu khớp mẫu rủi ro, kiểm tra cùng dòng có mẫu an toàn không (có thì bỏ qua)
    """
    hits = []
    for i, line in LC.strip_block_comments(text):
        s = line.strip()

        # Bỏ qua chú thích một dòng
        if _is_comment(s):
            continue

        # Kiểm tra mẫu rủi ro
        for pattern, desc in RISK_PATTERNS:
            if pattern.search(line):
                # Kiểm tra xem cùng dòng có mẫu an toàn không
                is_safe = any(sp.search(line) for sp in SAFE_PATTERNS)
                if not is_safe:
                    hits.append((i, desc, s[:100]))
                    break  # Mỗi dòng chỉ báo một lần
    return hits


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
    if os.path.splitext(path)[1].lower() not in TEXT_EXT:
        return 0
    if not os.path.isfile(path):
        return 0

    text = LC.read_source_text(path)
    if text is None:
        return 0

    hits = find_sql_injection_risks(text)
    if hits:
        lines = ["[SQL-INJECTION-WARN] 发现 SQL 注入风险（字符串拼接/变量插值）："]
        lines += ["  行 %d [%s] %s" % (n, d, p) for n, d, p in hits]
        lines.append("建议改用预处理语句（prepare + bindParam/bindValue）或 ORM 查询构造器。")
        LC.emit_context(lines)  # Giao ước gửi PostToolUse: stdout chỉ xuất JSON (print trần không truyền ngược về Agent)
    return 0


if __name__ == "__main__":
    sys.exit(main())
