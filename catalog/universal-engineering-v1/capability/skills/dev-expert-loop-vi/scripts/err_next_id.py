#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo hành nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
'Mã số khả dụng tiếp theo cho hai sổ thuận/nghịch (L2: cấp mã tự động, cấm tự điền theo trí nhớ).\\n\\nQuét đồng thời chỉ mục sổ và các mục đơn trên đĩa, lấy mã lớn nhất +1, rồi kiểm tra mã đó chưa bị chiếm dụng ở cả hai nơi. Chỉ đọc, không ghi đĩa.\\nQuy chuẩn = `ledger_common.ids_used` (hợp của chỉ mục ∪ đĩa, một triển khai duy nhất; bài học nhóm ERR-226:\\nlấy mã tránh tập hợp nhưng kiểm tra chiếm dụng chỉ kiểm tra đĩa ⇒ dòng chỉ mục ma sẽ khiến bước kiểm tra chiếm dụng cho qua đúng mã đã cố tình tránh).\\n\\nCách dùng:\\n  python err_next_id.py [--book err|suc]\\n'
import argparse
import os
import sys

sys.path.insert(0, os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), 'hooks'))
import ledger_common as LC  # noqa: E402


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--book', choices=('err', 'suc'), default='err',
                    help='Loại sổ: err=sổ mẫu nghịch (mặc định) / suc=sổ mẫu thuận')
    args = ap.parse_args()

    if LC.memory_root() is None:
        print('[FAIL] 记忆根不可解析：设 AI_MEMORY_DIR，或把记忆根按技能约定放在 '
              '{PROJECT_ROOT}/.ai-memory')
        sys.exit(3)  # Lỗi môi trường/nội tại = 3 (cấm nhầm lẫn với "phát hiện vấn đề = 1")

    idx = LC.ids_index(args.book)
    fil = LC.ids_files(args.book)
    # Quy chuẩn phép hợp qua nguồn đơn LC.ids_used (cấm viết lại nội tuyến trong tệp này — bản cài đặt thứ hai chắc chắn sẽ lệch)
    alln = LC.ids_used(args.book)
    cur = max(alln) if alln else 0
    nxt = cur + 1
    prefix = 'ERR' if args.book == 'err' else 'SUC'

    print('[%s-NEXT-ID] index_ids=%d file_ids=%d max=%d'
          % (prefix, len(idx), len(fil), cur))
    print('[%s-NEXT-ID] next=%s-%d' % (prefix, prefix, nxt))
    if idx != fil:
        print('[WARN] index ids != file ids (diff=%s)'
              % sorted(idx ^ fil)[:5])
    print('[%s-NEXT-ID] OK' % prefix)
    sys.exit(0)


if __name__ == '__main__':
    main()
