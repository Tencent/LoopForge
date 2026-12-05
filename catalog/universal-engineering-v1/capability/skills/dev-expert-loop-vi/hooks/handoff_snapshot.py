#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không đi kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreCompact hook (GLOBAL): ghi snapshot bàn giao ≤2KB vào thư mục gốc bộ nhớ dự án trước khi nén ngữ cảnh.

Vị trí lưu: {PROJECT_ROOT}/.ai-memory/_handoff_snapshot.md
(PROJECT_ROOT được phân giải theo «Giao thức dò tìm thư mục gốc đường dẫn» của project-memory-management, tuyệt đối
không gán cứng .codebuddy hay đường dẫn quy ước của IDE khác; bộ nhớ đi theo dự án, dùng chung đa IDE.)

hook không lấy được nội dung hội thoại nên snapshot được suy xuất từ hệ thống tệp (thông tin định vị lại hữu ích nhất sau khi nén):
- Các tệp dự án bị sửa trong 4 giờ gần đây (loại trừ thư mục sao lưu/phụ thuộc/cache/bộ nhớ), lấy 25 tệp mới nhất theo thời gian giảm dần
- Dòng trạng thái của Plan/*.md hiện tại (## 状态)
- Tên tệp memory hằng ngày mới nhất
"""
import sys
import os
import re
import time

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

CUTOFF_HOURS = 4
MAX_FILES = 25
MAX_SCAN_ENTRIES = 20000  # Nền tảng PreCompact có timeout=20s, dự án lớn cần đặt giới hạn trên để tránh quá giờ và lỗi âm thầm
EXCLUDE = {"backup", "vendor", "node_modules", "uploads",
           ".git", ".codebuddy", ".ai-memory", "ecachefiles",
           "__pycache__", "dist", "build", "cache", "tmp", "temp", "logs", "runtime"}
# Loại trừ phần mở rộng tệp sao lưu/tạm thời (tránh .bak / .bak.N của backup_on_write làm nhiễu snapshot)
EXCLUDE_EXT = {".bak", ".tmp", ".log", ".cache", ".pyc", ".swp", ".swo"}
# splitext("x.php.bak.1")[1] == ".1" không nằm trong EXCLUDE_EXT ⇒ các bản sao lưu xoay vòng .bak.1~.bak.9 đều lọt lưới;
# Nếu bản sao lưu lẫn vào danh sách thay đổi trong 4 giờ gần đây sẽ gây sai lệch khi định vị lại, nên kiểm tra toàn bộ hậu tố tên tệp
_BAK_ROT_RE = re.compile(r"\.bak(\.\d+)?$", re.IGNORECASE)


def _find_git_root(start):
    'Tìm ngược lên thư mục .git gần nhất, trả về thư mục chứa nó (gốc repository), không tìm thấy trả về None.'
    d = os.path.abspath(start)
    while True:
        if os.path.isdir(os.path.join(d, ".git")):
            return d
        nd = os.path.dirname(d)
        if nd == d:
            return None
        d = nd


def resolve_project_root(root):
    """Phân giải PROJECT_ROOT theo «Giao thức dò tìm thư mục gốc đường dẫn» của skill:

    1. Biến môi trường PROJECT_ROOT (dùng chung đa IDE, ưu tiên): đường dẫn tuyệt đối dùng trực tiếp, đường dẫn tương đối ghép theo root.
    2. Thư mục gốc Git repository: tìm ngược lên thư mục chứa .git.
    3. Thư mục gốc workspace IDE: chỉ fallback khi bản thân cwd đã chứa .ai-memory (xác thực là gốc bộ nhớ dự án).
    4. Không khớp mục nào ở trên: hook không thể hỏi người dùng, trả về None (bên gọi tự bỏ qua, nghiêm cấm tự tạo thư mục).
    """
    env = os.environ.get("PROJECT_ROOT")
    if env:
        return env if os.path.isabs(env) else os.path.join(root, env)
    git_root = _find_git_root(root)
    if git_root:
        return git_root
    if os.path.isdir(os.path.join(root, ".ai-memory")):
        return root
    return None


def main():
    LC.read_stdin_payload()

    cwd = os.getcwd()
    proj_root = resolve_project_root(cwd)
    if not proj_root:
        # Không phân giải được gốc dự án (như chạy trong thư mục skill, hoặc runtime lưu bộ nhớ trong cơ sở dữ liệu không ghi xuống hệ thống tệp): bỏ qua ghi đĩa
        return 0
    mem_dir = os.path.join(proj_root, ".ai-memory")
    root = proj_root  # Mọi thao tác quét và đường dẫn tương đối đều lấy gốc dự án đã phân giải làm chuẩn
    cutoff = time.time() - CUTOFF_HOURS * 3600

    recent = []
    scanned = 0
    truncated = False
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames
                       if d.lower() not in EXCLUDE and not d.startswith(".")]
        for fn in filenames:
            scanned += 1
            if scanned > MAX_SCAN_ENTRIES:
                truncated = True
                break
            # Lọc tệp sao lưu/tạm thời: tập hợp phần mở rộng + kiểm tra toàn bộ tên xoay vòng .bak.N
            ext = os.path.splitext(fn)[1].lower()
            if ext in EXCLUDE_EXT or _BAK_ROT_RE.search(fn):
                continue
            fp = os.path.join(dirpath, fn)
            try:
                mtime = os.path.getmtime(fp)
            except OSError:
                continue
            if mtime >= cutoff:
                recent.append((mtime, fp))
        if truncated:
            break
    recent.sort(reverse=True)
    recent = recent[:MAX_FILES]

    def rel(p):
        return os.path.relpath(p, root).replace("\\", "/")

    lines = ["# 压缩交接快照 (PreCompact 自动生成)", ""]
    lines.append("生成时间: " + time.strftime("%Y-%m-%d %H:%M:%S"))
    lines.append("工作区: " + root)
    if truncated:
        lines.append("扫描: 已达 %d 文件上限，近 %d 小时列表可能不完整"
                     % (MAX_SCAN_ENTRIES, CUTOFF_HOURS))
    lines.append("")

    # Thứ tự xuất: trạng thái Plan → bộ nhớ mới nhất → danh sách tệp thay đổi (đặt phần quan trọng nhất lên trước để tránh mất khi bị cắt)

    # Trạng thái Plan (tương thích hoa/thường tên thư mục Plan/plan)
    lines.append("## 进行中计划 (Plan/*.md 状态)")
    plan_dir = None
    for name in ("Plan", "plan"):
        candidate = os.path.join(root, name)
        if os.path.isdir(candidate):
            plan_dir = candidate
            break
    if plan_dir:
        for fn in sorted(os.listdir(plan_dir)):
            if not fn.endswith("_plan.md"):
                continue
            p = os.path.join(plan_dir, fn)
            status = ""
            try:
                with open(p, encoding="utf-8", errors="ignore") as f:
                    plines = f.read().splitlines()
                # Giá trị trạng thái có thể nằm cùng dòng (`## 状态: 进行中`) hoặc dòng tiếp theo (`## 状态` đứng riêng); lấy cả hai trường hợp,
                # quy tắc đồng nhất với việc quét 4 dòng kế tiếp của plan_guard.has_active_plan.
                for i, ln in enumerate(plines):
                    if not ln.strip().startswith("## 状态"):
                        continue
                    parts = [ln.strip()]
                    for j in range(i + 1, min(i + 4, len(plines))):
                        nxt = plines[j].strip()
                        if nxt.startswith("## "):
                            break
                        if nxt:
                            parts.append(nxt)
                            break
                    status = " ".join(parts)
                    break
            except OSError:
                pass
            lines.append("- %s  %s" % (fn, status))
    else:
        lines.append("- (无 Plan 目录)")
    lines.append("")

    # memory mới nhất (sắp xếp theo mtime để tránh sai lệch với tên tệp không theo định dạng ngày)
    lines.append("## 最新记忆")
    if os.path.isdir(mem_dir):
        mds = []
        for f in os.listdir(mem_dir):
            if not f.endswith(".md"):
                continue
            fp = os.path.join(mem_dir, f)
            try:
                mds.append((os.path.getmtime(fp), f))
            except OSError:
                continue
        mds.sort(reverse=True)  # Sắp xếp giảm dần theo mtime, mới nhất đứng trước
        rel_mem = os.path.relpath(mem_dir, root).replace("\\", "/")
        if mds:
            lines.append("- 最新: %s/%s" % (rel_mem, mds[0][1]))
        else:
            lines.append("- (无)")
    else:
        lines.append("- (无 memory 目录)")
    lines.append("")

    # Danh sách tệp thay đổi (đặt cuối cùng để khi bị cắt chỉ mất danh sách tệp, không mất Plan/bộ nhớ)
    lines.append("## 近 %d 小时改动文件 (前 %d)" % (CUTOFF_HOURS, MAX_FILES))
    if recent:
        for mtime, fp in recent:
            lines.append("- %s  (%s)" % (rel(fp),
                                          time.strftime("%m-%d %H:%M", time.localtime(mtime))))
    else:
        lines.append("- (无)")

    out = "\n".join(lines) + "\n"
    b = out.encode("utf-8")
    if len(b) > 2048:
        # Cắt theo byte và giải mã an toàn tại ranh giới ký tự, tránh cắt ngang ký tự tiếng Trung đa byte
        b = b[:2048]
        out = b.decode("utf-8", errors="ignore")
    try:
        os.makedirs(mem_dir, exist_ok=True)
        snap = os.path.join(mem_dir, "_handoff_snapshot.md")
        tmp = snap + ".tmp"
        # Ghi nhị phân: tránh chế độ văn bản của Windows chuyển \n thành \r\n làm phình tệp vượt quá 2048
        with open(tmp, "wb") as f:
            f.write(out.encode("utf-8"))
        try:
            os.replace(tmp, snap)  # Thay thế nguyên tử, tránh lỗi ghi khi tệp đích đang bị khóa đọc
        except OSError:
            # Trường hợp hiếm khi tệp đích bị khóa: chuyển về ghi đè trực tiếp
            with open(snap, "wb") as f:
                f.write(out.encode("utf-8"))
            try:
                os.remove(tmp)
            except OSError:
                pass
    except OSError:
        return 0
    return 0


if __name__ == "__main__":
    sys.exit(main())
