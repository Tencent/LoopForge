#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (Kỹ năng Chuyên gia Lập trình): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo hành nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc của gói hoặc https://www.gnu.org/licenses/.
"""Trình tạo chỉ mục sổ thành công (cấm bảo trì thủ công lần hai).

Đầu ra: `success_index.md` — tệp chỉ mục (sản phẩm sinh tự động, **cấm ghi nối thủ công**; phía ghi bị
`success_entry_guard.py` chặn, trình tạo này là điểm vào duy nhất). Chạy lại trình tạo ngay khi dữ liệu ghi thay đổi,
tránh tình trạng "chỉ mục lệch với từng mục mà không có cảnh báo".

Mã thoát: 0 thành công; 1 có mục không hợp lệ (thiếu trường/sai phạm vi kiểu) ⇒ **không ghi ra đĩa**, tránh chỉ mục chuyển đổi dở dang;
3 lỗi môi trường/nội tại (không phân giải được thư mục gốc bộ nhớ, thiếu thư mục — khớp hợp đồng mã lỗi với trình kiểm tra, cấm nhầm với 1). Cách dùng:
  python success_index_gen.py [--success-dir DIR] [--out FILE]
"""
import argparse
import glob
import io
import os
import re
import sys

sys.path.insert(0, os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), 'hooks'))
import ledger_common as LC  # noqa: E402

KEYS = ('suc', 'year_month', 'type', 'keywords', 'summary')
TITLE_RE = re.compile(r'^#{1,2}\s*\[?SUC-\d+\]?[：:]?\s*(.+?)\s*$', re.M)


def read_text(p):
    with io.open(p, encoding='utf-8', errors='ignore') as fh:
        return fh.read()


def fm_values(text):
    """Phân tích front-matter. **Bắt buộc hỗ trợ chỉ báo khối YAML `|-`** (giá trị nhiều dòng) — nếu bỏ sót sẽ đọc nhầm
    `keywords` thành chuỗi nguyên văn `|-`, làm mất toàn bộ đoạn 2 của chỉ mục trong khi trình kiểm tra vẫn báo PASS (xanh giả).

    Quy tắc dùng nguồn duy nhất từ `LC.fm_block` (cấm viết thêm một bộ phân tích khác trong tệp này — hai bản cài đặt từng xử lý khác nhau đối với dòng trống
    trong khối YAML, làm rơi dòng tiếp nối ⇒ mất từ ở cột 2 chỉ mục, truy hồi cơ học không thể đạt tới).
    """
    fm = LC.fm_block(text)
    if fm is None:
        return None
    return {k: v for k, v in fm.items() if v}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--success-dir', help='Thư mục success/ (mặc định phân giải theo thư mục gốc bộ nhớ)')
    ap.add_argument('--out', help='Đường dẫn ghi chỉ mục (mặc định <success-dir>/success_index.md)')
    args = ap.parse_args()

    if args.success_dir:
        sucdir = args.success_dir
        out = args.out or os.path.join(sucdir, 'success_index.md')
    else:
        root = LC.memory_root()
        if not root:
            sys.stderr.write('[SUC-GEN] Thư mục gốc bộ nhớ không khả dụng (hãy đặt AI_MEMORY_DIR hoặc chạy trong thư mục chứa .ai-memory/)\n')
            return 3
        sucdir = os.path.join(root, 'success')
        # Đầu ra mặc định được phân giải qua LC (hỗ trợ định vị bố cục nhiều chỉ mục/chỉ mục đặt tại gốc); cấm gán cứng thư mục sổ
        out = args.out or LC.success_index_path() or os.path.join(sucdir, 'success_index.md')
    if not os.path.isdir(sucdir):
        print('success dir missing: %s' % sucdir)
        return 3

    files = sorted(glob.glob(os.path.join(sucdir, '**', 'SUC-*.md'), recursive=True))
    rows, bad, no_code = [], [], []
    for p in files:
        rel = os.path.relpath(p, sucdir).replace('\\', '/')
        name = os.path.basename(p)
        text = read_text(p)
        fm = fm_values(text)
        if fm is None:
            bad.append('%s (缺 front-matter)' % rel)
            continue
        miss = [k for k in KEYS if not fm.get(k)]
        if miss:
            bad.append('%s (缺/空 %s)' % (rel, '/'.join(miss)))
            continue
        t = TITLE_RE.search(text)
        title = t.group(1).strip() if t else name.replace('.md', '')
        kw = fm.get('keywords', '').replace('\n', ' ').strip()
        if not LC.code_tokens(kw):
            no_code.append('%s (keywords 无代码字面词 ⇒ 机械召回不可达)' % rel)
        # Chuyển ký tự `|` nửa chiều rộng trong giá trị thành `｜` toàn chiều rộng (dấu `|` là ký tự ngăn cách cột, xuất hiện trong giá trị sẽ làm thừa ô trên dòng)
        kw = kw.replace('|', '｜')
        title_cell = title.replace('|', '｜')
        # Đoạn 1 của chỉ mục không kèm hậu tố .md (chỉ cần thêm .md khi định vị xác định)
        rows.append('%s | %s | %s' % (rel[:-3] if rel.endswith('.md') else rel, kw, title_cell))

    if bad:
        print('[SUC-GEN] [FAIL] bad entries=%d (không ghi ra đĩa, tránh chỉ mục chuyển đổi dở dang)' % len(bad))
        for x in bad:
            print('    - %s' % x)
        return 1

    body = ('# 正样本册索引（success/）\n\n'
            '> 索引＝生成物，禁手工追写；改单条后重跑 `python scripts/success_index_gen.py`。\n'
            '> 每行格式：`年/月/SUC-XXX | 触发关键词 | 标题`。\n\n'
            '## 索引区\n\n' + '\n'.join(rows) + '\n')
    with io.open(out, 'w', encoding='utf-8') as fh:
        fh.write(body)
    print('[SUC-GEN] written=%s rows=%d' % (out, len(rows)))
    if no_code:
        print('[SUC-GEN] Gợi ý: %d mục keywords không có từ nguyên văn mã nguồn (chỉ thống kê, không chặn; kênh truy hồi cơ học không thể chạm tới, nên bổ sung thủ công)'
              % len(no_code))
        for x in no_code:
            print('    - %s' % x)
    return 0


if __name__ == '__main__':
    sys.exit(main())
