#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""Bản nháp hook "thu thập kinh nghiệm" đa công cụ (dùng chung cho PostToolUse / UserPromptSubmit).

Tham khảo ý tưởng thiết kế từ activator.sh + error-detector.sh của elf-improving-agent,
viết lại bằng Python để tương thích với Windows và mọi công cụ Agent (CodeBuddy / Trae / Cursor /
Claude Code / Codex / OpenClaw), không phụ thuộc vào runtime bash của một nền tảng đơn lẻ.

Nguyên tắc thiết kế (nhất quán với 28 hook bảo vệ hiện có của dev-expert):
- Tương thích đa công cụ: hỗ trợ chịu lỗi nhiều tên trường sự kiện từ stdin (tool_input/filePath/file_path/path,
  tool_response/tool_output/output/result, prompt/query/user_input).
- Không chặn (non-blocking): mặc định exit 0 (chỉ in văn bản nhắc nhở để Agent tự quyết định); khi bật --strict và khớp tín hiệu thì exit 1 (nhắc nhở mạnh).
- Không tự động ghi tệp: tuân thủ nguyên tắc của elf "nhắc nhở thay vì tự ghi" + điều cấm của error-ledger "không ghi khi chưa xác nhận",
  chỉ xuất nhắc nhở "đề xuất ghi nhận", để Agent quyết định có lưu xuống .ai-memory/ hay không.
- Nhắc nhở chống trùng lặp: quét error_index.md để xác định Recurrence, khi tái diễn sẽ nhắc cập nhật Recurrence-Count.

Tín hiệu kích hoạt:
- Tín hiệu lỗi (đầu ra công cụ/lệnh chứa từ khóa): 16 từ khóa của elf + phần mở rộng theo ngữ cảnh dev-expert.
- Tín hiệu chỉnh sửa (đầu vào người dùng chứa mẫu câu): danh sách tiếng Trung/Anh, chỉ kiểm tra khi dùng --mode correction hoặc sự kiện có đầu vào người dùng.

Mã thoát (exit code):
  0 = không có tín hiệu / chỉ nhắc nhở (mặc định không chặn)
  1 = khớp tín hiệu và bật --strict (nhắc nhở mạnh, vẫn không chặn thao tác ghi/thực thi đã hoàn tất)
"""
import sys
import os
import re
import argparse

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

try:  # Tương thích console GBK (văn bản gợi ý và đoạn đầu ra công cụ có thể chứa ký tự tiếng Trung/ký hiệu)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass

# ---- Từ khóa lỗi (quét đầu ra lệnh/công cụ) ----
ERROR_PATTERNS = [
    "error:", "Error:", "ERROR:", "failed", "FAILED",
    "command not found", "No such file", "Permission denied",
    "fatal:", "Exception", "Traceback", "npm ERR!",
    "ModuleNotFoundError", "SyntaxError", "TypeError",
    "exit code", "non-zero",
    # Mở rộng ngữ cảnh dev-expert
    "Parse error", "Fatal error", "PHP Fatal", "PHP Warning",
    "断言失败", "AssertionError", "测试失败", "未通过", "GATE-CHECK 不足",
]

# ---- Mẫu câu sửa lỗi của người dùng (quét đầu vào người dùng) ----
CORRECTION_PATTERNS = [
    "不对", "错了", "搞混", "实际上", "应该是", "你理解", "你误会",
    "纠正", "混淆", "你之前",
    "no, that", "actually", "you're wrong", "that's outdated", "not right",
    "i said",
]


def read_event():
    'Đọc JSON sự kiện hook có khả năng chịu lỗi; trả về dict rỗng nếu phân tích cú pháp thất bại (exit 0 âm thầm).'
    payload, _err = LC.read_stdin_payload()
    return payload if isinstance(payload, dict) else {}


def pick(data, *keys, default=""):
    'Lấy chuỗi không rỗng đầu tiên từ danh sách tên trường đa nguồn.'
    for k in keys:
        v = data.get(k)
        if isinstance(v, str) and v.strip():
            return v
    return default


def get_output(data):
    return pick(data, "tool_response", "tool_output", "output", "result", "stdout", default="")


def get_prompt(data):
    return pick(data, "prompt", "query", "user_input", "input", default="")


def get_tool_name(data):
    return pick(data, "tool_name", "toolName", "name", default="")


def scan_error(text):
    'Trả về từ khóa lỗi khớp đầu tiên, hoặc None.'
    for p in ERROR_PATTERNS:
        if p in text:
            return p
    return None


def scan_correction(text):
    'Trả về mẫu câu sửa lỗi khớp đầu tiên, hoặc None.'
    low = text.lower()
    for p in CORRECTION_PATTERNS:
        if p.lower() in low:
            return p
    return None


def find_recurrence(index_path, keyword):
    'Quét error_index.md, trả về danh sách ERR-ID hiện có chứa từ khóa này (dùng để gợi ý chống trùng lặp).'
    if not index_path or not os.path.isfile(index_path):
        return []
    try:
        with open(index_path, encoding="utf-8") as f:
            content = f.read()
    except OSError:
        return []
    hits = []
    for line in content.splitlines():
        if "|" not in line:
            continue
        if keyword.lower() in line.lower():
            m = re.search(r"ERR-\d+", line)
            if m and m.group(0) not in hits:
                hits.append(m.group(0))
    return hits


def main():
    parser = argparse.ArgumentParser(description='Hook ghi nhận học hỏi liên công cụ (bản nháp)')
    parser.add_argument(
        "--mode", choices=["auto", "correction"], default="auto",
        help='auto=quét đầu ra+đầu vào; correction=chỉ quét câu sửa lỗi từ đầu vào người dùng',
    )
    parser.add_argument(
        "--strict", action="store_true",
        help='exit 1 khi khớp tín hiệu (cảnh báo mạnh, vẫn không chặn)',
    )
    parser.add_argument(
        "--index", default="",
        help='Đường dẫn error_index.md (mặc định phân giải qua ledger_common.err_index_path())',
    )
    args = parser.parse_args()

    data = read_event()
    if not data:
        return 0

    tool_name = get_tool_name(data)
    output = get_output(data)
    prompt = get_prompt(data)

    signal_kind = None
    signal_word = None
    snippet = ""

    if args.mode == "correction":
        c = scan_correction(prompt)
        if c:
            signal_kind, signal_word, snippet = "correction", c, prompt[:200]
    else:
        e = scan_error(output)
        if e:
            signal_kind, signal_word, snippet = "error", e, output[:200]
        else:
            c = scan_correction(prompt)
            if c:
                signal_kind, signal_word, snippet = "correction", c, prompt[:200]

    if not signal_kind:
        return 0

    # Gợi ý chống trùng / Recurrence: định vị chỉ mục qua nguồn đơn LC (cấm hardcode ứng viên đơn PROJECT_ROOT/.ai-memory)
    index_path = args.index or LC.err_index_path() or ''
    index_located = bool(index_path and os.path.isfile(index_path))
    hits = find_recurrence(index_path, signal_word) if index_located else []

    lines = ["[LEARN-CAPTURE] 检测到可提炼信号（建议记录到 error-ledger）",
             "  类型: %s | 关键词: %s" % (signal_kind, signal_word),
             "  工具: %s" % (tool_name or "unknown"),
             "  片段: %s" % snippet.replace("\n", " ").strip()]
    if hits:
        lines.append("  复现提示: 已记录 %s，建议更新其 Recurrence-Count" % ", ".join(hits))
    elif not index_located:
        # Cấm hiển thị "không tìm thấy chỉ mục" thành "không có lịch sử" — điều đó sẽ dẫn đến tạo mục trùng lặp
        lines.append("  复现提示: 反册索引未定位（LC 解析未命中），去重提示不可用；"
                     "设 AI_MEMORY_DIR 或在含 .ai-memory/ 的目录运行后重试")
    else:
        lines.append("  复现提示: 未见历史记录，建议新建 ERR-XXX 并附 Recurrence-Count: 1")
    lines.append("  动作: 落 errors/<年>/<月>/ERR-XXX.md 单条，再重跑索引生成器（禁手工追写索引行）")
    LC.emit_context(lines)

    return 1 if args.strict else 0


if __name__ == "__main__":
    sys.exit(main())
