#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Copyright (C) 2026 智慧&半岛 · https://www.ebandao.cn
# SPDX-License-Identifier: GPL-3.0-or-later
# Tệp này là một phần của dev-expert (编程专家.Skill): có thể phân phối lại và sửa đổi theo GPL-3.0-or-later,
# nhưng KHÔNG đi kèm bất kỳ bảo đảm nào; xem toàn văn điều khoản tại LICENSE.txt ở thư mục gốc gói hoặc https://www.gnu.org/licenses/.
"""PostToolUse hook (GLOBAL): Nhắc quét lỗ hổng bảo mật sau khi thay đổi dependency.

Khi phát hiện tệp kê khai dependency bị chỉnh sửa, xuất gợi ý lệnh quét lỗ hổng của trình quản lý gói tương ứng,
giúp AI chủ động kiểm tra các lỗ hổng đã biết sau khi cài đặt/cập nhật dependency (npm audit / pip-audit / composer audit).

Các tệp kích hoạt:
  - package.json / package-lock.json → npm audit
  - requirements.txt / Pipfile / pyproject.toml → pip-audit
  - composer.json / composer.lock → composer audit
  - go.mod / go.sum → govulncheck
  - pom.xml → mvn org.owasp:dependency-check-maven:check
  - build.gradle / build.gradle.kts / gradle.lockfile → ./gradlew dependencyCheckAnalyze
  - Gemfile / Gemfile.lock → bundle audit

Đầu ra là thông tin gợi ý (exit 0), không chặn thực thi; AI cần dựa vào gợi ý để quyết định có chạy quét hay không.
"""
import sys
import os

_HOOKS_DIR = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _HOOKS_DIR)
import ledger_common as LC  # noqa: E402

# Ánh xạ tệp dependency → lệnh quét
DEP_FILES = {
    "package.json": "npm audit --audit-level=moderate",
    "package-lock.json": "npm audit --audit-level=moderate",
    "yarn.lock": "yarn audit --level moderate",
    "pnpm-lock.yaml": "pnpm audit --audit-level moderate",
    "requirements.txt": "pip-audit -r requirements.txt",
    "pipfile": "pip-audit",
    "pipfile.lock": "pip-audit",
    "pyproject.toml": "pip-audit",
    "poetry.lock": "pip-audit",
    "composer.json": "composer audit",
    "composer.lock": "composer audit",
    "go.mod": "govulncheck ./...",
    "go.sum": "govulncheck ./...",
    "pom.xml": "mvn org.owasp:dependency-check-maven:check",
    "build.gradle": "./gradlew dependencyCheckAnalyze",
    "build.gradle.kts": "./gradlew dependencyCheckAnalyze",
    "gradle.lockfile": "./gradlew dependencyCheckAnalyze",
    "gemfile": "bundle audit check",
    "gemfile.lock": "bundle audit check",
}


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

    basename = os.path.basename(path).lower()
    scan_cmd = DEP_FILES.get(basename)
    if not scan_cmd:
        return 0

    LC.emit_context(["[DEP-SCAN] 检测到依赖文件变更: %s" % basename,
                     "建议执行漏洞扫描: %s" % scan_cmd,
                     "若存在已知漏洞，应在交付前在「已知限制/未验证项」中披露。"])
    return 0


if __name__ == "__main__":
    sys.exit(main())
