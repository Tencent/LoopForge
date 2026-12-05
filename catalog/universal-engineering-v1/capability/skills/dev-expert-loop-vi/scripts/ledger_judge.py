#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert（编程专家.Skill）: có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không đi kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở gốc gói hoặc https://www.gnu.org/licenses/.
'Tiêu chí quản trị sổ tay thuận/nghịch (thăng cấp/lưu trữ/loại biên/bổ sung chéo/trạng thái kế hoạch) — **một bản triển khai duy nhất**.\\n\\nPhân tầng (tách biệt khỏi tầng phân tích/tầng tổng hợp, cấm phán đoán lẫn lộn xuyên tầng):\\n  - Các hàm nguyên thủy phân tích (front-matter/trường/ngày/miền giá trị/mã số/dòng chỉ mục) đều đi qua `hooks/ledger_common.py`;\\n  - Mô-đun này chỉ đảm nhận **tiêu chí tầng quản trị**, được dùng chung bởi hai bên tiêu thụ thủ công:\\n      · `recurrence_promote.py` (CLI đề xuất thăng cấp)\\n      · `metrics_report.py` (tổng hợp chỉ số M1-M10/R1/R1-SUC)\\n  - Cấm viết thêm một bản tiêu chí khác ở phía bên tiêu thụ (nhóm ERR-226: hai bản triển khai cùng một tiêu chí chắc chắn sẽ lệch nhau khi phát triển).\\n\\nQuy chuẩn đồng nguồn với `references/error-ledger.md`; quyền phán quyết thuộc về **Agent tự đánh giá** (ERR-242) —\\nmô-đun này chỉ tạo ứng viên và dữ kiện, cấm chứa câu chữ phán quyết kiểu «cần người dùng xác nhận».\\n\\nCả bốn loại ứng viên đều có **lối ra xử lý** (chỉ số dạng ứng viên không có lối ra = nhiễu spam, ERR-228):\\n  thăng cấp không thăng / loại biên không loại / bổ sung chéo không bổ sung đều được đánh dấu bằng đoạn xử lý riêng trên từng mục, xóa đoạn là khôi phục ứng viên,\\n  và số mục đã xử lý **hiển thị rõ bộ đếm** (cấm bỏ qua âm thầm, ERR-109: chỉ số đã báo ≠ đã xử lý).\\n'
import os
import re
import sys
from datetime import date as _date, datetime as _dt, timedelta as _td

_HOOKS_DIR = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), 'hooks')
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# ---- Hằng số ngưỡng (đồng nguồn với văn bản error-ledger.md §2.11/§2.10/§3.4; sửa văn bản phải sửa đồng thời ở đây) ----
RECURRENCE_THRESHOLD = 3      # Thăng cấp sổ nghịch: Recurrence-Count ≥ giá trị này
MIN_TASKS = 2                 # Thăng cấp cả hai sổ: Tasks ≥ giá trị này
WINDOW_DAYS = 30              # Thăng cấp sổ nghịch: lần xác minh cuối nằm trong khung thời gian này (tái phát gần đây)
SUC_HIT_THRESHOLD = 3         # Thăng cấp sổ thuận: hit_count (được truy hồi sử dụng) ≥ giá trị này — với bên sổ nghịch
                              # RECURRENCE_THRESHOLD (tái phát) là **hai quy chuẩn riêng**, cấm áp lẫn
ARCHIVE_MONTHS = 12           # Đủ điều kiện chuyển lưu trữ: lần xác minh cuối ≥ số tháng này (lỗi cũ vẫn còn hiệu lực)
ARCHIVE_ZERO_MONTHS = 12      # Đủ điều kiện chuyển lưu trữ: xuất hiện lần đầu ≥ số tháng này và RC=1 (xấp xỉ máy móc cho trường hợp không tái sử dụng)
RETIRE_AGE_MONTHS = 12        # Ứng viên loại biên: year_month cách hiện tại ≥ số tháng này
RETIRE_ZERO_REUSE_MONTHS = 6  # Ứng viên loại biên: không tái sử dụng ≥ số tháng này (sổ thuận ít mục, không tái sử dụng là bình thường chứ không phải tín hiệu)
LOWQ_HIT_MIN = 10             # Ứng viên loại biên · mức hit chất lượng thấp: hit_count ≥ giá trị này
LOWQ_MIN = 5                  # Ứng viên loại biên · mức hit chất lượng thấp: low_quality_hit_count ≥ giá trị này
M10_NEW_DAYS = 30             # Bổ sung chéo giữa các sổ: xuất hiện lần đầu ≤ số ngày này ⇒ ứng viên mới (cần xử lý); phần tồn đọng còn lại vẫn hiển thị
PLAN_STATES = ('规划中', '进行中', '已完成', '已中止')
ERR_TYPES = ('事实型', '决策失败型')   # Hai giá trị của type bên sổ nghịch (đồng nguồn với hằng số trạng thái triển khai trong err_entry_guard)
# Ngưỡng sức khỏe cấu trúc phân loại M6/M7 (%): nhóm dự phòng >10% ⇒ nguy cơ thành thùng rác; nhóm lớn nhất >60% ⇒ tiêu chí nhóm đó
# quá rộng, đang nuốt chửng các tầng khác. Ngưỡng **chỉ kích hoạt rà soát**, không phải lý do để nới lỏng phân loại hay thêm nhóm mới.
# Chỉ số tỷ trọng tất yếu bị méo khi mẫu số quá nhỏ (khi chỉ có 1 mục thì cả hai đều 100%) ⇒ thiếu mẫu vẫn xuất tỷ lệ bình thường,
# không cảnh báo (kỷ luật thống kê: báo cáo cả tử số và mẫu số để theo dõi xu hướng).
FB_WARN_PCT = 10
TOPCAT_WARN_PCT = 60
MIN_CAT_SAMPLE = 20

# 「已处置」 (đã xử lý) phải là **kết luận xử lý** chứ không phải nhắc tới trong liệt kê (xóa đoạn là khôi phục ứng viên; cùng giao ước có thể hoàn tác).
DENIED_RE = re.compile(
    r'(?:处置|评估|评审|记录)[^：:]{0,24}[：:]\s*\*{0,2}(?:不升|已升格)'
    r'|\*{2}(?:不升|已升格|升格记录)\*{0,2}')
_RETIRE_DENIED_RE = re.compile(r'(?m)^#{2,4}\s*退役处置')
_XFEED_DENIED_RE = re.compile(r'(?m)^#{2,4}\s*反哺处置')
_STEP_SEQ_RE = re.compile(r'[①②③④⑤⑥]')
_CMD_RE = re.compile(r'`[^`]+`')
_TASKS_RE = re.compile(r'(?m)^[\s>*\-]*Tasks\s*[:：]\s*(.+)$')
# Dạng ngày tháng và dạng bắt đầu bằng số thứ tự 「số. 」 là tên tác vụ chứ không phải số lượng tác vụ, cần tách nhóm riêng với dạng thuần số (cùng họ ERR-235)
_TASKS_NAME_RE = re.compile(r'^\d{4}-\d{2}-\d{2}|^\d+[.、]\s*\S')


# ---------------------------------------------------------------- Phân tích cú pháp cơ bản (nguyên thủy qua LC)

def to_int(v):
    """Ép kiểu nguyên: thiếu/rỗng mặc định là 0 (thiếu trường là bình thường, không cảnh báo); khác rỗng nhưng phân tích thất bại → cảnh báo ra stderr.

    Âm thầm gán 0 sẽ khiến không phân biệt được "trường ghi lỗi" và "chưa đạt ngưỡng" (làm sai lệch tiêu chí loại Recurrence-Count).
    """
    s = '' if v is None else str(v).strip()
    if not s:
        return 0
    try:
        return int(s)
    except Exception:
        sys.stderr.write('[LEDGER-JUDGE] Không thể phân tích thành số nguyên, xử lý như 0: %r\n' % (v,))
        return 0


def to_date(v):
    for fmt in ("%Y-%m-%d", "%Y-%m-%dT%H:%M:%S%z", "%Y-%m-%d %H:%M:%S"):
        try:
            return _dt.strptime(str(v), fmt)
        except Exception:
            continue
    return None


def months_ago(iso, today=None):
    'Tính số tháng chênh lệch từ `YYYY-MM-DD`; trả về None nếu rỗng hoặc không hợp lệ (cấm âm thầm coi là 0).'
    m = re.match(r'(\d{4})-(\d{2})-(\d{2})', iso or '')
    if not m:
        return None
    today = today or _date.today()
    try:
        dd = _date(int(m.group(1)), int(m.group(2)), int(m.group(3)))
    except ValueError:
        return None
    return (today.year - dd.year) * 12 + (today.month - dd.month)


def _read(md_path):
    try:
        with open(md_path, encoding='utf-8', errors='ignore') as fh:
            return fh.read()
    except OSError:
        return ''


def parse_recurrence(md_path):
    """Phân tích các trường tái phát/tái sử dụng/mức độ của một mục → dict; trả về None nếu không đọc được.

    Hai khóa ngày đi qua LC.date_parse (cài đặt duy nhất cho sáu dạng); **ngày giữ chỗ trả về None**——
    giữ chỗ = "thiếu bản ghi gốc" luôn mang ngày ghi bù, nếu tham gia xét cửa sổ 30 ngày thì mục cũ sẽ bị nhận nhầm là
    "tái phát gần đây" và lọt vào ứng viên nâng cấp.
    hit_count/quality/utility ưu tiên đọc từ front-matter (LC.fm_block), cùng nguồn với bộ bảo vệ phía ghi.
    """
    text = _read(md_path)
    if not text:
        return None

    def _date_field(name_cn):
        d = LC.date_parse(text, name_cn)
        return None if (not d['date'] or d['placeholder']) else d['date']

    fm = LC.fm_block(text) or {}

    def _field(name):
        v = LC.value(text, name)
        if not v:
            v = (fm.get(name) or '').strip()
        return v.strip()

    def _num(name):
        # Trường số lấy **chữ số dẫn đầu**: giá trị nội dòng thường kèm chú thích trong ngoặc (`3（2026-09-04 同根因复发：…）`),
        # truyền nguyên giá trị vào to_int sẽ phân tích lỗi và về 0 ⇒ bỏ sót âm thầm ứng viên nâng cấp (đo thực tế parity, ERR-052/153).
        m = re.match(r'\d+', _field(name))
        return m.group(0) if m else ''

    return {
        'count': _num('Recurrence-Count'),
        'first': _date_field('首见'),
        'last': _date_field('末核'),
        'tasks': _num('Tasks'),
        'hit': _num('hit_count'),
        'quality': LC.strip_paren(_field('quality')),
        'utility': LC.strip_paren(_field('utility')),
    }


def tasks_of(md_path):
    """Số tác vụ liên quan (dùng chung cho hai sổ, cấm bên gọi tự viết bộ phân tích riêng — bản vá 3 mức ERR-235):
    dạng số lấy trực tiếp; dạng kèm ngoặc lấy chữ số dẫn đầu; dạng tên tác vụ (bắt đầu bằng ngày/số thứ tự) và dạng danh sách
    **đều đếm số mục theo dấu phân tách**; một mục không đọc được trả về 0."""
    m = _TASKS_RE.search(_read(md_path))
    if not m:
        return 0
    raw = m.group(1).strip()
    if raw.isdigit():
        return int(raw)
    m2 = re.match(r'^(\d+)\s*[（(]', raw)
    if m2:
        return int(m2.group(1))
    # Dạng tên tác vụ (bắt đầu bằng ngày/số thứ tự) và dạng danh sách đi cùng một luồng tách: bản cũ luôn trả về 1 cho dạng tên tác vụ,
    # số tác vụ liên quan bị đánh giá thấp ⇒ tasks>=MIN_TASKS không bao giờ thỏa (âm tính giả ở ứng viên nâng cấp, hồi quy bản vá ERR-235)
    return len([x for x in re.split(r'[,，、;；]', raw) if x.strip()])


def is_promote_denied(md_path):
    'Mục đã được đánh dấu xử lý 「不升/已升格」 (không nâng cấp/đã nâng cấp) hay chưa (khớp là không còn làm ứng viên; xóa đoạn là khôi phục).'
    return bool(DENIED_RE.search(_read(md_path)))


def retire_denied(text):
    'SUC này đã được đánh dấu xử lý 「不退役」 (không cho nghỉ hưu) hay chưa (cổng ra M9-SUC; xóa đoạn là khôi phục ứng viên).'
    return bool(_RETIRE_DENIED_RE.search(text)) and '不退役' in text


def xfeed_denied(text):
    'ERR này đã được đánh dấu xử lý 「不反哺」 (không phản hồi ngược) hay chưa (cổng ra M10; xóa đoạn là khôi phục ứng viên).'
    return bool(_XFEED_DENIED_RE.search(text)) and '不反哺' in text


# ---------------------------------------------------------------- Trạng thái kế hoạch (M1)

_RE_STATE_HEAD = re.compile(r'^##\s*状态\s*$', re.M)
_RE_STATE_INLINE = re.compile(r'状态[:：]\s*(' + '|'.join(PLAN_STATES) + ')')
_RE_STATE_PREFIX = re.compile(r'^(' + '|'.join(PLAN_STATES) + r')(?![^\s（(：:·,，。\-—])')


def plan_state(path):
    """Phân tích trạng thái plan: dòng đầu tiên khác rỗng trong mục `## 状态` (có thể có dạng tiền tố 「已完成（ngày）· tóm tắt」)
    → dự phòng sang `状态: X` nội dòng; không thể phân tích thì trả về chuỗi rỗng (cấm đoán)."""
    text = _read(path)
    m = _RE_STATE_HEAD.search(text)
    if m:
        for line in text[m.end():].splitlines():
            s = line.strip()
            if not s:
                continue
            if s in PLAN_STATES:
                return s
            m3 = _RE_STATE_PREFIX.match(s)
            if m3:
                return m3.group(1)
            break
    m2 = _RE_STATE_INLINE.search(text)
    return m2.group(1) if m2 else ''


# ---------------------------------------------------------------- Ứng viên nâng cấp (R1/R1-SUC)

def err_promote_candidates(err_index, err_dir, today=None):
    """Ứng viên nâng cấp sổ phản: RC≥3, Tasks≥2, kiểm tra cuối nằm trong cửa sổ 30 ngày và chưa đánh dấu 「不升」.

    Trả về [(mã số, mô tả)]; kiểm tra cuối lấy trường `末核` của mục, thiếu thì dự phòng cột date ở dòng chỉ mục.
    """
    out = []
    for r in LC.index_rows(err_index, 'ERR'):
        md_path = LC.ledger_md_path(err_dir, r['eid'])  # Tương thích cấu trúc phẳng/năm-tháng (cấm ghép cứng theo tiền tố)
        if not os.path.isfile(md_path):
            continue
        if is_promote_denied(md_path):
            continue
        rc = parse_recurrence(md_path)
        if not rc or not rc['count']:
            continue
        last = to_date(rc['last']) or to_date(r['date'])
        in_window = ((today or _dt.now()) - last).days <= WINDOW_DAYS if last else False
        if (to_int(rc['count']) >= RECURRENCE_THRESHOLD
                and tasks_of(md_path) >= MIN_TASKS and in_window):
            out.append((r['eid'], r['desc']))
    return out


def suc_promote_candidates(suc_index, suc_dir):
    """Ứng viên nâng cấp sổ chính (việc xét ngưỡng để bên gọi quyết định):
    trả về [(mã số, hit, tasks, đã đánh dấu 「不升」, mô tả)]."""
    out = []
    for r in LC.index_rows(suc_index, 'SUC'):
        md_path = LC.ledger_md_path(suc_dir, r['eid'])  # Tương thích cấu trúc phẳng/năm-tháng (cấm ghép cứng theo tiền tố)
        if not os.path.isfile(md_path):
            continue
        rc = parse_recurrence(md_path)
        if not rc or rc['hit'] == '':
            continue
        out.append((r['eid'], to_int(rc['hit']), tasks_of(md_path),
                    is_promote_denied(md_path), r['desc']))
    return out


def suc_promote_pass(candidates):
    'Các mục ứng viên sổ chính đạt ngưỡng và chưa xử lý (hit≥3, tasks≥2 và chưa đánh dấu 「不升」).'
    return [e for e, h, t, den, _d in candidates
            if h >= SUC_HIT_THRESHOLD and t >= MIN_TASKS and not den]


# ---------------------------------------------------------------- Đủ điều kiện lưu trữ/di chuyển (M9)

def archive_candidates(err_dir, today=None):
    """Danh sách ứng viên chuyển lưu trữ của sổ lỗi + danh sách ngày không xác định được.

    Tiêu chí (đồng nguồn với error-ledger §2.10): kiểm tra lần cuối ≥12 tháng, hoặc phát hiện lần đầu ≥12 tháng và RC=1.
    Ngày giữ chỗ/thiếu **không tham gia đánh giá** (giá trị giữ chỗ luôn là ngày nhập bù, khiến mục cũ nhất ngụy trang thành
    "vừa mới xác minh" để né bộ lọc lưu trữ vĩnh viễn) — nhưng phải trả về tường minh, cấm bỏ qua âm thầm.
    """
    cands, undated = [], []
    for base, _dirs, files in os.walk(err_dir):
        for name in sorted(files):
            if not (name.startswith('ERR-') and name.endswith('.md')):
                continue
            text = _read(os.path.join(base, name))
            d1 = LC.date_parse(text, '末核')
            d2 = LC.date_parse(text, '首见')
            a1 = None if d1['placeholder'] else months_ago(d1['date'], today)
            a2 = None if d2['placeholder'] else months_ago(d2['date'], today)
            if d1['placeholder'] or d2['placeholder'] or not (d1['date'] and d2['date']):
                undated.append(name[:-3])
            rc = to_int(LC.value(text, 'Recurrence-Count'))
            if ((a1 is not None and a1 >= ARCHIVE_MONTHS)
                    or (a2 is not None and a2 >= ARCHIVE_ZERO_MONTHS and rc == 1)):
                cands.append(name[:-3])
    return cands, undated


# ---------------------------------------------------------------- Ứng viên ngừng sử dụng của sổ thành công (M9-SUC)

def retire_candidates(suc_dir, today=None):
    """正册退役候选＋已处置计数＋全册最早 year_month（可达性判断）。

    判据四取一：year_month≥12 月 ｜ 零复用≥6 月 ｜ 低质命中（hit≥10 且 lowq≥5
    且 lowq×2≥hit）｜ utility∈{待复核,已失效}。⚠「零复用」「低质」都只作信号、
    **不等于失效**——是否退役须人工裁定（机械只做筛选）。
    """
    cands, denied_n, ym_min = [], 0, None
    for base, _dirs, files in os.walk(suc_dir):
        for name in sorted(files):
            if not (name.startswith('SUC-') and name.endswith('.md')):
                continue
            text = _read(os.path.join(base, name))
            fm = LC.fm_block(text) or {}
            ym = ''
            m = re.match(r'^(\d{4})/(\d{1,2})', (fm.get('year_month') or '').strip())
            if m:
                ym = '%s-%02d' % (m.group(1), int(m.group(2)))
            m_ago = months_ago(ym + '-01', today) if ym else None
            if ym and (ym_min is None or ym < ym_min):
                ym_min = ym
            hc = to_int(LC.value(text, 'hit_count'))
            lq = to_int(LC.value(text, 'low_quality_hit_count'))
            lowq = hc >= LOWQ_HIT_MIN and lq >= LOWQ_MIN and lq * 2 >= hc
            util = LC.strip_paren(LC.value(text, 'utility'))
            hit = ((m_ago is not None and m_ago >= RETIRE_AGE_MONTHS)
                   or (m_ago is not None and m_ago >= RETIRE_ZERO_REUSE_MONTHS and hc == 0)
                   or lowq or util in ('待复核', '已失效'))
            if not hit:
                continue
            if retire_denied(text):
                denied_n += 1
            else:
                cands.append(name[:-3])
    return cands, denied_n, ym_min


# ---------------------------------------------------------------- Ứng viên phản hồi ngược chéo sổ (M10)

def xfeed_candidates(err_dir, suc_dir, today=None):
    """Ứng viên phản hồi ngược chéo sổ (xấp xỉ máy móc cho "nghĩa vụ phản hồi ngược chéo sổ" của error-ledger).

    Phần máy móc có thể phán đoán: mục "Cách làm đúng" của ERR chứa đặc trưng **bước làm theo được** (≥3 số thứ tự ①②③,
    hoặc ≥2 số thứ tự + ≥2 lệnh trong dấu backtick — thà thiếu còn hơn nhầm, quá nhiều ứng viên = chỉ số vô hiệu), và mã ERR đó
    chưa xuất hiện trong bất kỳ mục SUC đơn lẻ nào (không có tham chiếu chéo).
    Phân cột theo phạm vi áp dụng quy tắc: mục mới (phát hiện lần đầu ≤30 ngày) là ứng viên cần xử lý; quá hạn mức/không xác định được ngày là
    danh sách tồn đọng để theo dõi (không truy xuất hàng loạt dữ liệu tồn đọng; đưa vào danh sách ứng viên sẽ khiến không thể xóa về 0 theo quy tắc — nhóm ERR-228).
    """
    suc_text = ''
    for base, _dirs, files in os.walk(suc_dir):
        for name in files:
            if name.startswith('SUC-') and name.endswith('.md'):
                suc_text += _read(os.path.join(base, name))
    cutoff = ((today or _date.today()) - _td(days=M10_NEW_DAYS)).isoformat()[:10]
    new, stock, linked, denied = [], [], 0, 0
    for base, _dirs, files in os.walk(err_dir):
        for name in sorted(files):
            if not (name.startswith('ERR-') and name.endswith('.md')):
                continue
            text = _read(os.path.join(base, name))
            how = LC.value(text, '正确做法')
            if not how:
                continue
            seq = len(_STEP_SEQ_RE.findall(how))
            cmd = len(_CMD_RE.findall(how))
            if not (seq >= 3 or (seq >= 2 and cmd >= 2)):
                continue
            eid = name[:-3]
            if eid in suc_text:
                linked += 1
            elif xfeed_denied(text):
                denied += 1
            else:
                d = LC.date_parse(text, '首见')
                if d['date'] and not d['placeholder'] and d['date'] >= cutoff:
                    new.append(eid)
                else:
                    stock.append(eid)
    return {'new': new, 'stock': stock, 'linked': linked, 'denied': denied}
