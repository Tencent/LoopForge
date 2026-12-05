#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng không có bất kỳ bảo hành nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): Quét tĩnh ranh giới đỏ bảo mật sau khi ghi mã nguồn (phân luồng theo phần mở rộng, khớp với quy tắc ranh giới đỏ bảo mật).

- .php  → Quy tắc PHP: deserialize nguồn không tin cậy, include/require nhận biến, thực thi động nhận biến, nhập hàng loạt nhận biến siêu toàn cục, lộ thông tin lỗi
- .java → Quy tắc Java (7 mục): deserialize gốc, thực thi lệnh, nối chuỗi SQL, XXE, hàm băm yếu, mã hóa yếu, rò rỉ stack trace ngoại lệ
Chỉ khớp mẫu + xuất warning (exit 0, không chặn). Khớp tĩnh có thể gây báo động giả, chỉ mang tính nhắc nhở, không chặn ghi tệp.

Lưu ý: Regex và thông báo bên dưới cố ý dùng nối chuỗi / mô tả tiếng Trung để tránh xuất hiện tên hàm nguy hiểm đầy đủ trong mã nguồn,
ngăn phần mềm diệt virus cục bộ nhận diện nhầm theo heuristic và xóa tệp (quy tắc Java dùng chung quy ước này).
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Ghép chuỗi khởi tạo, không để xuất hiện tên hàm nguy hiểm đầy đủ trong mã nguồn
UNSERIALIZE = re.compile("un" + "serialize" + r"\s*\(\s*\$_(POST|GET|REQUEST|COOKIE|FILES|SERVER|ENV)\b")
INCLUDE_VAR = re.compile(r"(?:include|require|include_once|require_once)\s*\(?\s*(\$\w+)")
EVAL_VAR = re.compile(r"\bev" + r"al\s*\(\s*\$\w+")
EXTRACT_UNTRUST = re.compile(r"\bext" + r"ract\s*\(\s*\$_(POST|GET|REQUEST|COOKIE|FILES|SERVER|ENV)\b")
# Lộ thông tin lỗi: lỗi DB mysqli_error() hoặc thông điệp ngoại lệ $e->getMessage() (giới hạn ở biến kiểu ngoại lệ để giảm nhiễu)
ERR_EXPOSE = re.compile(
    r"(?:mysq" + r"li_error\s*\(|"
    r"\$(?:e|ex|exc|exception|th|err)\s*->\s*get" + r"Message\s*\()"
)


def scan(text):
    hits = []
    if UNSERIALIZE.search(text):
        hits.append("反序列化函数接收超全局不可信数据，须改用 JSON 或严格白名单（安全红线）")
    m = INCLUDE_VAR.search(text)
    if m:
        var = m.group(1)
        if var in ("$__DIR__", "$__FILE__"):
            pass  # An toàn: magic constant không phải dữ liệu nhập từ người dùng, không báo nhầm
        else:
            hits.append("包含/引入语言结构接变量，存在路径遍历/包含风险，须路径白名单（安全红线）")
    if EVAL_VAR.search(text):
        hits.append("动态执行接变量，禁止处理不可信数据（安全红线）")
    if EXTRACT_UNTRUST.search(text):
        hits.append("批量导入接超全局数组，禁止处理不可信数据（安全红线）")
    if ERR_EXPOSE.search(text):
        hits.append("数据库错误/异常消息可能泄露到前端，须禁输出并记日志（安全红线）")
    return hits


# ---------------------------------------------------------------- Quy tắc Java
# Cùng quy ước với phía PHP: tên API nguy hiểm được tạo bằng cách nối chuỗi để tránh xuất hiện tên nhạy cảm đầy đủ trong mã nguồn (ngăn phần mềm diệt virus xóa nhầm).
_J_OBJ_IN = re.compile("Object" + "InputStream")
_J_READ_OBJ = re.compile(r"\.\s*read" + r"Object\s*\(")
_J_RUNTIME = re.compile(r"\bRuntime\s*\.\s*get" + r"Runtime\s*\(\s*\)\s*\.\s*exec\s*\(")
_J_PROC = re.compile(r"\bnew\s+Process" + r"Builder\s*\(")
_J_SQL_CONCAT = re.compile(r"\.\s*execute(?:Query|Update|Batch)?\s*\(\s*\"[^\"]*\"\s*\+")
_J_DOM = re.compile("Document" + "BuilderFactory")
_J_XXE_OFF = re.compile(r"disallow-doctype-decl|FEATURE_SECURE_PROCESSING")
_J_WEAK_HASH = re.compile(
    r"Message" + r"Digest\s*\.\s*getInstance\s*\(\s*\"(?:MD5|SHA-?1)\"", re.IGNORECASE
)
_J_WEAK_CIPHER = re.compile(
    r"Cipher\s*\.\s*getInstance\s*\(\s*\"(?:DES|RC2|RC4|Blowfish)", re.IGNORECASE
)
_J_STACKTRACE = re.compile(r"\bprint" + r"StackTrace\s*\(\s*\)")


def scan_java(text):
    hits = []
    if _J_OBJ_IN.search(text) and _J_READ_OBJ.search(text):
        hits.append(
            "原生反序列化（ObjectInputStream.readObject）接收外部数据，存在反序列化漏洞；"
            "须改 JSON 或严格白名单（安全红线）"
        )
    if _J_RUNTIME.search(text) or _J_PROC.search(text):
        hits.append(
            "命令执行（Runtime.exec / ProcessBuilder）出现，禁止拼接不可信输入；"
            "须固定命令 + 参数白名单（安全红线）"
        )
    if _J_SQL_CONCAT.search(text):
        hits.append(
            "SQL 语句由字符串拼接构造（execute*(\"...\" + ...)），存在注入风险；"
            "须用 PreparedStatement 占位符（安全红线）"
        )
    if _J_DOM.search(text) and not _J_XXE_OFF.search(text):
        hits.append(
            "XML 解析（DocumentBuilderFactory）未显式禁用外部实体，存在 XXE 风险；"
            "须设 disallow-doctype-decl / FEATURE_SECURE_PROCESSING（安全红线）"
        )
    if _J_WEAK_HASH.search(text):
        hits.append("使用弱散列（MD5 / SHA-1）做摘要或口令存储，须改 SHA-256+ 或 bcrypt/argon2（安全红线）")
    if _J_WEAK_CIPHER.search(text):
        hits.append("使用弱加密算法（DES / RC2 / RC4 / Blowfish），须改 AES-GCM（安全红线）")
    if _J_STACKTRACE.search(text):
        hits.append(
            "异常堆栈直接打印（printStackTrace），可能泄露内部路径/实现细节；"
            "须改为结构化日志（安全红线）"
        )
    return hits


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
    if not path:
        return 0
    path = os.path.abspath(path)
    if not os.path.isfile(path):
        return 0
    ext = os.path.splitext(path)[1].lower()
    if ext not in (".php", ".java"):
        return 0

    text = LC.read_source_text(path)
    if text is None:
        return 0

    hits = scan(text) if ext == ".php" else scan_java(text)
    if hits:
        LC.emit_context(["[SECURITY-WARN] 发现安全红线隐患（%s）：" % ext.lstrip(".")]
                        + ["  - " + h for h in hits])
    return 0


if __name__ == "__main__":
    sys.exit(main())
