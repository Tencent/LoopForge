#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo hành nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
'Tạo chỉ mục sổ mẫu nghịch từ front-matter từng mục ERR (L3: nguồn chân lý duy nhất nằm ở từng mục, chỉ mục là sản phẩm sinh ra).\\n\\n- Nội dung dòng = `year_month` / `err` / `keywords` / `summary` từ front-matter từng mục (mẫu chính 3 cột).\\n- Phần mô tả đầu tệp được trích nguyên văn từ trước mục `##` đầu tiên của `--header-from` (mặc định là chỉ mục hiện tại).\\n- Trạng thái hoạt động/lưu trữ do `archive: true` trong front-matter từng mục quyết định; vùng lưu trữ không tham gia truy hồi\\n  (`ledger_common.load_triggers` dừng khi gặp "## 归档区", hai bên dùng chung một nguồn).\\n- Thiếu front-matter hoặc thiếu trường khóa ⇒ báo lỗi và liệt kê (cấm bỏ qua âm thầm để tránh di trú dở dang), thoát với mã 1 và không ghi đĩa.\\n- Mặc định không ghi đĩa; chỉ ghi khi truyền `--out FILE`.\\n\\nCách dùng:\\n  python err_index_gen.py [--index FILE] [--header-from FILE] [--out FILE] [--summary-limit N]\\n'
import argparse
import io
import os
import re
import sys

try:  # Tương thích GBK trên console (nội dung chỉ mục và mô tả vùng lưu trữ có ký tự tiếng Trung/ký hiệu ⇒)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass
sys.path.insert(0, os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), 'hooks'))
import ledger_common as LC  # noqa: E402

FILE_RE = re.compile(r'^ERR-(\d+)\.md$')
ARCHIVE_NOTE = ('（单条数≥30 / 索引>50 行 / 单条>500 行 ⇒ 触发归档评审；'
                '实际迁移限「末核>12个月且非环境级」或「连续 12 个月零复用且 '
                'Recurrence-Count=1」，索引移入此处；单条不移动目录）')


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--index', help='Đường dẫn chỉ mục (mặc định phân giải theo thư mục gốc bộ nhớ)')
    ap.add_argument('--header-from', help='Nguồn mô tả đầu tệp (mặc định là chỉ mục hiện tại)')
    ap.add_argument('--out', help='Đường dẫn ghi ra (mặc định = stdout)')
    ap.add_argument('--summary-limit', type=int, default=0,
                    help='Số ký tự tối đa của tóm tắt; 0 = không cắt bớt (chỉ ảnh hưởng tầng hiển thị chỉ mục)')
    args = ap.parse_args()

    root = LC.memory_root()
    if not root:
        sys.stderr.write('[ERR-GEN] Thư mục gốc bộ nhớ không khả dụng (hãy đặt AI_MEMORY_DIR hoặc chạy trong thư mục có .ai-memory/)\\n')
        sys.exit(3)
    errd = os.path.join(root, 'errors')
    # Đường dẫn mặc định được phân giải qua LC (bố cục chỉ mục số nhiều errors/errors_index.md cũng định vị được);
    # Cấm ghi cứng error_index.md ở thư mục gốc——phần mô tả đầu tệp sẽ mất toàn bộ và gây hiểu nhầm cho Agent
    idx_path = args.index or LC.err_index_path() or os.path.join(root, 'error_index.md')
    header_src = args.header_from or idx_path

    header = ''
    if os.path.isfile(header_src):
        ht = io.open(header_src, encoding='utf-8', errors='ignore').read()
        cut = ht.find('## ')
        header = ht[:cut].rstrip() if cut > 0 else ht.rstrip()

    entries, bad, not_usable = [], [], []
    if os.path.isdir(errd):
        for dp, _dn, fn in os.walk(errd):
            for f in sorted(fn):
                m = FILE_RE.match(f)
                if not m:
                    continue
                text = io.open(os.path.join(dp, f), encoding='utf-8', errors='ignore').read()
                fm = LC.fm_block(text)
                if fm is None:
                    bad.append((f, 'no front-matter'))
                    continue
                miss = [k for k in ('err', 'year_month', 'keywords', 'summary')
                        if not fm.get(k)]
                if miss:
                    bad.append((f, 'missing ' + ','.join(miss)))
                    continue
                # year_month phải có dạng YYYY/MM: giá trị sai định dạng (2026-8 / 2026-08-01) sẽ khiến cả dòng chỉ mục lẫn
                # mã số biến mất khỏi phía tiêu thụ (không khớp _MAIN_ID_RE), và ids_used đếm thiếu ⇒ trùng mã
                if not re.match(r'^\d{4}/\d{2}$', str(fm['year_month']).strip()):
                    bad.append((f, 'year_month 非法（须 YYYY/MM）: %r' % fm['year_month']))
                    continue
                if not LC.code_tokens(fm.get('keywords', '')):
                    not_usable.append(f)  # Cảnh báo không chặn thực thi: tạo chỉ mục cả sổ thất bại còn tệ hơn vài mục không dùng được
                entries.append((int(m.group(1)), fm))

    if bad:
        # Tuyến phòng thủ di trú dở dang (cam kết docstring): thiếu front-matter/thiếu trường khóa ⇒ liệt kê rồi thoát mã 1, không ghi đĩa——
        # chỉ mục ghi ra trong trạng thái lỗi sẽ làm mất âm thầm các mục này, và mã thoát 0 bị quy trình tự động hiểu là thành công.
        print('[FAIL] bad entries=%d (thoát mã 1, không ghi đĩa để tránh chỉ mục di trú dở dang)' % len(bad))
        for f, why in bad[:10]:
            print('  - %s: %s' % (f, why))
        sys.exit(1)
    if not_usable:
        # Chỉ cảnh báo "từ kích hoạt không khả dụng": vài mục lỗi không nên chặn việc tạo chỉ mục cả sổ (quy chuẩn docstring:76)
        print('[GEN][warn] 触发词不可用（机械召回不可达）%d 条：%s'
              '（告警不阻断，索引照常生成）'
              % (len(not_usable), ', '.join(not_usable[:10])))

    entries.sort(key=lambda x: x[0])
    active = [e for e in entries if str(e[1].get('archive', '')).lower() != 'true']
    archive = [e for e in entries if str(e[1].get('archive', '')).lower() == 'true']

    out = []
    if header:
        out.append(header)
        out.append('')

    def row(fm):
        'Dòng chỉ mục; nén giá trị nhiều dòng thành một dòng (xuống dòng ở keywords → nối bằng `/`, xuống dòng ở summary → khoảng trắng),\\n        tránh một dòng chỉ mục bị tách thành nhiều dòng khiến phía hạ nguồn phân tích nhầm thành các dòng độc lập. Ký tự `|` nửa chiều rộng trong giá trị được chuyển thành `｜` toàn chiều rộng\\n        (`|` nửa chiều rộng là dấu phân cách cột, xuất hiện trong giá trị sẽ làm dòng bị dư cột).'
        kw = '/'.join(x.strip() for x in str(fm['keywords']).splitlines() if x.strip())
        s = ' '.join(x.strip() for x in str(fm['summary']).splitlines() if x.strip())
        lim = args.summary_limit
        if lim and len(s) > lim:
            s = s[:lim].rstrip() + '…'
        kw = kw.replace('|', '｜')
        s = s.replace('|', '｜')
        return '%s/%s | %s | %s' % (fm['year_month'], fm['err'], kw, s)

    out.append('## 活跃坑')
    for _n, fm in active:
        out.append(row(fm))
    out.append('')
    out.append('## 归档区')
    out.append(ARCHIVE_NOTE)
    for _n, fm in archive:
        out.append(row(fm))
    content = '\n'.join(out) + '\n'

    if not args.out:
        sys.stdout.write(content)
        print('[GEN] rows=%d active=%d archive=%d (no --out, stdout only)'
              % (len(entries), len(active), len(archive)), file=sys.stderr)
        sys.exit(0)

    with io.open(args.out, 'w', encoding='utf-8') as f:
        f.write(content)
    print('[GEN] written=%s rows=%d active=%d archive=%d'
          % (args.out, len(entries), len(active), len(archive)))
    sys.exit(0)


if __name__ == '__main__':
    main()
