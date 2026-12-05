#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng KHÔNG đi kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): Quét mã gỡ lỗi còn sót lại sau khi ghi mã nguồn (đa ngôn ngữ).

Tuân thủ chất lượng mã nguồn (đóng vòng lỗi / không để sót mã debug). Các mẫu áp dụng:
- PHP: var_dump / print_r / var_export / die() / exit()
- JS/TS: console.log / console.debug
- Java/Kotlin: System.out|err.print[ln|f]() / printStackTrace()
- Laravel/Symfony: dd() / dump()
Chỉ áp dụng cho tệp nguồn dạng văn bản (bao gồm .java/.kt/.gradle/.xml/.sql, v.v.), bỏ qua thư mục tests (cho phép mã hỗ trợ kiểm thử).
Không chặn thực thi: khi khớp mẫu sẽ phản hồi lại AI qua quy ước JSON của PostToolUse và thoát với exit 0; thông báo nhắc là "Vui lòng xác nhận xem có nên giữ lại không" — đầu ra stdout bình thường của công cụ CLI có thể khớp.
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

TEXT_EXT = {
    ".php", ".html", ".htm", ".js", ".css", ".py", ".json", ".md", ".txt",
    # Hệ sinh thái Java / mã nguồn thông dụng khác
    ".java", ".kt", ".gradle", ".jsp", ".xml", ".sql", ".vue", ".ts", ".tsx",
}
DEBUG = re.compile(
    # PHP
    r"(?:var_dump|print_r|var_export|\bdie\b|(?<!\.)\bexit\b)\s*\("
    # JS / TS
    r"|console\s*\.\s*(?:log|debug)\s*\("
    # Java / Kotlin
    r"|System\s*\.\s*(?:out|err)\s*\.\s*print(?:ln|f)?\s*\("
    r"|printStackTrace\s*\(\s*\)"
    # Laravel / Symfony
    r"|\bdd\s*\("
    r"|\bdump\s*\("
)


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
    # Bỏ qua thư mục kiểm thử để tránh cảnh báo nhầm mã hỗ trợ test
    if any(s.lower() in ("tests", "test") for s in path.split(os.sep)):
        return 0
    if not os.path.isfile(path):
        return 0

    text = LC.read_source_text(path)
    if text is None:
        return 0

    hits = []
    for m in DEBUG.finditer(text):
        line = text.count("\n", 0, m.start()) + 1
        hits.append((line, m.group(0).strip()))
    if hits:
        lines = ["[DEBUG-WARN] 发现调试残留，请确认是否应保留（代码质量）："]
        lines += ["  行 %d: %s" % (n, tok) for n, tok in hits]
        LC.emit_context(lines)  # Quy ước truyền tải PostToolUse: stdout chỉ xuất JSON (print thuần sẽ không truyền lại cho Agent)
    return 0


if __name__ == "__main__":
    sys.exit(main())
