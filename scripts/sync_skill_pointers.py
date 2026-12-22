#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""校验 / 修复各 AI 工具目录下的技能指针，使其与唯一技能源 ai/skills 一致。

为什么需要：不同工具只从固定目录加载技能（如 Claude Code 读 .claude/skills/、
CodeBuddy 读 .codebuddy/skills/、Codex 读 .agents/skills/）。本仓库只在 ai/skills/
维护技能正文，其它工具目录里放**指针**（frontmatter + 指向正文的说明），不存副本。
指针的 frontmatter 复制了 name/description（工具靠它列技能），所以改了技能的
description 或增删技能后要跑一次本脚本。

用法：
  python scripts/sync_skill_pointers.py           # 只检查，不一致时退出码 1
  python scripts/sync_skill_pointers.py --fix     # 刷新指针、补缺失、清理已删除技能的指针
"""
import argparse
import os
import shutil
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC = os.path.join(ROOT, "ai", "skills")
TOOL_DIRS = [".claude", ".agents", ".codebuddy", ".qoder", ".workbuddy"]
POINTER_MARK = "唯一来源是 `ai/skills/`"


def read_frontmatter(path):
    """返回 (name, description)；description 支持单行与 | / > 块。"""
    with open(path, encoding="utf-8") as f:
        lines = f.read().splitlines()
    if not lines or lines[0].strip() != "---":
        raise ValueError("缺少 YAML frontmatter（首行应为 ---）")
    fields = {}
    i = 1
    while i < len(lines):
        line = lines[i]
        if line.strip() == "---":
            break
        if ":" in line and not line.startswith((" ", "\t")):
            key, _, val = line.partition(":")
            val = val.strip()
            if val in ("|", ">", "|-", ">-"):
                block = []
                i += 1
                while i < len(lines) and (lines[i].startswith(" ") or not lines[i].strip()):
                    block.append(lines[i].strip())
                    i += 1
                fields[key.strip()] = " ".join(b for b in block if b)
                continue
            fields[key.strip()] = val.strip("'\"")
        i += 1
    return fields.get("name", ""), fields.get("description", "")


def load_skills():
    if not os.path.isdir(SRC):
        raise SystemExit("技能源目录不存在: %s" % SRC)
    skills = {}
    for entry in sorted(os.listdir(SRC)):
        skill_dir = os.path.join(SRC, entry)
        skill_md = os.path.join(skill_dir, "SKILL.md")
        if not os.path.isdir(skill_dir) or not os.path.isfile(skill_md):
            continue
        name, desc = read_frontmatter(skill_md)
        if not name or not desc:
            raise SystemExit("技能 %s 的 frontmatter 缺少 name 或 description" % entry)
        skills[entry] = (name, desc)
    return skills


def pointer_text(dirname, name, desc):
    return (
        "---\n"
        "name: %s\n"
        "description: %s\n"
        "---\n\n"
        "# 指针：本技能主体在 `ai/skills/%s/`\n\n"
        "本仓库所有 AI 工具共用的技能唯一来源是 `ai/skills/`，本目录不维护内容副本（多副本必然漂移）。\n\n"
        "使用本技能前，先完整读取 `ai/skills/%s/SKILL.md` 及其配套文件（scripts/、references/、assets/），"
        "一切以 `ai/skills/` 下的内容为准。\n" % (name, desc, dirname, dirname)
    )


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--fix", action="store_true", help="写入/刷新指针并清理过期指针")
    args = ap.parse_args()

    skills = load_skills()
    problems = []
    changed = 0

    for tool in TOOL_DIRS:
        skills_root = os.path.join(ROOT, tool, "skills")
        # 1) 每个技能都要有指针，且内容最新
        for dirname, (name, desc) in skills.items():
            target_dir = os.path.join(skills_root, dirname)
            target = os.path.join(target_dir, "SKILL.md")
            want = pointer_text(dirname, name, desc)
            current = None
            if os.path.isfile(target):
                with open(target, encoding="utf-8") as f:
                    current = f.read()
            if current == want:
                continue
            problems.append("%s/skills/%s/SKILL.md %s" % (tool, dirname, "缺失" if current is None else "过期"))
            if args.fix:
                os.makedirs(target_dir, exist_ok=True)
                with open(target, "w", encoding="utf-8", newline="\n") as f:
                    f.write(want)
                changed += 1

        # 2) 工具目录里不能有 ai/skills 已不存在的技能指针
        if os.path.isdir(skills_root):
            for entry in sorted(os.listdir(skills_root)):
                entry_dir = os.path.join(skills_root, entry)
                pointer = os.path.join(entry_dir, "SKILL.md")
                if entry in skills or not os.path.isdir(entry_dir) or not os.path.isfile(pointer):
                    continue
                with open(pointer, encoding="utf-8") as f:
                    content = f.read()
                if POINTER_MARK not in content:
                    problems.append("%s/skills/%s 不在 ai/skills 中且不是本脚本生成的指针，请人工确认" % (tool, entry))
                    continue
                problems.append("%s/skills/%s/SKILL.md 过期指针（技能已不存在）" % (tool, entry))
                if args.fix:
                    shutil.rmtree(entry_dir)
                    changed += 1

    if problems:
        for p in problems:
            print("[问题] " + p)
        if args.fix:
            print("已修复 %d 处；重新运行检查确认" % changed)
            return 0
        print("运行 `python scripts/sync_skill_pointers.py --fix` 修复")
        return 1

    print("[OK] %d 个技能 × %d 个工具目录指针一致" % (len(skills), len(TOOL_DIRS)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
