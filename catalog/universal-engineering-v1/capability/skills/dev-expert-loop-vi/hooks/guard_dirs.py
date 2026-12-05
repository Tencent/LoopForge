#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse hook (GLOBAL): Chặn các thao tác ghi vào thư mục dữ liệu/phụ thuộc.

Khớp với lằn ranh đỏ an toàn và các thư mục được bảo vệ: uploads (thư mục tải lên, cấm sửa mã nguồn thủ công), backup (nơi lưu bản khôi phục),
vendor/node_modules (thư viện phụ thuộc) không được để AI chỉnh sửa mã nguồn ghi trực tiếp. Khớp là exit 2 để chặn ngay.
- Chỉ kiểm tra thư mục chứa chính đường dẫn tệp đích, không chặn nhầm thư mục cha bình thường.
- Sự kiện dạng lệnh (Bash/PowerShell) không có file_path, chuyển sang đánh giá theo "động từ ghi/xóa + tên thư mục được bảo vệ";
  lệnh chỉ đọc được cho qua, trong lệnh có `hook-allow` có thể cho qua tường minh.
- Xuất ra lý do từ chối rõ ràng để AI nhận biết ngay và chuyển hướng.
"""
import sys
import os

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Các thư mục cấm AI ghi trực tiếp (dữ liệu/phụ thuộc/khôi phục, không phân biệt hoa thường)
FORBIDDEN = {"uploads", "backup", "vendor", "node_modules"}
ROOT_MARKERS = (".git", ".ai-memory", ".codebuddy")


def _project_root(path):
    'Gốc dự án: biến môi trường PROJECT_ROOT → ngược lên tìm thư mục đánh dấu → None (không xác định được gốc).'
    env = os.environ.get("PROJECT_ROOT", "")
    if env and os.path.isdir(env):
        return os.path.abspath(env)
    d = os.path.dirname(os.path.abspath(path))
    while True:
        if any(os.path.exists(os.path.join(d, m)) for m in ROOT_MARKERS):
            return d
        nd = os.path.dirname(d)
        if nd == d:
            return None
        d = nd


def _forbidden_parts(path):
    'Các phân đoạn thư mục cần kiểm tra: tương đối so với gốc dự án; khi không có gốc (hoặc gốc không phải thư mục cha) thì lùi về 4 đoạn cuối để tránh nhầm lẫn do thư mục cha trùng tên.'
    ap = os.path.abspath(path)
    root = _project_root(path)
    if root:
        rel = os.path.relpath(ap, root)
        if not rel.startswith(".."):
            return rel.replace("\\", "/").lower().split("/")[:-1]
    return ap.replace("\\", "/").lower().split("/")[-4:]


def main():
    LC.fix_stdio()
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
        # Phía lệnh (Bash/PowerShell): thao tác xóa/ghi đĩa ở phiên bản 5.0 không có file_path, chỉ có thể kiểm tra chuỗi lệnh
        if LC.shell_command(tool_input).lower().find("hook-allow") >= 0:
            return 0
        hit = LC.shell_write_hit(tool_input, FORBIDDEN)
        if hit:
            print('[GUARD-BLOCK] Từ chối ghi/xóa thư mục được bảo vệ thông qua lệnh: %s' % hit)
            print("uploads/backup/vendor/node_modules 不应由 AI 直接改动；"
                  "确需改动用写工具并在计划中说明理由（或在命令内加 hook-allow）。")
            return 2  # Chặn
        return 0

    if any(part in FORBIDDEN for part in _forbidden_parts(path)):
        print('[GUARD-BLOCK] Từ chối ghi vào thư mục được bảo vệ: %s' % path)
        print("该目录(uploads/backup/vendor/node_modules)不应由 AI 直接编辑源码，"
              "如确需改动请先在计划中明确并说明理由。")
        return 2  # Chặn
    return 0


if __name__ == "__main__":
    sys.exit(main())
