#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): kiểm tra tệp có phải UTF-8 hợp lệ sau khi ghi mã nguồn.

Đồng bộ quy chuẩn mã hóa: môi trường này dùng PHP mặc định UTF-8, lưu nhầm bằng GBK trên Windows sẽ làm hỏng âm thầm ký tự tiếng Trung.
Chỉ áp dụng cho tệp mã nguồn dạng văn bản. Không chặn: khi phát hiện không phải UTF-8, trả về cho AI qua giao ước JSON của PostToolUse, exit 0.
Các lỗi khác thoát im lặng với exit 0.
"""
import sys
import os

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

TEXT_EXT = {".php", ".html", ".htm", ".js", ".css", ".json", ".py", ".md",
            ".txt", ".xml", ".sql", ".conf", ".ini", ".cfg"}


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

    try:
        if os.path.getsize(path) > LC.MAX_SOURCE_BYTES:
            LC.note_skip("%s 超过 %d KB，未检查编码" % (path, LC.MAX_SOURCE_BYTES // 1024))
            return 0
        with open(path, "rb") as f:
            data_bytes = f.read()
    except Exception as exc:
        LC.note_skip("%s 读取失败: %r" % (path, exc))
        return 0

    try:
        data_bytes.decode("utf-8")
    except UnicodeDecodeError:
        LC.emit_context(["[UTF8-WARN] 文件不是合法 UTF-8 编码（可能是 GBK 损坏），"
                         "请转 UTF-8 保存（编码规范）"])  # Giao ước gửi dữ liệu PostToolUse
    return 0


if __name__ == "__main__":
    sys.exit(main())
