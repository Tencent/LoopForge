#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""Trình cài đặt thay thế placeholder cho hooks.json.

Thay thế các placeholder {{PYTHON_BIN}} và {{HOOKS_DIR}} trong hooks.json bằng đường dẫn thực,
tạo cấu hình hooks có thể nạp trực tiếp, giảm phụ thuộc vào khả năng thay thế placeholder khi chạy.

Cách dùng:
  # 1. Tự động phát hiện (khuyên dùng): dùng trình thông dịch Python hiện tại + thư mục chứa script làm HOOKS_DIR
  python install_hooks.py

  # 2. Chỉ định qua tham số dòng lệnh
  python install_hooks.py --python-bin /usr/bin/python3 --hooks-dir /path/to/hooks

  # 3. Chỉ định qua biến môi trường
  PYTHON_BIN=/usr/bin/python3 HOOKS_DIR=/path/to/hooks python install_hooks.py

  # 4. Chỉ định đường dẫn đầu ra (mặc định xuất ra hooks.installed.json, không ghi đè template gốc)
  python install_hooks.py --output /path/to/hooks.final.json

  # 5. Ghi đè tại chỗ (sử dụng cẩn thận)
  python install_hooks.py --in-place

Độ ưu tiên: Tham số dòng lệnh > Biến môi trường > Tự động phát hiện
"""
import argparse
import json
import os
import re
import shutil
import sys

# Nhãn bổ sung cho trường "_comment" trong tệp sinh ra (đồng bộ quy ước với GENERATED_COMMENT_SUFFIX trong scripts/init_deploy.py)
GENERATED_COMMENT_SUFFIX = (" ｜ 【自动生成】占位符已替换为真实机器路径，勿手改；"
                            "换机 / 换项目 / 技能升级后重跑部署器覆盖本文件即可。")


def _fix_stdio():
    'Trình cài đặt có thể được sao chép và chạy độc lập (không đi kèm ledger_common), nên tự triển khai xuất UTF-8 cục bộ.'
    for name in ("stdout", "stderr"):
        stream = getattr(sys, name, None)
        if stream is None or not hasattr(stream, "reconfigure"):
            continue
        try:
            stream.reconfigure(encoding="utf-8", errors="replace")
        except (ValueError, OSError):
            pass


def main():
    _fix_stdio()
    parser = argparse.ArgumentParser(
        description='Trình cài đặt thay thế placeholder cho hooks.json',
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument(
        "--python-bin",
        default=os.environ.get("PYTHON_BIN", ""),
        help='Đường dẫn trình thông dịch Python (mặc định: sys.executable hiện tại, hoặc biến môi trường PYTHON_BIN)',
    )
    parser.add_argument(
        "--hooks-dir",
        default=os.environ.get("HOOKS_DIR", ""),
        help='Thư mục chứa hook script (mặc định: thư mục chứa script này, hoặc biến môi trường HOOKS_DIR)',
    )
    parser.add_argument(
        "--input",
        default=None,
        help='Đường dẫn template hooks.json đầu vào (mặc định: <thư_mục_gốc_skill>/scripts/hooks.json)',
    )
    parser.add_argument(
        "--output",
        default=None,
        help='Đường dẫn đầu ra (mặc định: hooks.installed.json cùng thư mục với tệp đầu vào, không ghi đè template gốc)',
    )
    parser.add_argument(
        "--in-place",
        action="store_true",
        help='Ghi đè tại chỗ tệp đầu vào (sử dụng cẩn thận, sẽ làm mất placeholder của template; tự động sao lưu thành .bak)',
    )
    args = parser.parse_args()

    script_dir = os.path.dirname(os.path.abspath(__file__))

    # Phân giải đường dẫn trình thông dịch Python
    python_bin = args.python_bin or sys.executable
    if not os.path.isabs(python_bin):
        python_bin = os.path.abspath(python_bin)
    if not os.path.isfile(python_bin):
        print('[INSTALL-HOOKS] Lỗi: Trình thông dịch Python không tồn tại: %s' % python_bin, file=sys.stderr)
        return 1

    # Phân giải thư mục hooks
    hooks_dir = args.hooks_dir or script_dir
    if not os.path.isabs(hooks_dir):
        hooks_dir = os.path.abspath(hooks_dir)
    if not os.path.isdir(hooks_dir):
        print('[INSTALL-HOOKS] Lỗi: Thư mục hooks không tồn tại: %s' % hooks_dir, file=sys.stderr)
        return 1

    # Phân giải đường dẫn đầu vào (mặc định <thư_mục_gốc_skill>/scripts/hooks.json; nguồn cấu hình nằm cùng thư mục với bộ triển khai)
    input_path = args.input or os.path.abspath(os.path.join(script_dir, "..", "scripts", "hooks.json"))
    if not os.path.isfile(input_path):
        print('[INSTALL-HOOKS] Lỗi: Template hooks.json không tồn tại: %s' % input_path, file=sys.stderr)
        return 1

    # Phân giải đường dẫn đầu ra
    if args.in_place:
        output_path = input_path
    else:
        output_path = args.output or os.path.join(
            os.path.dirname(input_path), "hooks.installed.json"
        )
        output_path = os.path.abspath(output_path)
        # Đầu ra trùng tệp đầu vào và không chỉ định rõ --in-place ⇒ ghi đè âm thầm cấu hình đã cài đặt (không tạo cả .bak)
        if output_path == os.path.abspath(input_path):
            print("[INSTALL-HOOKS] 错误：输出路径与输入模板相同（%s）；"
                  "若确要原地覆盖请显式传 --in-place（会自动备份 .bak）"
                  % output_path, file=sys.stderr)
            return 1

    # Đọc template
    try:
        with open(input_path, encoding="utf-8") as f:
            raw = f.read()
    except OSError as e:
        print('[INSTALL-HOOKS] Lỗi: Đọc template thất bại: %s' % e, file=sys.stderr)
        return 1

    # Thay thế placeholder (dấu gạch chéo ngược trong đường dẫn Windows cần được escape trong chuỗi JSON)
    python_bin_escaped = python_bin.replace("\\", "\\\\")
    hooks_dir_escaped = hooks_dir.replace("\\", "\\\\")
    replacements = {
        "{{PYTHON_BIN}}": python_bin_escaped,
        "{{HOOKS_DIR}}": hooks_dir_escaped,
    }
    result = raw
    for placeholder, value in replacements.items():
        result = result.replace(placeholder, value)

    # Giữ nguyên _comment: việc thay thế placeholder sẽ sửa luôn "_comment" ở cấp cao nhất (mô tả đường dẫn thực là "placeholder" gây mâu thuẫn);
    # điền lại bằng nguyên văn từ template và nối thêm nhãn "tự động sinh" — đồng bộ quy ước với scripts/init_deploy.py (cùng nguồn hợp đồng ghép cặp).
    try:
        origin_comment = json.loads(raw).get("_comment") or ""
    except ValueError:
        origin_comment = ""
    if origin_comment:
        m = re.search(r'"_comment"\s*:\s*"((?:[^"\\]|\\.)*)"', result)
        if m:
            tail = origin_comment + GENERATED_COMMENT_SUFFIX
            result = (result[:m.start()] + '"_comment": ' + json.dumps(tail, ensure_ascii=False)
                      + result[m.end():])

    # Kiểm tra tính hợp lệ của JSON
    try:
        json.loads(result)
    except json.JSONDecodeError as e:
        print('[INSTALL-HOOKS] Lỗi: Phân tích JSON thất bại sau khi thay thế: %s' % e, file=sys.stderr)
        print('[INSTALL-HOOKS] Đoạn kết quả thay thế:', file=sys.stderr)
        print(result[:500], file=sys.stderr)
        return 1

    # Sao lưu trước khi ghi đè tại chỗ
    if args.in_place:
        bak = input_path + ".bak"
        try:
            shutil.copy2(input_path, bak)
            print('[INSTALL-HOOKS] Đã sao lưu template gốc tới: %s' % bak)
        except OSError as e:
            print('[INSTALL-HOOKS] Cảnh báo: Sao lưu thất bại: %s' % e, file=sys.stderr)

    # Ghi đầu ra
    try:
        with open(output_path, "w", encoding="utf-8") as f:
            f.write(result)
    except OSError as e:
        print('[INSTALL-HOOKS] Lỗi: Ghi đầu ra thất bại: %s' % e, file=sys.stderr)
        return 1

    # Tóm tắt
    print('[INSTALL-HOOKS] Cài đặt thành công')
    print('  Template: %s' % input_path)
    print('  Đầu ra: %s' % output_path)
    print("  Python: %s" % python_bin)
    print("  Hooks Dir: %s" % hooks_dir)
    if not args.in_place:
        print("")
        print('Bước tiếp theo: Tích hợp %s vào điểm cấu hình hooks trên runtime Agent của bạn' % output_path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
