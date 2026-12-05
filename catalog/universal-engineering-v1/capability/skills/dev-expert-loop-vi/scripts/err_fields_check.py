#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo hành nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""Kiểm tra tính hợp lệ của từng trường ERR (chỉ đọc). Tiêu chí xem tại `references/error-ledger.md`
trong hai mục 「根因分类（值域纪律）」 và 「决策失败型三栏」 (**chỉ dẫn tên mục, cấm dẫn số dòng** — số dòng sẽ bị lệch khi chỉnh sửa).

Các hạng mục kiểm tra:
  ① `类型:` phải nhận giá trị 事实型 | 决策失败型
  ② Dạng lỗi quyết định phải có đủ 3 mục: 错判点 / 正确判据 / 盲区
  ③ Thống kê danh sách thiếu `Recurrence-Count` / `Tasks` (chỉ thống kê, không kết luận vi phạm — cấm điền cứng giá trị 1 cho các mục lịch sử)
  ④ Miền giá trị `category` (nguồn chuẩn = bảng error-ledger.md §2.6; tách bỏ chú thích trong ngoặc trước khi đối chiếu)
  ⑤ Số dòng tham chiếu sai lệch (số dòng vượt giới hạn / tham chiếu tài nguyên tạm ⇒ kết luận vi phạm)
  ⑥ Tham chiếu chưa thể xác minh (ngoài workspace / đã xóa ⇒ chỉ thống kê, "không xác minh được" ≠ "xác minh thất bại")
  ⑦ Các khóa thống kê lượt trúng (hit_count/last_hit_at/low_quality_hit_count, kiểm tra khi tồn tại)
  ⑧ Lần đầu xuất hiện / lần kiểm cuối (dạng chuẩn nội dòng; 6 dạng tồn đọng cũ do ledger_common phân tích thống nhất)

Toàn bộ việc phân tích đều đi qua nguồn duy nhất `ledger_common` (cấm tự viết regex khác trong tệp này — nhóm ERR-226/099:
hai bản cài đặt cho cùng một tiêu chí chắc chắn sẽ lệch nhau, dẫn đến lỗi âm thầm "trình kiểm tra PASS nhưng bên tiêu thụ nhận giá trị rỗng").

Mã thoát đồng nguồn với verdict: 0=PASS / 1=FAIL (cấm luôn return 0 — quy trình tự động dựa vào mã thoát
sẽ đọc nhầm trường hợp vi phạm thành đạt, ERR-239). Cách dùng:
  python err_fields_check.py [--report FILE]
"""
import io
import os
import re
import sys

try:  # Tương thích console GBK: không được crash khi đầu ra chứa ký hiệu như ⇒ (SUC-015: ưu tiên lưu vết hơn hình thức)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass
sys.path.insert(0, os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), 'hooks'))
import ledger_common as LC  # noqa: E402


def main():
    root = LC.memory_root()
    if not root:
        sys.stderr.write('[ERR-FIELDS] Thư mục gốc bộ nhớ không khả dụng (hãy đặt AI_MEMORY_DIR hoặc chạy trong thư mục có chứa .ai-memory/)\n')
        return 3  # Lỗi môi trường/nội tại = 3 (tránh nhầm lẫn với "kiểm tra FAIL = 1")
    errd = os.path.join(root, 'errors')
    if not os.path.isdir(errd):
        # Thiếu thư mục sổ = lỗi cấu hình (như trỏ sai AI_MEMORY_DIR), cấm in PASS để tránh hiểu nhầm là "sổ bình thường"
        print('[ERR-FIELDS] thiếu thư mục errors: %s (không thể kiểm tra ⇒ thoát 3)' % errd)
        return 3
    files = []
    for base, _dirs, names in os.walk(errd):
        for name in names:
            if name.startswith('ERR-') and name.endswith('.md'):
                files.append(os.path.join(base, name))
    files.sort()

    valid_cats = LC.load_categories()
    if not valid_cats:
        print('[ERR-FIELDS] Kết quả phân tích miền giá trị category bị rỗng (thiếu bảng giá trị miền hoặc cấu trúc đã thay đổi), lần này không kết luận vi phạm mục ④')
    bad_type, bad_cat, bad_ref, unver_ref, missing_cols = [], [], [], [], []
    no_rec, no_tasks, bad_hit, miss_date = [], [], [], []
    for path in files:
        rel = os.path.relpath(path, root).replace('\\', '/')
        text = io.open(path, encoding='utf-8', errors='ignore').read()
        t = LC.fm_value(text, 'type') or LC.value(text, '类型')
        if t not in ('事实型', '决策失败型'):
            bad_type.append('%s (类型=%s)' % (rel, t or 'MISSING'))
        c = LC.strip_paren(LC.fm_value(text, 'category') or LC.value(text, '根因分类'))
        if valid_cats and c not in valid_cats:
            bad_cat.append('%s (category=%s)' % (rel, c or 'MISSING'))
        _hard, _unver = LC.check_refs(text, root)
        for r in _hard:
            bad_ref.append('%s %s' % (rel, r))
        for r in _unver:
            unver_ref.append('%s %s' % (rel, r))
        if t == '决策失败型':
            miss = [k for k in ('错判点', '正确判据', '盲区') if not LC.present(text, k)]
            if miss:
                missing_cols.append('%s (缺 %s)' % (rel, '/'.join(miss)))
        if not LC.present(text, 'Recurrence-Count'):
            no_rec.append(rel)
        if not LC.present(text, 'Tasks'):
            no_tasks.append(rel)
        # ⑧ Đồng nhất quy cách với phía ghi: dạng nội dòng (`- 首见(First-Seen): YYYY-MM-DD`)
        for _nm in ('首见', '末核'):
            _d = LC.date_parse(text, _nm)
            if not _d['date']:
                miss_date.append('%s (缺 %s)' % (rel, _nm))
            elif _d['form'] != 'inline':
                miss_date.append('%s (%s 形态非行内式: 实测=%s)' % (rel, _nm, _d['form']))
        # ⑦ Kiểm tra kiểu dữ liệu khi tồn tại; dữ liệu cũ chưa ghi bổ sung không tính là vi phạm
        raw_hit = LC.fm_value(text, 'hit_count')
        if raw_hit and not re.match(r'^\d+$', raw_hit.strip()):
            bad_hit.append('%s (hit_count=%s 非非负整数)' % (rel, raw_hit.strip()))
        raw_last = LC.fm_value(text, 'last_hit_at')
        if raw_last and raw_last.strip() != 'null' and not re.match(
                r'^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?)?$', raw_last.strip()):
            bad_hit.append('%s (last_hit_at=%s 非 ISO 日期或 null)' % (rel, raw_last.strip()))
        raw_lowq = LC.fm_value(text, 'low_quality_hit_count')
        if raw_lowq and not re.match(r'^\d+$', raw_lowq.strip()):
            bad_hit.append('%s (low_quality_hit_count=%s 非非负整数)' % (rel, raw_lowq.strip()))

    lines = ['[ERR-FIELDS] ERR files=%d' % len(files)]
    lines.append('[ERR-FIELDS] ① 类型值不合规: %d' % len(bad_type))
    lines += ['    - %s' % x for x in bad_type]
    lines.append('[ERR-FIELDS] ② 决策失败型缺三栏: %d' % len(missing_cols))
    lines += ['    - %s' % x for x in missing_cols]
    lines.append('[ERR-FIELDS] ③ 缺 Recurrence-Count: %d / 缺 Tasks: %d（仅统计，历史条目不判不合规）'
                 % (len(no_rec), len(no_tasks)))
    lines += ['    - 缺RC: %s' % x for x in no_rec[:8]]
    lines.append('[ERR-FIELDS] ④ category 值域不合规: %d（真源=error-ledger.md 根因分类表，括注已剥离后比对）'
                 % len(bad_cat))
    lines += ['    - %s' % x for x in bad_cat]
    lines.append('[ERR-FIELDS] ⑤ 引用行号失真: %d（仅「行号越界」与「临时资产引用」判不合规；'
                 '裸文件名不归判据、URL 已剔除）' % len(bad_ref))
    lines += ['    - %s' % x for x in bad_ref]
    lines.append('[ERR-FIELDS] ⑥ 引用未能验证: %d（工作区外路径无法验证，仅统计——'
                 '「没验证到」≠「验证失败」）' % len(unver_ref))
    lines += ['    - %s' % x for x in unver_ref[:8]]
    lines.append('[ERR-FIELDS] ⑦ 命中统计键不合规: %d（hit_count 须非负整数／last_hit_at 须 ISO '
                 '日期或 null／low_quality_hit_count 须非负整数；缺失不判——存量未回写）' % len(bad_hit))
    lines += ['    - %s' % x for x in bad_hit]
    lines.append('[ERR-FIELDS] ⑧ 首见/末核不合规: %d（判据＝**行内式** '
                 '`- 首见(First-Seen): YYYY-MM-DD`，与写侧 err_entry_guard 新建要求同口径；'
                 '解析唯一实现＝ledger_common.date_parse）' % len(miss_date))
    lines += ['    - %s' % x for x in miss_date[:8]]
    verdict = 'PASS' if (not bad_type and not bad_cat and not bad_ref and not missing_cols
                         and not bad_hit and not miss_date) else 'FAIL'
    lines.append('[ERR-FIELDS] 结论: %s' % verdict)
    text = '\n'.join(lines) + '\n'
    sys.stdout.write(text)
    if '--report' in sys.argv:
        # Cấm truy cập trần sys.argv[index+1]: nếu là tham số cuối ⇒ IndexError ⇒ traceback + exit 1 bị hiểu nhầm thành FAIL
        try:
            rp = sys.argv[sys.argv.index('--report') + 1]
            if not rp.startswith('-'):
                with io.open(rp, 'w', encoding='utf-8') as fh:
                    fh.write(text)
                print('[ERR-FIELDS] report=%s' % rp)
            else:
                sys.stderr.write('[ERR-FIELDS] --report thiếu tham số đường dẫn (chưa ghi báo cáo)\n')
        except (IndexError, OSError) as exc:
            sys.stderr.write('[ERR-FIELDS] Xử lý --report thất bại: %s\n' % exc)
    return 0 if verdict == 'PASS' else 1


if __name__ == '__main__':
    sys.exit(main())
