#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không kèm bất kỳ bảo đảm nào; xem toàn bộ điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""Trình triển khai khởi tạo (**công cụ**, dành cho người dùng skill chạy trên máy của họ): dò tìm công cụ → lập kế hoạch → triển khai hooks lũy đẳng → kiểm chứng.

Vị trí: Script này là **công cụ được gọi chủ động**, nằm tại `scripts/` (cùng cấp với `build_graph.py`),
**không được** đăng ký trong `hooks.json` và không do IDE tự động kích hoạt; thư mục `hooks/` chỉ chứa các script hook thời gian chạy.

Phân công với `hooks/install_hooks.py` (tuân thủ ràng buộc thiết kế hooks):
- `hooks/install_hooks.py`: chỉ thay thế các placeholder trong `hooks.json` bằng đường dẫn thật (đơn trách nhiệm).
- Script này: **điều phối** — dò tìm công cụ đã cài/đang dùng trên máy người dùng → xác định vị trí cấu hình hooks cho từng công cụ
  → triển khai lũy đẳng → đọc lại để kiểm chứng.

Nguồn dữ liệu: Định nghĩa nền tảng (đường dẫn dò tìm / vị trí cấu hình / dạng nạp skill) **toàn bộ** lấy từ `scripts/platforms.json`
— nguồn sự thật duy nhất (single source of truth), script này không nhúng bất kỳ dữ liệu nền tảng nào; thêm hoặc sửa nền tảng chỉ sửa JSON đó, không sửa script này.
Nếu thiếu tệp hoặc nội dung không hợp lệ sẽ **từ chối khởi chạy** (mã thoát 2), không âm thầm hạ cấp thành bảng rỗng.

Các chiều dò tìm (**cấp công cụ**, khớp một trong năm bằng chứng là coi như "đang dùng"):
1. `exe`: tệp thực thi tại các vị trí cài đặt phổ biến (ứng viên đường dẫn %VAR%/~/tuyệt đối, đa nền tảng)
2. `cmd`: lệnh CLI trong PATH (`shutil.which`)
3. `data`: thư mục dữ liệu ứng dụng (bằng chứng mạnh cho thấy công cụ "đã từng dùng")
4. `user_cfg`: vị trí cấu hình **cấp người dùng** (như `~/.codebuddy/settings.json`)
5. `proj_cfg`: vị trí cấu hình **cấp dự án** (như `<gốc dự án>/.codebuddy/settings.json`)

Phạm vi triển khai (`--scope`):
- `project` (mặc định): chỉ ghi cấu hình cho **dự án hiện tại** (`<gốc dự án>/<tool>/...`), phạm vi ảnh hưởng nhỏ nhất.
- `user`: chỉ ghi cấu hình **cấp người dùng** (`~/...`) — ⚠️ ảnh hưởng đến **mọi dự án** của người dùng đó.
- `both`: ghi cả hai nơi.

Biên an toàn (đối với máy người dùng):
- **Mặc định dry-run**: không có `--apply` tuyệt đối không ghi bất kỳ tệp nào.
- Tạo `.bak` trước khi ghi từng đích; gộp cấu hình theo nguyên tắc **chỉ thêm, không xóa**; xung đột trùng tên mặc định bỏ qua (chỉ thay thế khi có `--allow-overwrite`).
- Lỗi ghi ở một đích **không ảnh hưởng đến các đích khác** (cô lập từng đích, lỗi được ghi vào báo cáo).
- Cấu hình đích trùng tệp với mẫu skill → từ chối ghi; khi thư mục cài đặt skill đóng vai trò **gốc dự án** thì từ chối ghi cấu hình cấp dự án.
- Mọi đường dẫn đều mở rộng qua `%VAR%` / `~`, **không gắn cứng đường dẫn tuyệt đối của bất kỳ máy cụ thể nào**.

Cách dùng:
  python scripts/init_deploy.py                       # Dò tìm + lập kế hoạch (dry-run)
  python scripts/init_deploy.py --apply               # Triển khai theo kết quả dò tìm (mặc định phạm vi project)
  python scripts/init_deploy.py --scope both --apply  # Ghi cả cấp người dùng + cấp dự án (⚠️ ảnh hưởng toàn cục)
  python scripts/init_deploy.py --tools codebuddy,trae --apply
  python scripts/init_deploy.py --json
Mã thoát: 0 = thành công (bao gồm dry-run); 2 = kiểm tra tiên quyết thất bại (thiếu mẫu / thiếu script / không có Python); 3 = ghi thất bại một phần hoặc toàn bộ đích.
"""
import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

# Script nằm tại <gốc skill>/scripts/ → gốc skill lấy thư mục cha; nếu bị đặt ở nơi khác thì lùi về thư mục chứa script
SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
SKILL_ROOT = (os.path.dirname(SCRIPT_DIR)
              if os.path.basename(SCRIPT_DIR).lower() == "scripts" else SCRIPT_DIR)
DEFAULT_HOOKS_DIR = os.path.join(SKILL_ROOT, "hooks")
# Nguồn cấu hình và bên tiêu thụ nằm cùng thư mục: tệp mẫu và script đặt chung trong scripts/
DEFAULT_TEMPLATE = os.path.join(SCRIPT_DIR, "hooks.json")
# Khai báo nền tảng (nguồn sự thật duy nhất): đường dẫn dò tìm / vị trí cấu hình / dạng nạp skill
DEFAULT_PLATFORMS = os.path.join(SCRIPT_DIR, "platforms.json")

# Nối vào cuối _comment khi sinh hooks.installed.json: giữ nguyên văn bản mẫu (gồm hướng dẫn tương thích từng nền tảng),
# chỉ bổ sung một câu nhắc tự động sinh để tránh chú thích mâu thuẫn với thực tế "các placeholder đã được thay bằng đường dẫn thật"
GENERATED_COMMENT_SUFFIX = (" ｜ 【自动生成】占位符已替换为真实机器路径，勿手改；"
                            "换机 / 换项目 / 技能升级后重跑部署器覆盖本文件即可。")

# ---------------------------------------------------------------- Khai báo nền tảng (nguồn dữ liệu ngoài)
# Xem định nghĩa trong _comment của scripts/platforms.json; nếu tệp này thiếu hoặc không hợp lệ thì dừng theo cơ chế fail-closed, không hạ cấp thành bảng rỗng
TOOL_PROFILES = []

PLACEHOLDER_PY = "{{PYTHON_BIN}}"
PLACEHOLDER_DIR = "{{HOOKS_DIR}}"
PY_NAME_RE = re.compile(r"([\w\-]+\.py)")
ROOT_MARKERS = (".codebuddy", ".claude", ".trae", ".cursor", ".windsurf", ".ai-memory", ".git")
# Thư mục tương đối đích mặc định cho `--copy-to-project` (có thể ghi đè bằng --copy-rel)
COPY_REL = os.path.join(".codebuddy", "hooks")
MAX_DETAIL = 20


def _fix_stdout_encoding():
    'Console Windows mặc định dùng GBK, xuất tiếng Trung/ký hiệu sẽ ném UnicodeEncodeError (tương tự cho cả stdout và stderr).'
    try:
        import io
        for name in ("stdout", "stderr"):
            stream = getattr(sys, name, None)
            if stream is None or not hasattr(stream, "buffer"):
                continue
            enc = (stream.encoding or "").lower().replace("-", "")
            if enc != "utf8":
                setattr(sys, name, io.TextIOWrapper(stream.buffer, encoding="utf-8", errors="replace"))
    except Exception:
        pass


# ---------------------------------------------------------------- Đường dẫn và dò tìm
def expand_path(p, root=""):
    'Mở rộng `~` và `%VAR%` (Windows) / `$VAR` (Unix); đường dẫn tương đối được gắn vào dưới root.'
    if not p:
        return ""
    if p.startswith("~"):
        p = os.path.expanduser(p)
    p = os.path.expandvars(p)
    if not os.path.isabs(p) and root:
        p = os.path.join(root, p)
    return os.path.normpath(p)


def _climb(start, markers):
    d = os.path.abspath(start)
    while True:
        for mk in markers:
            if os.path.exists(os.path.join(d, mk)):
                return d
        nd = os.path.dirname(d)
        if nd == d:
            return None
        d = nd


def detect_python(cli_bin):
    for cand in (cli_bin, os.environ.get("PYTHON_BIN", "")):
        if cand and os.path.isfile(cand):
            return os.path.abspath(cand)
    if sys.executable and os.path.isfile(sys.executable):
        return sys.executable
    for name in ("python3", "python"):
        p = shutil.which(name)
        if p:
            return p
    return ""


def detect_root(cli_root):
    if cli_root:
        return os.path.abspath(cli_root)
    env = os.environ.get("PROJECT_ROOT", "")
    if env and os.path.isdir(env):
        return os.path.abspath(env)
    return _climb(os.getcwd(), ROOT_MARKERS) or _climb(SCRIPT_DIR, ROOT_MARKERS)


def detect_hooks_dir(cli_dir):
    'Thư mục script hooks: `--hooks-dir` → `<thư mục gốc skill>/hooks` → thư mục chứa script (dự phòng).'
    if cli_dir:
        return os.path.abspath(cli_dir)
    if os.path.isdir(DEFAULT_HOOKS_DIR):
        return DEFAULT_HOOKS_DIR
    return SCRIPT_DIR


def _fail(msg):
    'Kiểm tra tiền điều kiện thất bại: ghi ra stderr và thoát với mã thoát 2 (2 = kiểm tra tiền điều kiện thất bại, xem docstring của module).'
    print("[FAIL] " + msg, file=sys.stderr)
    raise SystemExit(2)


def load_platforms(path=""):
    """Nạp tệp khai báo nền tảng (nguồn chân lý duy nhất `scripts/platforms.json`).

    Thất bại là dừng ngay (fail-closed) — **không** âm thầm quay về bảng rỗng: bảng rỗng sẽ bị bước sau đọc thành "máy này chưa cài công cụ nào",
    khiến lỗi cấu hình bị ngụy trang thành thiếu môi trường. Trả về danh sách mục nền tảng, ý nghĩa các trường xem `_comment` trong tệp đó.
    """
    p = os.path.abspath(path) if path else DEFAULT_PLATFORMS
    if not os.path.isfile(p):
        _fail("平台声明文件缺失: %s\n"
              "       该文件是平台落点的单一事实源，随技能包分发（scripts/platforms.json）。\n"
              "       请确认技能包完整；或用 --platforms <路径> 显式指定。" % p)
    try:
        # utf-8-sig: Notepad / PowerShell trên Windows thường lưu kèm BOM, tương thích cả hai dạng có và không có BOM
        with open(p, encoding="utf-8-sig") as f:
            data = json.load(f)
    except (ValueError, OSError) as e:
        _fail("平台声明文件无法解析: %s\n       %s" % (p, e))
    profs = data.get("platforms") if isinstance(data, dict) else None
    if not isinstance(profs, list) or not profs:
        _fail("平台声明文件缺少非空的 platforms 数组: %s" % p)
    ids = []
    for i, prof in enumerate(profs):
        if not isinstance(prof, dict) or not prof.get("id") or not prof.get("name"):
            _fail("platforms[%d] 缺少 id 或 name: %s" % (i, p))
        ids.append(prof["id"])
    dup = sorted({x for x in ids if ids.count(x) > 1})
    if dup:
        _fail("platforms 中 id 重复: %s (%s)" % (", ".join(dup), p))
    return profs


def detect_tools(root):
    'Phát hiện công cụ bằng hợp nhất 5 luồng bằng chứng. Trả về [tool_dict...], mỗi mục gồm installed / evidence / vị trí cấu hình.'
    out = []
    for prof in TOOL_PROFILES:
        ev = []
        for raw in prof.get("cmd", []):
            p = shutil.which(raw)
            if p:
                ev.append({"kind": "cmd", "ref": raw, "path": p})
        for kind in ("exe", "data", "user_cfg"):
            for raw in prof.get(kind, []):
                p = expand_path(raw)
                if p and os.path.exists(p):
                    ev.append({"kind": kind, "ref": raw, "path": p})
        for rel in prof.get("proj_cfg", []):
            if root:
                p = os.path.normpath(os.path.join(root, rel))
                if os.path.isfile(p):
                    ev.append({"kind": "proj_cfg", "ref": rel, "path": p})
        item = {
            "id": prof["id"],
            "name": prof["name"],
            "installed": bool(ev),
            "evidence": ev,
            "user_cfg": [expand_path(x) for x in prof.get("user_cfg", [])],
            "proj_cfg": [os.path.normpath(os.path.join(root, x)) if root else ""
                         for x in prof.get("proj_cfg", [])],
        }
        out.append(item)
    return out


def resolve_targets(tool, scope, root):
    'Trả về danh sách vị trí cấu hình của công cụ theo phạm vi (loại trùng, giữ nguyên thứ tự).'
    out = []
    if scope in ("user", "both"):
        for p in tool["user_cfg"]:
            if p and p not in out:
                out.append(("user", p))
    if scope in ("project", "both") and root:
        for p in tool["proj_cfg"]:
            if p and p not in out:
                out.append(("project", p))
    return out


# ---------------------------------------------------------------- Render template
def load_template(template_path):
    with open(template_path, encoding="utf-8") as f:
        raw = f.read()
    data = json.loads(raw)
    if not isinstance(data, dict) or not isinstance(data.get("hooks"), dict):
        raise ValueError("模板缺少 hooks 段: %s" % template_path)
    return raw, data


def template_scripts(template):
    names = set()
    for _event, items in (template.get("hooks") or {}).items():
        for it in items or []:
            for h in (it or {}).get("hooks", []) or []:
                for m in PY_NAME_RE.finditer(h.get("command", "")):
                    names.add(m.group(1))
    return sorted(names)


def check_scripts(hooks_dir, names):
    ok, missing = [], []
    for n in names:
        (ok if os.path.isfile(os.path.join(hooks_dir, n)) else missing).append(n)
    return ok, missing


def render_command(template_cmd, python_bin, hooks_dir):
    """Thay thế placeholder trong command mẫu bằng đường dẫn thực (đường dẫn **gốc**, không escape tại đây).

    Kết quả hàm này sẽ được ghi ra đĩa qua json.dump, bản thân json.dump sẽ tự escape dấu gạch chéo ngược; nếu escape trước tại đây sẽ bị escape hai lần
    thành `\\\\`. Việc escape chỉ giữ lại ở nhánh "thay thế cấp chuỗi trên văn bản mẫu" (ghi hooks.installed.json).
    """
    return template_cmd.replace(PLACEHOLDER_PY, python_bin).replace(PLACEHOLDER_DIR, hooks_dir)


def _norm_cmd(cmd):
    """Chuẩn hóa command để so sánh lũy đẳng: gộp các dấu gạch chéo ngược liên tiếp thành một.

    Các phiên bản cũ ghi đường dẫn bằng hai dấu gạch chéo ngược; sau khi gộp để so sánh bằng với chuỗi sinh ra lần này, khi chạy lại --apply trên bản triển khai cũ
    sẽ không bị coi là "đường dẫn khác" dẫn đến đăng ký trùng script cùng tên.
    """
    while "\\\\" in cmd:
        cmd = cmd.replace("\\\\", "\\")
    return cmd


def count_entries(template):
    n = 0
    for _event, items in (template.get("hooks") or {}).items():
        for it in items or []:
            n += len((it or {}).get("hooks", []) or [])
    return n


# ---------------------------------------------------------------- Hợp nhất và kiểm tra cấu hình
def load_config(cfg_path):
    if not os.path.isfile(cfg_path):
        return {}
    with open(cfg_path, encoding="utf-8") as f:
        raw = f.read().lstrip("\ufeff")
    if not raw.strip():
        return {}
    data = json.loads(raw)
    if not isinstance(data, dict):
        raise ValueError("配置根不是对象: %s" % cfg_path)
    return data


def _existing_keys(cfg, event):
    keys = set()
    for it in ((cfg.get("hooks") or {}).get(event) or []):
        matcher = (it or {}).get("matcher", "")
        for h in (it or {}).get("hooks", []) or []:
            keys.add((matcher, _norm_cmd(h.get("command", ""))))
    return keys


def merge_config(cfg, template, python_bin, hooks_dir, allow_overwrite):
    'Hợp nhất lũy đẳng: chỉ thêm các mục còn thiếu, giữ nguyên các mục khác đã có. Trả về (new_cfg, added, skipped).'
    new_cfg = json.loads(json.dumps(cfg))
    hooks = new_cfg.setdefault("hooks", {})
    added, skipped = [], []
    for event, items in (template.get("hooks") or {}).items():
        bucket = hooks.setdefault(event, [])
        have = _existing_keys(new_cfg, event)
        for it in items or []:
            matcher = (it or {}).get("matcher", "")
            for h in (it or {}).get("hooks", []) or []:
                cmd = render_command(h.get("command", ""), python_bin, hooks_dir)
                cmd_key = _norm_cmd(cmd)
                if (matcher, cmd_key) in have:
                    skipped.append((event, matcher, "已存在"))
                    continue
                m = PY_NAME_RE.search(cmd)
                base = m.group(1) if m else ""
                conflict = False
                for it2 in bucket:
                    if (it2 or {}).get("matcher", "") != matcher:
                        continue
                    for h2 in (it2 or {}).get("hooks", []) or []:
                        m2 = PY_NAME_RE.search(h2.get("command", ""))
                        if m2 and base and m2.group(1) == base and h2.get("command", "") != cmd:
                            conflict = True
                            break
                    if conflict:
                        break
                if conflict and not allow_overwrite:
                    skipped.append((event, matcher, "同名脚本已由其他路径注册，跳过（--allow-overwrite 可替换）"))
                    continue
                if conflict and allow_overwrite:
                    for it2 in bucket:
                        if (it2 or {}).get("matcher", "") != matcher:
                            continue
                        hs = (it2 or {}).get("hooks", []) or []
                        for h2 in list(hs):
                            m2 = PY_NAME_RE.search(h2.get("command", ""))
                            if m2 and base and m2.group(1) == base:
                                hs.remove(h2)
                entry = dict(h)
                entry["command"] = cmd
                bucket.append({"matcher": matcher, "hooks": [entry]})
                have.add((matcher, cmd_key))
                added.append((event, matcher, base))
    return new_cfg, added, skipped


def verify_config(cfg, hooks_dir):
    ok, problems = 0, []
    for event, items in (cfg.get("hooks") or {}).items():
        for it in items or []:
            for h in (it or {}).get("hooks", []) or []:
                m = PY_NAME_RE.search(h.get("command", ""))
                if not m:
                    continue
                script = m.group(1)
                if os.path.isfile(os.path.join(hooks_dir, script)):
                    ok += 1
                else:
                    problems.append("%s / %s：脚本不存在 %s" % (event, script, os.path.join(hooks_dir, script)))
    return ok, problems


# ---------------------------------------------------------------- Điều phối
def _write_config(cfg_path, new_cfg, report):
    """Ghi một tệp cấu hình đích (nếu đã tồn tại thì sao lưu .bak trước). Thành công trả về (True, bak_path hoặc ""); thất bại trả về (False, "").

    Lưu ý: **tệp tạo mới đương nhiên không có .bak**, không được dựa vào "có tạo bản sao lưu hay không" để suy ngược kết quả thành công (nếu không tệp tạo mới sẽ bị đánh giá nhầm là thất bại).
    """
    bak = ""
    try:
        if os.path.isfile(cfg_path):
            shutil.copy2(cfg_path, cfg_path + ".bak")
            bak = cfg_path + ".bak"
        os.makedirs(os.path.dirname(cfg_path), exist_ok=True)
        with open(cfg_path, "w", encoding="utf-8", newline="\n") as f:
            json.dump(new_cfg, f, ensure_ascii=False, indent=2)
            f.write("\n")
        return True, bak
    except Exception as e:
        report["errors"].append("写入失败 %s：%s" % (cfg_path, e))
        return False, ""


def probe_hooks(python_bin, hooks_dir, names, timeout=8):
    """Smoke test chạy thật: chạy từng script đã đăng ký với payload rỗng, rc≠0 / quá thời gian là kết luận hook đó "không chạy được".

    Chỉ kiểm tra sự tồn tại của tệp sẽ cho kết quả xanh giả (`verify_config` là ví dụ): script lỗi cú pháp, thiếu `ledger_common`,
    hoặc sai trình thông dịch đều qua được bước kiểm tra tồn tại nhưng lại sập mỗi khi ghi đĩa. Vì vậy cần chạy thử thật trước khi triển khai.
    Cô lập tác dụng phụ: cả cwd và `AI_MEMORY_DIR` đều trỏ vào thư mục tạm, xóa `PROJECT_ROOT`,
    `handoff_snapshot` / `memory_prune` sẽ không ghi vào dự án thật.
    Trả về `(ok_count, bad_list, total)`.
    """
    tmp = tempfile.mkdtemp(prefix="devexpert_probe_")
    env = dict(os.environ)
    env["PROJECT_ROOT"] = tmp  # Cố định vào thư mục tạm: tránh đi ngược từ temp hệ thống lên repo git thật
    env["AI_MEMORY_DIR"] = tmp
    env["PYTHONIOENCODING"] = "utf-8"
    ok, bad = 0, []
    try:
        for n in names:
            rc, tail = None, ""
            try:
                p = subprocess.run(
                    [python_bin, os.path.join(hooks_dir, n)], cwd=tmp, env=env,
                    input=b"{}", stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                    timeout=timeout)
                rc = p.returncode
                lines = p.stderr.decode("utf-8", "replace").strip().splitlines()
                tail = lines[-1][:120] if lines else ""
            except subprocess.TimeoutExpired:
                rc, tail = -1, "超时 %ss" % timeout
            except Exception as exc:
                rc, tail = -2, repr(exc)[:120]
            if rc == 0:
                ok += 1
            else:
                bad.append("%s(rc=%s %s)" % (n, rc, tail))
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    return ok, bad, len(names)


def build_report(args):
    hooks_dir = detect_hooks_dir(args.hooks_dir)
    template_path = args.template or DEFAULT_TEMPLATE
    root = detect_root(args.root)
    python_bin = detect_python(args.python_bin)

    rp = {
        "mode": "apply" if args.apply else "dry-run",
        "scope": args.scope,
        "project_root": root or "",
        "python_bin": python_bin,
        "hooks_dir": hooks_dir,
        "template": template_path,
        "skill_root": SKILL_ROOT,
        "errors": [],
        "warnings": [],
        "tools": [],
        "targets": [],
    }

    if not os.path.isfile(template_path):
        rp["errors"].append("模板不存在：%s（用 --template 指定）" % template_path)
        return rp, 2
    if not python_bin:
        rp["errors"].append("未探测到 Python 解释器（用 --python-bin 或设置 PYTHON_BIN）")
        return rp, 2
    try:
        _raw, template = load_template(template_path)
    except (OSError, ValueError) as e:
        rp["errors"].append("模板读取/解析失败：%s" % e)
        return rp, 2

    names = template_scripts(template)
    ok, missing = check_scripts(hooks_dir, names)
    rp["scripts_total"], rp["scripts_ok"], rp["scripts_missing"] = len(names), len(ok), missing
    rp["hooks_entries"] = count_entries(template)
    if missing:
        rp["errors"].append("hooks 目录缺少脚本：%s（补齐后重跑，本次不写任何文件）" % "、".join(missing))
        return rp, 2

    # Smoke test chạy thật: tồn tại ≠ chạy được. Thất bại thì coi như lỗi kiểm tra tiền điều kiện (không ghi đĩa, tránh "triển khai thành công nhưng toàn bộ hook đều lỗi")
    rp["probe_ok"], rp["probe_bad"], rp["probe_total"] = probe_hooks(python_bin, hooks_dir, names)
    if rp["probe_bad"]:
        rp["errors"].append("活体冒烟失败（钩子跑不起来，部署后不会生效）：" + "；".join(rp["probe_bad"]))
        return rp, 2

    # --- Phát hiện công cụ ---
    tools = detect_tools(root)
    if args.tools:
        allow = {t.strip().lower() for t in args.tools.split(",") if t.strip()}
        tools = [t for t in tools if t["id"] in allow]
    rp["tools"] = tools
    installed = [t for t in tools if t["installed"]]
    if args.scope in ("user", "both"):
        rp["warnings"].append("作用域含 user：将写入用户级配置（%s/…），影响该用户**所有项目**" % os.path.expanduser("~"))
    if not installed:
        rp["warnings"].append("未探测到已安装/在用的工具：仅生成 hooks.installed.json；接入方式见 README「方式 B」")
    root_is_skill = bool(root) and os.path.abspath(root) == SKILL_ROOT
    if root_is_skill:
        rp["warnings"].append("项目根疑似技能安装目录（%s）：项目级配置不写入，请用 --root 指定真实项目根" % SKILL_ROOT)

    # --- Lập kế hoạch ---
    plan = []
    for tool in installed:
        targets = resolve_targets(tool, args.scope, root)
        if root_is_skill:
            targets = [t for t in targets if t[0] != "project"]
        for kind, cfg in targets:
            if os.path.abspath(cfg) == os.path.abspath(template_path):
                rp["warnings"].append("目标与技能模板同文件，拒绝写入：%s" % cfg)
                continue
            plan.append({"tool": tool["id"], "tool_name": tool["name"], "kind": kind,
                         "cfg": cfg, "exists": os.path.isfile(cfg)})
    if args.first_only and plan:
        plan = plan[:1]
    rp["plan"] = plan

    installed_path = os.path.join(os.path.dirname(template_path), "hooks.installed.json")
    rp["installed_json"] = installed_path

    if not args.apply:
        # dry-run: chỉ thống kê, không ghi đĩa; khi cấu hình đích bị hỏng vẫn trả về rc=3 (tránh tự động hóa hiểu nhầm thất bại là thành công)
        dry_failed = 0
        for item in plan:
            try:
                cfg = load_config(item["cfg"])
                _n, added, skipped = merge_config(cfg, template, python_bin, hooks_dir, args.allow_overwrite)
                item["add_entries"], item["skip_entries"] = len(added), len(skipped)
            except ValueError as e:
                item["error"] = "配置解析失败（apply 时将拒绝写入）：%s" % e
                dry_failed += 1
        return rp, (3 if dry_failed else 0)

    # --- apply ---
    failed = 0
    try:
        raw, tpl = load_template(template_path)
        rendered = raw.replace(PLACEHOLDER_PY, python_bin.replace("\\", "\\\\")) \
                      .replace(PLACEHOLDER_DIR, hooks_dir.replace("\\", "\\\\"))
        json.loads(rendered)
        # Giữ nguyên _comment: việc thay thế placeholder sẽ ghi đè cả "_comment" ở cấp cao nhất, nên điền lại nguyên văn từ template rồi gắn nhãn
        m = re.search(r'"_comment"\s*:\s*"((?:[^"\\]|\\.)*)"', rendered)
        if m:
            tail = (tpl.get("_comment") or "") + GENERATED_COMMENT_SUFFIX
            rendered = (rendered[:m.start()] + '"_comment": ' + json.dumps(tail, ensure_ascii=False)
                        + rendered[m.end():])
        json.loads(rendered)
        if args.events:
            keep = {e.strip() for e in args.events.split(",") if e.strip()}
            cfg = json.loads(rendered)
            hk = cfg.get("hooks")
            if isinstance(hk, dict):
                cfg["hooks"] = {k: v for k, v in hk.items() if k in keep}
                rendered = json.dumps(cfg, ensure_ascii=False, indent=2) + "\n"
                json.loads(rendered)
                rp["events_kept"] = sorted(cfg["hooks"].keys())
        if os.path.isfile(installed_path):
            shutil.copy2(installed_path, installed_path + ".bak")
        with open(installed_path, "w", encoding="utf-8", newline="\n") as f:
            f.write(rendered)
        rp["installed_json_written"] = installed_path
    except Exception as e:
        rp["errors"].append("生成 hooks.installed.json 失败：%s" % e)
        return rp, 3

    eff_hooks_dir = hooks_dir
    if args.copy_to_project and root and not root_is_skill and plan:
        dest_dir = os.path.join(root, args.copy_rel)
        copied, skip_files = [], []
        # Phụ thuộc lúc chạy phải được sao chép cùng script đã đăng ký: mọi hook đều `import ledger_common` ở cấp cao nhất,
        # `step_ref_guard` còn gọi `step_ref_check.py` dưới dạng tiến trình con. Nếu chỉ sao chép script đã đăng ký sẽ khiến
        # toàn bộ bản sao triển khai bị ModuleNotFoundError (đo thực tế rc=1), trong khi verify_config chỉ kiểm tra tồn tại ⇒ xanh giả.
        copy_names = list(names) + [d for d in ("ledger_common.py", "step_ref_check.py")
                                    if d not in names]
        try:
            os.makedirs(dest_dir, exist_ok=True)
            for n in copy_names:
                src = os.path.join(hooks_dir, n)
                if not os.path.isfile(src):
                    continue
                dst = os.path.join(dest_dir, n)
                if os.path.exists(dst):
                    skip_files.append(n)
                    continue
                shutil.copy2(src, dst)
                copied.append(n)
            eff_hooks_dir = dest_dir
            rp["copied"], rp["copy_skipped"] = copied, skip_files
        except Exception as e:
            rp["errors"].append("复制脚本失败：%s" % e)
            failed += 1
    elif args.copy_to_project:
        rp["warnings"].append("--copy-to-project 已忽略：当前无可用部署落点（plan 为空）")

    for item in plan:
        try:
            cfg = load_config(item["cfg"])
        except ValueError as e:
            item["error"] = "配置解析失败，拒绝写入以免破坏：%s" % e
            rp["errors"].append(item["error"])
            failed += 1
            continue
        new_cfg, added, skipped = merge_config(cfg, template, python_bin, eff_hooks_dir, args.allow_overwrite)
        ok, bak = _write_config(item["cfg"], new_cfg, rp)
        if ok:
            item["add_entries"], item["skip_entries"] = len(added), len(skipped)
            if bak:
                item["backup"] = bak
            try:
                chk = load_config(item["cfg"])
                okc, problems = verify_config(chk, eff_hooks_dir)
                item["verify_ok"], item["verify_problems"] = okc, problems
            except Exception as e:
                item["verify_problems"] = ["校验回读失败：%s" % e]
                failed += 1
        else:
            failed += 1
        rp["targets"].append(item)

    return rp, (3 if failed else 0)


def print_report(rp):
    L = []
    L.append("[INIT-DEPLOY] 模式：%s ｜ 作用域：%s" % (
        "apply（已落地）" if rp["mode"] == "apply" else "dry-run（未写入）", rp.get("scope", "project")))
    L.append("  技能根    : %s" % rp.get("skill_root", ""))
    L.append("  项目根    : %s" % (rp["project_root"] or "（未探测到）"))
    L.append("  Python    : %s" % (rp["python_bin"] or "（未探测到）"))
    L.append("  hooks 目录: %s" % rp["hooks_dir"])
    L.append("  模板      : %s（%s 个钩子条目）" % (rp["template"], rp.get("hooks_entries", "?")))
    if "scripts_total" in rp:
        L.append("  脚本完整性: %d/%d%s" % (
            rp.get("scripts_ok", 0), rp.get("scripts_total", 0),
            "（缺：%s）" % "、".join(rp["scripts_missing"]) if rp.get("scripts_missing") else " OK"))
    if "probe_total" in rp:
        bad = rp.get("probe_bad") or []
        L.append("  活体冒烟  : %d/%d%s" % (
            rp.get("probe_ok", 0), rp.get("probe_total", 0),
            "（失败：%s）" % "、".join(bad) if bad else " OK"))
    L.append("  工具探测  :")
    for t in rp.get("tools", []):
        mark = "✓ 在用" if t["installed"] else "· 未探测到"
        ev = "；".join("%s=%s" % (e["kind"], e["path"]) for e in t["evidence"][:3]) or "-"
        L.append("    %s %s —— %s" % (mark, t["name"], ev))
    plan = rp.get("plan") or []
    if plan:
        L.append("  部署计划  :")
        for it in plan:
            extra = ""
            if "add_entries" in it:
                extra = "（新增 %s 条 / 跳过 %s 条）" % (it.get("add_entries"), it.get("skip_entries"))
            if it.get("error"):
                extra = "（%s）" % it["error"]
            L.append("    [%s] %s → %s%s" % (
                "用户级" if it["kind"] == "user" else "项目级", it["tool_name"], it["cfg"], extra))
    elif rp.get("tools"):
        if any(t.get("installed") for t in rp["tools"]):
            L.append("  部署计划  : 无（已探测到在用工具，但当前作用域 / 项目根下无可用落点，见下方提示）")
        else:
            L.append("  部署计划  : 无（未探测到在用工具）")
    if rp.get("installed_json_written"):
        L.append("  hooks.installed.json → %s" % rp["installed_json_written"])
    if rp.get("copied") is not None:
        L.append("  复制脚本  : %d 个（跳过 %d 个已存在）" % (len(rp.get("copied") or []), len(rp.get("copy_skipped") or [])))
    for it in rp.get("targets", []):
        if it.get("add_entries") is not None:
            L.append("  已写入    : %s → 新增 %s 条 / 跳过 %s 条%s%s" % (
                it["cfg"], it.get("add_entries"), it.get("skip_entries"),
                "｜备份 %s" % it["backup"] if it.get("backup") else "",
                "｜校验 ✅ %d 条" % it["verify_ok"] if it.get("verify_ok") else ""))
    if rp.get("warnings"):
        L.append("  提示      :")
        for w in rp["warnings"]:
            L.append("    - %s" % w)
    if rp.get("errors"):
        L.append("  错误      :")
        for e in rp["errors"]:
            L.append("    - %s" % e)
    if rp["mode"] == "dry-run" and not rp.get("errors"):
        L.append("  执行      : 加 --apply 落地（写前 .bak；只追加不删除；同名冲突默认跳过）")
    print("\n".join(L))


def main():
    _fix_stdout_encoding()
    parser = argparse.ArgumentParser(
        description='Trình khởi tạo và triển khai dev-expert (công cụ): phát hiện công cụ → lập kế hoạch → triển khai hooks lũy đẳng → kiểm tra',
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument("--root", default="", help='Thư mục gốc dự án (mặc định: PROJECT_ROOT hoặc đi ngược lên thư mục đánh dấu)')
    parser.add_argument("--hooks-dir", default="", help='Thư mục script hook (mặc định: <thư mục gốc skill>/hooks)')
    parser.add_argument("--python-bin", default="", help='Đường dẫn trình thông dịch Python (mặc định: PYTHON_BIN hoặc trình thông dịch hiện tại)')
    parser.add_argument("--template", default="", help='Đường dẫn mẫu hooks.json (mặc định: <gốc skill>/scripts/hooks.json)')
    parser.add_argument("--platforms", default="",
                        help='Tệp khai báo nền tảng (mặc định: <gốc skill>/scripts/platforms.json)')
    parser.add_argument("--scope", choices=["project", "user", "both"], default="project",
                        help='Phạm vi triển khai: project=chỉ dự án hiện tại (mặc định); user=chỉ cấp người dùng (⚠️ ảnh hưởng mọi dự án); both=cả hai')
    parser.add_argument("--tools", default="", help='Giới hạn id công cụ (phân tách bằng dấu phẩy, vd: codebuddy,trae; mặc định tất cả công cụ phát hiện được)')
    parser.add_argument("--first-only", action="store_true", help='Chỉ xử lý vị trí đích đầu tiên của công cụ đầu tiên phát hiện được')
    parser.add_argument("--copy-to-project", action="store_true",
                        help='Sao chép script vào <gốc dự án>/<--copy-rel> (bỏ qua nếu đã tồn tại tệp trùng tên)')
    parser.add_argument("--copy-rel", default=COPY_REL,
                        help='Thư mục đích tương đối cho --copy-to-project (mặc định %s)' % COPY_REL)
    parser.add_argument("--apply", action="store_true", help='Áp dụng thực tế (mặc định dry-run, không ghi tệp nào)')
    parser.add_argument("--allow-overwrite", action="store_true",
                        help='Thay thế khi script cùng tên đã được đăng ký từ đường dẫn khác (mặc định bỏ qua)')
    parser.add_argument("--json", action="store_true", help='Xuất JSON cho máy đọc')
    parser.add_argument("--events", default="",
                        help="顶层事件键白名单（逗号分隔，如 PreToolUse,PostToolUse）；默认全量不裁剪。"
                             "平台不认某事件键时可裁剪，避免整份配置加载失败")
    args = parser.parse_args()

    global TOOL_PROFILES
    TOOL_PROFILES = load_platforms(args.platforms)

    report, code = build_report(args)
    if args.json:
        print(json.dumps(report, ensure_ascii=False, indent=2))
    else:
        print_report(report)
    return code


if __name__ == "__main__":
    sys.exit(main())
