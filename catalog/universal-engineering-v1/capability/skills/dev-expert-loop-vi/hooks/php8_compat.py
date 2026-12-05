#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không đi kèm bất kỳ bảo đảm nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): Quét tĩnh tính tương thích PHP 8.x sau khi ghi tệp .php (đồng bộ với tương thích PHP 8).

Chỉ khớp mẫu thuần túy (không phụ thuộc php -l vì mã thoát của php -l trong môi trường này không đáng tin cậy), khi khớp sẽ xuất warning phản hồi cho AI,
không chặn (exit 0). Bao gồm: short tag, khóa mảng trần (bare array key), each()/create_function()/get_magic_quotes_gpc().
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Sau <? không phải php/=/xml được coi là short tag (<?php / <?= / <?xml hợp lệ; không phân biệt hoa thường, <?PHP không phải short tag)
# Không thêm \b sau `=`: sau `=` trong `<?= $x ?>` là khoảng trắng hoặc `$`, không có ranh giới từ, thêm \b sẽ nhận nhầm thẻ short echo thành short tag
SHORT_TAG = re.compile(r'<\?(?!php\b|xml\b|=)', re.IGNORECASE)
# Khóa trần $arr[key] (key bắt đầu bằng chữ cái, không phải biến $, không có dấu nháy, không phải thuần số)
BARE_KEY = re.compile(r'\$\w+\[([A-Za-z_][A-Za-z0-9_]*)\]')
BAD_FUNCS = [
    (re.compile(r'\beach\s*\('), 'each()'),
    (re.compile(r'\bcreate_function\s*\('), 'create_function()'),
    (re.compile(r'\bget_magic_quotes_gpc\s*\('), 'get_magic_quotes_gpc()'),
]


def scan(text):
    hits = []
    if SHORT_TAG.search(text):
        hits.append("短标签 <?（非 <?php/<?=/<?xml），须改 <?php")
    mk = BARE_KEY.search(text)
    if mk:
        key = mk.group(1)
        # Bỏ qua hằng số viết hoa toàn bộ (như $arr[MY_CONST]) và các hằng ngôn ngữ true/false/null,
        # tránh bắt nhầm cách dùng hằng số hợp lệ; kiểm tra tương thích PHP 8 nhắm vào khóa chuỗi trần (chữ thường/hoa thường lẫn lộn)
        if key.isupper() or key.lower() in ("true", "false", "null"):
            pass
        else:
            hits.append("裸数组键 $arr[%s] 未加引号，须 $arr['%s']（PHP 8 兼容）" % (key, key))
    for rx, name in BAD_FUNCS:
        if rx.search(text):
            hits.append("已废弃函数 %s（PHP8 已移除），须替换（PHP 8 兼容）" % name)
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
    if os.path.splitext(path)[1].lower() != ".php":
        return 0
    if not os.path.isfile(path):
        return 0

    text = LC.read_source_text(path)
    if text is None:
        return 0

    hits = scan(text)
    if hits:
        LC.emit_context(["[PHP8-COMPAT-WARN] 发现 PHP8 兼容隐患："]
                        + ["  - " + h for h in hits])
    return 0


if __name__ == "__main__":
    sys.exit(main())
