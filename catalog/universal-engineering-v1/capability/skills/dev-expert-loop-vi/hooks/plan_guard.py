#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không đi kèm bất kỳ bảo đảm nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse hook (GLOBAL): Bắt buộc phải có *_plan.md đang thực hiện trước khi sửa thư mục lõi (đồng bộ với cổng kiểm soát lập kế hoạch).

- Chặn thao tác ghi tệp mã nguồn nằm trong "thư mục lõi/nguy hiểm"; không chặn tests/, Plan/, thư mục phụ thuộc/tài nguyên.
- Điều kiện chặn: đích nằm trong thư mục lõi VÀ dưới Plan/ của workspace đó không có tệp *_plan.md nào ở trạng thái Đang lập kế hoạch / Đang thực hiện.
- Điều kiện cho qua (ngoại lệ có chủ đích): tự động cho qua khi workspace chưa tạo thư mục Plan/ (không có hệ thống Plan) để tránh ảnh hưởng nhầm các dự án không dùng quy trình này. Hành vi này nhất quán với "bắt buộc lập kế hoạch" — cổng kiểm soát lập kế hoạch áp dụng cho các dự án đã dùng hệ thống Plan.
- Khi khớp sẽ chặn bằng exit 2 và nhắc tạo kế hoạch trước (luồng Trivial Fix xem tại luồng nhanh mức nhẹ, nhưng sửa đổi thư mục lõi vẫn bắt buộc lập kế hoạch).

Có thể cấu hình (biến môi trường, phân cách bằng dấu chấm phẩy, dùng giá trị mặc định nếu chưa thiết lập):
- PLAN_GUARD_CORE_DIRS: tập tên thư mục lõi, mặc định src;app;lib;core;internal;system;engine
- PLAN_GUARD_EXCLUDE_DIRS: tập tên thư mục loại trừ, mặc định tests;Plan;backup;vendor;node_modules;uploads;.codebuddy;dist;build;public;static;assets;test;__pycache__;.git
- PLAN_GUARD_TARGET_EXTS: các phần mở rộng tệp bị chặn, mặc định .php;.js;.ts;.jsx;.tsx;.py;.java;.go;.vue

Tên thư mục không phân biệt hoa thường: `Plan/` và `plan/` được nhận diện như nhau (trên ổ đĩa phân biệt hoa thường, cài đặt cũ chỉ nhận chữ hoa,
khiến việc xác định workspace thất bại ⇒ cổng kiểm soát âm thầm mất hiệu lực, cùng nguồn gốc với kiểm tra p.lower() của plan_quality_guard).
Công tắc chính là "có thư mục Plan hay không" và "trạng thái kế hoạch": dự án chưa áp dụng hệ thống Plan không đặt `Plan/` sẽ được cho qua hoàn toàn,
dự án đã áp dụng chỉ cần chuyển kế hoạch sang "Đã hoàn thành/Đã hủy" sẽ được coi là không có tác vụ đang chạy — không đặt thêm công tắc env/tệp riêng.

Dự án CMS (như EmpireCMS) cần thiết lập:
- PLAN_GUARD_CORE_DIRS=e/class;e/data;e/config;e/mods;e/member;e/template;e/admin
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

def _split_env(name, default):
    """Đọc tập hợp phân cách bằng dấu chấm phẩy từ biến môi trường, dùng giá trị mặc định nếu chưa thiết lập.

    Tập tên thư mục luôn được chuẩn hóa về chữ thường: bên gọi so sánh theo phân đoạn đường dẫn đã lowercased,
    các mục chứa chữ hoa (như `Plan` trong tập mặc định) sẽ không bao giờ khớp được (miễn trừ âm thầm mất hiệu lực).
    """
    val = os.environ.get(name, "")
    if not val.strip():
        return {d.lower() for d in default}
    return set(p.strip().lower() for p in val.split(";") if p.strip())

# Thư mục lõi: có thể cấu hình qua PLAN_GUARD_CORE_DIRS; mặc định là các thư mục gốc mã nguồn thông dụng
CORE_DIRS = _split_env(
    "PLAN_GUARD_CORE_DIRS",
    {"src", "app", "lib", "core", "internal", "system", "engine"},
)
# Thư mục loại trừ: có thể cấu hình qua PLAN_GUARD_EXCLUDE_DIRS; mặc định là tập loại trừ dùng chung
EXCLUDE_DIRS = _split_env(
    "PLAN_GUARD_EXCLUDE_DIRS",
    {
        "tests", "test", "Plan", "backup", "vendor", "node_modules",
        "uploads", ".codebuddy", "dist", "build", "public",
        "static", "assets", "__pycache__", ".git",
    },
)
# Phần mở rộng bị chặn: có thể cấu hình qua PLAN_GUARD_TARGET_EXTS
TARGET_EXTS = _split_env(
    "PLAN_GUARD_TARGET_EXTS",
    {".php", ".js", ".ts", ".jsx", ".tsx", ".py", ".java", ".go", ".vue"},
)

# Dòng tiêu đề trạng thái: tương thích hai cách viết, đồng nhất với logic kiểm tra của handoff_snapshot.py.
# ① "状态" ("## 状态") đứng riêng một dòng, giá trị trạng thái ghi ở dòng kế tiếp (mẫu chuẩn canonical của cổng kiểm soát kế hoạch)
# ② "## 状态: 进行中" giá trị trạng thái viết cùng dòng sau dấu hai chấm (cách viết trong delivery-assurance.md)
# Không dùng regex neo cuối dòng chặt chẽ nữa, tránh bỏ sót định dạng "giá trị cùng dòng" gây chặn nhầm.

PLAN_DIR_NAME = "plan"          # Tên thư mục, chuyển về chữ thường (lower) khi so sánh (Plan / plan tương đương nhau)


def _plan_dir(parent):
    """Trả về đường dẫn thực của thư mục tên `Plan`/`plan` dưới parent; nếu không có thì trả về None.

    Không phân biệt hoa thường: trên Linux/macOS khi thư mục tên `plan`, cách cũ `isdir(parent/"Plan")`
    luôn là False ⇒ workspace bị coi là rỗng ⇒ cho qua luôn, cổng kiểm soát mất hiệu lực âm thầm. Ở đây so sánh
    theo `name.lower()`, đồng bộ với logic kiểm tra phân đoạn thư mục của `plan_quality_guard.py`.
    """
    try:
        names = os.listdir(parent)
    except OSError:
        return None
    for name in names:
        p = os.path.join(parent, name)
        if name.lower() == PLAN_DIR_NAME and os.path.isdir(p):
            return p
    return None


def find_workspace(path):
    'Tìm ngược lên thư mục cha có chứa thư mục con Plan/plan để làm workspace.'
    d = os.path.dirname(path)
    while True:
        if _plan_dir(d):
            return d
        nd = os.path.dirname(d)
        if nd == d:
            return None
        d = nd


def has_active_plan(workspace):
    """Nếu trong Plan/*.md có kế hoạch ở trạng thái 规划中/进行中 thì được coi là đang kích hoạt.

    Giá trị trạng thái có thể nằm cùng dòng với "## 状态" (## 状态: 进行中) hoặc ở dòng kế tiếp (mẫu chuẩn canonical của cổng kiểm soát kế hoạch),
    cả hai cách viết đều được nhận diện, nhất quán với logic startswith("## 状态") của handoff_snapshot.py.
    """
    plan_dir = _plan_dir(workspace)
    if not plan_dir:
        return False
    try:
        names = sorted(os.listdir(plan_dir))
    except OSError:
        return False
    for fn in names:
        if not fn.endswith("_plan.md"):
            continue
        p = os.path.join(plan_dir, fn)
        try:
            with open(p, encoding="utf-8", errors="ignore") as f:
                lines = f.read().splitlines()
        except OSError:
            continue
        for i, line in enumerate(lines):
            stripped = line.strip()
            if not stripped.startswith("## 状态"):
                continue
            # Chỉ lấy giá trị trạng thái ở hai vị trí: sau dấu hai chấm cùng dòng, hoặc dòng không rỗng đầu tiên sau tiêu đề. Cấm tìm từ khóa trong cả đoạn——
            # Nội dung quanh kế hoạch đã hoàn tất có chứa "…无进行中事项" sẽ bị nhận nhầm là đang kích hoạt ⇒ cổng kiểm soát bị qua mặt.
            same = stripped.split(":", 1)[1] if ":" in stripped else ""
            if re.search(r'(规划中|进行中)', same):
                return True
            for j in range(i + 1, min(i + 4, len(lines))):
                nxt = lines[j].strip()
                if not nxt:
                    continue  # Cho phép có dòng trống giữa tiêu đề và giá trị
                if nxt.startswith("## "):
                    break  # Dòng không rỗng đầu tiên đã là tiêu đề kế tiếp: mục này không có giá trị trạng thái
                return bool(re.search(r'(规划中|进行中)', nxt))
            break
    return False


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
        return 0
    path = os.path.abspath(path)
    ext = os.path.splitext(path)[1].lower()
    if ext not in TARGET_EXTS:
        return 0

    workspace = find_workspace(path)
    if workspace is None:
        return 0  # Không có hệ thống Plan thì không chặn

    # Thư mục lõi/loại trừ đều xét tương đối theo workspace: tránh nhận nhầm tên trùng ở gốc dự án (app/src/Plan)
    rel = os.path.relpath(path, workspace).replace("\\", "/").lower()
    parts = rel.split("/")[:-1]
    exclude_lc = {d.lower() for d in EXCLUDE_DIRS}
    if any(part in exclude_lc for part in parts):
        return 0
    core_lc = {d.lower() for d in CORE_DIRS}
    if not any(part in core_lc for part in parts):
        return 0

    if has_active_plan(workspace):
        return 0

    plan_dir = _plan_dir(workspace) or os.path.join(workspace, "Plan")
    try:
        plans = [fn for fn in os.listdir(plan_dir) if fn.endswith("_plan.md")]
    except OSError:
        plans = []
    print('[PLAN-GUARD] Bị chặn: Trước khi sửa thư mục lõi phải có sẵn *_plan.md đang thực hiện (cổng kiểm soát kế hoạch)')
    print('Mục tiêu: %s' % path)
    if plans:
        print('Đã tìm thấy %s (%d tệp *_plan.md), nhưng không có tệp nào ở trạng thái "规划中/进行中".' % (plan_dir, len(plans)))
    else:
        print('Đã tìm thấy %s, nhưng bên trong không có tệp *_plan.md nào.' % plan_dir)
    print('Vui lòng tạo mới hoặc khôi phục kế hoạch ở trạng thái "规划中/进行中" trong thư mục đó rồi mới chỉnh sửa.')
    return 2  # Chặn thực thi


if __name__ == "__main__":
    sys.exit(main())
