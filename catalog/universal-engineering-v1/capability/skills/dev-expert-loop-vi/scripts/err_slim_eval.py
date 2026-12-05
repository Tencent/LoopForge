#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn bộ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""Công cụ đánh giá "tỷ lệ nén vs suy giảm độ phủ" khi cắt ngắn tóm tắt chỉ mục (bắt buộc chạy trước khi chốt mức).

Bối cảnh: Chỉ mục đã chuyển thành kết quả sinh bởi `err_index_gen.py`, để nén tóm tắt chỉ cần truyền `--summary-limit`.
Tuy nhiên nén và suy giảm độ phủ gần như tỷ lệ 1:1 (phần lớn dung lượng = cột đường dẫn + từ khóa, mà từ khóa là cốt lõi của truy hồi cơ học),
cho nên **bắt buộc phải chạy công cụ này trước khi chốt mức**, cấm ước lượng cảm tính để chọn mức.

Tiêu chí đánh giá:
  - Đường cơ sở = chỉ mục sinh ra khi không cắt ngắn (không truyền `--summary-limit`);
  - Suy giảm độ phủ = tỷ lệ giữ lại số dòng hiển thị của **từ kích hoạt tần suất cao** trong dòng cơ sở ở từng mức (từ kích hoạt mặc định
    được suy xuất tự động từ cột từ khóa cơ sở — lấy top N theo tần suất, cũng có thể ghi đè bằng `--words`);
  - Xuất cho mỗi mức: shrink% (nén dung lượng) / keep% (giữ lại từ kích hoạt) / lost% (chi tiết mất theo từng từ).
  - Con người tự đưa ra kết luận: công cụ này chỉ cung cấp số liệu, cấm tự động đổi mức.

Cách dùng:
  python err_slim_eval.py [--gen PATH_TO_GEN] [--words từ1,từ2,...] [--top N]
"""
import argparse
import collections
import io
import os
import re
import subprocess
import sys
import tempfile

try:  # Tương thích GBK trên console: cấm sập khi xuất ký tự tiếng Trung/⇒ (SUC-015: ưu tiên lưu vết hơn thẩm mỹ)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass
_HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(_HERE), 'hooks'))
import ledger_common as LC  # noqa: E402

PY = sys.executable
LIMITS = (200, 120, 80, 60, 40)
ROW = re.compile(r'^\d{4}/\d{2}/ERR-\d+', re.M)
DEFAULT_TOP = 10


def _gen_index(gen, tmp, limit=None):
    cmd = [PY, gen, '--out', tmp]
    if limit:
        cmd += ['--summary-limit', str(limit)]
    try:
        subprocess.run(cmd, capture_output=True, text=True,
                       encoding='utf-8', timeout=180)
    except Exception:
        return []
    if not os.path.isfile(tmp):
        return []
    t = io.open(tmp, encoding='utf-8', errors='ignore').read()
    return [x for x in t.splitlines() if ROW.match(x.strip())]


def _derive_words(rows, top):
    """Suy xuất từ kích hoạt tần suất cao từ các dòng cơ sở: lấy cột từ khóa (đoạn thứ 2, tách theo `/`, `、`),
    lấy top N theo tần suất (cùng tần suất ưu tiên từ dài hơn — dài hơn = cụ thể hơn = giá trị truy hồi cao hơn)."""
    cnt = collections.Counter()
    for r in rows:
        cells = [c.strip() for c in r.strip().strip('|').split('|')]
        if len(cells) < 2:
            continue
        for w in re.split(r'[/，、,；;・]+', cells[1]):
            w = w.strip()
            if len(w) >= 2:
                cnt[w] += 1
    ranked = sorted(cnt.items(), key=lambda kv: (-kv[1], -len(kv[0]), kv[0]))
    return [w for w, _n in ranked[:top]]


def main():
    ap = argparse.ArgumentParser(description='Đánh giá chốt mức cắt ngắn tóm tắt chỉ mục')
    ap.add_argument('--gen', default=os.path.join(_HERE, 'err_index_gen.py'),
                    help='Đường dẫn tới err_index_gen.py (mặc định: cùng thư mục với script này)')
    ap.add_argument('--words', default='',
                    help='Các từ theo dõi độ phủ (phân tách bằng dấu phẩy; mặc định tự động suy xuất top 10 từ cột từ khóa cơ sở)')
    ap.add_argument('--top', type=int, default=DEFAULT_TOP,
                    help='Số lượng từ kích hoạt tự động suy xuất (mặc định 10)')
    args = ap.parse_args()

    if not os.path.isfile(args.gen):
        print('[FAIL] generator missing: %s' % args.gen)
        return 1
    if not LC.memory_root():
        print('[FAIL] Không thể phân giải thư mục gốc bộ nhớ (AI_MEMORY_DIR/PROJECT_ROOT/duyệt ngược lên đều không khớp)')
        return 1
    fd, tmp = tempfile.mkstemp(prefix='_err_slim_eval.', suffix='.md')
    os.close(fd)
    try:
        base = _gen_index(args.gen, tmp, 0)
        if not base:
            print('[FAIL] generator produced no rows (deleted/empty errors dir?)')
            return 1
        words = ([w.strip() for w in args.words.split(',') if w.strip()]
                 if args.words else _derive_words(base, args.top))
        if not words:
            print('[FAIL] Danh sách từ theo dõi độ phủ trống (đường cơ sở không có cột từ khóa? Hãy chỉ định tường minh bằng --words)')
            return 1
        avg0 = sum(len(x) for x in base) // len(base)
        hits0 = {w: sum(1 for x in base if w in x) for w in words}
        total0 = sum(hits0.values()) or 1
        print('baseline rows=%d avg_chars=%d' % (len(base), avg0))
        print('baseline ' + ' '.join('%s=%d' % (w, hits0[w]) for w in words))
        for lim in LIMITS:
            rows = _gen_index(args.gen, tmp, lim)
            if not rows:
                print('limit=%-3d (no output)' % lim)
                continue
            hits = {w: sum(1 for x in rows if w in x) for w in words}
            tot = sum(hits.values())
            avg = sum(len(x) for x in rows) // len(rows)
            lost = ['%s(%d->%d)' % (w, hits0[w], hits[w])
                    for w in words if hits[w] < hits0[w]]
            print('limit=%-3d avg=%-4d shrink=%d%% keep=%d%% lost=%s'
                  % (lim, avg, int(round((avg0 - avg) * 100.0 / avg0)),
                     int(round(tot * 100.0 / total0)), ','.join(lost) or '-'))
        print('结论由人下：shrink 高而 keep 低的档位＝拿召回换体积，禁选；'
              '两指标接近的档位方可考虑，且改档后须同批重跑本工具确认。')
        return 0
    finally:
        if os.path.isfile(tmp):
            try:
                os.remove(tmp)
            except OSError:
                pass


if __name__ == '__main__':
    sys.exit(main())
