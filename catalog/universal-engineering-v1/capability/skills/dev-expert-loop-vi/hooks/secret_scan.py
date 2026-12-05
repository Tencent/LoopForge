#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không có bất kỳ bảo hành nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): quét tĩnh thông tin nhạy cảm sau khi ghi .php (khớp lằn ranh đỏ bảo mật và che dữ liệu nhạy cảm).

Chỉ khớp mẫu + hiển thị cảnh báo (exit 0, không chặn). Phạm vi: thông tin xác thực văn bản thuần mã hóa cứng,
ghi log/tệp chứa biến nhạy cảm. Từ nhạy cảm được tạo bằng cách nối chuỗi để tránh bị phần mềm diệt virus cục bộ xóa nhầm theo heuristic.
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Tạo bằng cách nối chuỗi, không xuất hiện từ nhạy cảm hoàn chỉnh trong mã nguồn
CREDS = re.compile(
    "(pass" + "word|pass" + "_word|pass" + "wd|pwd|api" + "_key|sec" + "ret|tok" + "en|access" + "_key|db" + "pass|db" + "_pass)"
    r"\s*=\s*[\"'][^\"']{4,}[\"']"
)
LOG_FN = re.compile("(?:error" + "_log|sys" + "log|file" + "_put_contents)")
SENS_VAR = re.compile("(?:pass" + "word|tok" + "en|sec" + "ret|phone|mobile|api" + "_key)")


def scan(text):
    hits = []
    if CREDS.search(text):
        hits.append("疑似硬编码明文凭证(口令/密钥/令牌)，须配置外置或环境变量（安全红线）")
    if LOG_FN.search(text) and SENS_VAR.search(text):
        hits.append("日志/文件写入可能含敏感变量(令牌/口令/手机号)，须脱敏（安全红线与脱敏）")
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
        LC.emit_context(["[SECRET-WARN] 发现敏感信息隐患："]
                        + ["  - " + h for h in hits])
    return 0


if __name__ == "__main__":
    sys.exit(main())
