#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook: Tự động đính kèm "Tóm tắt phạm vi ảnh hưởng thượng nguồn" sau khi ghi tệp mã nguồn (trình tăng tốc đồ thị tri thức).

Định vị: Bổ sung cơ chế dự phòng tự động cho `SKILL.md Step 3 (tra cứu thượng nguồn trước khi thực thi)` — bước này vốn yêu cầu agent gọi tường minh
`--query` nhưng thực tế dễ bị bỏ sót; hook này sẽ tự động truy vấn phụ thuộc thượng nguồn 2 bước **sau khi ghi đĩa**, tóm tắt kết quả
thành ≤3 dòng gửi tới Agent (JSON `hookSpecificOutput.additionalContext`).

Phạm vi giới hạn (chủ đích thu hẹp để tránh nhiễu):
- Chỉ áp dụng cho tệp mã nguồn (.php/.phtml/.inc/.php3/.php5/.js/.jsx/.ts/.tsx/.py/.java);
- Bỏ qua vùng bộ nhớ/công cụ/quy tắc (`.ai-memory/**`, `.codebuddy/**`) — thuộc vùng siêu công cụ, đồ thị không có ý nghĩa;
- **Chỉ truy vấn khi đủ bộ ba đồ thị** (graph/meta/symbols): khi dùng kèm `--no-rebuild`,
  `build_graph` sẽ tái sử dụng bộ nhớ đệm trực tiếp và **tuyệt đối không dựng lại**; thiếu bộ ba → im lặng, không mạo hiểm kích hoạt dựng lại toàn bộ;
- **Không có phụ thuộc thượng nguồn → im lặng**; mọi ngoại lệ/quá thời gian → im lặng `exit 0`, **tuyệt đối không chặn thao tác ghi**.

Kỷ luật: Đồ thị chỉ là công cụ tăng tốc, **phạm vi ảnh hưởng đầy đủ phải được kiểm tra lại bằng grep**, phần tóm tắt có kèm nhắc nhở này.
"""
import sys
import os
import json
import subprocess

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

HOOK_DIR = os.path.dirname(os.path.abspath(__file__))

CODE_EXT = {".php", ".phtml", ".inc", ".php3", ".php5",
            ".js", ".jsx", ".ts", ".tsx", ".py", ".java"}
MAX_SHOW = 5         # Số lượng tệp thượng nguồn hiển thị trong bản tóm tắt
DEPTH = 2
TIMEOUT = 15

# Thư mục gốc bộ nhớ (quy ước skill: {PROJECT_ROOT}/.ai-memory)
MEMORY_RELS = (".ai-memory",)
# Bộ ba tệp đồ thị
GRAPH_FILES = ("graph.json", "meta.json", "symbols.json")
# Dấu hiệu gốc dự án
ROOT_MARKERS = (".ai-memory", ".codebuddy", ".git")
SKIP_PREFIXES = (".ai-memory/", ".codebuddy/")


def _fix_stdout_encoding():
    'Bảng điều khiển Windows mặc định dùng GBK, gọi print trực tiếp ký tự không phải ASCII (như ⚠) sẽ ném ra UnicodeEncodeError.'
    try:
        import io
        enc = (sys.stdout.encoding or "").lower().replace("-", "")
        if enc != "utf8":
            sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
    except Exception:
        pass


def emit(lines, event="PostToolUse"):
    """Đầu ra theo giao ước JSON: `hookSpecificOutput.additionalContext` truyền được tới Agent trong PostToolUse
    (nền tảng chèn qua <system-reminder>). `systemMessage` dành cho IDE UI.
    **Chỉ xuất duy nhất JSON này**, không trộn lẫn với print thô."""
    msg = "\n".join(lines)
    print(json.dumps({
        "systemMessage": msg,
        "hookSpecificOutput": {"hookEventName": event, "additionalContext": msg},
    }, ensure_ascii=False))


def read_event():
    payload, _err = LC.read_stdin_payload()
    return payload if isinstance(payload, dict) else {}


def _climb(start, markers):
    'Duyệt ngược từ start lên từng cấp, trả về thư mục đầu tiên chứa bất kỳ mục con nào trong markers.'
    d = os.path.abspath(start)
    while True:
        for mk in markers:
            if os.path.exists(os.path.join(d, mk)):
                return d
        nd = os.path.dirname(d)
        if nd == d:
            return None
        d = nd


def resolve_root(target_path):
    'Phân giải thư mục gốc dự án: biến môi trường PROJECT_ROOT → duyệt ngược từ tệp đích → duyệt ngược từ vị trí script.'
    env = os.environ.get("PROJECT_ROOT", "")
    if env and os.path.isdir(env):
        return os.path.abspath(env)
    r = _climb(os.path.dirname(os.path.abspath(target_path)), ROOT_MARKERS)
    if r:
        return r
    return _climb(HOOK_DIR, ROOT_MARKERS)


def find_graph_dir(root):
    'Dò tìm thư mục đồ thị theo thứ tự; chỉ trả về khi đủ bộ ba tệp, nếu không trả về None.'
    if not root:
        return None
    for rel in MEMORY_RELS:
        kg = os.path.join(root, rel, "knowledge-graph")
        try:
            if all(os.path.isfile(os.path.join(kg, f)) for f in GRAPH_FILES):
                return kg
        except OSError:
            continue
    return None


def find_graph_script(root=None):
    """Dò tìm build_graph.py theo thứ tự: biến môi trường → cùng thư mục với script → scripts/ của skill → các vị trí phổ biến trong dự án.

    Sau khi triển khai dạng sao chép (`--copy-to-project`), đường dẫn tương đối của skill mất hiệu lực nên cần bổ sung các đường dẫn ứng viên trong dự án;
    kênh tường minh `BUILD_GRAPH_BIN` dùng cho vị trí cài đặt tùy chỉnh.
    """
    cands = [os.environ.get("BUILD_GRAPH_BIN", "")]
    cands += [
        os.path.join(HOOK_DIR, "build_graph.py"),
        os.path.abspath(os.path.join(HOOK_DIR, "..", "scripts", "build_graph.py")),
    ]
    if root:
        cands += [
            os.path.join(root, ".codebuddy", "scripts", "build_graph.py"),
            os.path.join(root, ".codebuddy", "hooks", "build_graph.py"),
            os.path.join(root, "scripts", "build_graph.py"),
        ]
    for c in cands:
        if c and os.path.isfile(c):
            return c
    return None


def main():
    _fix_stdout_encoding()
    data = read_event()
    tool_input = LC.tool_input_of(data)
    path = (tool_input.get("filePath") or tool_input.get("file_path")
            or tool_input.get("path") or "")
    if not path:
        return 0
    if os.path.splitext(path)[1].lower() not in CODE_EXT:
        return 0

    root = resolve_root(path)
    if not root:
        return 0
    try:
        rel = os.path.relpath(os.path.abspath(path), root).replace("\\", "/")
    except Exception:
        return 0
    if rel.startswith("..") or rel.startswith(SKIP_PREFIXES):
        return 0                       # Ngoài dự án / vùng siêu công cụ

    kg = find_graph_dir(root)
    if not kg:
        return 0                       # Đồ thị bị thiếu/cũ → im lặng (không kích hoạt dựng lại)
    graph_script = find_graph_script(root)
    if not graph_script:
        return 0

    try:
        r = subprocess.run(
            [sys.executable, graph_script, "--root", root, "--query", rel,
             "--direction", "up", "--depth", str(DEPTH), "--no-rebuild"],
            capture_output=True, text=True, timeout=TIMEOUT,
        )
    except Exception:
        return 0
    out = r.stdout or ""
    i = out.find("{")
    if i < 0:
        return 0
    try:
        graph = json.loads(out[i:])
    except Exception:
        return 0

    nodes = graph.get("nodes") or {}
    ups = sorted(k for k in nodes if k != rel)
    if not ups:
        return 0                       # Không có phụ thuộc thượng nguồn → im lặng
    show = ", ".join(ups[:MAX_SHOW])
    more = len(ups) - MAX_SHOW
    lines = ["[GRAPH-IMPACT] %s 被 %d 处上游依赖：%s%s"
             % (rel, len(ups), show, ("…（+%d）" % more) if more > 0 else "")]
    cyc = graph.get("cycle") or 0
    if cyc:
        lines.append("⚠ 该依赖闭包含 %d 个环（循环依赖，图谱已折叠）" % cyc)
    lines.append("（图谱仅加速器：完整影响面须 grep 复核，见 依赖影响面门禁 G1/G2'/G3）")
    emit(lines)
    return 0


if __name__ == "__main__":
    sys.exit(main())
