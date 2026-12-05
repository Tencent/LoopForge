#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL, không chặn): Tự động gợi ý kết quả khớp từ hai sổ trước khi viết mã + tự động ghi sổ lượt khớp.

- Sổ mẫu lỗi `error_index.md` → [ERR-RECALL]; sổ mẫu thành công `success_index.md` → [SUC-RECALL].
  Thực hiện khớp nhẹ trên "tên tệp (không gồm thư mục) + nội dung" của thao tác ghi này (chỉ lấy tên tệp: từ chung chung trong đường dẫn đầy đủ
  sẽ khiến mọi thao tác ghi trong cả thư mục luôn bị báo nhầm).
- Kênh gợi nhớ duy nhất (nguyên tắc cứng): Cả hai sổ do hook này đảm nhiệm chung, dùng cùng quy chuẩn khử trùng, **mỗi sổ có hạn mức độc lập
  MAX_HITS=3**; cấm tạo thêm hook nhắc nhở thứ hai riêng cho sổ mẫu thành công.
- **Ghi sổ lượt khớp (cơ giới hóa khép kín, Plan/49)**: Ngay khi xác định gợi nhớ thành công, tăng `hit_count` trong front-matter của mục đó
  thêm 1 và làm mới `last_hit_at`; khi chỉ khớp từ ngắn thông dụng (kênh boundary) thì tăng
  `low_quality_hit_count` thêm 1 (nghi ngờ khớp chất lượng thấp, phục vụ rà soát tinh chỉnh thủ công, không tự động hạ cấp).
  Việc ghi sổ thực hiện trước khi cắt theo hạn mức hiển thị — gắn vào tầng hiển thị sẽ bỏ sót lượt khớp bị khử trùng và lượt vượt hạn mức, làm
  sai lệch vĩnh viễn tiêu chí "N tháng liên tiếp gợi nhớ 0 lần ⇒ từ kích hoạt chết". Lỗi ghi sổ phải ghi vết theo **mã mục**
  (chỉ ghi số lượng thì không xác định được mục nào lỗi; dấu vết không định vị được còn nguy hiểm hơn không có dấu vết).
- Luôn exit 0 (không chặn); bỏ qua trực tiếp các thao tác ghi bảo trì bộ nhớ (dưới thư mục gốc bộ nhớ) để tránh tự gây nhiễu.
- Nếu thiếu sổ nào thì âm thầm bỏ qua sổ đó (không tạo nhiễu cho dự án không có hệ thống bộ nhớ).

Thư mục gốc bộ nhớ/phân tích chỉ mục/tiêu chí từ kích hoạt đều dùng một nguồn duy nhất qua `ledger_common` (cấm viết bản phân tích thứ hai trong tệp này).
Mã thoát: hook này được đăng ký ở PostToolUse (phía Pre không có kênh truyền), luôn trả về 0.
"""
import datetime
import io
import json
import os
import re
import sys

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

try:  # Tương thích GBK trên console (văn bản thông báo có chứa ký tự tiếng Trung và ký hiệu)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass

MAX_HITS = 3
_BOM = '﻿'
_BOOK_DIR = {'err': 'errors', 'suc': 'success'}


def _skip_path(path):
    'Bỏ qua các thao tác ghi bảo trì bộ nhớ (dưới thư mục gốc bộ nhớ) để tránh tự gây nhiễu (ghi sổ/sửa chỉ mục không kích hoạt gợi nhớ).'
    norm = os.path.abspath(path).replace('\\', '/').lower()
    if '.ai-memory' in norm:
        return True
    root = LC.memory_root()
    if root:
        r = os.path.abspath(root).replace('\\', '/').lower()
        if norm.startswith(r + '/') or norm == r:
            return True
    return False


def _entry_path(book, entry_id):
    'Dòng chỉ mục entry_id (có thể mang tiền tố `Năm/Tháng/`) → đường dẫn tệp mục đơn lẻ; nếu không tìm thấy thì duyệt thư mục làm phương án dự phòng.'
    root = LC.memory_root()
    if not root:
        return None
    base = entry_id.split('/')[-1]
    cand = os.path.join(root, _BOOK_DIR[book], entry_id + '.md')
    if os.path.isfile(cand):
        return cand
    d = os.path.join(root, _BOOK_DIR[book])
    if os.path.isdir(d):
        for dp, _dn, fn in os.walk(d):
            if base + '.md' in fn:
                return os.path.join(dp, base + '.md')
    return None


def _bump(book, entry_id, weak=False):
    'Điểm vào ghi sổ: tuần tự hóa liên tiến trình cho cùng một mục ERR/SUC (bảo vệ tranh chấp đọc-sửa-ghi); nếu khóa không khả dụng thì hạ cấp chạy trực tiếp.'
    lock = LC.acquire_lock("bump:%s:%s" % (book, entry_id))
    try:
        return _bump_impl(book, entry_id, weak)
    finally:
        LC.release_lock(lock)


def _bump_impl(book, entry_id, weak=False):
    """Ghi sổ tiêu thụ: tăng `hit_count` +1, làm mới `last_hit_at` trong front-matter của từng mục,
    và tăng `low_quality_hit_count` +1 (khi weak=True).

    - Chỉ sửa vùng front-matter: thay thế tại chỗ theo dòng, nếu thiếu thì nối thêm vào dòng cuối của front-matter;
    - Giữ nguyên kiểu kết thúc dòng gốc (\\r\\n / \\n), giữ nguyên từng chữ phần nội dung chính;
    - Ghi nguyên tử (tệp tạm + os.replace) và đọc lại để kiểm chứng (đếm neo đầu dòng — `low_quality_hit_count:`
      chứa chuỗi con `hit_count:`, dùng count() sẽ tự tăng nhầm thành 2);
    - Nếu thất bại trả về (False, nguyên nhân) — nguyên nhân phải định vị được (ERR-229: chỉ ghi "thất bại N mục" thì không định vị được).
    """
    path = _entry_path(book, entry_id)
    if not path:
        return False, 'entry-not-found'
    try:
        with io.open(path, encoding='utf-8', newline='') as fh:
            text = fh.read()
        lines = text.splitlines(keepends=True)
        # Xác định vị trí khối front-matter (từ --- dòng đầu đến --- tiếp theo)
        if not lines or lines[0].lstrip(_BOM).strip() != '---':
            return False, 'no-front-matter'
        end = None
        for i in range(1, len(lines)):
            if lines[i].strip() == '---':
                end = i
                break
        if end is None:
            return False, 'fm-unclosed'
        hit_i = last_i = low_i = -1
        cnt = low_cnt = 0
        for i in range(1, end):
            ln = lines[i]
            if ln.startswith('hit_count:'):
                hit_i = i
                m = re.match(r'^\d+', ln.split(':', 1)[1].strip())
                cnt = int(m.group(0)) if m else 0
            elif ln.startswith('last_hit_at:'):
                last_i = i
            elif ln.startswith('low_quality_hit_count:'):
                low_i = i
                m = re.match(r'^\d+', ln.split(':', 1)[1].strip())
                low_cnt = int(m.group(0)) if m else 0
        now = datetime.datetime.now().isoformat(timespec='seconds')
        new_keys = []
        if hit_i >= 0:
            lines[hit_i] = 'hit_count: %d%s' % (cnt + 1, _eol(lines[hit_i]))
        else:
            new_keys.append('hit_count: %d' % (cnt + 1))
        if last_i >= 0:
            lines[last_i] = 'last_hit_at: %s%s' % (now, _eol(lines[last_i]))
        else:
            new_keys.append('last_hit_at: %s' % now)
        if weak:
            if low_i >= 0:
                lines[low_i] = 'low_quality_hit_count: %d%s' % (low_cnt + 1, _eol(lines[low_i]))
            else:
                new_keys.append('low_quality_hit_count: %d' % (low_cnt + 1))
        for k in reversed(new_keys):
            lines.insert(end, k + _eol(lines[end - 1]))
        out = ''.join(lines)
        tmp = path + '.tmp'
        with io.open(tmp, 'w', encoding='utf-8', newline='') as fh:
            fh.write(out)
        os.replace(tmp, path)
        with io.open(path, encoding='utf-8', newline='') as fh:
            verify = fh.read()
        return (len(re.findall(r'(?m)^hit_count:', verify)) == 1
                and len(re.findall(r'(?m)^last_hit_at:', verify)) == 1
                and len(re.findall(r'(?m)^low_quality_hit_count:', verify)) <= 1), 'verified'
    except Exception as exc:
        return False, repr(exc)[:80]


def _eol(line):
    'Lấy ký tự kết thúc dòng gốc của dòng đó; nếu không có (dòng cuối tệp) thì trả về chuỗi rỗng.'
    m = re.search(r'(\r\n|\n|\r)$', line)
    return m.group(1) if m else ''


def emit(lines, event="PostToolUse"):
    """Xuất theo hợp đồng JSON: `hookSpecificOutput.additionalContext` có thể truyền tới Agent tại PostToolUse
    (nền tảng chèn qua <system-reminder>). `systemMessage` dùng cho IDE UI.
    **Chỉ xuất duy nhất JSON này**, không trộn lẫn với lệnh print trần."""
    msg = "\n".join(lines)
    print(json.dumps({
        "systemMessage": msg,
        "hookSpecificOutput": {"hookEventName": event, "additionalContext": msg},
    }, ensure_ascii=False))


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
    if not path or _skip_path(path):
        return 0

    # Hợp nhất tên khóa: host loại Edit truyền `new_string`, nếu chỉ nhận new_str sẽ lấy rỗng → gợi nhớ âm thầm mất tác dụng
    content = (tool_input.get("content") or tool_input.get("new_string")
               or tool_input.get("new_str") or tool_input.get("text")
               or tool_input.get("newText") or tool_input.get("fileText") or "")
    # Chỉ đưa tên tệp (gồm phần mở rộng) vào đối khớp, không ghép đường dẫn đầy đủ: từ chung chung trong đường dẫn sẽ khiến
    # mọi thao tác ghi trong thư mục đó luôn báo nhầm.
    hay = (os.path.basename(path).lower() + "\n" + content).lower()

    # Truy hồi hai sổ: cùng chuẩn khử trùng lặp, hạn mức riêng cho từng sổ (một kênh truy hồi duy nhất, cấm tách)
    buckets = (("err", LC.err_index_path(), []),
               ("suc", LC.success_index_path(), []))
    for _kind, index_path, hits in buckets:
        if not index_path or not os.path.isfile(index_path):
            continue
        for row_id, keyword, desc in LC.load_triggers(index_path):
            strong, boundary = LC.tokenize(keyword)
            matched, weak = None, False
            for tok in strong:
                if tok in hay:
                    matched = tok
                    break
            if matched is None:
                for tok in boundary:
                    if re.search(r"(?<![0-9a-z_])" + re.escape(tok) + r"(?![0-9a-z_])", hay):
                        matched = tok
                        weak = True     # Chỉ khớp từ ngắn chung chung = nghi ngờ khớp kém chất lượng
                        break
            if matched is not None:
                hits.append((matched, row_id, desc or keyword, weak))

    # Ghi nhận: ghi ngay khi truy hồi được xác nhận, trước khi cắt theo hạn mức hiển thị (quy chuẩn xem docstring của module)
    failed = []
    for kind, _ip, hits in buckets:
        for matched, row_id, _desc, weak in hits:
            ok, why = _bump(kind, row_id, weak=weak)
            if not ok:
                failed.append('%s(%s)' % (row_id, why))

    lines = []
    if buckets[0][2]:
        lines += ["[ERR-RECALL] 操作可能命中踩坑册触发词「%s」（%s：%s）。" % (t, e, d)
                  for t, e, d, _w in buckets[0][2][:MAX_HITS]]
        lines.append("建议 Read 对应单条复核（踩坑记忆 #2 动手前必查，禁全量读 errors/）。")
    if buckets[1][2]:
        lines += ["[SUC-RECALL] 操作可能命中正样本册触发词「%s」（%s：%s）。" % (t, e, d)
                  for t, e, d, _w in buckets[1][2][:MAX_HITS]]
        lines.append("建议 Read 对应单条复核，并按「命中即复核」验证：实际套用 ⇒ "
                     "Recurrence-Count+1；失效 ⇒ 改 utility 并留痕（禁全量读 success/）。")
    if failed:
        lines.append(
            "[ERR-RECALL-NOTE] 本次召回记账失败 %d 条（%s；hit_count 未递增）。"
            % (len(failed), ",".join(failed[:5])))
    if lines:
        emit(lines)
    return 0  # Không chặn


if __name__ == "__main__":
    sys.exit(main())
