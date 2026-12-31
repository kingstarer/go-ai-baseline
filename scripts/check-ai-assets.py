#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""仓库自检：开源基线在提交/发布前必须干净且自洽。

检查项：
  1. 脱敏：检查内网地址、个人路径、凭据及额外敏感词（AI_ASSET_FORBIDDEN_WORDS，逗号分隔）。
  2. 技能：ai/skills/<name>/SKILL.md 必须有 frontmatter 的 name + description，name 与目录一致。
  3. 技能指针：.claude/.agents/.codebuddy/.qoder/.workbuddy 下的指针与 ai/skills 同步。
  4. 知识卡：ai/knowledge/INDEX.md 登记的卡片与目录内 *.md 一一对应。
  5. Markdown 相对链接：指向的文件/目录必须存在。
  6. 迁移脚本：V{版本}__{描述}.sql 命名合法、版本不重复、含 V1 基线。
  7. ADR：docs/adr/NNNN-*.md 都在 docs/adr/README.md 登记。

用法：python scripts/check-ai-assets.py   （有问题退出码 1）
"""
import os
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sync_skill_pointers import TOOL_DIRS, load_skills, pointer_text  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SKIP_DIRS = {".git", "node_modules", "dist", "__pycache__", "temp", ".idea", ".vscode"}
# 内网 IPv4 固定扫描；项目专有敏感词放环境变量，避免把内部词写进公开仓库。
PRIVATE_IP_RE = re.compile(
    r"\b(?:10\.\d{1,3}\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3}|172\.(?:1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3})\b"
)
EXTRA_WORDS = [w.strip() for w in os.environ.get("AI_ASSET_FORBIDDEN_WORDS", "").split(",") if w.strip()]
FORBIDDEN_RE = [
    ("内网地址", PRIVATE_IP_RE),
    ("本机目录", re.compile(r"(?i)(?:[a-z]:[\\/]+(?:users|code|worktrees?|documents and settings)[\\/]+|/(?:home|Users)/[\w.-]+/)")),
    ("含口令的连接串", re.compile(r"(?i)\b[a-z][\w+.-]*://[^/\s:@]+:[^/\s@]+@")),
    ("私钥", re.compile(r"-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----")),
    ("令牌", re.compile(r"\b(?:gh[pousr]_|github_pat_|sk-|Bearer\s+)[a-zA-Z0-9_.-]{16,}")),
    ("明文凭据", re.compile(r'''(?i)\b(?:\w+_)?(?:password|passwd|token|secret)["']?\s*[:=]\s*["'][a-z0-9+/_-]{6,}["']''')),
    ("明文配置", re.compile(r"(?i)^\s*(?:export\s+)?(?:\w+_)?(?:password|passwd|token|secret)\s*[:=]\s*[a-z0-9+/_-]{6,}\s*$")),
    ("邮箱", re.compile(r"(?i)\b[\w.%+-]+@(?![\w.-]+\.invalid\b|example\.(?:com|net|org)\b)[\w.-]+\.[a-z]{2,}\b")),
]
FORBIDDEN_RE.extend(("自定义敏感词", re.compile(re.escape(w), re.I)) for w in EXTRA_WORDS)

errors = []
oks = []


def ok(msg):
    oks.append(msg)


def err(msg):
    errors.append(msg)


def walk_files():
    # 包含未跟踪源码，也覆盖已跟踪但后来被忽略的文件。源码归档可以脱离 Git 自检。
    if os.path.exists(os.path.join(ROOT, ".git")):
        names = subprocess.check_output(
            ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"], cwd=ROOT
        )
        for entry in names.decode("utf-8").split(chr(0)):
            path = os.path.join(ROOT, entry)
            if entry and os.path.isfile(path):
                yield path
        return
    for base, dirs, files in os.walk(ROOT):
        dirs[:] = [d for d in dirs if d not in SKIP_DIRS]
        for name in files:
            path = os.path.join(base, name)
            if name in (".env", "AGENTS.local.md") or rel(path).startswith("tools/bugctl/data/"):
                continue
            yield path


def rel(path):
    return os.path.relpath(path, ROOT).replace("\\", "/")


def check_forbidden():
    hits = 0
    for path in walk_files():
        r = rel(path)
        try:
            with open(path, encoding="utf-8") as f:
                lines = f.read().splitlines()
        except UnicodeDecodeError:
            continue  # 仅检查 UTF-8 文本。
        except OSError:
            err("%s 无法读取" % r)
            continue
        for i, ln in enumerate(lines):
            for category, pattern in FORBIDDEN_RE:
                if category == "明文配置" and not path.endswith((".yaml", ".yml", ".ini", ".conf", ".example", ".env", ".sh")):
                    continue
                if pattern.search(ln):
                    err("%s:%d 疑似%s" % (r, i + 1, category))
                    hits += 1
    if hits == 0:
        ok("敏感词扫描通过")


def check_skills():
    skills = load_skills()
    for name in skills:
        skill_md = os.path.join(ROOT, "ai", "skills", name, "SKILL.md")
        fm_name, fm_desc = skills[name]
        if fm_name.lower() != name.lower():
            err("ai/skills/%s/SKILL.md frontmatter name=%r 与目录名不一致" % (name, fm_name))
        if len(fm_desc.strip()) < 10:
            err("ai/skills/%s/SKILL.md description 过短" % name)
        if not os.path.isfile(skill_md):
            err("ai/skills/%s 缺少 SKILL.md" % name)
    ok("技能 frontmatter 检查通过（%d 个）" % len(skills))

    # 指针一致性
    bad = 0
    for tool in TOOL_DIRS:
        skills_root = os.path.join(ROOT, tool, "skills")
        for name, (fm_name, fm_desc) in skills.items():
            target = os.path.join(skills_root, name, "SKILL.md")
            want = pointer_text(name, fm_name, fm_desc)
            if not os.path.isfile(target):
                err("%s/skills/%s/SKILL.md 缺失，运行 sync_skill_pointers.py --fix" % (tool, name))
                bad += 1
                continue
            with open(target, encoding="utf-8") as f:
                if f.read() != want:
                    err("%s/skills/%s/SKILL.md 与 ai/skills 不同步，运行 sync_skill_pointers.py --fix" % (tool, name))
                    bad += 1
        if os.path.isdir(skills_root):
            for entry in os.listdir(skills_root):
                if entry not in skills:
                    err("%s/skills/%s 在 ai/skills 中不存在（过期指针？）" % (tool, entry))
                    bad += 1
    if bad == 0:
        ok("技能指针一致（%d 个技能 × %d 个工具目录）" % (len(skills), len(TOOL_DIRS)))


def check_knowledge():
    kdir = os.path.join(ROOT, "ai", "knowledge")
    index = os.path.join(kdir, "INDEX.md")
    if not os.path.isfile(index):
        err("ai/knowledge/INDEX.md 不存在")
        return
    files = {n for n in os.listdir(kdir) if n.endswith(".md") and n != "INDEX.md"}
    with open(index, encoding="utf-8") as f:
        lines = f.read().splitlines()
    indexed = set()
    for ln in lines:
        m = re.match(r"^\|[^|]+\|\s*([A-Za-z0-9_.\-]+\.md)\s*\|", ln)
        if m and m.group(1) != "INDEX.md":
            indexed.add(m.group(1))
    for n in sorted(indexed - files):
        err("ai/knowledge/INDEX.md 登记了不存在的卡片 %s" % n)
    for n in sorted(files - indexed):
        err("ai/knowledge/%s 未在 INDEX.md 登记" % n)
    if indexed == files:
        ok("知识卡与 INDEX 一一对应（%d 张）" % len(files))


def iter_markdown():
    for path in walk_files():
        if path.endswith(".md") and not rel(path).startswith(".claude/") and ".agents/" not in path \
                and ".codebuddy/" not in path and ".qoder/" not in path and ".workbuddy/" not in path:
            yield path


def check_links():
    bad = 0
    pattern = re.compile(r"\[[^\]]*\]\(([^)]+)\)")
    for path in iter_markdown():
        with open(path, encoding="utf-8") as f:
            text = f.read()
        # 去掉代码块，避免把示例里的括号当链接
        text = re.sub(r"```.*?```", "", text, flags=re.S)
        for i, line in enumerate(text.splitlines()):
            for m in pattern.finditer(line):
                target = m.group(1).strip()
                if target.startswith(("http://", "https://", "mailto:", "#", "/")):
                    continue
                target = target.split("#", 1)[0].split(" ", 1)[0].strip()
                if not target or "<" in target or ">" in target:
                    continue
                resolved = os.path.normpath(os.path.join(os.path.dirname(path), target))
                if not os.path.exists(resolved):
                    err("%s 存在断链: %s" % (rel(path), m.group(1)))
                    bad += 1
    if bad == 0:
        ok("Markdown 相对链接检查通过")


def check_migrations():
    business_dir = os.path.join(ROOT, "backend", "internal", "migrate", "sql")
    timeseries_dir = os.path.join(ROOT, "backend", "internal", "migrate", "timeseries")
    if not os.path.isdir(business_dir):
        err("迁移目录不存在: backend/internal/migrate/sql")
        return
    if not os.path.isdir(timeseries_dir):
        err("迁移目录不存在: backend/internal/migrate/timeseries")
        return
    name_re = re.compile(r"^V([0-9]+(?:_[0-9]+)*)__[a-z0-9][a-z0-9_]*\.sql$")
    versions = {}
    for label, mdir in (("sql", business_dir), ("timeseries", timeseries_dir)):
        for n in sorted(os.listdir(mdir)):
            m = name_re.match(n)
            if not m:
                err("迁移脚本命名不合法: %s/%s（应为 V{版本}__{英文描述}.sql）" % (label, n))
                continue
            ver = m.group(1)
            if ver in versions:
                err("迁移版本号 V%s 重复: %s 与 %s/%s（两套迁移共用全局唯一版本号）" % (ver, versions[ver], label, n))
                continue
            versions[ver] = "%s/%s" % (label, n)
    if "1" not in versions:
        err("业务库缺少 V1__*.sql 基线迁移")
    if len(versions) > 0 and "1" in versions:
        ok("迁移脚本命名检查通过（%d 个：业务库 + 时序库）" % len(versions))

    # 登记表：每个脚本版本都要登记且状态合法（已建脚本 / 已合入）
    reg_path = os.path.join(ROOT, "docs", "migrations.md")
    if not os.path.isfile(reg_path):
        err("缺少 docs/migrations.md 迁移版本号登记表（用 scripts/migration_number.py 维护）")
        return
    reg_rows = {}
    with open(reg_path, encoding="utf-8") as f:
        for ln in f:
            m = re.match(r"^\|\s*V([0-9_]+)\s*\|\s*([^|]+?)\s*\|", ln)
            if not m:
                continue
            ver, status = m.group(1), m.group(2)
            if ver in reg_rows:
                err("docs/migrations.md 版本 V%s 重复登记" % ver)
            reg_rows[ver] = status
            if status not in ("已登记", "已建脚本", "已合入", "已取消", "已改号"):
                err("docs/migrations.md V%s 状态不合法：%s" % (ver, status))
    for ver, name in sorted(versions.items()):
        if ver not in reg_rows:
            err("迁移脚本 %s 未在 docs/migrations.md 登记（python scripts/migration_number.py）" % name)
        elif reg_rows[ver] not in ("已建脚本", "已合入"):
            err("迁移脚本 %s 在登记表中状态为 %s，应为 已建脚本 或 已合入" % (name, reg_rows[ver]))
    if not any(e for e in errors if "migrations" in e or "登记" in e):
        ok("迁移版本号登记表检查通过（%d 条）" % len(reg_rows))


def check_adr():
    adir = os.path.join(ROOT, "docs", "adr")
    if not os.path.isdir(adir):
        return
    index = os.path.join(adir, "README.md")
    listing = ""
    if os.path.isfile(index):
        with open(index, encoding="utf-8") as f:
            listing = f.read()
    files = [n for n in sorted(os.listdir(adir)) if re.match(r"^\d{4}-.+\.md$", n)]
    for n in files:
        if n not in listing:
            err("docs/adr/%s 未在 docs/adr/README.md 登记" % n)
    ok("ADR 索引检查通过（%d 篇）" % len(files))


def main():
    check_forbidden()
    if errors:
        for message in errors:
            print("[FAIL] " + message)
        return 1  # 在链接等检查回显原文前停止。
    check_skills()
    check_knowledge()
    check_links()
    check_migrations()
    check_adr()
    for m in oks:
        print("[OK] " + m)
    for m in errors:
        print("[FAIL] " + m)
    if errors:
        print("共 %d 个问题" % len(errors))
        return 1
    print("全部检查通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
