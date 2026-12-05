#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem đầy đủ điều khoản tại LICENSE.txt ở thư mục gốc của gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse: Bộ bảo vệ ghi sổ mẫu lỗi (errors/) (xử lý tận gốc L1 — đẩy ràng buộc lên phía ghi).

Kiểm tra hợp lệ (trúng bất kỳ điều kiện nào sẽ exit 2 từ chối, lý do trả về qua stdout):
- Ghi `**/ERR-*.md`: phải có front-matter; `err/keywords/summary/type/category`
  bắt buộc có và không rỗng (**tạo mới** bắt buộc thêm `year_month`); `type` ∈ {事实型, 决策失败型};
  nội dung loại quyết định sai (决策失败型) phải có đủ 3 mục `错判点/正确判据/盲区`; `category` phải nằm trong miền giá trị
  (nhóm dự phòng 「其他」 phải kèm chú thích trong ngoặc không rỗng); `quality`/`utility` nếu có phải đúng mức enum;
  ngày thấy đầu/xác minh cuối ở mục tạo mới phải viết dạng nội dòng và không phải placeholder; từ kích hoạt phải chứa từ khóa mã nguồn khớp máy móc được;
  số hiệu mục tạo mới không được trùng với số đã dùng (hợp của chỉ mục ∪ đĩa).
- Ghi chỉ mục sổ (`error_index.md`/`errors_index.md`): **từ chối** (chỉ mục là
  tệp sinh bởi `scripts/err_index_gen.py`), nhắc chạy lại trình sinh.
- **Kiểm tra miền giá trị (type/category/quality/utility) và 3 mục loại quyết định sai: tạo mới kiểm tra toàn bộ, chỉnh sửa chỉ kiểm tra các khóa
  được ghi trong đoạn lần này** — nếu không, các mục tồn đọng nhập theo chuẩn cũ (như `category: 其他` không có ngoặc chú thích) dù chỉ sửa nội dung chính
  cũng bị từ chối, nhất quán với nguyên tắc tận gốc «chỉ bắt buộc đủ trường khi tạo mới».

Phân định đường dẫn qua `ledger_common.ledger_target` (quy ước riêng của skill, cấm hardcode bất kỳ thư mục dự án nào).
Tiêu chí (miền giá trị/ngày tháng/từ kích hoạt/số hiệu) đều lấy từ nguồn duy nhất `ledger_common`, cấm viết regex riêng trong tệp này
(nhóm ERR-226/099: cùng một tiêu chí có hai bản cài đặt chắc chắn sẽ lệch nhau).

Cho qua khi lỗi (fail-open): payload không hợp lệ/thiếu trường/bất kỳ ngoại lệ nào → `exit 0` và ghi vết (cấm fail-close im lặng).
Cửa thoát: nội dung có dòng riêng chỉ chứa `hook-allow` → cho qua.
"""
import io
import os
import re
import sys

_HOOK_NAME = "err_entry_guard"
ALLOW_MARK = "hook-allow"
_BOM = '﻿'

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

try:  # Tương thích GBK trên console (lý do từ chối và cảnh báo lưu vết chứa chữ Hán; không để lỗi ghi làm sập rồi bị fail-open nuốt mất)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
    sys.stderr.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass

FM_KEYS = ("err", "keywords", "summary", "type", "category")
# `year_month` cũng bắt buộc khi tạo mới: trình sinh chỉ mục đọc từng mục theo khóa này để phân nhóm năm/tháng, thiếu sẽ FAIL ngay khi sinh
# ⇒ Nếu tập bắt buộc của bộ bảo vệ không có khóa này sẽ gây lệch chuẩn kiểm soát «bộ bảo vệ cho qua → sinh chỉ mục thất bại» (nhóm ERR-226).
FM_KEYS_NEW = FM_KEYS + ("year_month",)
VALID_TYPES = ("事实型", "决策失败型")
THREE_FIELDS = ("错判点", "正确判据", "盲区")
# Hai thang chất lượng và hiệu dụng: dùng mức enum, cấm điểm chủ quan 0-100; chỉ kiểm tra khi tồn tại (mục cũ không ghi lại sẽ không bị ảnh hưởng).
VALID_QUALITY = ("可用", "待补", "不可用")
VALID_UTILITY = ("现行", "待复核", "已失效")

PATH_KEYS = ("file_path", "filePath", "path", "file")
CONTENT_KEYS = ("content", "new_str", "new_string", "text", "fileText",
                "newText", "new_text")


def _log_failopen(exc):
    'Ghi vết fail-open (cấm im lặng — không phân biệt được «chưa kiểm tra» với «kiểm tra đạt» chính là xanh giả).'
    sys.stderr.write('[ERR-ENTRY] Lần ghi này chưa được kiểm tra (fail-open): %r\n' % (exc,))


def _payload():
    payload, _err = LC.read_stdin_payload()  # Lỗi payload đã được LC ghi vết thống nhất, cấm ghi trùng lặp
    return payload if isinstance(payload, dict) else {}


def _field(payload, keys):
    ti = LC.tool_input_of(payload)
    for k in keys:
        v = ti.get(k)
        if isinstance(v, str) and v:
            return v
    return ""


def _realign(s, nl):
    """Chuẩn hóa ký tự xuống dòng của đoạn nội dung cho khớp với tệp đích (`
` ↔ `
`)."""
    return s.replace('\r\n', '\n').replace('\n', nl)


def _merged_content(path, content, payload):
    """Tổng hợp «nội dung đầy đủ sau khi ghi» — **cấm coi đoạn sửa là toàn văn bản** (xử lý tận gốc ERR-212).

    Kiểm tra trực tiếp đoạn new_str sẽ phán nhầm «sửa một dòng thân bài» thành «thiếu front-matter» rồi từ chối. Thứ tự ưu tiên:
    1) Định vị được `old_str/new_str` trong tệp ⇒ đánh giá theo kết quả sau khi gộp (phát hiện được lỗi phá hỏng kiểu «chỉnh sửa làm
       xóa mất front-matter»);
    2) Thử tương tự với biến thể tên khóa (`old_string/new_string`), và chuẩn hóa ký tự xuống dòng cho tệp CRLF rồi thử lại;
    3) Không lấy được cả hai ⇒ coi là «chỉnh sửa tăng dần phần thân», dùng **nội dung hiện tại của tệp** để đánh giá (sự tồn tại của front-matter
      là thuộc tính của bản thân tệp, đoạn sửa chỉ chứa dòng bị thay thế); nếu dòng đầu của đoạn là `---` (ghi đè toàn bộ) ⇒ lấy theo đoạn sửa.
    Giới hạn đã biết (nêu rõ): nhánh 3 không kiểm tra giá trị mới của khóa fm bên trong đoạn sửa, chỉ đảm bảo cấu trúc tổng thể của tệp và các quy tắc khác trong đoạn.
    """
    old_s = _field(payload, ("old_str", "old_string", "oldText", "old_text"))
    new_s = _field(payload, ("new_str", "new_string", "newText", "new_text"))
    if not os.path.isfile(path):
        return content                      # Tạo mới: đoạn sửa chính là toàn văn bản
    try:
        cur = io.open(path, encoding="utf-8", errors="ignore").read()
    except Exception:
        return content
    if old_s and new_s:
        nl = '\r\n' if '\r\n' in cur else '\n'
        for o, n in ((old_s, new_s), (_realign(old_s, nl), _realign(new_s, nl))):
            if o and o in cur:
                return cur.replace(o, n, 1)
    if content.lstrip(_BOM).lstrip().startswith('---'):
        return content                      # Ghi đè toàn bộ: thiếu fm sẽ báo lỗi đúng thực tế
    sys.stderr.write(
        '[ERR-ENTRY] 编辑 %s：未取到可定位的 old_str（键名/内容失配），按「正文增量编辑」'
        '处理——front-matter 存在性以**文件当前内容**判定（片段内 fm 键新值本次不校验）\n'
        % os.path.basename(path))
    return cur


def main():
    payload = _payload()
    path = _field(payload, PATH_KEYS)
    content = _field(payload, CONTENT_KEYS)
    if not path or not content:
        sys.exit(0)
    frag = content                            # Nguyên văn đoạn sửa/toàn tệp (tiêu chí «có chạm tới hay không» khi kiểm tra miền giá trị)
    content = _merged_content(path, content, payload)

    kind = LC.ledger_target(path)
    if kind is None:
        sys.exit(0)                          # Không phải đích ghi sổ lỗi: bộ bảo vệ này không can thiệp

    if any(ln.strip() == ALLOW_MARK for ln in content.splitlines()):
        sys.exit(0)

    if kind == 'err_index':
        sys.stdout.write(
            "[ERR-ENTRY] 索引为生成物，禁手工编辑：改单条后重跑 "
            "`python scripts/err_index_gen.py --out <err_index_path() 解析出的索引>`")
        sys.exit(2)

    errs = []
    # Tạo mới = tệp đích chưa tồn tại; chỉnh sửa = tệp đã tồn tại. Các mục tồn đọng có thể vốn đã thiếu trường,
    # nếu bắt buộc đủ mọi trường cả khi chỉnh sửa ⇒ các mục này sẽ bị khóa cứng vĩnh viễn, sửa chính nó cũng không được.
    is_new = not os.path.isfile(path)
    # Ngữ nghĩa chỉnh sửa + đường dẫn đích không tồn tại ⇒ nguyên nhân gốc là **sai đường dẫn**, không phải thiếu fm (thông báo lỗi phải chỉ đúng nguyên nhân).
    _edit_intent = bool(_field(payload, ("old_str", "old_string", "oldText", "old_text"))
                        or _field(payload, ("new_str", "new_string", "newText", "new_text")))
    fm = None
    if is_new and _edit_intent:
        errs.append("目标文件不存在：%s（编辑语义但路径不存在 ⇒ 核年/月目录与编号，"
                    "禁凭印象拼路径；若确为新建请改用写入类工具）" % path)
    else:
        fm = LC.fm_block(content)
        if fm is None:
            errs.append("缺 YAML front-matter（新建与编辑均须有）")
    if fm is not None:
        def _touched(key):
            """Lần ghi này có chạm tới trường này hay không: khi tạo mới luôn đúng; khi chỉnh sửa chỉ tính các khóa xuất hiện trong đoạn sửa.

            Các mục tồn đọng có thể được nhập theo chuẩn cũ (như `category: 其他` không có ngoặc chú thích), nếu ép kiểm tra
            miền giá trị cả khi chỉnh sửa sẽ làm chúng bị **khóa cứng vĩnh viễn** — nhất quán với nguyên tắc tận gốc «chỉ bắt buộc đủ trường khi tạo mới».
            """
            return is_new or bool(re.search(
                r'(?m)^\s*(?:[>\-*]\s*)?' + re.escape(key) + r'\s*[:：]', frag))

        if is_new:
            for k in FM_KEYS_NEW:
                if not fm.get(k):
                    errs.append("front-matter 缺字段: %s" % k)
            # year_month phải theo định dạng YYYY/MM: giá trị sai định dạng làm dòng chỉ mục và số hiệu biến mất khỏi phía tiêu thụ ⇒ trùng số hiệu (cùng chuẩn với err_index_gen)
            _ym = str(fm.get('year_month', '')).strip()
            if _ym and not re.match(r'^\d{4}/\d{2}$', _ym):
                errs.append("year_month 非法: %r（须 YYYY/MM，如 2026/10）" % _ym)
            if not LC.code_tokens(fm.get('keywords', '')):
                errs.append("keywords 无可机械命中的代码字面词：%s"
                            "（须含函数名/文件路径/后缀等真实会出现的字面词）"
                            % (fm.get('keywords', '')[:60],))
        t = fm.get("type", "")
        if t and _touched("type") and t not in VALID_TYPES:
            errs.append("type 取值非法: %s（须为 事实型 或 决策失败型）" % t)
        cat_raw = fm.get("category", "")
        if cat_raw and _touched("category"):
            cats = LC.load_categories()
            if not cats:
                sys.stderr.write('[ERR-ENTRY] Miền giá trị của category không khả dụng (thiếu bảng giá trị miền), lần này chưa kiểm tra (tiêu chí mất hiệu lực)\n')
            else:
                base = LC.strip_paren(cat_raw)
                if base not in cats:
                    errs.append("category 取值非法: %s（须为根因分类表内值；限定语请放括注内）"
                                % base)
                elif base == LC.FALLBACK_CAT and not re.match(
                        r'^\s*' + re.escape(LC.FALLBACK_CAT)
                        + r'\s*[（(]\s*[^\s（()）]', cat_raw):
                    errs.append(
                        "category 选兜底类「%s」时须在括注内写明真实根因，如「%s（流程缺失："
                        "评审环节无独立证据源）」" % (LC.FALLBACK_CAT, LC.FALLBACK_CAT))
        for _key, _vals in (("quality", VALID_QUALITY), ("utility", VALID_UTILITY)):
            _v = (fm.get(_key) or "").strip()
            if not _v:
                _m = re.search(r'(?:^|\n)\s*(?:[>\-*]\s*)?' + _key + r'\s*[:：]\s*([^\n]+)', content)
                _v = _m.group(1).strip() if _m else ""
            if _v and _touched(_key) and LC.strip_paren(_v) not in _vals:
                errs.append("%s 取值非法: %s（须为 %s 之一；来源/限定语请放括注内）"
                            % (_key, LC.strip_paren(_v), "/".join(_vals)))
        if is_new:
            for _nm, _en in (("首见", "First-Seen"), ("末核", "Last-Seen")):
                _d = LC.date_parse(content, _nm)
                _tag = "%s(%s)" % (_nm, _en)
                if not _d["date"]:
                    errs.append(
                        "缺或非法 %s: 新建条目正文须写 `- %s: YYYY-MM-DD`" % (_tag, _tag))
                elif _d["placeholder"]:
                    errs.append(
                        "%s 用了占位值 %s: 新建条目的日期必然可考，禁占位"
                        "（占位仅限存量补录，须写「（占位：原始记录缺失）」）"
                        % (_tag, _d["date"]))
                elif _d["form"] != "inline":
                    errs.append(
                        "%s 形态不规范（实测形态=%s）: 须写行内式 `- %s: YYYY-MM-DD`"
                        % (_tag, _d["form"] or "?", _tag))
        if t == "决策失败型" and (is_new or "决策失败型" in frag):
            miss = [x for x in THREE_FIELDS if x not in content]
            if miss:
                errs.append("决策失败型缺三栏: %s" % "/".join(miss))
        eid = fm.get("err", "")
        m = re.match(r'^ERR-(\d+)$', eid)
        if m:
            used = LC.ids_used('err')
            n = int(m.group(1))
            mb = re.match(r'^ERR-(\d+)\.md$', os.path.basename(path))
            same = bool(mb and int(mb.group(1)) == n)
            # Số chữ số đệm 0 trong tên tệp khác với số hiệu (như ERR-047.md vs 47), chỉ được so sánh giá trị số, không được ghép chuỗi
            if n in used and not same:
                errs.append("编号已占用: %s（用 scripts/err_next_id.py 取号）" % eid)

    if errs:
        sys.stdout.write('[ERR-ENTRY] Từ chối ghi %s:\n  - %s'
                         % (os.path.basename(path), "\n  - ".join(errs)))
        sys.exit(2)
    sys.exit(0)


if __name__ == "__main__":
    try:
        sys.exit(main())  # SystemExit kế thừa BaseException, sẽ không bị khối except bên dưới nuốt mất
    except Exception as exc:
        _log_failopen(exc)
        sys.exit(0)
