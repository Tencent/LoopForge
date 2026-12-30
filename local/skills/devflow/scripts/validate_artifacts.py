#!/usr/bin/env python3
import argparse
import json
import re
from pathlib import Path
from typing import Dict, List, Optional, Tuple

from template_registry import ARTIFACTS, required_artifacts


SKILL_ROOT = Path(__file__).resolve().parent.parent
CONTRACT: Dict[str, List[List[str]]] = {
    relative: spec["content_concepts"] for relative, spec in ARTIFACTS.items()
}
DEFAULTS = json.loads((SKILL_ROOT / "config/workflow.json").read_text(encoding="utf-8"))
PLACEHOLDER_PATTERN = re.compile(
    r"^(?:tbd|todo|fixme|placeholder|待补充|待完善|待定)(?:\s*[:：-].*)?$",
    re.IGNORECASE,
)
TEMPLATE_SLOT_PATTERN = re.compile(r"\{\{[^{}]+\}\}")


def markdown_headings(text: str) -> List[Tuple[int, int, int, str]]:
    matches = []
    fence_char = None
    fence_length = 0
    offset = 0
    for line in text.splitlines(keepends=True):
        fence = re.match(r"^\s{0,3}(`{3,}|~{3,})", line)
        if fence:
            marker = fence.group(1)
            if fence_char is None:
                fence_char = marker[0]
                fence_length = len(marker)
            elif marker[0] == fence_char and len(marker) >= fence_length:
                fence_char = None
                fence_length = 0
            offset += len(line)
            continue
        if fence_char is None:
            heading = re.match(r"^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*(?:\r?\n)?$", line)
            if heading:
                matches.append((offset, offset + len(line.rstrip("\r\n")), len(heading.group(1)), heading.group(2).strip()))
        offset += len(line)
    return matches


def sections(text: str) -> List[Tuple[str, str]]:
    matches = markdown_headings(text)
    result = []
    for index, match in enumerate(matches):
        start, content_start, level, title = match
        end = len(text)
        for following in matches[index + 1:]:
            if following[2] <= level:
                end = following[0]
                break
        result.append((title.lower(), text[content_start:end].strip()))
    return result


def normalize_heading(value: str) -> str:
    value = re.sub(r"^\s*(?:\d+(?:\.\d+)*[.)、]?|[（(]?[一二三四五六七八九十]+[）)、.])\s*", "", value)
    value = re.sub(r"[()（）\[\]【】{}]", " ", value)
    value = re.sub(r"\s*(?:/|&|、|和|与|及|:|：|—|–|-)+\s*", " ", value)
    return re.sub(r"\s+", " ", value.strip().lower())


def heading_matches(heading: str, alias: str) -> bool:
    heading = normalize_heading(heading)
    alias = normalize_heading(alias)
    return heading == alias or bool(re.search(rf"(?:^|\s){re.escape(alias)}(?:$|\s)", heading))


def find_section(items: List[Tuple[str, str]], aliases: List[str]) -> Optional[Tuple[str, str]]:
    return next((item for item in items if any(heading_matches(item[0], alias) for alias in aliases)), None)


def is_placeholder(body: str) -> bool:
    normalized = re.sub(r"^[\s`*_#>-]+|[\s`*_#-]+$", "", body.strip())
    if not normalized:
        return True
    lines = [re.sub(r"^[\s`*_#>-]+|[\s`*_#-]+$", "", line) for line in normalized.splitlines()]
    meaningful = [line for line in lines if line]
    return bool(meaningful) and all(PLACEHOLDER_PATTERN.fullmatch(line) for line in meaningful)


def review_passed(verdict: str) -> bool:
    # Markdown emphasis must not separate a negation from its verdict.
    body = " ".join(re.sub(r"[*`]|__", "", verdict.lower()).split())
    if not re.search(
        r"\b(?:pass(?:ed|ing)?|approved?|lgtm|(?:no|zero|0) blockers?|(?:no|zero|0) blocking (?:issues?|findings?))\b"
        r"|通过|批准|合入|合并|无阻断|没有阻断|不存在阻断",
        body,
    ):
        return False
    # Strip only known negated findings: they describe what is absent and must
    # not trigger the failure keywords below. A separate negated approval,
    # rejection or remaining failure still rejects.
    remaining = re.sub(
        r"(?:无|没有|不存在|未发现)\s*(?:阻断|阻塞|失败)(?:性|的)?(?:问题|项|测试|用例)?"
        r"|\b(?:no|zero|0|without)\s+(?:any\s+)?(?:remaining\s+)?"
        r"(?:failed tests?|tests? failed|failing tests?|tests? failing|(?:test )?failures?"
        r"|failed checks?|blockers?|blocking (?:issues?|findings?|problems?)|pending (?:changes|rework))\b",
        " ",
        body,
    )
    return not re.search(
        # Chinese negated approvals/verdicts and blocking failures.
        r"(?:无法|没能|没有|没|未|不|暂(?:时)?(?:不|未|缓)|拒绝|禁止|严禁)"
        r"(?:能|曾|可|以|予|予以|获得?|获|有|应|建议|同意|允许|准|得|够|宜|合适|适合)?\s*"
        r"(?:通过|批准|合入|合并)"
        r"|(?:未|不|没有|没能)(?:达到|满足|符合)\s*[^\s，。；;,.!?！？]{0,8}?(?:标准|条件|要求)"
        r"|(?:修改|返工|整改)\s*(?:后|再)(?:重新|再)?\s*(?:审查|复审|评审|提交|合入|合并|通过)"
        r"|打回|驳回|否决|退回修改"
        r"|(?:仍)?(?:有|存在)阻断"
        # English negated verdicts, failures and blocking findings.
        r"|\b(?:fail(?:s|ed|ing|ures?)?|reject(?:ed|s)?|unapproved"
        r"|changes requested|request(?:ed|ing|s)? changes|needs? (?:more )?(?:work|rework|changes)|pending (?:changes|rework))\b"
        r"|\b(?:not|never|cannot|can['’]t|\w+n['’]t)\s+"
        r"(?:(?:yet|been|be|a|an|ready|to|fully|completely|currently)\s+){0,3}"
        r"(?:approved?|pass(?:ed|ing)?|lgtm|merge[ds]?)\b"
        r"|\b(?:approval|merge)\s+(?:was\s+|is\s+|has\s+)?not\s+(?:been\s+)?(?:granted|given|approved?)\b"
        r"|\b(?:blockers?|blocking (?:issues?|findings?))\s+(?:remains?|remain|found|present|exist)\b",
        remaining,
    )


def validate_file(path: Path, relative: str) -> List[str]:
    errors = []
    if not path.is_file():
        return [f"{relative}: missing file"]
    text = path.read_text(encoding="utf-8").strip()
    if not text:
        return [f"{relative}: empty file"]
    items = sections(text)
    slots = TEMPLATE_SLOT_PATTERN.findall(text)
    if slots:
        errors.append(f"{relative}: 仍有 {len(slots)} 个模板占位项未填写")
    substantive = re.sub(r"[#*_`>\s\-]+", "", text)
    if len(substantive) < 40:
        errors.append(f"{relative}: report has too little substantive content")
    for aliases in CONTRACT.get(relative, []):
        found = find_section(items, aliases)
        label = aliases[0]
        if not found:
            errors.append(f"{relative}: 缺少必要章节：{label}")
            continue
        if is_placeholder(found[1]):
            errors.append(f"{relative}: 模板内容为空或仍是占位内容：{label}")
    if relative == "03-code/review-report.md":
        verdict = find_section(items, ["verdict", "审查结论"])
        if verdict is None:
            errors.append(f"{relative}: review verdict is required")
        elif not is_placeholder(verdict[1]) and not review_passed(verdict[1]):
            errors.append(f"{relative}: 审查结论必须明确表示通过")
    if relative in {"01-solo/solo-report.md", "03-code/change-report.md"}:
        api_docs = find_section(items, ["API 接口文档", "api documentation"])
        if api_docs is not None and not is_placeholder(api_docs[1]):
            body = api_docs[1].strip()
            no_change = re.search(r"无\s*(?:HTTP\s*)?(?:API\s*)?接口变动|no api changes?", body, re.IGNORECASE)
            if not no_change:
                expected = (
                    "01-solo/api-docs.md"
                    if relative == "01-solo/solo-report.md"
                    else "03-code/api-docs.md"
                )
                if expected not in re.findall(r"`([^`]+)`", body):
                    errors.append(f"{relative}: 有接口变动时必须记录已生成 `{expected}`")
                else:
                    target = path.parents[1] / expected
                    if not target.is_file() or not target.read_text(encoding="utf-8").strip():
                        errors.append(f"{relative}: API 接口文档不存在或为空：{expected}")
                    else:
                        errors.extend(validate_file(target, expected))
    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description="Validate DevFlow report contents")
    parser.add_argument("artifact_root", type=Path)
    parser.add_argument("--path", choices=sorted(CONTRACT), action="append")
    args = parser.parse_args()
    if args.path:
        selected = args.path
    else:
        state_path = args.artifact_root / "workflow-state.json"
        if state_path.is_file():
            state = json.loads(state_path.read_text(encoding="utf-8"))
            route = state.get("route")
            known_stages = {item["stage"] for item in ARTIFACTS.values()}
            if not isinstance(route, list) or any(stage not in known_stages for stage in route):
                print("ERROR:\n- workflow-state.json: invalid route")
                return 1
            selected = [
                relative
                for stage in route
                for relative in required_artifacts(
                    stage, bool(state.get("requires_design_artifacts", False))
                )
            ]
        else:
            print("ERROR:\n- workflow-state.json is required when --path is omitted")
            return 1
    errors = []
    for relative in selected:
        errors.extend(validate_file(args.artifact_root / relative, relative))
    if errors:
        print("ERROR:\n- " + "\n- ".join(errors))
        return 1
    print(f"OK: validated {len(selected)} artifact reports")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
