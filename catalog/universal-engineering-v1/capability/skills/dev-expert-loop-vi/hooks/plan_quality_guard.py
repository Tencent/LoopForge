#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không có bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PreToolUse hook (GLOBAL): Khẳng định các mục cốt lõi của "ngoại hóa chuỗi suy luận" đều đầy đủ **và đạt chuẩn nội dung** khi ghi vào Plan/*_plan.md.

Bối cảnh: `plan_guard.py` chỉ đảm bảo "có plan đang thực hiện trước khi sửa thư mục lõi", không kiểm tra bản thân plan
có mang chuỗi suy luận hay không — nếu thiếu mục tiêu / bước / xác minh, plan chỉ là vỏ rỗng, cổng kế hoạch mất tác dụng.
Hook này bổ sung khâu đó: khi ghi `Plan/*_plan.md` sẽ kiểm tra các mục cốt lõi và **mật độ nội dung**, không đạt sẽ chặn và
trả về phần thiếu cho Agent (stdout của PostToolUse không truyền về Agent, chỉ có PreToolUse exit 2 mới gửi được lý do).

Phân cấp kiểm tra (cố ý phân cấp để tránh chặn nhầm khi viết từng bước và plan tinh gọn):
- **Cấp chặn · Hình thức** (thiếu bất kỳ mục nào là exit 2): `## 目标` / `## 步骤` / `## 验证方式`
  —— Ba mục lần lượt ứng với "làm gì / làm thế nào / kiểm chứng ra sao", là **tập tối thiểu** để ngoại hóa chuỗi suy luận.
- **Cấp chặn · Nội dung** (có mục nhưng quá sơ sài cũng exit 2): `## 目标` có < 2 dòng nội dung; `## 步骤` không có mục đánh dấu
  (`- [ ]` / `- [x]`); `## 验证方式` không có bằng chứng mức lệnh (khối mã hoặc dòng chứa từ khóa lệnh).
  Mục đích: bịt lỗ hổng "chỉ gõ ba tiêu đề là qua cửa" (chi phí lách cổng mức tiêu đề ≈ 0).
  **Chỉ xét "có cụ thể hóa hay không", không xét "suy luận đúng sai"** —— phần sau không thể kiểm tra máy móc, phải dựa vào đối chiếu thủ công SELF-AUDIT.
- **Cấp chặn · Xác nhận hoàn tất** (chỉ hiệu lực khi `## 状态` chứa "已完成"): `## 步骤` không được còn mục chưa đánh dấu;
  `## 验证方式` phải có dấu vết thực nghiệm (✅ / 实测 / exit / PASS). Mục đích: gắn nguyên tắc "chưa ngoại hóa coi như chưa làm" vào
  **thời điểm kết thúc** —— tức bước đối chiếu hoàn tất của Layer 3 "ngoại hóa suy luận" (trước đây chỉ kiểm tra hình thức lúc ghi).
  Phạm vi **cố ý giới hạn** trong `## 步骤`: mục "phần còn lại [không khớp]" trong bảng đối chiếu cổng là mục chưa đánh dấu hợp lệ, xét toàn văn sẽ chặn nhầm.
- **Cấp nhắc nhở** (chỉ liệt kê kèm lý do khi đã bị chặn): `## 状态` / `## 文件清单` /
  `## 风险点` / `## 决策记录`.

Phạm vi áp dụng: chỉ `Plan/*_plan.md`. `_audit_logic.md`, `*_spec.md` và mọi tệp khác đều cho qua.
**Ghi từng phần (`Edit`/`replace_in_file`) được xét theo "toàn văn sau khi hợp nhất"** (nếu định vị được `old_string` thì thay thế,
ngược lại lấy nội dung hiện tại trên đĩa) —— lấy thẳng đoạn cắt làm toàn văn sẽ nhận nhầm việc đánh dấu bước hay sửa một dòng là "thiếu mục cốt lõi";
và ghi từng phần chỉ chặn khi "sửa hỏng một plan đang đạt chuẩn", plan tồn đọng vốn chưa đạt chuẩn sẽ không bị khóa cứng chỉ vì một lần sửa.

Van thoát và cho qua khi lỗi (đồng bộ nguyên tắc "tuyệt đối không chặn nhầm" của gói này):
1. Đích không phải `Plan/*_plan.md` → cho qua; 2. Nội dung có **một dòng riêng biệt** là hook-allow → cho qua;
3. Mọi ngoại lệ (stdin không phải JSON / không lấy được nội dung, v.v.) → cho qua.

> Van thoát chọn "đứng riêng một dòng" thay vì chuỗi con toàn văn: nội dung plan thường **thảo luận chính dấu hiệu này** (ví dụ trong bảng test case
> ghi "van thoát hook-allow"), kiểm tra theo chuỗi con sẽ làm các plan đó miễn nhiễm cổng kiểm soát —— chính Plan/31/32 của hook này
> từng vướng điểm mù này. Các hook chặn khác hướng tới mã/lệnh nên giữ ngữ nghĩa chuỗi con
> (vì `# hook-allow` trong chuỗi lệnh là chú thích cuối dòng, đòi đầu dòng sẽ mất tác dụng), nên ở đây cố ý không thống nhất.

Mã thoát: thiếu mục hoặc nội dung quá mỏng → 2 (từ chối và trả lý do về Agent); ngược lại → 0.
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

ALLOW_MARK = "hook-allow"
# Van thoát phải đứng riêng một dòng (xem docstring); các hook về mã/lệnh vẫn dùng ngữ nghĩa chuỗi con
ALLOW_LINE = re.compile(r"^\s*hook-allow\b")

# Cấp chặn · Hình thức: tập tối thiểu để ngoại hóa chuỗi suy luận (làm gì / làm thế nào / kiểm chứng ra sao)
REQUIRED = ("## 目标", "## 步骤", "## 验证方式")
# Mức cảnh báo gợi ý: chỉ liệt kê kèm khi đã bị chặn, không tự kích hoạt chặn riêng lẻ
ADVISORY = ("## 状态", "## 文件清单", "## 风险点", "## 决策记录")
# Mức chặn · Nội dung: tiêu chí cụ thể hóa (chỉ xét tính cụ thể, không xét đúng sai)
GOAL_MIN_LINES = 2
CHECKBOX = re.compile(r"^\s*[-*]\s*\[[ xX]\]")
# Mục chưa đánh dấu: chỉ dùng cho tiêu chí "thực thi trạng thái hoàn thành" và chỉ kiểm tra khối `## 步骤`
CHECKBOX_OPEN = re.compile(r"^\s*[-*]\s*\[ \]")
# Mục tiêu kiểm chứng của tiêu chí thực thi trạng thái hoàn thành
DONE_MARK = "已完成"
EVIDENCE_MARKS = ("✅", "实测", "exit", "PASS")
CMD_WORDS = ("python", "pytest", "npm ", "pnpm", "yarn", "php ", "composer",
             "java ", "mvn", "gradle", "curl", "grep", "node ", "dotnet")


def _fix_stdout_encoding():
    'Console Windows mặc định dùng GBK; gọi print trực tiếp ký tự không phải ASCII (như ✅) sẽ ném ra UnicodeEncodeError.'
    try:
        import io
        enc = (sys.stdout.encoding or "").lower().replace("-", "")
        if enc != "utf8":
            sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
    except Exception:
        pass


def _sections(text: str) -> "list[tuple[str, list[str]]]":
    'Tách theo `## `, trả về [(tiêu đề, danh sách dòng nội dung)]; `###` và nội dung của nó được gộp vào mục cha.'
    secs: "list[tuple[str, list[str]]]" = []
    title = None
    body: "list[str]" = []
    for line in text.splitlines():
        if line.startswith("## ") and not line.startswith("### "):
            if title is not None:
                secs.append((title, body))
            title, body = line.strip(), []
        elif title is not None:
            body.append(line)
    if title is not None:
        secs.append((title, body))
    return secs


def _density_problems(sections: "list[tuple[str, list[str]]]") -> "list[str]":
    'Trả về mô tả các mục thiếu do "nội dung quá mỏng" (danh sách rỗng = đạt chuẩn). Nhận diện mục theo tiền tố, chỉ kiểm tra các mục đã tồn tại.'
    problems: "list[str]" = []
    for key in REQUIRED:
        lines = [l for title, body in sections if title.startswith(key) for l in body]
        if not lines:
            continue
        if key == "## 目标":
            n = len([l for l in lines if l.strip()])
            if n < GOAL_MIN_LINES:
                problems.append("`## 目标` 内容过薄（实 %d 行，需 ≥ %d 行）" % (n, GOAL_MIN_LINES))
        elif key == "## 步骤":
            if not any(CHECKBOX.match(l) for l in lines):
                problems.append("`## 步骤` 无可勾选条目（需 `- [ ]` / `- [x]`，便于执行与跟踪）")
        elif key == "## 验证方式":
            has_fence = any(l.strip().startswith("```") for l in lines)
            has_cmd = any(w in l.lower() for l in lines for w in CMD_WORDS)
            if not (has_fence or has_cmd):
                problems.append("`## 验证方式` 无命令级证据（需代码围栏或含命令词的行）")
    return problems


def _status_lines(sections: "list[tuple[str, list[str]]]") -> "list[str]":
    """Thu thập dòng tiêu đề và các dòng nội dung của mục `## 状态`.

    Lấy cả dòng tiêu đề: giá trị trạng thái có cách viết cùng dòng "## 状态: 已完成"; chỉ lấy dòng nội dung sẽ khiến cách viết này
    vượt qua cổng kiểm soát trạng thái hoàn thành do phần nội dung trống.
    """
    out: "list[str]" = []
    for title, body in sections:
        if title.startswith("## 状态"):
            out.append(title)
            out.extend(body)
    return out


def _done_problems(sections: "list[tuple[str, list[str]]]") -> "list[str]":
    """Tiêu chí thực thi trạng thái hoàn thành: chỉ có hiệu lực khi `## 状态` khai báo đã hoàn thành.

    Phạm vi được **giới hạn có chủ đích**: các mục chưa đánh dấu chỉ kiểm tra khối `## 步骤` — mục
    "các mục còn lại [không khớp]" trong bảng kiểm cổng là mục chưa đánh dấu hợp lệ; kiểm tra toàn văn bản sẽ chặn nhầm kế hoạch thật.
    """
    status = _status_lines(sections)
    if not any(DONE_MARK in l for l in status):
        return []
    problems: "list[str]" = []
    steps = [l for t, b in sections if t.startswith("## 步骤") for l in b]
    opened = [l for l in steps if CHECKBOX_OPEN.match(l)]
    if opened:
        problems.append("`## 状态` 已声明完成，但 `## 步骤` 仍有 %d 项未勾选"
                        "（勾选完成项，或把延后项移入「已知限制」）" % len(opened))
    verify = [l for t, b in sections if t.startswith("## 验证方式") for l in b]
    if not any(m in l for l in verify for m in EVIDENCE_MARKS):
        problems.append("`## 状态` 已声明完成，但 `## 验证方式` 无实测痕迹"
                        "（需 ✅ / 实测 / exit / PASS 等结果标记——未外化即视为未做）")
    return problems


def _has_allow_mark(text: str) -> bool:
    'Kiểm tra van thoát hiểm: chỉ nhận hook-allow nằm trên "một dòng riêng biệt", tránh việc nhắc tới trong nội dung lại được miễn cổng kiểm soát.'
    return any(ALLOW_LINE.match(l) for l in text.splitlines())


def _read_text(path: str) -> str:
    'Đọc toàn bộ nội dung tệp đích; nếu không đọc được thì trả về chuỗi rỗng (bên gọi xử lý như "chưa có nội dung sẵn").'
    try:
        with open(path, encoding="utf-8", errors="ignore") as f:
            return f.read()
    except OSError:
        return ""


def _keyed(tool_input: dict, keys) -> str:
    'Lấy theo thứ tự giá trị chuỗi không rỗng đầu tiên (chịu lỗi tên trường khác nhau giữa các host).'
    for key in keys:
        v = tool_input.get(key)
        if isinstance(v, str) and v:
            return v
    return ""


def _merged(tool_input: dict, path: str):
    """Trả về `(toàn văn bản cần xét, toàn văn bản trước sửa|None, đoạn mã|'')`.

    Ghi từng phần (`Edit`/`replace_in_file`) chỉ mang `new_string`/`new_str`; **coi trực tiếp như toàn văn bản sẽ
    xét nhầm "sửa một dòng nội dung / đánh dấu một bước" thành "thiếu mục cốt lõi" rồi từ chối** — trong khi hook này lại yêu cầu khi kết thúc phải
    đánh dấu xong các bước, tức là tự mâu thuẫn. Do đó đồng cấu trúc với `err_entry_guard._merged_content`:
    1) Có mặt `content` ⇒ ngữ nghĩa toàn tệp, dùng trực tiếp (đặt trường đoạn mã về rỗng);
    2) Đích tồn tại và định vị được `old_string` ⇒ dùng kết quả "sau khi thay thế nội dung tệp";
    3) Đích tồn tại nhưng không định vị được đoạn mã ⇒ lấy theo nội dung hiện tại trên đĩa (mục cốt lõi là thuộc tính tự thân của tệp);
    4) Đích không tồn tại ⇒ đoạn mã chính là toàn văn bản (xét theo ngữ nghĩa toàn tệp).
    """
    content = _keyed(tool_input, ("content", "text"))
    if content:
        return content, None, ""
    frag = _keyed(tool_input, ("new_string", "new_str", "newText", "new_text"))
    if not os.path.isfile(path):
        # Đích không tồn tại: chỉ có `content` (toàn tệp) mới xét được; đoạn mã thuần túy không thể khôi phục toàn văn bản,
        # cho qua để công cụ ghi tự báo "tệp không tồn tại", tránh dùng "thiếu mục cốt lõi" gây hiểu nhầm nguyên nhân thật.
        return "", None, ""
    cur = _read_text(path)
    old = _keyed(tool_input, ("old_string", "old_str", "oldText", "old_text"))
    if old and frag:
        nl = "\r\n" if "\r\n" in cur else "\n"
        for o, n in ((old, frag),
                     (old.replace("\r\n", "\n").replace("\n", nl),
                      frag.replace("\r\n", "\n").replace("\n", nl))):
            if o and o in cur:
                return cur.replace(o, n, 1), cur, frag
    return cur, cur, frag


def _violations(text: str, done_check: bool):
    """Trả về `(mục thiếu, hạng mục nội dung chưa đạt)`; cả hai danh sách đều rỗng = đạt chuẩn.

    Việc xét thiếu mục bắt buộc phải qua bộ phân tích tiêu đề của `_sections()`: cách cài đặt cũ kiểm tra chuỗi con trần toàn văn bản `s not in text`,
    chỉ cần viết một câu "cần có ## 目标 / ## 步骤 / ## 验证方式" trong nội dung là kế hoạch rỗng vẫn lọt cổng
    (lại thêm `_density_problems` chỉ kiểm tra mục đã tồn tại) — hai yếu tố cộng hưởng làm vô hiệu hóa cả cổng kiểm soát.
    """
    sections = _sections(text)
    titles = [t for t, _body in sections]
    missing = [s for s in REQUIRED if not any(t.startswith(s) for t in titles)]
    thin = _density_problems(sections)
    if done_check:
        thin = thin + _done_problems(sections)
    return missing, thin


def main():
    _fix_stdout_encoding()
    data, _err = LC.read_stdin_payload()
    if not isinstance(data, dict):
        return 0

    tool_input = LC.tool_input_of(data)

    path = ""
    for key in ("filePath", "file_path", "path"):
        if tool_input.get(key):
            path = str(tool_input[key])
            break
    if not path:
        return 0

    parts = os.path.abspath(path).replace("\\", "/").split("/")
    # Tên thư mục không phân biệt hoa thường (đồng bộ với kiểm tra isdir của plan_guard và bộ đôi ("Plan","plan") của handoff
    # chấp nhận cả hai dạng; trên Windows khi tên thư mục là plan/ thì hành vi ở ba nơi từng không nhất quán)
    if "plan" not in [p.lower() for p in parts] or not parts[-1].endswith("_plan.md"):
        return 0

    content, before, frag = _merged(tool_input, path)
    if not content or _has_allow_mark(content):
        return 0

    # Thực thi trạng thái hoàn thành chỉ kiểm tra khi "ghi toàn tệp" hoặc "đoạn mã khai báo hoàn thành": khi đoạn mã sửa dòng không liên quan thì không nên bị
    # từ chối lây bởi trạng thái có sẵn (nếu không việc đánh dấu và sửa nội dung sẽ triệt tiêu nhau).
    done_check = (not frag) or (DONE_MARK in frag)
    missing, thin = _violations(content, done_check)

    # Ghi từng phần + đích đã tồn tại: chỉ chặn trường hợp "sửa hỏng plan đang hợp lệ", không khóa cứng khi bản sẵn có vốn chưa đạt chuẩn.
    if frag and before is not None and (missing or thin):
        b_missing, b_thin = _violations(before, done_check)
        if b_missing or b_thin:
            return 0

    if not missing and not thin:
        return 0

    titles = [t for t, _b in _sections(content)]
    advisory = [s for s in ADVISORY if not any(t.startswith(s) for t in titles)]
    print("[PLAN-QUALITY] 拒绝写入未达标的计划：" + path)
    if missing:
        print("推理链外化核心节缺失：" + "、".join(missing))
    if thin:
        print('Hạng mục chưa đạt chuẩn (mật độ nội dung / thực thi trạng thái hoàn thành):')
        for item in thin:
            print("  - " + item)
    print('Ba mục này tương ứng với "làm gì / làm thế nào / kiểm chứng ra sao"; nếu chỉ có tiêu đề mà nội dung quá mỏng thì kế hoạch vẫn chỉ là vỏ rỗng, cổng kiểm soát lập kế hoạch sẽ mất ý nghĩa (đồng bộ với khung 10 mục và tự rà soát của cổng lập kế hoạch).')
    print('Hook này chỉ xét "có cụ thể hóa hay không", không phán đoán suy luận đúng sai; vui lòng bổ sung nội dung có thể thực thi rồi thử lại.')
    if advisory:
        print("另建议补齐（本次不阻断）：" + "、".join(advisory))
    print("如确需先落骨架再补，请**独立一行**写 " + ALLOW_MARK + " 放行（正文提及不算）。")
    return 2


if __name__ == "__main__":
    sys.exit(main())
