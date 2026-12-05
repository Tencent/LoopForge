#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn bộ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse hook (GLOBAL): Bộ bảo vệ vệ sinh câu lệnh — chặn các cách viết lệnh "chắc chắn thất bại hoặc làm bẩn sản phẩm đầu ra".

Bối cảnh: Sổ lỗi của gói này đã ghi nhận hai loại làm lại do **cách viết lệnh** (chứ không phải logic) gây ra, và cả hai đều có thể
xác định trước khi thực thi lệnh, nên đặt chặn tại đây (stdout thô của PostToolUse không gửi lại cho Agent, nhắc nhở sau khi chạy không thể cứu vãn kết quả đã bị bẩn):
- `ERR-003`: Python nhiều câu lệnh / có ký tự thoát regex truyền tham số nội tuyến qua dòng lệnh, bị lớp từ vựng của PowerShell viết lại dẫn đến thất bại;
- `ERR-002`: `py_compile` dù thêm `-B` vẫn ghi `.pyc`, làm bẩn thư mục bàn giao (tự kiểm tra cú pháp nên dùng `ast.parse`).

Các mục kiểm tra (khớp một trong số đó sẽ exit 2 từ chối, đồng thời trả về cách làm đúng cho Agent):
- A. Payload Python nội tuyến chứa **xuống dòng** hoặc **dấu gạch chéo ngược** (regex / ký tự thoát) → yêu cầu ghi ra tệp probe trên đĩa rồi mới thực thi.
  Cố ý **không gồm dấu chấm phẩy**: gói này đã kiểm chứng thực tế dạng một dòng dùng dấu chấm phẩy (như `import ast,io;ast.parse(...)`) chạy bình thường,
  và đó chính là cách thay thế được khuyến nghị ở quy tắc B — chặn nó sẽ tự mâu thuẫn.
- B. Lệnh chứa `-m py_compile` hoặc `py_compile.` → yêu cầu chuyển sang dùng `ast.parse` để tự kiểm tra cú pháp không tạo tệp rác.

Nguồn trường dữ liệu: chuỗi lệnh của công cụ nhóm thực thi lệnh (`command` / `cmd` / `script`, đồng nhất với `step_ref_guard.py`);
công cụ nhóm ghi (không có trường lệnh) mặc nhiên cho qua.

Van thoát hiểm và fail-open (tuân theo nguyên tắc "tuyệt đối không chặn nhầm" của gói):
1. Lệnh không chứa đặc trưng trên → cho qua; 2. Chuỗi lệnh chứa đánh dấu hook-allow → cho qua;
3. Mọi ngoại lệ (gồm lỗi mã hóa stdout) → cho qua, và ghi một dòng lưu vết ra stderr (chưa kiểm tra ≠ đạt).

Mã thoát: khớp → 2 (từ chối và trả lý do về Agent); ngược lại 0.
"""
import os
import sys
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

ALLOW_MARK = "hook-allow"
CMD_KEYS = ("command", "cmd", "script")

# A. Python nội tuyến: py / python / python3 (gồm `.exe`, số bản vá `python3.11` và dạng có dấu ngoặc kép),
# cho phép các cờ trung gian -B / -u / -3. Bài học thực tế: `python -B -c` và `python3.11 -c` từng bị bỏ sót.
_INLINE_PY = re.compile(
    r'\b(?:py|python3?(?:\.\d+)?)(?:\.exe)?["\']?\s+(?:-\S+\s+)*-c\b', re.IGNORECASE)
# A. Ký tự payload nguy hiểm: xuống dòng (đa dòng thực sự) và dấu gạch chéo ngược (regex / ký tự thoát)
_RISKY_CHARS = ("\n", "\\")
# B. Tự kiểm tra cú pháp dùng nhầm py_compile (chắc chắn ghi .pyc)
_PY_COMPILE = re.compile(r"-m\s+py_compile\b|py_compile\s*\.", re.IGNORECASE)


def _payload_after_c(cmd):
    """Trả về chuỗi con payload nội tuyến sau `-c`; trả về None nếu không khớp Python nội tuyến.

    Chỉ kiểm tra ký tự nguy hiểm trên **payload**: toàn bộ dòng lệnh thường chứa đường dẫn Windows (nhiều `\\`), kiểm tra trên toàn chuỗi sẽ
    chặn nhầm hàng loạt lệnh hợp lệ dạng "Python nội tuyến + đường dẫn bất kỳ" — gói này từng gặp lỗi báo nhầm này khi chạy thực tế.
    """
    m = _INLINE_PY.search(cmd)
    if not m:
        return None
    rest = cmd[m.end():]
    i = 0
    while i < len(rest) and rest[i] in " \t":
        i += 1
    if i < len(rest) and rest[i] in "\"'":
        j = rest.find(rest[i], i + 1)
        return rest[i:j + 1] if j > i else rest[i:]
    for k in range(i, len(rest)):
        if rest[k] in ";|&\n":
            return rest[i:k]
    return rest[i:]


def _fix_stdout_encoding():
    'Console Windows mặc định là GBK, gọi print trực tiếp ký tự non-ASCII sẽ ném ra UnicodeEncodeError.'
    try:
        import io
        enc = (sys.stdout.encoding or "").lower().replace("-", "")
        if enc != "utf8":
            sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
    except Exception:
        pass


def main():
    _fix_stdout_encoding()
    data, _err = LC.read_stdin_payload()
    if not isinstance(data, dict):
        return 0

    tool_input = LC.tool_input_of(data)
    if not isinstance(tool_input, dict):
        tool_input = {}
    src = tool_input or data

    cmd = ""
    for key in CMD_KEYS:
        v = src.get(key)
        if isinstance(v, str) and v.strip():
            cmd = v
            break
    if not cmd or ALLOW_MARK in cmd:
        return 0

    reason = ""
    if _PY_COMPILE.search(cmd):
        reason = ("命令含 `py_compile`：即使加 `-B` 仍会写出 `.pyc`，污染交付目录（本包 ERR-002）。\n"
                  "改用零产物通道做语法自检（单行分号式，不含换行与反斜杠，不会被本 hook 拦）：\n"
                  "  python -c \"import ast,io;ast.parse(io.open('X.py',encoding='utf-8').read());print('SYNTAX_OK')\"")
    elif any(c in (_payload_after_c(cmd) or "") for c in _RISKY_CHARS):
        reason = ("内联 Python 载荷含换行或反斜杠（正则 / 转义）：会被 shell 词法层改写而失败（本包 ERR-003）。\n"
                  "改为落盘探针三步：写入属性为「临时目录/<name>.py」的文件 → 用 python <file> 执行 → 执行后删除并核验其不存在。")
    if not reason:
        return 0

    print("[CMD-HYGIENE] 拒绝执行该命令：" + cmd.strip().splitlines()[0][:120])
    print(reason)
    print('Nếu thực sự là ngoại lệ cần cho qua, vui lòng thêm đánh dấu %s vào chuỗi lệnh.' % ALLOW_MARK)
    return 2


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as exc:  # fail-open nhưng bắt buộc phải lưu vết (chưa kiểm tra ≠ đạt)
        try:
            sys.stderr.write('[CMD-HYGIENE] Lệnh lần này chưa được kiểm tra (fail-open): %r\n' % (exc,))
            sys.stderr.flush()
        except Exception:
            pass
        sys.exit(0)
