#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (Kỹ năng Chuyên gia Lập trình): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng KHÔNG CÓ BẤT KỲ BẢO ĐẢM NÀO; xem toàn bộ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
'Quét đề xuất thăng cấp (CLI mỏng) — toàn bộ tiêu chí lấy từ `ledger_judge.py` (một cài đặt duy nhất).\\n\\nSổ mẫu lỗi: RC≥3 và Tasks≥2 và lần xác minh cuối trong cửa sổ 30 ngày (theo tái diễn).\\nSổ mẫu chuẩn (--success-index hoặc tự động phát hiện): hit_count≥3 và Tasks≥2 (theo tái sử dụng).\\nTiêu chuẩn hai sổ cố ý khác nhau — sổ lỗi xét "tái diễn", sổ chuẩn xét "tái sử dụng", cấm áp dụng lẫn lộn.\\n\\nChỉ xuất đề xuất, không tự động ghi đè tệp quy tắc (việc thăng cấp do Agent đọc từng mục tự đánh giá, quyết định và ghi đoạn xử lý có thể hoàn tác;\\nmục đã gắn xử lý "không thăng cấp/đã thăng cấp" không còn được liệt kê làm ứng viên — xóa đoạn là khôi phục).\\nCấm ghi chéo giữa các dự án vẫn giữ nguyên. Thiếu hit_count tính là 0, cấm suy diễn tái sử dụng từ dữ liệu thiếu.\\n\\nMã thoát: 0 = hoàn tất (bất kể có đề xuất hay không); 2 = thiếu chỉ mục sổ lỗi.\\n'
import argparse
import io
import os
import sys
from datetime import datetime

try:  # Tương thích GBK trên console: cấm sập khi đầu ra chứa chữ Hán/⇒ (SUC-015: ưu tiên lưu vết hơn thẩm mỹ)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(
    os.path.abspath(__file__))), 'hooks'))
import ledger_common as LC  # noqa: E402
import ledger_judge as LJ  # noqa: E402


def _discover_suc_index(index_path):
    'Tự động phát hiện chỉ mục sổ chuẩn: cùng cấp chỉ mục → chỉ mục/success/ → gốc bộ nhớ/success/ → phân giải qua LC.'
    base = os.path.dirname(index_path)
    for cand in (os.path.join(base, 'success_index.md'),
                 os.path.join(base, 'success', 'success_index.md'),
                 os.path.join(os.path.dirname(base), 'success', 'success_index.md')):
        if os.path.isfile(cand):
            return cand
    return LC.success_index_path() or ''


def _has_err_entries(d):
    'Kiểm tra thư mục (gồm thư mục con bất kỳ cấp nào: `errors/<năm>/<tháng>/ERR-XXX.md` sâu hai cấp) có chứa mục lẻ ERR-*.md hay không.'
    if not os.path.isdir(d):
        return False
    for _base, _dirs, files in os.walk(d):
        if any(n.startswith('ERR-') and n.endswith('.md') for n in files):
            return True
    return False


def _has_suc_entries(d):
    'Dò tìm bố cục đối xứng phía sổ chuẩn: khi chỉ mục nằm ở gốc bộ nhớ còn các mục lẻ nằm trong thư mục con success/,\\n    cách ghép md_path cũ luôn không khớp ⇒ toàn bộ SUC bị skip âm thầm (lỗi tiềm ẩn chưa bộc phát, bổ sung dò tìm đối xứng trước).'
    if not os.path.isdir(d):
        return False
    for _base, _dirs, files in os.walk(d):
        if any(n.startswith('SUC-') and n.endswith('.md') for n in files):
            return True
    return False


def main():
    parser = argparse.ArgumentParser(description='Quét đề xuất thăng cấp (tiêu chí xem ledger_judge)')
    parser.add_argument('--index', required=True, help='Đường dẫn tới error_index.md')
    parser.add_argument('--errors-dir', default='',
                        help='Thư mục chứa từng tệp ERR-XXX.md (mặc định: thư mục chứa chỉ mục hoặc thư mục con errors/ của nó, chọn thư mục thực sự chứa mục lẻ)')
    parser.add_argument('--success-index', default='',
                        help='Đường dẫn tới chỉ mục sổ chuẩn success_index.md (mặc định tự động phát hiện)')
    parser.add_argument(
        '--target',
        default='CLAUDE.md / AGENTS.md / project_memory.md（项目级记忆；具体项目的规则文件名不同则用 --target 覆盖）',
        help='Đích đề xuất promote (mặc định là bộ nhớ Agent cấp dự án; nếu dự án dùng tệp quy tắc cụ thể như 主规则.mdc, dùng --target để ghi đè)')
    args = parser.parse_args()

    if not os.path.isfile(args.index):
        print('[RECUR-PROMOTE] Lỗi: chỉ mục sổ lỗi không tồn tại: %s' % args.index, file=sys.stderr)
        return 2
    errors_dir = args.errors_dir
    if not errors_dir:
        # Hỗ trợ cả hai bố cục: chỉ mục nằm trong thư mục sổ (errors/errors_index.md, mục nằm trong thư mục con năm/tháng)
        # và chỉ mục nằm ở gốc bộ nhớ, sổ nằm trong thư mục con errors/ (error_index.md).
        base = os.path.dirname(args.index)
        errors_dir = base if _has_err_entries(base) else os.path.join(base, 'errors')

    rows = LC.index_rows(args.index, 'ERR')
    if not rows:
        print('[RECUR-PROMOTE] Chỉ mục không có mục ERR nào')
        return 0
    today = datetime.now()
    # Tiêu chí một nguồn duy nhất: verdict luôn lấy từ LJ.err_promote_candidates, cấm viết lại logic boolean trong CLI này
    # (Bài học lịch sử: cài đặt ở hai nơi chắc chắn sẽ lệch nhau — nhóm ERR-226)
    cand = {eid for eid, _d in LJ.err_promote_candidates(args.index, errors_dir, today)}
    suggestions = 0
    print('[RECUR-PROMOTE] Quét %d mục ERR, quy tắc cứng: >=%d lần / >=%d tác vụ / cửa sổ %d ngày'
          % (len(rows), LJ.RECURRENCE_THRESHOLD, LJ.MIN_TASKS, LJ.WINDOW_DAYS))
    for r in rows:
        md_path = LC.ledger_md_path(errors_dir, r['eid'])  # Tương thích cả cấu trúc phẳng và theo năm/tháng
        rc = LJ.parse_recurrence(md_path) if os.path.isfile(md_path) else None
        if not rc or not rc['count']:
            continue  # Trường chưa mở rộng hoặc thiếu mục lẻ, bỏ qua
        count = LJ.to_int(rc['count'])
        tasks = LJ.tasks_of(md_path)
        last = LJ.to_date(rc['last']) or LJ.to_date(r['date'])
        in_window = (today - last).days <= LJ.WINDOW_DAYS if last else False
        denied = LJ.is_promote_denied(md_path)
        ok = r['eid'] in cand
        tag = '[PROMOTE]' if ok else '[skip]'
        print('[RECUR-PROMOTE] %s %s | count=%d tasks=%d last=%s window=%s%s'
              % (r['eid'], tag, count, tasks, rc['last'] or r['date'] or '-',
                 in_window, '（已标不升，删段即恢复）' if denied else ''))
        if ok:
            suggestions += 1
            print('      → Đề xuất ghi vào %s: quy tắc phòng tái phạm (từ %s: %s)'
                  % (args.target, r['eid'], r['desc']))

    suc_suggestions = 0
    suc_index = args.success_index or _discover_suc_index(args.index)
    suc_rows = LC.index_rows(suc_index, 'SUC') if suc_index and os.path.isfile(suc_index) else []
    if suc_rows:
        # Dò thư mục mục lẻ đối xứng với sổ lỗi: cùng cấp chỉ mục → chỉ mục/success/ → gốc bộ nhớ/success/
        suc_dir = os.path.dirname(suc_index)
        if not _has_suc_entries(suc_dir):
            for cand in (os.path.join(suc_dir, 'success'),
                         os.path.join(os.path.dirname(suc_dir), 'success')):
                if _has_suc_entries(cand):
                    suc_dir = cand
                    break
        print('[SUC-PROMOTE] Quét %d mục SUC, tiêu chí sổ chuẩn: hit_count>=%d (tái sử dụng) / Tasks>=%d'
              % (len(suc_rows), LJ.SUC_HIT_THRESHOLD, LJ.MIN_TASKS))
        # Tiêu chí một nguồn duy nhất: danh sách ứng viên lấy từ LJ.suc_promote_candidates, tiêu chí đạt chuẩn lấy từ LJ.suc_promote_pass
        # (pass trả về danh sách mã số, cấm giải nén theo tuple 5 phần tử)
        pass_set = set(LJ.suc_promote_pass(LJ.suc_promote_candidates(suc_index, suc_dir)))
        for r in suc_rows:
            md_path = LC.ledger_md_path(suc_dir, r['eid'])  # Tương thích cả cấu trúc phẳng và theo năm/tháng
            rc = LJ.parse_recurrence(md_path) if os.path.isfile(md_path) else None
            if not rc or rc['hit'] == '':
                print('[SUC-PROMOTE] %s [skip] | Thiếu hit_count (cấm suy diễn tái sử dụng từ dữ liệu thiếu)'
                      % r['eid'])
                continue
            hits = LJ.to_int(rc['hit'])
            tasks = LJ.tasks_of(md_path)
            denied = LJ.is_promote_denied(md_path)
            ok = r['eid'] in pass_set
            tag = '[PROMOTE]' if ok else '[skip]'
            print('[SUC-PROMOTE] %s %s | hits=%d tasks=%d%s'
                  % (r['eid'], tag, hits, tasks,
                     '（已标不升，删段即恢复）' if denied else ''))
            if ok:
                suc_suggestions += 1
                print('      → Đề xuất thăng cấp vào %s: cách làm đã kiểm chứng (từ %s: %s); khi thăng cấp phải ghi điểm hoàn tác'
                      % (args.target, r['eid'], r['desc']))
    print('[RECUR-PROMOTE] Tổng cộng %d mục ERR đáp ứng điều kiện promote; sổ chính có %d mục đáp ứng điều kiện thăng hạng'
          % (suggestions, suc_suggestions))
    return 0


if __name__ == '__main__':
    sys.exit(main())
