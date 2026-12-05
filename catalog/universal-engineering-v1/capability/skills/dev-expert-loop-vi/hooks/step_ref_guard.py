#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn bộ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook: Tự động chạy kiểm tra tính nhất quán số bước liên tệp sau khi sửa tài liệu skill.

Bối cảnh: `hooks/step_ref_check.py` là trình kiểm tra thường trực, nhưng trước đây **không có luồng kích hoạt tự động** —
chỉ dựa vào việc Agent nhớ để chạy thủ công, model yếu bỏ sót sẽ không có cơ chế dự phòng. Hook này bổ sung luồng tự động đó.

Điều kiện kích hoạt (khớp một trong các điều kiện sau là chạy):
- **Trường đường dẫn** (filePath/file_path/path/target_file) của lần gọi công cụ này khớp với
  `SKILL.md` / `README.md` / `FAQ.md` hoặc `references/**.md` dưới thư mục gốc skill (các tệp này chứa tham chiếu số bước liên tệp)
- Hoặc chuỗi **trường lệnh** (command/cmd/script) có xuất hiện `step_ref_check`
> Chỉ kiểm tra trường đường dẫn/lệnh, **không lấy content/new_str** (nếu không, mọi thao tác ghi tài liệu có nhắc đến tên các tệp này đều sẽ kích hoạt nhầm).

Hành vi:
- Gọi `step_ref_check.py --root <thư mục gốc skill>` trong cùng thư mục để đối chiếu số bước; chỉ xuất phản hồi khi phát hiện không khớp hoặc trình kiểm tra
  gặp lỗi nội tại (rc∉{0,1}, chưa kiểm tra ≠ đạt) (kênh gửi PostToolUse = JSON
  `hookSpecificOutput.additionalContext`); không có tham chiếu treo / quá thời gian / lỗi khởi chạy đều im lặng `exit 0`.

Tham số kiểm thử (dùng tạo phản ví dụ, không truyền ở môi trường production): `--root`
Mã thoát: 0 = chưa kích hoạt / không có tham chiếu treo / đã xuất thông báo (bao gồm lỗi nội tại của trình kiểm tra); 1 = phát hiện tham chiếu treo (đã xuất thông báo)
"""
import argparse
import json
import os
import subprocess
import sys

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

HOOK_DIR = os.path.dirname(os.path.abspath(__file__))
# Thư mục gốc skill: script nằm tại <thư mục gốc skill>/hooks/ → lùi lên một cấp
DEFAULT_ROOT = os.path.abspath(os.path.join(HOOK_DIR, ".."))

# Tài liệu skill chứa tham chiếu số bước liên tệp (tương đối theo thư mục gốc skill)
DOC_RELS = ("SKILL.md", "README.md", "FAQ.md")
REFS_REL = "references"

# Chỉ đọc các trường này để xét kích hoạt (tránh văn bản trong content/new_str gây kích hoạt nhầm)
PATH_KEYS = ("filePath", "file_path", "path", "target_file", "notebook_path")
CMD_KEYS = ("command", "cmd", "script")

TIMEOUT = 12          # Timeout cứng cho tiến trình con (giây): nền tảng timeout=15, chừa lại 3s dự phòng; quá thời gian thì im lặng cho qua
MAX_DETAIL_LINES = 8  # Giới hạn số dòng chi tiết hiển thị (tránh trôi màn hình)


def _fix_stdout_encoding():
    'Console mặc định trên Windows dùng GBK, print trực tiếp ký tự không phải ASCII sẽ ném ra UnicodeEncodeError.'
    try:
        enc = (sys.stdout.encoding or "").lower().replace("-", "")
        if enc != "utf8":
            import io
            sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
    except Exception:
        pass


def emit(lines, event="PostToolUse"):
    """Đầu ra theo khế ước JSON: `hookSpecificOutput.additionalContext` có thể truyền tới Agent trong PostToolUse
    (nền tảng chèn qua <system-reminder>). **Chỉ xuất duy nhất JSON này**, không trộn lẫn với lệnh print trần."""
    msg = "\n".join(lines)
    print(json.dumps({
        "systemMessage": msg,
        "hookSpecificOutput": {"hookEventName": event, "additionalContext": msg},
    }, ensure_ascii=False))


def detect_target(tool_input, root):
    'Xác định thay đổi lần này có khớp tài liệu skill hay không; khớp trả về True. Chỉ đọc các trường đường dẫn/lệnh.'
    chunks = []
    for k in PATH_KEYS + CMD_KEYS:
        v = tool_input.get(k)
        if isinstance(v, str) and v.strip():
            chunks.append(v.replace("\\", "/"))
    blob = " ".join(chunks).lower()
    if not blob:
        return False
    if "step_ref_check" in blob:
        return True
    try:
        for rel in DOC_RELS:
            if os.path.join(root, rel).replace("\\", "/").lower() in blob:
                return True
        if (os.path.join(root, REFS_REL).replace("\\", "/").lower() in blob
                and ".md" in blob):
            return True
        # Dự phòng: cách viết đường dẫn tương đối (SKILL.md / references/xxx.md) được xét theo từng thành phần đường dẫn;
        # Cấm khớp chuỗi con trần — `my-skill.md`/`xxx/faq.md` nếu khớp chuỗi con sẽ kích hoạt nhầm kiểm tra toàn phần
        tokens = [t for t in blob.replace("\\", "/").split("/") if t]
        if any(rel.lower() in [t.lower() for t in tokens] for rel in DOC_RELS):
            return True
        if any(t.lower() == REFS_REL.lower() for t in tokens) and ".md" in blob:
            return True
    except Exception:
        return False
    return False


def main():
    _fix_stdout_encoding()
    parser = argparse.ArgumentParser(description='Tự động chạy kiểm tra tính nhất quán số bước sau khi sửa tài liệu skill')
    parser.add_argument("--root", default=DEFAULT_ROOT, help='Thư mục gốc skill (mặc định: thư mục cha của script)')
    args = parser.parse_args()
    root = os.path.abspath(args.root)

    data, _err = LC.read_stdin_payload()
    if not isinstance(data, dict):
        return 0  # Mọi ngoại lệ phân tích cú pháp đều cho qua (không chặn)

    tool_input = LC.tool_input_of(data)
    if not isinstance(tool_input, dict):
        return 0
    if not detect_target(tool_input, root):
        return 0  # Thao tác ghi không liên quan đến tài liệu skill: im lặng (không gây nhiễu)

    checker = os.path.join(HOOK_DIR, "step_ref_check.py")
    if not os.path.isfile(checker):
        return 0  # Thiếu trình kiểm tra: cho qua (tuyệt đối không ảnh hưởng việc thực thi công cụ gốc)
    cmd = [sys.executable, checker, "--root", root]
    try:
        proc = subprocess.run(cmd, cwd=root, capture_output=True, timeout=TIMEOUT)
    except Exception:
        return 0  # Hết thời gian chờ/khởi chạy thất bại: cho qua âm thầm

    if proc.returncode == 0:
        return 0  # Nhất quán: im lặng (không gây nhiễu)
    if proc.returncode != 1:
        # Bản thân trình kiểm tra thất bại (như rc=3: thiếu references, v.v.): chưa kiểm tra ≠ đạt, phải gửi tới Agent
        err_text = (proc.stderr or b"").decode("utf-8", "replace").strip()
        reason = err_text.splitlines()[-1][:200] if err_text else "（校验器未输出原因）"
        reason = reason.replace(root, "<技能根>")  # Hiển thị lỗi: không in ra đường dẫn tuyệt đối
        emit(["[STEP-REF] 校验器未能完成检查（rc=%d）：本次步骤号一致性未校验（非通过）"
              % proc.returncode,
              "技能根: %s" % root,
              "原因: %s" % reason,
              "处置：手动跑 `python hooks/step_ref_check.py` 复核；修复环境后重试"])
        return 0

    out = (proc.stdout or b"").decode("utf-8", "replace")
    detail = [ln.strip() for ln in out.splitlines()
              if ("不匹配" in ln or "期望" in ln or "上下文" in ln)][:MAX_DETAIL_LINES]
    if not detail:
        detail = ["（校验器未输出明细；请手动跑 step_ref_check.py 复核）"]
    emit(["[STEP-REF] 跨文件步骤号一致性：发现不匹配（hook 自动执行，对齐 跨文件引用一致性）",
          "技能根: %s" % root] + detail +
         ["处置：改正引用文案或目标 reference 章节号；自查 `python hooks/step_ref_check.py`"])
    return 1


if __name__ == "__main__":
    sys.exit(main())
