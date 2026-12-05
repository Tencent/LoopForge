#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo giấy phép GPL-3.0-or-later,
# nhưng không đi kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản trong LICENSE.txt ở thư mục gốc của gói hoặc tại https://www.gnu.org/licenses/.
"""PostToolUse hook: 国内常用 CMS（帝国/织梦/Discuz/WordPress/PHPCMS）高危风险检测。

检测 5 类风险：
1. 文件包含漏洞：include/require + $_GET/$_POST/$_REQUEST/$_COOKIE
2. 命令执行：eval/system/exec/passthru/shell_exec/popen/proc_open/assert + 用户输入
3. 反射型 XSS：echo/print/printf + $_GET/$_POST/$_REQUEST 未转义
4. 任意文件上传：move_uploaded_file 目标路径不可控
5. SSRF/远程包含：include/require + http:// 或 https://

安全模式（不报警）：
- htmlspecialchars/htmlentities/esc_html/esc_url/e() 转义函数
- intval/floatval 强制类型转换
- 常量/配置变量（如 DIR_FS_*, __DIR__）
"""
import sys
import os
import re

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Chỉ kiểm tra các tệp PHP (ngôn ngữ chính của các CMS nội địa)
TARGET_EXT = ".php"

# Hàm escape/bảo mật (bỏ qua nếu xuất hiện trên cùng dòng)
SAFE_FUNC = (
    r"htmlspecialchars", r"htmlentities", r"strip_tags",
    r"esc_html", r"esc_attr", r"esc_url", r"esc_js",
    r"intval", r"floatval", r"doubleval",
    r"\be\(",  # Hàm escape e() của Laravel Blade
    r"wp_kses", r"sanitize_text_field",
    r"addslashes",
)

# Các mẫu rủi ro
PATTERNS = [
    # 1. Lỗ hổng File Inclusion
    {
        "id": "FILE_INCLUDE",
        "regex": re.compile(
            r"(?:include|require|include_once|require_once)\s*\(?\s*"
            r"(?:\$_(?:GET|POST|REQUEST|COOKIE)\b"
            r"|\$[a-z_]\w*\s*\.\s*\$_(?:GET|POST|REQUEST|COOKIE)\b)",
            re.IGNORECASE
        ),
        "msg": "文件包含漏洞：include/require 直接使用用户输入，可能导致 LFI/RFI",
    },
    # 2. Remote File Inclusion (SSRF)
    {
        "id": "RFI_SSRF",
        "regex": re.compile(
            r"(?:include|require|include_once|require_once)\s*\(?\s*"
            r"['\"]https?://",
            re.IGNORECASE
        ),
        "msg": "远程文件包含/SSRF：include/require 远程 URL，极高风险",
    },
    # 3. Thực thi lệnh: eval/assert + dữ liệu đầu vào người dùng
    {
        "id": "CODE_EXEC",
        "regex": re.compile(
            r"(?:eval|assert)\s*\(\s*"
            r"(?:\$_(?:GET|POST|REQUEST|COOKIE)\b"
            r"|base64_decode\s*\(\s*\$_)",
            re.IGNORECASE
        ),
        "msg": "代码执行漏洞：eval/assert 执行用户输入，极高风险（常见后门）",
    },
    # 4. Thực thi lệnh: system/exec/passthru/shell_exec/popen/proc_open + dữ liệu đầu vào người dùng
    {
        "id": "CMD_EXEC",
        "regex": re.compile(
            r"(?:system|exec|passthru|shell_exec|popen|proc_open)\s*\(\s*"
            r"(?:\$_(?:GET|POST|REQUEST|COOKIE)\b"
            r"|\$[a-z_]\w*\s*\(\s*\$_(?:GET|POST|REQUEST|COOKIE)\b)",
            re.IGNORECASE
        ),
        "msg": "命令执行漏洞：system/exec/passthru 执行用户输入",
    },
    # 5. Reflected XSS: echo/print + $_GET/$_POST chưa escape
    {
        "id": "XSS_REFLECT",
        "regex": re.compile(
            r"(?:echo|print|printf)\b[^;]{0,80}"
            r"\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "反射型 XSS：直接输出用户输入未转义",
    },
    # 6. Tải lên tệp tùy ý: move_uploaded_file + đường dẫn có thể kiểm soát
    {
        "id": "FILE_UPLOAD",
        "regex": re.compile(
            r"move_uploaded_file\s*\([^,]+,\s*"
            r"(?:\$_(?:GET|POST|REQUEST)\b"
            r"|\$[a-z_]\w*\s*\.\s*\$_(?:GET|POST|REQUEST)\b)",
            re.IGNORECASE
        ),
        "msg": "任意文件上传：move_uploaded_file 目标路径含用户输入",
    },
    # 7. Nối chuỗi SQL + nối chuỗi $empire->query đặc trưng của EmpireCMS
    {
        "id": "CMS_SQL_QUERY",
        "regex": re.compile(
            r"(?:empire->query|empire->fetch|db->query|db->fetchAll)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "CMS SQL 注入：帝国/织梦 DB 对象拼接用户输入",
    },
    # 8. Đặc trưng của DedeCMS: nối chuỗi $dsql->ExecuteNoneQuery
    {
        "id": "DEDESQL",
        "regex": re.compile(
            r"dsql->(?:ExecuteNoneQuery|Execute|GetOne)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "织梦 DedeCMS SQL 注入：$dsql 拼接用户输入",
    },
    # 9. Đặc trưng của Discuz!: nối chuỗi DB::query
    {
        "id": "DISCUZSQL",
        "regex": re.compile(
            r"DB::query\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Discuz! SQL 注入：DB::query 拼接用户输入",
    },
    # 10. Đặc trưng của WordPress: nối chuỗi $wpdb->query
    {
        "id": "WPSQL",
        "regex": re.compile(
            r"wpdb->(?:query|get_results|get_var|get_row|get_col)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "WordPress SQL 注入：$wpdb->query/get_results 拼接用户输入",
    },
    # 11. Đặc trưng của PHPCMS: nối chuỗi $this->db->query / pc_base::load_model
    {
        "id": "PHPCMS_SQL",
        "regex": re.compile(
            r"(?:this->db->query|this->db->select|this->db->get_one)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "PHPCMS SQL 注入：$this->db->query/select 拼接用户输入",
    },
    # 12. Đặc trưng của Drupal: nối chuỗi db_query / db_select
    {
        "id": "DRUPAL_SQL",
        "regex": re.compile(
            r"(?:db_query|db_select|db_delete|db_update|db_insert|db_merge)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Drupal SQL 注入：db_query/db_select 拼接用户输入",
    },
    # 13. Đặc trưng của Joomla: nối chuỗi $db->setQuery / $db->loadResult
    {
        "id": "JOOMLA_SQL",
        "regex": re.compile(
            r"db->(?:setQuery|loadResult|loadObjectList|loadAssocList|loadRow)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Joomla SQL 注入：$db->setQuery/loadResult 拼接用户输入",
    },
    # 14. Đặc trưng của ThinkPHP: nối chuỗi Db::query / M()->query / $model->query
    {
        "id": "THINKPHP_SQL",
        "regex": re.compile(
            r"(?:Db::query|Db::execute|M\(\w+\)->query|model->query|model->execute)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "ThinkPHP SQL 注入：Db::query/M()->query 拼接用户输入",
    },
    # 15. Đặc trưng của CodeIgniter: nối chuỗi $this->db->query
    {
        "id": "CI_SQL",
        "regex": re.compile(
            r"this->db->query\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "CodeIgniter SQL 注入：$this->db->query 拼接用户输入",
    },
    # 16. Đặc trưng của Laravel: nối chuỗi DB::select / DB::statement (không dùng prepared statement)
    {
        "id": "LARAVEL_SQL",
        "regex": re.compile(
            r"DB::(?:select|statement|unprepared)\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Laravel SQL 注入：DB::select/statement/unprepared 拼接用户输入",
    },
    # 17. Đặc trưng của Yii: nối chuỗi Yii::$app->db->createCommand
    {
        "id": "YII_SQL",
        "regex": re.compile(
            r"db->createCommand\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Yii SQL 注入：createCommand 拼接用户输入",
    },
    # 18. Đặc trưng của Symfony: nối chuỗi $conn->executeQuery
    {
        "id": "SYMFONY_SQL",
        "regex": re.compile(
            r"conn->(?:executeQuery|executeUpdate|executeStatement)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Symfony SQL 注入：executeQuery 拼接用户输入",
    },
    # 19. Đặc trưng của Typecho: nối chuỗi $db->query / $db->fetchRow
    {
        "id": "TYPECHO_SQL",
        "regex": re.compile(
            r"db->(?:query|fetchRow|fetchALL)\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Typecho SQL 注入：$db->query/fetchRow 拼接用户输入",
    },
    # 20. Đặc trưng của Z-Blog: nối chuỗi $zbp->db->query
    {
        "id": "ZBLOG_SQL",
        "regex": re.compile(
            r"zbp->db->query\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Z-Blog SQL 注入：$zbp->db->query 拼接用户输入",
    },
    # 21. Đặc trưng của emlog: nối chuỗi $db->query / $db->fetch_array
    {
        "id": "EMLOG_SQL",
        "regex": re.compile(
            r"\bdb->(?:query|fetch_array|fetch_row|num_rows)\s*\(\s*"
            r"[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "emlog SQL 注入：$db->query 拼接用户输入",
    },
    # 22. PDO dùng chung: nối chuỗi $pdo->query / $pdo->exec (không dùng prepared statement)
    {
        "id": "PDO_SQL",
        "regex": re.compile(
            r"pdo->(?:query|exec)\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "PDO SQL 注入：$pdo->query/exec 拼接用户输入（应使用 prepare）",
    },
    # 23. mysqli dùng chung: nối chuỗi mysqli_query / $mysqli->query
    {
        "id": "MYSQLI_SQL",
        "regex": re.compile(
            r"(?:mysqli_query|mysqli->query)\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "mysqli SQL 注入：mysqli_query 拼接用户输入（应使用 bind_param）",
    },
    # 24. mysql dùng chung (đã lỗi thời): nối chuỗi mysql_query
    {
        "id": "MYSQL_DEPRECATED_SQL",
        "regex": re.compile(
            r"mysql_query\s*\(\s*[\"'].*?\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "mysql_query SQL 注入：已废弃 API + 拼接用户输入（极高风险）",
    },
    # === Rủi ro đặc thù của framework (không phải SQL injection) ===
    # 25. Lỗ hổng deserialization: unserialize + đầu vào người dùng (áp dụng cho mọi PHP framework)
    {
        "id": "DESERIALIZE",
        "regex": re.compile(
            r"unserialize\s*\(\s*(?:\$_(?:GET|POST|REQUEST|COOKIE)\b"
            r"|file_get_contents\s*\(\s*\$_)",
            re.IGNORECASE
        ),
        "msg": "反序列化漏洞：unserialize 用户输入，可能导致 RCE",
    },
    # 26. Template injection - ThinkPHP: display/assign/fetch + đầu vào người dùng
    {
        "id": "TP_TEMPLATE_INJECT",
        "regex": re.compile(
            r"(?:this->assign|this->display|this->fetch)\s*\([^)]{0,80}"
            r"\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "ThinkPHP 模板注入：assign/display/fetch 含用户输入",
    },
    # 27. Template injection - Twig/Symfony: render + đầu vào người dùng
    {
        "id": "TWIG_INJECT",
        "regex": re.compile(
            r"(?:render|renderView|Twig::render)\s*\([^)]{0,80}"
            r"\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Twig 模板注入：render 含用户输入",
    },
    # 28. Template injection - Blade/Laravel: Blade::compileString + đầu vào người dùng
    {
        "id": "BLADE_INJECT",
        "regex": re.compile(
            r"Blade::compileString\s*\([^)]{0,80}\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Laravel Blade 模板注入：compileString 含用户输入",
    },
    # 29. SSRF: file_get_contents/curl_exec + URL đầu vào người dùng
    {
        "id": "SSRF",
        "regex": re.compile(
            r"(?:file_get_contents|curl_exec|fopen|readfile)\s*\(\s*"
            r"(?:\$_(?:GET|POST|REQUEST)\b"
            r"|\$[a-z_]\w*\s*\.\s*\$_(?:GET|POST|REQUEST)\b)",
            re.IGNORECASE
        ),
        "msg": "SSRF/任意文件读取：file_get_contents/curl_exec 含用户输入",
    },
    # 30. XXE: simplexml_load_string/DOMDocument + đầu vào người dùng
    {
        "id": "XXE",
        "regex": re.compile(
            r"(?:simplexml_load_string|DOMDocument|XMLReader|xml_parse)\s*\(\s*"
            r"(?:\$_(?:GET|POST|REQUEST)\b"
            r"|\$[a-z_]\w*\s*\.\s*\$_(?:GET|POST|REQUEST)\b)",
            re.IGNORECASE
        ),
        "msg": "XXE 漏洞：XML 解析器含用户输入，可能读取服务器文件",
    },
    # 31. Thực thi mã: modifier /e của preg_replace (PHP < 7)
    {
        "id": "PREG_E_EXEC",
        "regex": re.compile(
            # e giới hạn trong nhóm modifier của chuỗi pattern `/.../` (`/a/e`, `/foo/imsxe`);
            # Chuỗi thay thế ở tham số thứ hai không tham gia khớp mẫu, loại bỏ cảnh báo giả từ các chuỗi kết thúc bằng e như `'value'/'name'`.
            r"preg_replace\s*\(\s*['\"][^'\"]*/[^'\"]*/[imsxUe]*e[imsxUe]*['\"]\s*,",
            re.IGNORECASE
        ),
        "msg": "代码执行：preg_replace 使用 /e 修饰符（PHP<7 代码执行）",
    },
    # 32. Thực thi mã: create_function (PHP < 8, đã lỗi thời)
    {
        "id": "CREATE_FUNCTION",
        "regex": re.compile(
            r"create_function\s*\(",
            re.IGNORECASE
        ),
        "msg": "代码执行：create_function 已废弃（PHP 8+ 移除），存在注入风险",
    },
    # 33. Đặc thù ThinkPHP: hàm I() không lọc được đưa thẳng vào SQL
    {
        "id": "TP_I_SQL",
        "regex": re.compile(
            r"(?:empire->query|db->query|Db::query)\s*\([^)]{0,80}"
            r"\bI\(['\"](?:get|post|request|param)\.",
            re.IGNORECASE
        ),
        "msg": "ThinkPHP SQL 注入：I() 函数结果直接入 SQL（需 where 条件绑定）",
    },
    # 34. Đặc thù Laravel: Artisan::call + đầu vào người dùng (command injection)
    {
        "id": "ARTISAN_INJECT",
        "regex": re.compile(
            r"Artisan::call\s*\([^)]{0,80}\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "Laravel 命令注入：Artisan::call 含用户输入",
    },
    # 35. Đặc thù CodeIgniter: $this->load->view + tên template từ đầu vào người dùng
    {
        "id": "CI_VIEW_INJECT",
        "regex": re.compile(
            r"this->load->view\s*\(\s*\$_(?:GET|POST|REQUEST)\b",
            re.IGNORECASE
        ),
        "msg": "CodeIgniter 模板注入：load->view 含用户输入模板名",
    },
    # 36. Đặc thù Yii: unserialize + đầu vào người dùng (lỗ hổng deserialization phổ biến trên Yii)
    {
        "id": "YII_DESERIALIZE",
        "regex": re.compile(
            r"unserialize\s*\(\s*(?:\$request->(?:get|post|body)\b"
            r"|\$_(?:GET|POST|REQUEST)\b)",
            re.IGNORECASE
        ),
        "msg": "Yii 反序列化漏洞：unserialize 用户输入",
    },
    # 37. Ghi tệp + đường dẫn từ đầu vào người dùng (ghi tệp tùy ý)
    {
        "id": "FILE_WRITE",
        "regex": re.compile(
            r"(?:file_put_contents|fwrite|fputs)\s*\(\s*"
            r"(?:\$_(?:GET|POST|REQUEST)\b"
            r"|\$[a-z_]\w*\s*\.\s*\$_(?:GET|POST|REQUEST)\b)",
            re.IGNORECASE
        ),
        "msg": "任意文件写入：file_put_contents/fwrite 路径含用户输入",
    },
]

# Regex hàm an toàn (dùng để lọc cảnh báo giả)
SAFE_RE = re.compile("|".join(SAFE_FUNC), re.IGNORECASE)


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

    path = os.path.abspath(path)  # Khi CWD không khớp với công cụ thì open sẽ thất bại ⇒ âm thầm bỏ sót toàn bộ bộ quy tắc
    if not path.lower().endswith(TARGET_EXT):
        return 0

    text = LC.read_source_text(path)
    if text is None:
        return 0

    # Tách bỏ comment khối dùng nguồn đơn ledger_common (đồng bộ chuẩn với precheck / sql_injection_check / select_star
    # ): cách cài đặt cũ chỉ bỏ qua dòng bắt đầu bằng `/*`, `*`, nên dòng giữa `/* ... */` không bắt đầu bằng `*` sẽ bị coi như
    # mã thật ⇒ ví dụ đã comment (như `include($_GET['page'])`) bị báo nhầm mức độ nguy hiểm cao cho CMS.
    scan_lines = LC.strip_block_comments(text)

    # Theo dõi vết biến trung gian (taint tracking): thu thập các biến được gán đầu vào người dùng để phát hiện LFI xuyên dòng
    #   $page = $_GET['page']; include($page);
    taint_assign_re = re.compile(
        r"\$([A-Za-z_]\w*)\s*=\s*"
        r"(?:\$_(?:GET|POST|REQUEST|COOKIE)\b"
        r"|\$[A-Za-z_]\w*\s*\.\s*\$_(?:GET|POST|REQUEST|COOKIE)\b)",
        re.IGNORECASE,
    )
    tainted_vars = set()
    for _i, line in scan_lines:
        for m in taint_assign_re.finditer(line):
            tainted_vars.add(m.group(1))

    hits = []
    for i, line in scan_lines:
        # Bỏ qua dòng comment (comment khối đã được nguồn đơn tách bỏ, ở đây chỉ xử lý comment đơn dòng và *) còn sót)
        stripped = line.strip()
        if stripped.startswith("//") or stripped.startswith("#"):
            continue
        if stripped.startswith("/*") or stripped.startswith("*"):
            continue

        # Bỏ qua dòng chứa hàm an toàn
        if SAFE_RE.search(line):
            continue

        for pat in PATTERNS:
            if pat["regex"].search(line):
                hits.append((i, pat["id"], pat["msg"], stripped[:120]))
                break  # Mỗi dòng chỉ báo một lần (tránh các quy tắc trùng ngữ nghĩa cảnh báo lặp lại và làm tăng ảo số lượng)

    # LFI qua biến trung gian: tham số của include/require là biến đã được gán giá trị từ dữ liệu đầu vào của người dùng
    if tainted_vars:
        inter_include_re = re.compile(
            r"(?:include|require|include_once|require_once)\s*\(?\s*"
            r"\$(" + "|".join(re.escape(v) for v in sorted(tainted_vars, key=len, reverse=True)) + r")\b",
            re.IGNORECASE,
        )
        for i, line in scan_lines:
            stripped = line.strip()
            if stripped.startswith("//") or stripped.startswith("#"):
                continue
            if stripped.startswith("/*") or stripped.startswith("*"):
                continue
            if SAFE_RE.search(line):
                continue
            if inter_include_re.search(line):
                hits.append((i, "FILE_INCLUDE",
                    "文件包含漏洞：include/require 使用被用户输入赋值过的中间变量，可能导致 LFI/RFI",
                    stripped[:120]))

    if not hits:
        return 0

    lines = ["[CMS-RISK] 检测到 %d 处 CMS 高危风险 (%s):" % (len(hits), path)]
    for line_no, risk_id, msg, code in hits[:20]:
        lines.append("  L%d [%s] %s" % (line_no, risk_id, msg))
        lines.append("    > %s" % code)
    if len(hits) > 20:
        lines.append("  ... 还有 %d 处" % (len(hits) - 20))
    lines.append("[CMS-RISK] 建议使用预处理语句/参数绑定/转义函数修复")
    LC.emit_context(lines)  # Quy ước truyền tải PostToolUse: stdout chỉ xuất JSON (print thuần sẽ không truyền lại cho Agent)
    return 0


if __name__ == "__main__":
    sys.exit(main())
