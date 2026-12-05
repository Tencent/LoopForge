#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng KHÔNG đi kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse hook (GLOBAL): Phát hiện tổ hợp "gửi dữ liệu ra ngoài" trước khi ghi (lời gọi gửi ra ngoài + nguồn dữ liệu nhạy cảm xuất hiện đồng thời).

Bối cảnh: stdout của PostToolUse không truyền lại cho Agent, chỉ có exit 2 của PreToolUse mới gửi lý do từ chối
về cho Agent; hành vi "gửi dữ liệu nhạy cảm ra ngoài" bắt buộc phải chặn trước khi ghi, nên kiểm tra này được gắn vào PreToolUse.

Quy tắc xác định: **Chế độ tổ hợp** — chỉ xác định vi phạm khi dòng khớp "lời gọi gửi ra ngoài" (bao gồm cửa sổ một số dòng trước đó) đồng thời xuất hiện "nguồn dữ liệu nhạy cảm",
không bắt theo tên hàm đơn lẻ để giảm thiểu tối đa cảnh báo nhầm.

Phần mở rộng áp dụng: .php / .py / .js / .jsx / .ts / .tsx / .java / .go / .sh / .bash

**Phạm vi xác định (chủ động thu hẹp)**: Chỉ kiểm tra "lời gọi gửi ra ngoài phía máy chủ" + "nguồn nhạy cảm rõ ràng" (biến siêu toàn cục /
`request.*` / `req.*` / thông tin xác thực từ biến môi trường). Không bao gồm `fetch`/`axios`/`XMLHttpRequest` phía trình duyệt và
tên biến trần `token`/`password` — loại đầu không thể xác định tĩnh tên miền đích, loại sau xuất hiện dày đặc trong mã xác thực hợp lệ;
chặn chung sẽ khiến van thoát `hook-allow` bị lạm dụng thành thói quen; phần này giao cho `code-review`/`threat-modeling`.

Miễn trừ / Van thoát:
  1. Phần mở rộng mục tiêu không nằm trong tập áp dụng → cho qua; 2. Nội dung có thẻ hook-allow → cho qua;
  3. Bất kỳ ngoại lệ nào → cho qua (fail-open, tuyệt đối không chặn nhầm).

Mã thoát: Khớp → 2 (từ chối và trả lý do về cho Agent); ngược lại trả về 0.

Lưu ý: Các từ khóa nhạy cảm và tên hàm gửi ra ngoài đều được ghép chuỗi để khởi tạo, không xuất hiện nguyên văn chuỗi đầy đủ trong mã nguồn (tránh phần mềm diệt virus xóa nhầm theo heuristic,
    đồng thời tránh hook này tự chặn chính mình khi được ghi lại).
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

EXTS = (".php", ".py", ".js", ".jsx", ".ts", ".tsx", ".java", ".go", ".sh", ".bash")
ALLOW_MARK = "hook-allow"
WINDOW = 3

# --- Lời gọi gửi ra ngoài (ghép chuỗi khởi tạo, tránh chuỗi nguyên văn đầy đủ; chỉ thu thập phía máy chủ) ---
_SEND = re.compile(
    "curl" + "_exec|curl" + "_multi|fsock" + "open|"
    "requests?\\.(?:get|post|put|patch)|url" + "lib\\.request|http\\.client|"
    "urlopen\\s*\\(|"
    "Http" + "Client|URL" + "Connection|Rest" + "Template|Ok" + "Http|"
    "http\\.(?:Get|Post|Head|NewRequest)\\s*\\(|mail\\s*\\(",
    re.IGNORECASE,
)

# --- Nguồn nhạy cảm: dữ liệu nhập từ người dùng hoặc thông tin xác thực môi trường (phải xuất hiện cùng lời gọi gửi ra ngoài mới khớp) ---
# Chủ đích không thu thập tên biến trần (token/password/session_id): xuất hiện thường xuyên trong mã xác thực hợp lệ, chặn nhầm sẽ buộc
# lạm dụng van thoát thường xuyên; tương tự, fetch/axios phía frontend không đưa vào hook này (giao cho code-review/threat-modeling).
_SENS = re.compile(
    "\\$_(?:GET|POST|REQUEST|COOKIE|FILES)\\b|"
    "request\\.(?:form|args|json|data|values|get_json)\\b|"
    "req\\.(?:body|query|params|cookies)\\b|"
    "process\\.env\\.[A-Za-z_]*(?:TOKEN|SECRET|KEY|PASSWORD|PASSWD|CRED)[A-Za-z_]*|"
    "os\\.environ(?:\\[[^\\]]*(?:TOKEN|SECRET|KEY|PASSWORD|PASSWD|CRED)[^\\]]*\\]"
    "|\\.get\\(\\s*['\"][^'\"]*(?:TOKEN|SECRET|KEY|PASSWORD|PASSWD|CRED))|"
    "getenv\\(\\s*['\"][^'\"]*(?:TOKEN|SECRET|KEY|PASSWORD|PASSWD|CRED)",
    re.IGNORECASE,
)

_COMMENT_PREFIX = ("#", "//", "*", "/*", "--")


def new_text_of(tool_input):
    'Lấy phần văn bản mới thêm trong lần ghi này (dùng new_str cho replace, dùng toàn bộ content cho write).'
    for key in ("new_str", "new_string", "content", "text"):
        v = tool_input.get(key)
        if isinstance(v, str) and v:
            return v
    return ""


def scan(text):
    'Trả về [(số dòng, tóm tắt dòng)]; khớp = dòng gửi ra ngoài (hoặc cửa sổ WINDOW dòng trước đó) có chứa nguồn nhạy cảm.'
    hits = []
    lines = text.splitlines()
    for i, line in enumerate(lines):
        s = line.strip()
        if not s or s.startswith(_COMMENT_PREFIX):
            continue
        if not _SEND.search(line):
            continue
        ctx = "\n".join(lines[max(0, i - WINDOW): i + 1])
        if _SENS.search(ctx):
            hits.append((i + 1, s[:120]))
    return hits


def main():
    LC.fix_stdio()
    data, _err = LC.read_stdin_payload()
    if not isinstance(data, dict):
        return 0

    ti = LC.tool_input_of(data)
    path = ti.get("filePath") or ti.get("file_path") or ti.get("path") or ""
    if not path or os.path.splitext(str(path))[1].lower() not in EXTS:
        return 0

    text = new_text_of(ti)
    if not text or ALLOW_MARK in text:
        return 0

    try:
        hits = scan(text)
    except Exception:
        return 0

    if hits:
        print('[EGRESS-BLOCK] Nghi ngờ gửi dữ liệu nhạy cảm ra ngoài (chặn trước khi ghi):')
        for ln, src in hits[:5]:
            print("  - L%d: %s" % (ln, src))
        print('  Cách xử lý: chuyển sang proxy phía máy chủ / ẩn danh hóa dữ liệu trước khi gửi; nếu xác nhận là cảnh báo nhầm, hãy thêm thẻ hook-allow vào nội dung')
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
