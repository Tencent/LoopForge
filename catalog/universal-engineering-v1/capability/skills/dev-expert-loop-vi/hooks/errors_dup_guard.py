#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc của gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL, không chặn): kiểm tra trùng lặp trước khi tạo mới/ghi thêm mục vào sổ kinh nghiệm lỗi, phòng trùng lặp gần giống.

Bù đắp khe hở khử trùng do errors_recall_guard bỏ qua tường minh khi ghi vào vùng bộ nhớ:
recall guard tự loại trừ (self-exclude) lúc ghi từng mục ERR/dòng chỉ mục, nên tại thời điểm tạo mục mới không có ai nhắc «có thể đã tồn tại».

- Chỉ can thiệp khi đích ghi là từng tệp `errors/ERR-*.md` hoặc `error_index.md`; các thao tác ghi khác exit 0 ngay.
- Trích xuất các từ kích hoạt ứng viên từ nội dung ghi lần này, đối chiếu từng mục với chỉ mục đang hoạt động hiện có: trùng từ nguyên/cụm từ >=1 hoặc
  trùng bigram tiếng Trung >=3 sẽ coi là nghi ngờ trùng lặp (tính trọng số riêng cho bigram để tránh báo nhầm các từ 2 chữ tần suất cao như 「弹窗/编辑」).
- Cụm từ ASCII có khoảng trắng (như ERROR 1046) khớp chuỗi con theo nguyên văn sau khi gộp khoảng trắng, không qua giao tập tách từ.
- Luôn exit 0 (không chặn): chỉ nhắc nhở để Agent đối chiếu trước khi tạo (xác nhận từ người dùng).

Việc phân giải thư mục gốc bộ nhớ và phân tích chỉ mục đi qua nguồn duy nhất `ledger_common` (`memory_root`/`err_index_path`/
`load_triggers`: `AI_MEMORY_DIR` → `PROJECT_ROOT/.ai-memory` → truy ngược lên từ cwd/vị trí script;
`ledger_target` phân định đích ghi). Cách tách từ kiểm tra trùng (whole/bigram) và tiêu chí khớp gợi nhớ cố ý khác nhau, xem
docstring của `tokenize`.
"""
import sys
import os
import re
import json
import argparse

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

STRONG_MIN = 1  # Đạt ngưỡng chia sẻ cấp toàn từ/cụm từ này thì coi là nghi ngờ trùng lặp
WEAK_MIN = 3    # Khi chỉ chia sẻ bigram tiếng Trung thì phải đạt ngưỡng này (tránh báo nhầm từ hai chữ tần suất cao như 「弹窗/编辑」)

MAX_HITS = 3


def tokenize(keyword):
    """Tách từ phía kiểm tra trùng lặp (tiêu chí giao whole/bigram) — **khác biệt có chủ đích** với tiêu chí khớp gợi nhớ:

    Gợi nhớ = khớp chuỗi con/ranh giới từ giữa nội dung ghi vào và từ kích hoạt (`ledger_common.tokenize`);
    Kiểm tra trùng = chia sẻ toàn từ/cụm từ và chia sẻ bigram tiếng Trung giữa hai từ kích hoạt (hàm này).
    Hai tiêu chí phục vụ hai quyết định khác nhau, cấm áp dụng lẫn cho nhau; phân tích chỉ mục (`LC.load_triggers`) đã hợp nhất về một nguồn.
    """
    whole, bigram = [], []
    for t in re.split(r"[/\，、,；;]+", keyword):
        t = t.strip().lower()
        if not t:
            continue
        if t.isascii():
            if len(t) < 6:
                continue
            whole.append(t)
        else:
            if len(t) == 1:
                continue
            whole.append(t)            # Toàn từ (ví dụ: 缓存击穿)
            # Chỉ bổ sung bigram cho toàn từ thuần tiếng Trung; không tách từ hỗn hợp có lẫn số/chữ cái để tránh nhiễu bigram ASCII.
            if len(t) >= 3 and re.fullmatch(r"[\u4e00-\u9fff]+", t):
                for i in range(len(t) - 1):
                    bigram.append(t[i:i + 2])
    return whole, bigram


def content_tokens(text):
    """Tách từ phía ứng viên, trả về (cand_whole, cand_bigram, norm_text).

    - Tách theo khoảng trắng trước rồi mới chạy tokenize trên từng từ, đảm bảo chuỗi như 'ehref whhref 后台404'
      trong nội dung được tách thành các từ độc lập.
    - norm_text: nguyên văn chuyển chữ thường với khoảng trắng gộp thành một dấu cách, dùng cho từ kích hoạt ASCII **có chứa khoảng trắng**
      (ERROR 1046 / CREATE TABLE …) để khớp chuỗi con.
    """
    cand_whole, cand_bigram = set(), set()
    for word in re.split(r"\s+", text or ""):
        w, b = tokenize(word)
        cand_whole.update(w)
        cand_bigram.update(b)
    norm_text = re.sub(r"\s+", " ", text or "").lower()
    return cand_whole, cand_bigram, norm_text


def read_event():
    'Đọc JSON sự kiện hook có chịu lỗi; nếu phân tích thất bại sẽ ghi vết thống nhất qua ledger_common (chưa kiểm chứng ≠ đạt).'
    payload, _err = LC.read_stdin_payload()
    return payload if isinstance(payload, dict) else {}


def main():
    parser = argparse.ArgumentParser(description='Bộ bảo vệ kiểm tra trùng lặp khi tạo mục mới trong sổ lỗi')
    parser.add_argument("--event-file", default="", help='Dùng cho kiểm thử: đọc JSON sự kiện hook từ tệp')
    args = parser.parse_args()

    if args.event_file:
        try:
            with open(args.event_file, encoding="utf-8") as f:
                data = json.load(f)
        except Exception:
            return 0
    else:
        data = read_event()
    if not data:
        return 0

    tool_input = LC.tool_input_of(data)
    path = (tool_input.get("filePath") or tool_input.get("file_path")
            or tool_input.get("path") or "")
    if not path:
        return 0
    # Phân loại đường dẫn qua ledger_common (quy ước riêng của skill; áp dụng cho cả mục err đơn lẻ và chỉ mục err)
    if LC.ledger_target(path) not in ('err', 'err_index'):
        return 0

    index_path = LC.err_index_path()
    if not index_path or not os.path.isfile(index_path):
        return 0

    # Loại trừ mã số của chính mình để tránh tự khớp khi cập nhật mục hiện có.
    low = os.path.abspath(path).replace("\\", "/").lower()
    self_id = None
    m = re.search(r"err-(\d+)\.md$", low)
    if m:
        self_id = "ERR-" + m.group(1)
    # Hợp nhất tên khóa: host loại Edit truyền `new_string`, nếu chỉ nhận new_str sẽ lấy rỗng → kiểm tra trùng âm thầm mất tác dụng
    content = (tool_input.get("content") or tool_input.get("new_string")
               or tool_input.get("new_str") or tool_input.get("text")
               or tool_input.get("newText") or tool_input.get("fileText") or "")
    cm = re.search(r"ERR-(\d+)", content, re.IGNORECASE)
    if cm and not self_id:
        self_id = "ERR-" + cm.group(1)

    cand_whole, cand_bigram, norm_text = content_tokens(content)
    if not cand_whole and not cand_bigram:
        return 0

    triggers = LC.load_triggers(index_path)
    if not triggers:
        return 0

    hits = []
    for err_id, keyword, desc in triggers:
        # err_id trong chỉ mục có thể có tiền tố Năm/Tháng/ (như 2026/08/ERR-007), cần căn chỉnh với mã tự loại trừ
        # ERR-XXX trước khi so sánh, nếu không khi sửa mục lỗi cũ sẽ báo nhầm do tự khớp.
        if err_id.split("/")[-1] == self_id:
            continue
        kw_whole, kw_bigram = tokenize(keyword)
        strong = set()
        for t in kw_whole:
            if " " in t:
                if t in norm_text:
                    strong.add(t)
            elif t in cand_whole:
                strong.add(t)
        weak = cand_bigram & set(kw_bigram)
        # Khớp mạnh (toàn từ/cụm từ) chỉ cần 1 kết quả là nghi ngờ trùng; nếu chỉ khớp bigram thì cần >=3.
        if len(strong) >= STRONG_MIN or len(weak) >= WEAK_MIN:
            hits.append((len(strong), len(weak), err_id, desc or keyword, strong, weak))
    if not hits:
        return 0

    hits.sort(key=lambda x: (x[0], x[1]), reverse=True)
    lines = ["[ERR-DUP] 新建/追加踩坑条目与现有条目高度相似，先核对是否重复（踩坑记忆 #4）："]
    lines += ["  疑似重复 %s（强匹配：%s；弱匹配：%s）：%s"
              % (eid, "/".join(sorted(st)) or "无", "/".join(sorted(wk)) or "无", desc)
              for _ns, _nw, eid, desc, st, wk in hits[:MAX_HITS]]
    lines.append("  若确为新坑，请在描述中明确差异点后再建；若重复，更新既有 ERR 的 Recurrence-Count。")
    LC.emit_context(lines)
    return 0


if __name__ == "__main__":
    sys.exit(main())
