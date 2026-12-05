#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Bản quyền (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert（编程专家.Skill）: có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không đi kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): Cảnh báo phương pháp đo — gửi nhắc nhở về "phép đo định lượng không đáng tin cậy" sau khi lệnh chạy xong.

Bối cảnh: Sổ tay lỗi của gói này ghi nhận hai loại kết luận sai do **phương pháp đo**:
- `ERR-001`: PowerShell `Get-Content` không chỉ định `-Encoding`, mặc định đọc tệp tiếng Trung UTF-8 theo ANSI/GBK,
  làm số ký tự bị thổi phồng, suy luận dựa trên đó chắc chắn sai;
- `ERR-004`: Dùng ký tự đại diện quá rộng (như `-Filter "*26*"`) để đếm số tệp, tính gộp cả tệp không liên quan, khiến nhiễu bị hiểu nhầm thành chênh lệch thực tế.

Cả hai đều không phải "lệnh thất bại" mà là "**kết quả không đáng tin cậy**" — bản thân việc đếm là thao tác hợp lệ nên **không chặn**: lệnh vẫn chạy bình thường,
nhưng sẽ gửi cảnh báo rủi ro ngay trước khi Agent diễn giải kết quả.

Kênh truyền: stdout thô của PostToolUse không gửi về Agent; JSON `hookSpecificOutput.additionalContext`
có thể truyền tới (nền tảng tiêm qua `<system-reminder>`), tương tự tiền lệ `step_ref_guard.py` trong gói này.

Các mục kiểm tra (khớp một mục là cảnh báo; luôn exit 0):
- A. Xuất hiện `Get-Content` nhưng **không kèm** `-Encoding`, đồng thời lệnh có thao tác đếm (`Measure-Object` / `.Count` /
  `.Length` / `-Line`) → nhắc chuyển sang dùng Python đếm với UTF-8 tường minh.
- B. Giá trị của `-Filter` **có ký tự đại diện ở cả hai đầu và chứa chữ số** (như `"*26*"`, đặc trưng của `ERR-004`), đồng thời lệnh có thao tác
  đếm → nhắc chuyển sang kiểm tra từng mục theo **danh sách chính xác**. Cố ý chỉ bắt chuỗi mờ "chứa chữ số": dạng phần mở rộng (`*.py`) và
  dạng tên (`*test*`) thường là cách dùng bình thường nên không cảnh báo.
- C. Lệnh đồng thời xuất hiện `open(` và `len(`, nhưng **không có** `encoding=` → nhắc chỉ định rõ bảng mã. Lý do: chính quy tắc A
  đã khuyến nghị "dùng Python đếm với bảng mã tường minh", nếu làm theo mà quên `encoding=` thì vẫn lặp lại cùng một lỗi (cùng loại với `ERR-001`).

Van thoát và bỏ qua khi lỗi: không lấy được trường lệnh / có chứa hook-allow → exit 0 im lặng; mọi ngoại lệ → exit 0 và ghi một dòng dấu vết ra
stderr (kênh stdout vẫn chỉ xuất JSON; chưa kiểm tra ≠ đạt).
Mã thoát: luôn 0 (dạng cảnh báo, không chặn).
"""
import os
import sys
import json
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

ALLOW_MARK = "hook-allow"
CMD_KEYS = ("command", "cmd", "script")

_GET_CONTENT = re.compile(r"\bGet-Content\b", re.IGNORECASE)
_ENCODING = re.compile(r"-Encoding\b", re.IGNORECASE)
_FILTER = re.compile(r"-Filter\s+['\"]([^'\"]+)['\"]", re.IGNORECASE)
# Thao tác đếm: Measure-Object của PowerShell (gồm -Line) và đếm theo thuộc tính
_COUNT_OP = re.compile(r"Measure-Object|\.Count\b|\.Length\b|-Line\b", re.IGNORECASE)
_HAS_DIGIT = re.compile(r"\d")
# C. Python đọc tệp thiếu encoding (cùng loại với A: vấn đề bảng mã)
_OPEN_CALL = re.compile(r"\bopen\s*\(")
_LEN_CALL = re.compile(r"\blen\s*\(")
_ENCODING_KW = re.compile(r"encoding\s*=")


def _fix_stdout_encoding():
    'Console Windows mặc định dùng GBK, gọi print trực tiếp ký tự không phải ASCII sẽ ném ra UnicodeEncodeError.'
    try:
        import io
        enc = (sys.stdout.encoding or "").lower().replace("-", "")
        if enc != "utf8":
            sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
    except Exception:
        pass


def emit(lines):
    'Đầu ra JSON contract: additionalContext truyền được tới Agent trong PostToolUse. Chỉ xuất một JSON này.'
    msg = "\n".join(lines)
    print(json.dumps({
        "systemMessage": msg,
        "hookSpecificOutput": {"hookEventName": "PostToolUse", "additionalContext": msg},
    }, ensure_ascii=False))


def collect(cmd):
    'Trả về danh sách các dòng gợi ý khớp (danh sách rỗng = không cần gợi ý).'
    notes = []
    counting = bool(_COUNT_OP.search(cmd))
    if counting and _GET_CONTENT.search(cmd) and not _ENCODING.search(cmd):
        notes.append("- `Get-Content` 未指定 `-Encoding`：Windows 默认按 ANSI/GBK 读，"
                     "UTF-8 中文字档的字符数会虚高（本包 ERR-001）。下量化结论前改用 Python 显式编码计数，"
                     "或补 `-Encoding UTF8`。")
    if counting:
        for m in _FILTER.finditer(cmd):
            val = m.group(1)
            if len(val) > 2 and val.startswith("*") and val.endswith("*") and _HAS_DIGIT.search(val):
                notes.append("- `-Filter \"%s\"` 两侧皆通配符且含数字：模糊匹配会把无关文件算进来，"
                             "噪声易被当成事实差异（本包 ERR-004）。存在性核验请用**精确名单逐个**判定，"
                             "不要用通配符统计计数。" % val)
                break
    if _OPEN_CALL.search(cmd) and _LEN_CALL.search(cmd) and not _ENCODING_KW.search(cmd):
        notes.append("- Python 读文件未显式指定 `encoding=`：Windows 默认按 locale 解码，"
                     "UTF-8 中文字档的字符 / 行数会虚高（本包 ERR-001 同类）。"
                     "请写 `encoding='utf-8'`（或 `'utf-8-sig'`）后重新计数。")
    return notes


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

    notes = collect(cmd)
    if not notes:
        return 0
    emit(["⚠️ 测量口径提示（本条命令的结果可能不可信，下结论前先复核）："] + notes)
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as exc:  # fail-open nhưng bắt buộc lưu dấu vết (chưa kiểm tra ≠ đạt)
        try:
            sys.stderr.write('[MEASURE] Tiêu chuẩn đo lường lần này chưa được kiểm tra (fail-open): %r\n' % (exc,))
            sys.stderr.flush()
        except Exception:
            pass
        sys.exit(0)
