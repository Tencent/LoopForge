#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn bộ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""Trình kiểm tra tính nhất quán số bước liên tệp.

Quét tất cả tham chiếu dạng "<tên reference> 第<số chữ Hán>步" trong SKILL.md / README.md / FAQ.md,
đối chiếu với số mục "第N步" thực tế trong tệp reference đích và báo cáo các mục không khớp.

Danh sách reference được phát hiện động theo `references/*.md` (gồm 25 reference chuyên biệt), cấm hardcode danh sách trắng;
chấp nhận cả tiêu đề bước H2/H3 (`root-cause-debugging`/`dev-navigation` dùng H2); khi một câu có nhiều
số bước, truy ngược từng mục về tên reference gần nhất, cấm chỉ tra mục đầu tiên.

Dùng để ngăn trôi lệch số bước (ví dụ v1.9.0 thêm "bước 2.5" khiến các số bước sau +1,
nhưng tham chiếu số bước trong nhật ký thay đổi lịch sử/FAQ chưa cập nhật đồng bộ).

Cách dùng:
  python step_ref_check.py [--root <thư mục gốc skill>]

Mã thoát:
  0 = Khớp toàn bộ
  1 = Phát hiện không khớp
  3 = Lỗi nội bộ của trình kiểm tra (như thư mục references không tồn tại; tách luồng với rc=1 để tuyến dưới phân biệt "tham chiếu lơ lửng thật" và "tự lỗi")
"""
import argparse
import os
import re
import sys

# Ánh xạ chữ số tiếng Trung
CN_NUM = {
    "一": 1, "二": 2, "三": 3, "四": 4, "五": 5,
    "六": 6, "七": 7, "八": 8, "九": 9, "十": 10,
}

# Quét tách biệt tham chiếu số bước và tên reference: một câu có thể có nhiều "第N步", truy ngược từng mục về ref gần nhất
CN_STEP_RE = re.compile(r'第([一二三四五六七八九十]+)步')
REF_TOKEN_RE = re.compile(r'`?([a-z][a-z0-9-]+)(?:\.md)?`?')
REF_WINDOW = 120  # Giới hạn truy ngược sang trái cho "第N步"; cắt thêm theo cuối câu/xuống dòng để tránh ghép nhầm xuyên câu


def left_context(content, pos):
    'Lấy đoạn văn bản bên trái "第N步" trong cùng một câu: tối đa REF_WINDOW, cắt ngay sau dấu kết thúc câu/xuống dòng/phân tách bảng gần nhất.'
    seg = content[max(0, pos - REF_WINDOW):pos]
    cut = max(seg.rfind('。'), seg.rfind('；'), seg.rfind('\n'), seg.rfind('|'))
    return seg[cut + 1:] if cut >= 0 else seg

# Khớp tiêu đề mục "第N步" trong tệp đích (nhận cả H2/H3)
STEP_HEAD_RE = re.compile(r'^#{2,3}\s*第([一二三四五六七八九十]+)步', re.MULTILINE)


def discover_refs(ref_root):
    'Hiện có trong thư mục ∪ đã đăng ký trong routing.md: tự động bao phủ ref mới thêm, vẫn báo tham chiếu lơ lửng sau khi xóa tệp.'
    refs_dir = os.path.join(ref_root, "references")
    names = set()
    try:
        names = {os.path.splitext(n)[0] for n in os.listdir(refs_dir) if n.endswith(".md")}
    except OSError:
        return set()
    try:
        with open(os.path.join(refs_dir, "routing.md"), encoding="utf-8", errors="ignore") as f:
            names |= set(re.findall(r'references/([a-z0-9-]+)\.md', f.read()))
    except (OSError, UnicodeDecodeError):
        pass
    return names


def cn_to_int(cn):
    'Chuyển chữ số tiếng Trung sang số nguyên (hỗ trợ từ 1 đến 99).'
    if cn == "十":
        return 10
    if cn.startswith("十"):
        return 10 + CN_NUM.get(cn[1:], 0)
    if cn.endswith("十"):
        return CN_NUM.get(cn[:-1], 0) * 10
    if "十" in cn:
        parts = cn.split("十")
        return CN_NUM.get(parts[0], 0) * 10 + CN_NUM.get(parts[1], 0)
    return CN_NUM.get(cn, 0)


def int_to_cn(n):
    'Chuyển số nguyên sang chữ số tiếng Trung (hỗ trợ từ 1 đến 10).'
    cn_map = {1: "一", 2: "二", 3: "三", 4: "四", 5: "五",
              6: "六", 7: "七", 8: "八", 9: "九", 10: "十"}
    return cn_map.get(n, str(n))


def find_step_heads(content):
    'Tìm tất cả mục "第N步" trong nội dung tệp và trả về tập hợp số bước.'
    steps = {}
    for m in STEP_HEAD_RE.finditer(content):
        cn = m.group(1)
        n = cn_to_int(cn)
        if n > 0:
            steps[n] = cn
    return steps


def check_file(ref_root, src_path, src_name, known_refs):
    'Kiểm tra toàn bộ tham chiếu số bước trong một tệp nguồn (nhiều số trong cùng câu thì truy ngược từng số về ref gần nhất).'
    try:
        with open(src_path, encoding="utf-8") as f:
            content = f.read()
    except (OSError, UnicodeDecodeError) as e:
        # UnicodeDecodeError là lớp con của ValueError (không phải OSError): khi tệp được lưu dưới dạng GBK
        # bản cài đặt cũ xuyên qua except và sập với exit 1, bị step_ref_guard tuyến dưới hiểu nhầm thành cảnh báo giả "phát hiện không khớp"
        print('[STEP-CHECK] Lỗi: đọc %s thất bại: %s' % (src_name, e), file=sys.stderr)
        return [], 0

    issues = []
    checked = 0
    seen = set()  # Khử trùng lặp: (ref, expected)
    for m in CN_STEP_RE.finditer(content):
        cn_step = m.group(1)
        expected = cn_to_int(cn_step)
        if expected <= 0:
            continue
        left = left_context(content, m.start())
        names = [c.group(1) for c in REF_TOKEN_RE.finditer(left)]
        ref_name = next((n for n in reversed(names) if n in known_refs), None)
        if ref_name is None:
            continue
        key = (ref_name, expected)
        if key in seen:
            continue
        seen.add(key)
        ref_path = os.path.join(ref_root, "references", ref_name + ".md")
        ctx = (left + m.group(0)).replace("\n", " ").strip()[-80:]
        if not os.path.isfile(ref_path):
            issues.append({
                "src": src_name,
                "ref": ref_name,
                "expected_cn": cn_step,
                "expected_n": expected,
                "actual": "文件不存在（悬空引用）",
                "context": ctx,
            })
            continue
        try:
            with open(ref_path, encoding="utf-8") as f:
                ref_content = f.read()
        except (OSError, UnicodeDecodeError):
            continue
        actual_steps = find_step_heads(ref_content)
        checked += 1
        if expected not in actual_steps:
            actual_str = "、".join(
                "第%s步" % actual_steps[k] for k in sorted(actual_steps)
            ) if actual_steps else "无步骤章节"
            issues.append({
                "src": src_name,
                "ref": ref_name,
                "expected_cn": cn_step,
                "expected_n": expected,
                "actual": actual_str,
                "context": ctx,
            })
    return issues, checked


def _fix_stdout_encoding():
    """Console mặc định trên Windows dùng GBK, print trực tiếp emoji (✅/❌) sẽ ném ra UnicodeEncodeError.
    Nếu mã hóa stdout không phải utf-8 và không có buffer, chuyển sang thay thế các ký tự không mã hóa được để đảm bảo script không bị lỗi."""
    try:
        if sys.stdout.encoding and sys.stdout.encoding.lower().replace("-", "") not in (
            "utf8",
        ):
            import io
            sys.stdout = io.TextIOWrapper(
                sys.stdout.buffer, encoding="utf-8", errors="replace"
            )
    except Exception:
        pass


def main():
    _fix_stdout_encoding()
    parser = argparse.ArgumentParser(
        description='Trình kiểm tra tính nhất quán số bước liên tệp',
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument(
        "--root",
        default=None,
        help='Thư mục gốc skill (mặc định: thư mục cha của script)',
    )
    args = parser.parse_args()
    root = args.root or os.path.abspath(
        os.path.join(os.path.dirname(__file__), "..")
    )
    refs_dir = os.path.join(root, "references")
    if not os.path.isdir(refs_dir):
        print('[STEP-CHECK] Lỗi: thư mục references không tồn tại: %s' % refs_dir, file=sys.stderr)
        return 3  # Lỗi nội tại của trình kiểm tra, tách biệt với rc=1 khi phát hiện không khớp (tuyến sau dựa vào mã thoát để phán đoán, tránh báo nhầm)

    src_files = ["SKILL.md", "README.md", "FAQ.md"]
    known_refs = discover_refs(root)
    all_issues = []
    total_checked = 0
    for src in src_files:
        src_path = os.path.join(root, src)
        if not os.path.isfile(src_path):
            continue
        issues, checked = check_file(root, src_path, src, known_refs)
        all_issues.extend(issues)
        total_checked += checked

    print('[STEP-CHECK] Kiểm tra hoàn tất: đã quét %d tham chiếu số bước' % total_checked)
    if not all_issues:
        print('[STEP-CHECK] ✅ Tất cả đều khớp')
        return 0
    print('[STEP-CHECK] ❌ Phát hiện %d vị trí không khớp:' % len(all_issues))
    for i, issue in enumerate(all_issues, 1):
        print('  %d. [%s] %s kỳ vọng Bước %s (%d), thực tế %s' % (
            i, issue["src"], issue["ref"],
            issue["expected_cn"], issue["expected_n"], issue["actual"]
        ))
        print('     Ngữ cảnh: %s' % issue["context"])
    return 1


if __name__ == "__main__":
    sys.exit(main())
