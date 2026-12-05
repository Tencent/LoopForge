#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo hành nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""Kiểm định tính duy nhất của mã số sổ lỗi (chống trùng lặp ở tầng cơ học).

Bù đắp điểm mù của kiểu kiểm tra "đối chiếu tập hợp": khi đối chiếu theo **tập hợp** mã số, cùng một mã xuất hiện nhiều dòng trong chỉ mục vẫn báo
"đối xứng khớp nhau" (số lượng phần tử không khớp nhưng vẫn báo xanh). Kiểm định này gồm 4 hạng mục:

  ① Trùng mã số trong chỉ mục (cùng mã ERR xuất hiện >1 dòng)
  ② Số dòng chỉ mục không khớp với số lượng tệp đơn lẻ (dấu hiệu trực tiếp của trùng mã)
  ③ Đường dẫn khai báo trong chỉ mục không khớp với đường dẫn thực tế
  ④ Phát hiện trùng nội dung: độ tương đồng có trọng số 5 chiều theo từng cặp (≥0.75 đồng cấu phải gộp / 0.45–0.74 liên quan chỉ nhắc nhở)

Chỉ đọc, không ghi đĩa; mã thoát 1 nghĩa là có vấn đề, 0 nghĩa là đạt.
Cách dùng: python err_id_dup_check.py
"""
import collections
import io
import os
import re
import sys

sys.path.insert(0, os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), 'hooks'))
import ledger_common as LC  # noqa: E402

ROW_RE = re.compile(r'^(\d{4}/\d{2})/(ERR-(\d+))', re.M)
FILE_RE = re.compile(r'^ERR-(\d+)\.md$')

# Trọng số 5 chiều + ngưỡng: ≥0.75 đồng cấu phải gộp / 0.45–0.74 liên quan (chỉ nhắc nhở) / <0.45 độc lập
W_DIM = (("Pattern-Key", 0.30), ("keywords", 0.25), ("标题", 0.20),
         ("触发信号", 0.15), ("根因", 0.10))
MERGE_AT, RELATED_AT = 0.75, 0.45


def _norm(s):
    return re.sub(r'\s+', ' ', s or '').strip().lower()


def _jacc(a, b):
    A = set(x for x in re.split(r'[/，。；、\s]+', _norm(a)) if x)
    B = set(x for x in re.split(r'[/，。；、\s]+', _norm(b)) if x)
    return (len(A & B) / len(A | B)) if (A and B) else 0.0


def _field(text, key):
    'Ưu tiên front-matter, dự phòng dạng nội dòng trong phần thân (cả hai cách cài đặt đều lấy từ ledger_common, đồng nhất quy cách).'
    return LC.fm_value(text, key) or LC.value(text, key) or ''


def _title(text):
    m = re.search(r'^#{1,2}\s*\[?ERR-\d+\]?[：:]?\s*(.+)$', text, re.M)
    return m.group(1) if m else ''


def content_sim(t1, t2):
    tot = 0.0
    for key, w in W_DIM:
        v1 = _title(t1) if key == '标题' else _field(t1, key)
        v2 = _title(t2) if key == '标题' else _field(t2, key)
        tot += w * _jacc(v1, v2)
    return tot


def rd(p):
    with io.open(p, encoding='utf-8', errors='ignore') as f:
        return f.read()


def main():
    root = LC.memory_root()
    if not root:
        sys.stderr.write('[ERR-DUP-CHECK] Thư mục gốc bộ nhớ không khả dụng (hãy đặt AI_MEMORY_DIR hoặc chạy trong thư mục có chứa .ai-memory/)\n')
        sys.exit(3)  # Lỗi môi trường/nội tại = 3 (tránh nhầm lẫn với "kiểm tra FAIL = 1")
    errd = os.path.join(root, 'errors')
    # Đường dẫn chỉ mục được phân giải qua nguồn đơn LC (định vị được cả bố cục chỉ mục số nhiều lẫn chỉ mục đặt ở thư mục gốc)
    idx_path = LC.err_index_path() or os.path.join(root, 'error_index.md')

    fails = 0

    def rep(ok, name, detail):
        nonlocal fails
        if not ok:
            fails += 1
        print('[%s] %s  %s' % ('PASS' if ok else 'FAIL', name, detail))

    if not os.path.isfile(idx_path):
        rep(False, 'index exists', 'missing: %s' % idx_path)
        print('[ERR-DUP-CHECK] fail=%d' % fails)
        sys.exit(1)

    text = rd(idx_path)
    rows = ROW_RE.findall(text)
    counts = collections.Counter(r[1] for r in rows)
    dup = sorted([(k, v) for k, v in counts.items() if v > 1])
    rep(not dup, 'no duplicate id', 'dup=%s' % dup if dup
        else '%d rows / %d unique ids' % (len(rows), len(counts)))

    files = {}
    if os.path.isdir(errd):
        for dp, _dn, fn in os.walk(errd):
            for f in fn:
                m = FILE_RE.match(f)
                if m:
                    files[m.group(1)] = os.path.join(dp, f)
    rep(len(rows) == len(files), 'index rows == err files',
        'index %d vs files %d' % (len(rows), len(files))
        if len(rows) != len(files) else '%d == %d' % (len(rows), len(files)))

    bad = []
    for ym, name, _num in rows:
        if name in files:
            real = os.path.relpath(files[name], errd).replace(os.sep, '/')
            if real != '%s/%s.md' % (ym, name):
                bad.append((name, '%s/%s' % (ym, name), real))
    rep(not bad, 'index path == real path', 'bad=%s' % bad[:3] if bad
        else '%d paths ok' % len(rows))

    # ④ Phát hiện trùng lặp nội dung: độ tương đồng có trọng số 5 chiều theo cặp (chỉ đọc)
    texts = {}
    skipped = []
    for num, p in files.items():
        try:
            texts[num] = rd(p)
        except Exception as exc:
            skipped.append((num, str(exc)))
    # Mục không đọc được phải được tính vào kết luận: bỏ qua âm thầm sẽ khiến "đạt kiểm tra trùng lặp" và "chưa tham gia kiểm tra trùng lặp" không thể phân biệt
    rep(not skipped, 'readable entries',
        'skipped=%s' % skipped[:3] if skipped else '%d readable' % len(texts))
    keys = sorted(texts, key=int)
    merge, related = [], []
    for i in range(len(keys)):
        for j in range(i + 1, len(keys)):
            s = content_sim(texts[keys[i]], texts[keys[j]])
            if s >= MERGE_AT:
                merge.append(('ERR-%s' % keys[i], 'ERR-%s' % keys[j], round(s, 2)))
            elif s >= RELATED_AT:
                related.append(('ERR-%s' % keys[i], 'ERR-%s' % keys[j], round(s, 2)))
    rep(not merge, 'content duplicate (merge)', 'merge=%s' % merge[:3] if merge
        else 'no pair >= %.2f (related pairs=%d)' % (MERGE_AT, len(related)))

    print('[ERR-DUP-CHECK] %s (fail %d)'
          % ('all passed' if not fails else 'problems found', fails))
    sys.exit(1 if fails else 0)


if __name__ == '__main__':
    main()
