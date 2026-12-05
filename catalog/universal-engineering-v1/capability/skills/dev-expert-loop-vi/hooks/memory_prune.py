#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không đi kèm bất kỳ bảo đảm nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook: Lưu trữ các thư mục nhật ký quá KEEP_DAYS ngày trong thư mục gốc bộ nhớ vào `backup/YYYY/MM/`.

- Không chặn (non-blocking): mọi ngoại lệ đều exit 0, tuyệt đối không chặn việc thực thi công cụ gốc.
- Tính tuổi dựa trên **ngày trong tên thư mục** `YYYYMMDD`, không phụ thuộc vào mtime của thư mục.
- Chỉ khớp các thư mục nhật ký dạng `^\\d{8}$` dưới thư mục gốc bộ nhớ (skill này lưu `daily.md` theo từng thư mục ngày);
  tất cả các mục như `backup/` / `errors/` / `knowledge-graph/` / `project_memory.md` / `handoff.md`
  đều được bỏ qua.
- Lũy đẳng (idempotent): thư mục đã lưu trữ không còn ở thư mục gốc nên tự nhiên không xử lý lại; nếu đích đã tồn tại thì bỏ qua và cảnh báo (giữ cả nguồn và đích, cấm xóa nguồn).
- Chỉ di chuyển, không xóa nội dung gốc, giữ lại lịch sử để có thể truy vết.

Phân giải thư mục gốc bộ nhớ giống errors_recall_guard: `AI_MEMORY_DIR` → `PROJECT_ROOT/.ai-memory`
→ truy ngược cwd → truy ngược vị trí script; nếu không tìm thấy thì âm thầm exit 0.
Hỗ trợ `--dry-run` (chỉ báo cáo không di chuyển, dùng cho kiểm chứng phản ví dụ).
"""
import sys
import os
import re
import shutil
import argparse
from datetime import date, datetime

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

KEEP_DAYS = 14
DATE_DIR_RE = re.compile(r"^(\d{4})(\d{2})(\d{2})$")
SKIP_NAMES = {"backup", "errors", "knowledge-graph", "__pycache__"}


def resolve_memory_root():
    'Phân giải thư mục gốc bộ nhớ; trả về None (im lặng) nếu không xác định được.'
    env_dir = os.environ.get("AI_MEMORY_DIR", "")
    if env_dir and os.path.isdir(env_dir):
        return os.path.abspath(env_dir)
    roots = []
    proj = os.environ.get("PROJECT_ROOT", "")
    if proj:
        roots.append(os.path.join(os.path.abspath(proj), ".ai-memory"))
    for start in (os.getcwd(), os.path.dirname(os.path.abspath(__file__))):
        d = os.path.abspath(start)
        while True:
            roots.append(os.path.join(d, ".ai-memory"))
            nd = os.path.dirname(d)
            if nd == d:
                break
            d = nd
    seen = set()
    for r in roots:
        if r in seen:
            continue
        seen.add(r)
        if os.path.isdir(r):
            return r
    return None


def main():
    parser = argparse.ArgumentParser(description='Lưu trữ nhật ký (>KEEP_DAYS ngày)')
    parser.add_argument("--dry-run", action="store_true", help='Chỉ báo cáo không di chuyển (dùng cho kiểm chứng phản ví dụ)')
    args = parser.parse_args()

    # Payload stdin chỉ được đọc để tương thích, không tham gia vào logic
    LC.read_stdin_payload()

    mem_root = resolve_memory_root()
    if not mem_root:
        return 0

    today = date.today()
    archived = []
    skipped = []
    lock = LC.acquire_lock("prune:" + mem_root)
    try:
        for name in os.listdir(mem_root):
            if name in SKIP_NAMES:
                continue
            m = DATE_DIR_RE.match(name)
            if not m:
                continue
            src = os.path.join(mem_root, name)
            if not os.path.isdir(src):
                continue
            try:
                fdate = datetime.strptime(name, "%Y%m%d").date()
            except Exception:
                continue
            if (today - fdate).days <= KEEP_DAYS:
                continue
            dest_dir = os.path.join(mem_root, "backup", m.group(1), m.group(2))
            dst = os.path.join(dest_dir, name)
            if os.path.exists(dst):
                # Cấm xóa bộ nhớ nguồn (khi không có kiểm soát phiên bản, xóa = mất vĩnh viễn). Giữ cả nguồn và đích, cảnh báo rồi bỏ qua.
                skipped.append("%s -> %s" % (src, dst))
                continue
            if args.dry_run:
                archived.append(name)
                continue
            os.makedirs(dest_dir, exist_ok=True)
            shutil.move(src, dst)
            archived.append(name)
    except Exception:
        return 0
    finally:
        LC.release_lock(lock)

    if archived or skipped:
        lines = []
        if archived:
            lines.append("memory_prune: archived %d daily dir(s) >%d days -> backup/%s/%s/ (e.g. %s)"
                         % (len(archived), KEEP_DAYS, archived[0][:4], archived[0][4:6], archived[0]))
        if skipped:
            lines.append("memory_prune: 目标已存在，跳过归档（源保留，请人工核对）：" + "；".join(skipped))
        LC.emit_context(lines)
    return 0


if __name__ == "__main__":
    sys.exit(main())
