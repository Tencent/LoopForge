#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse: Bộ bảo vệ ghi vào sổ mẫu dương (success/) — đối xứng với `err_entry_guard.py`.

Kiểm tra (khớp bất kỳ điều kiện nào sẽ exit 2 để từ chối, lý do trả về qua stdout):
- Ghi `**/SUC-*.md`: phải có front-matter; khi **tạo mới**, `suc`/`year_month`/`type`/
  `keywords`/`summary` bắt buộc có và không rỗng; `type` ∈ 3 giá trị phân loại (nguồn chuẩn = bảng
  error-ledger.md §3.2, phân tích qua `ledger_common`); nội dung chính phải chứa `类型`/`场景`/`做法`/`验证证据`/
  `Recurrence-Count`/`Tasks`/`Revisit if` (`Revisit if` là khai báo hết hiệu lực duy nhất của sổ dương,
  thiếu sẽ không bao giờ được xét duyệt loại bỏ); `utility` nếu có phải thuộc mức enum hợp lệ; từ kích hoạt phải chứa
  từ khóa mã nguồn khớp máy móc được; mã số mục tạo mới không được trùng (hợp của chỉ mục ∪ đĩa).
- Ghi chỉ mục sổ (`success_index.md`): **từ chối** (chỉ mục là tệp sinh từ `scripts/success_index_gen.py`),
  nhắc chạy lại trình sinh.
- Đường dẫn không thuộc sổ dương: cho qua.

Kỷ luật tái sử dụng (cấm viết bản thứ hai, họ ERR-226): tầng giao thức (phân tích payload gồm tách BOM,
tổng hợp nội dung chỉnh sửa, ghi dấu vết fail-open, phân tích front-matter) nhập từ `err_entry_guard`; tiêu chuẩn qua
nguồn đơn `ledger_common` — phía ghi và phía quét dữ liệu tồn đọng (`success_fields_check.py`) phải cùng một chuẩn,
nếu không sẽ xảy ra phân mảnh cổng kiểm tra "bảo vệ cho qua → quét FAIL".

Cho qua khi lỗi: thiếu phụ thuộc/bất kỳ ngoại lệ nào → `exit 0` và ghi dấu vết (cấm fail-close âm thầm).
Cửa thoát: nội dung chứa dòng riêng `hook-allow` → cho qua.
"""
import os
import re
import sys

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402
from err_entry_guard import (_field, _log_failopen, _merged_content,  # noqa: E402
                             _payload, ALLOW_MARK)

try:  # Tương thích GBK trên console (lý do từ chối và cảnh báo dấu vết chứa ký tự Trung; cấm để lỗi ghi bị fail-open nuốt mất)
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
    sys.stderr.reconfigure(encoding='utf-8', errors='replace')
except Exception:
    pass

FM_KEYS = ("suc", "year_month", "type", "keywords", "summary")
# Trường bắt buộc trong nội dung: đối chiếu từng trường theo mẫu; `Revisit if` là khai báo hết hiệu lực duy nhất (cùng mức `utility` tạo thành
# hai lớp "tự khai + trạng thái hiện hành"), phải chặn ngay tại cổng ghi.
BODY_KEYS = ("类型", "场景", "做法", "验证证据", "Recurrence-Count", "Tasks",
             "Revisit if")
VALID_UTILITY = ("现行", "待复核", "已失效")


def main():
    payload = _payload()
    path = _field(payload, ("file_path", "filePath", "path", "file"))
    content = _field(payload, ("content", "new_str", "new_string", "text", "fileText",
                               "newText", "new_text"))
    if not path or not content:
        sys.exit(0)                          # Giao thức thông suốt: không có nội dung thì không có gì để kiểm tra

    kind = LC.ledger_target(path)
    if kind is None:
        sys.exit(0)
    if kind == 'suc_index':
        sys.stdout.write(
            "[SUC-ENTRY] 拒绝写入 %s：索引是 success_index_gen.py 的生成物，"
            "禁手工编辑；请改单条后重跑：\n  python scripts/success_index_gen.py "
            "--out <记忆根>/success/success_index.md" % os.path.basename(path))
        sys.exit(2)
    if kind != 'suc':
        sys.exit(0)                          # Mục tiêu sổ âm không thuộc phạm vi bộ bảo vệ này

    if any(ln.strip() == ALLOW_MARK for ln in content.splitlines()):
        sys.exit(0)

    errs = []
    is_new = not os.path.isfile(path)
    frag = content                            # Nguyên văn đoạn/toàn văn (tiêu chí "có chạm tới hay không" cho kiểm tra miền giá trị)
    _edit_intent = bool(_field(payload, ("old_str", "old_string", "oldText", "old_text"))
                        or _field(payload, ("new_str", "new_string", "newText", "new_text")))
    if is_new and _edit_intent:
        errs.append("目标文件不存在：%s（编辑语义但路径不存在 ⇒ 先核 success/<年>/<月>/ "
                    "与编号，禁凭印象拼路径）" % path)
    else:
        content = _merged_content(path, content, payload)
        fm = LC.fm_block(content)
        if fm is None:
            errs.append("缺 YAML front-matter（新建与编辑均须有）")
        else:
            def _touched(key):
                """Lần ghi này có chạm tới trường đó hay không: tạo mới luôn đúng; chỉnh sửa chỉ tính khóa có mặt trong đoạn sửa.

                Cùng chuẩn với `err_entry_guard._touched` — khi mục tồn đọng được nhập theo chuẩn cũ (như mức utility
                không hợp lệ), việc ép kiểm tra miền giá trị cả khi chỉnh sửa sẽ khóa chết mục đó vĩnh viễn (sửa nội dung cũng không được).
                """
                return is_new or bool(re.search(
                    r'(?m)^\s*(?:[>\-*]\s*)?' + re.escape(key) + r'\s*[:：]', frag))

            if is_new:
                for k in FM_KEYS:
                    if not fm.get(k):
                        errs.append("front-matter 缺字段: %s" % k)
                if not LC.code_tokens(fm.get('keywords', '')):
                    errs.append("keywords 无可机械命中的代码字面词：%s"
                                "（须含函数名/文件路径/后缀等真实会出现的字面词）"
                                % (fm.get('keywords', '')[:60],))
            t = fm.get("type", "")
            if t:
                valid = LC.load_success_types()
                if not valid:
                    sys.stderr.write("[SUC-ENTRY] 类型值域解析为空（域值表缺失或结构变化），"
                                     "② 本次不判不合规\n")
                elif t not in valid:
                    errs.append("type 取值非法: %s（须为类型判定三值之一；真源＝"
                                "error-ledger.md §3.2 表，禁自造值）" % t)
            if is_new:
                miss = [k for k in BODY_KEYS if not LC.present(content, k)]
                if miss:
                    errs.append("正文缺字段: %s（`Revisit if` 是正册唯一失效声明，必填）"
                                % "/".join(miss))
            u = (fm.get("utility") or "").strip()
            if not u:
                m = re.search(r'(?:^|\n)\s*(?:[>\-*]\s*)?utility\s*[:：]\s*([^\n]+)', content)
                u = m.group(1).strip() if m else ""
            if u and (is_new or _touched("utility")) and LC.strip_paren(u) not in VALID_UTILITY:
                errs.append("utility 取值非法: %s（须为 %s 之一）"
                            % (LC.strip_paren(u), "/".join(VALID_UTILITY)))
            eid = fm.get("suc", "")
            m = re.match(r'^SUC-(\d+)$', eid)
            if m:
                n = int(m.group(1))
                mb = re.match(r'^SUC-(\d+)\.md$', os.path.basename(path))
                same = bool(mb and int(mb.group(1)) == n)
                # Cùng chuẩn với err_entry_guard: miễn trừ mã số của chính mục khi tự chỉnh sửa (chỉ so sánh giá trị số, không ghép chuỗi)
                if n in LC.ids_used('suc') and not same:
                    errs.append("编号已占用: %s（用 scripts/err_next_id.py --book suc 取号）"
                                % eid)

    if errs:
        sys.stdout.write('[SUC-ENTRY] Từ chối ghi %s:\n  - %s'
                         % (os.path.basename(path), "\n  - ".join(errs)))
        sys.exit(2)
    sys.exit(0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as exc:  # fail-open nhưng phải ghi dấu vết (im lặng còn khó phát hiện hơn sập chương trình)
        try:
            _log_failopen(exc)
        except Exception:
            sys.stderr.write("[SUC-ENTRY] fail-open: %r\n" % (exc,))
        sys.exit(0)
