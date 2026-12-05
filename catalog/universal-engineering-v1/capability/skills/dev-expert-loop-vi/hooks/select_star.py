#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (Chuyên gia lập trình.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): Quét truy vấn trần SELECT * sau khi ghi mã nguồn.

Tuân thủ quy tắc cấm về hiệu năng (cấm SELECT *, phải liệt kê rõ tên cột). Chỉ áp dụng cho tệp mã nguồn văn bản.
Không chặn: khi khớp sẽ phản hồi lại AI qua giao ước JSON của PostToolUse (hookSpecificOutput.additionalContext), exit 0. Vẫn nhận diện được SELECT và * nằm khác dòng (\\s+); count(*) không chứa 'select *' nên không báo nhầm.
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

TEXT_EXT = {".php", ".html", ".htm", ".js", ".css", ".py", ".sql", ".inc"}
SELECT_STAR = re.compile(r"select\s+\*", re.IGNORECASE)


def find_select_star_lines(text):
    """Quét từng dòng, bỏ qua chú thích PHP/JS/CSS (//, #, /* */), trả về số dòng khớp.

    Loại bỏ chú thích khối qua nguồn duy nhất `LC.strip_block_comments` (`/*` trong chuỗi không tính là mở chú thích,
    phần mã phía sau trên cùng dòng đóng chú thích vẫn được giữ lại để quét).
    SQL thực tế thường nằm trên dòng chứa chuỗi ký tự nên vẫn được bắt; chỉ loại trừ dòng chú thích
    để giảm báo động giả khi select * xuất hiện trong chú thích giải thích.
    """
    hits = []
    for i, line in LC.strip_block_comments(text):
        s = line.strip()
        if s.startswith("//") or s.startswith("#"):
            continue
        if SELECT_STAR.search(line):
            hits.append(i)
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

    hits = find_select_star_lines(text)
    if hits:
        lines = ["[SQL-WARN] 发现 SELECT * 裸查询，请改为显式列名（性能禁则）："]
        lines += ["  行 %d" % n for n in hits]
        LC.emit_context(lines)  # Giao ước truyền tải PostToolUse: stdout chỉ xuất JSON (print trần không truyền về Agent)
    return 0


if __name__ == "__main__":
    sys.exit(main())
