#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse hook (GLOBAL): Tự động sao lưu thành <file>.bak trước khi AI ghi/sửa tệp mã nguồn đã tồn tại.

Độc lập với dự án: sự kiện ghi sao lưu theo đường dẫn tệp từ stdin; sự kiện lệnh (Bash/PowerShell) trích xuất
đường dẫn đích từ chuỗi lệnh để sao lưu (trên 5.0 thao tác ghi đĩa phía lệnh không kèm file_path).
Nguyên tắc thiết kế (tuân theo quy tắc cứng trong Rules của dự án: không dùng Git, .bak là phương án rollback duy nhất):
- Không chặn (non-blocking): luôn exit 0 trong mọi trường hợp, tuyệt đối không ảnh hưởng đến việc thực thi công cụ gốc.
- Chỉ áp dụng cho tệp mã nguồn "đã tồn tại"; bỏ qua tệp mới, tệp nhị phân và thư mục nhạy cảm.
- Nếu .bak đã tồn tại và có nội dung trùng với tệp hiện tại thì bỏ qua, tránh ghi đè/dao động vô ích.
- Sao lưu đa phiên bản: giữ lại MAX_VERSIONS phiên bản lịch sử gần nhất (.bak / .bak.1 / ... / .bak.<MAX_VERSIONS-1>),
  xoay vòng các phiên bản cũ trước mỗi lần sao lưu và tự động xóa bản vượt quá giới hạn.
- Khi sao lưu thất bại vẫn cho qua âm thầm (exit 0), không để logic sao lưu làm gián đoạn công việc của người dùng.
"""
import sys
import os
import shutil
import filecmp

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Giữ lại N phiên bản lịch sử gần nhất (.bak / .bak.1 / ... / .bak.<N-1>)
MAX_VERSIONS = 10

# Chỉ sao lưu tệp mã nguồn/cấu hình, tránh để .bak làm rác các tệp nhị phân như hình ảnh
# 30 loại phần mở rộng (gồm `.htaccess`) + 5 mục bổ sung từ DOTFILE_SUFFIXES = 35 loại có hiệu lực
# Danh sách phụ thuộc (.lock/.toml/.gradle/.kts/.mod/.sum/.lockfile) phải có mặt: đây chính là những tệp mà dep_scan cảnh báo,
# và cũng là các tệp hay bị ghi đè hàng loạt nhất; bỏ sót sao lưu sẽ tạo lỗ hổng trong lưới rollback.
BACKUP_EXT = {
    ".php", ".html", ".htm", ".js", ".css", ".json", ".py", ".txt",
    ".md", ".conf", ".xml", ".sql", ".inc", ".tpl", ".vue", ".ts",
    ".tsx", ".jsx", ".yml", ".yaml", ".ini", ".htaccess",
    ".toml", ".lock", ".lockfile", ".gradle", ".kts", ".mod", ".sum", ".properties",
}
# Tệp bắt đầu bằng dấu chấm/không có phần mở rộng (dạng `splitext` không tách được phần mở rộng): kiểm tra theo toàn bộ đoạn cuối đường dẫn
DOTFILE_SUFFIXES = (".htaccess", ".gitignore", ".env", ".editorconfig",
                    "/pipfile", "/gemfile")

# Bỏ qua các thư mục này (đồng bộ với danh sách thư mục bỏ qua khi rà soát / danh sách loại trừ)
EXCLUDE_DIRS = {
    "backup", "vendor", "runtime", "node_modules", "uploads",
    ".git", ".codebuddy", "ecachefiles",
}


def _backup_one(path):
    'Thực hiện sao lưu đa phiên bản cho một tệp mã nguồn đã tồn tại; không ném ra bất kỳ ngoại lệ nào (không chặn).'
    path = os.path.abspath(path)
    norm = path.replace("\\", "/").lower()

    # Không sao lưu chính các tệp .bak / .broken
    if norm.endswith(".bak") or norm.endswith(".broken"):
        return 0
    # Bỏ qua thư mục nhạy cảm/bị loại trừ
    if any(part in EXCLUDE_DIRS for part in norm.split("/")):
        return 0
    # Chỉ sao lưu phần mở rộng thuộc nhóm mã nguồn/cấu hình
    # Kiểm tra phần mở rộng: khớp trong tập hợp hoặc khớp hậu tố tên tệp chấm (dạng không phần mở rộng như .htaccess)
    if (os.path.splitext(norm)[1] not in BACKUP_EXT
            and not norm.endswith(DOTFILE_SUFFIXES)):
        return 0
    # Tệp mới không cần rollback
    if not os.path.isfile(path):
        return 0

    # Không tự động sao lưu tệp lớn: xoay vòng 10 bản = 10× dung lượng, dễ đầy đĩa (vẫn cho phép ghi, có cảnh báo để tra cứu)
    try:
        size = os.path.getsize(path)
    except OSError:
        size = 0
    if size > LC.MAX_BACKUP_BYTES:
        sys.stderr.write("[BACKUP-WARN] 文件 %d MB 超过自动备份上限 %d MB，本次不备份"
                         "（请手工备份后改）：%s\n"
                         % (size // (1024 * 1024), LC.MAX_BACKUP_BYTES // (1024 * 1024), path))
        return 0

    bak = path + ".bak"
    lock = LC.acquire_lock("bak:" + path)
    try:
        # Nội dung trùng khớp thì bỏ qua (không cần sao lưu cũng không cần xoay vòng)
        if os.path.exists(bak) and filecmp.cmp(bak, path, shallow=False):
            return 0

        # Xoay vòng bản sao lưu cũ: .bak.(N-1) → .bak.N, xóa các bản vượt quá MAX_VERSIONS
        # Xử lý từ bản cũ nhất trước để tránh ghi đè
        oldest = "%s.bak.%d" % (path, MAX_VERSIONS - 1)
        if os.path.exists(oldest):
            os.remove(oldest)
        for i in range(MAX_VERSIONS - 2, 0, -1):
            src = "%s.bak.%d" % (path, i)
            dst = "%s.bak.%d" % (path, i + 1)
            if os.path.exists(src):
                os.rename(src, dst)
        # .bak → .bak.1
        if os.path.exists(bak):
            os.rename(bak, "%s.bak.1" % path)

        # Sao lưu tệp hiện tại
        shutil.copy2(path, bak)
    except Exception as e:
        sys.stderr.write('[BACKUP-WARN] Sao lưu thất bại (%s): %s; cho phép lượt ghi này đi qua, nhưng lưới rollback chưa được thiết lập\n'
                         % (path, e))
        return 0
    finally:
        LC.release_lock(lock)
    return 0


def main():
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
    if path:
        _backup_one(path)
        return 0
    # Phía lệnh (Bash/PowerShell): thao tác ghi/xóa ở 5.0 không kèm file_path, đích chỉ xuất hiện trong chuỗi lệnh
    for target in LC.shell_write_targets(tool_input):
        _backup_one(target)
    return 0


if __name__ == "__main__":
    sys.exit(main())
