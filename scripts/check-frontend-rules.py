#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""前端结构与样式规则检查（不依赖 Node 依赖，CI 与本地可直接跑）。

规则（见 ai/conventions.md「前端」）：
  1. 表格单元格里有两个及以上可点击元素（RouterLink / button / a）时，
     必须放在 `.row-actions` 容器（td 自身或内部元素带该 class），由容器统一设置间距。
  2. `frontend/src/style.css` 必须定义 `.row-actions` 且包含 `gap`，保证操作之间不紧贴。

用法：python scripts/check-frontend-rules.py   （有问题退出码 1）
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC = os.path.join(ROOT, "frontend", "src")

TD_RE = re.compile(r"<td\b([^>]*)>(.*?)</td>", re.S)
INTERACTIVE_RE = re.compile(r"<(?:RouterLink|router-link|button|a)\b", re.I)
ROW_ACTIONS_CSS_RE = re.compile(r"\.row-actions\s*\{[^}]*\b(?:gap|margin-left)\s*:[^}]*\}", re.S)


def check_views():
    errors = []
    for base, dirs, files in os.walk(SRC):
        dirs[:] = [d for d in dirs if d not in {"node_modules", "dist"}]
        for name in sorted(files):
            if not name.endswith(".vue"):
                continue
            path = os.path.join(base, name)
            rel = os.path.relpath(path, ROOT).replace("\\", "/")
            with open(path, encoding="utf-8") as f:
                text = f.read()
            for m in TD_RE.finditer(text):
                attrs, inner = m.group(1), m.group(2)
                if len(INTERACTIVE_RE.findall(inner)) < 2:
                    continue
                if "row-actions" in attrs or "row-actions" in inner:
                    continue
                line = text[: m.start()].count("\n") + 1
                snippet = re.sub(r"\s+", " ", inner).strip()[:80]
                errors.append(
                    "%s:%d 单元格内有多个可点击元素但未使用 .row-actions 容器：%s"
                    % (rel, line, snippet)
                )
    return errors


def check_css():
    path = os.path.join(SRC, "style.css")
    if not os.path.isfile(path):
        return ["frontend/src/style.css 不存在"]
    with open(path, encoding="utf-8") as f:
        css = f.read()
    if not ROW_ACTIONS_CSS_RE.search(css):
        return ["frontend/src/style.css 缺少 .row-actions 的间距定义（需包含 gap，如 display:flex; gap:8px）"]
    return []


def main():
    errors = check_views() + check_css()
    if errors:
        for e in errors:
            print("ERROR: " + e)
        print("frontend rules check failed: %d 个问题" % len(errors))
        return 1
    print("frontend rules OK: 操作列容器与 .row-actions 间距检查通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
