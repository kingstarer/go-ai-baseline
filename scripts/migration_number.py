#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""迁移版本号取号、校验与改号（多人 / 多分支 / 多 AI 会话并行时防止撞号）。

背景：脚本命名 V{yyyyMMdd}_{两位序号}__描述.sql，同一天并行开发的任务很容易取到同一个号；
Flyway 语义与 cmd/migrate 都不允许乱序（新脚本版本必须大于已应用/已合入的最大版本），
撞号或号偏小都会在合入/部署时才暴露。所以：
  - 取号只防撞：写任务/方案时先 next 登记，别的任务不会再拿到同一个号；
  - 号不写死：合入前跑 check，号小于目标分支已有最大号时用 renumber 改大（旧号作废不复用）。

扫描范围：当前仓库两套迁移目录（业务库 sql/ 与时序库 timeseries/）、所有 git worktree 的迁移目录与
docs/migrations.md、所有分支/标签里的 V*.sql、本表已登记的号；取号取当日最大序号 + 1。
两套目录共用同一版本号序列与登记表（版本号全局唯一）。
数据库已执行的最大版本由 `cmd/migrate` 的乱序校验兜底（号偏小会直接报错），本脚本不连数据库。

用法：
  python scripts/migration_number.py next --task <任务名> [--note 备注]
  python scripts/migration_number.py check <V20261221_01>       # 合入前检查（不通过退出码 2）
  python scripts/migration_number.py renumber <V20261221_01> --task <任务名>
  python scripts/migration_number.py set <V20261221_01> --status 已建脚本|已合入|已取消|已改号
  python scripts/migration_number.py list

登记表：docs/migrations.md（入库，随分支合并；同一版本号只允许一行）。
"""
import argparse
import datetime
import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SQL_RELS = [
    os.path.join("backend", "internal", "migrate", "sql"),
    os.path.join("backend", "internal", "migrate", "timeseries"),
]
REGISTRY = os.path.join(ROOT, "docs", "migrations.md")
VERSION_RE = re.compile(r"^V(\d{8})_(\d{2,})$")
SCRIPT_RE = re.compile(r"^V(\d+(?:_\d+)*)__.+\.sql$")
STATUSES = ("已登记", "已建脚本", "已合入", "已取消", "已改号")


def die(msg):
    print("migration_number: %s" % msg, file=sys.stderr)
    sys.exit(2)


def run_git(*args):
    try:
        r = subprocess.run(["git", "-C", ROOT] + list(args), capture_output=True, text=True, timeout=30)
    except (OSError, subprocess.TimeoutExpired):
        return ""
    return r.stdout if r.returncode == 0 else ""


def version_of_script(filename):
    """从 V*.sql 文件名取版本号（V 后面的部分），不合法返回 None。"""
    m = SCRIPT_RE.match(filename)
    return m.group(1) if m else None


def version_key(version):
    """按数字段排序的键：'1' -> (1,)，'20261221_01' -> (20261221, 1)。"""
    return tuple(int(p) for p in version.split("_"))


def sql_files_in(dirpath):
    """返回 [(相对迁移目录, 文件名)]，覆盖业务库 sql/ 与时序库 timeseries/。"""
    out = []
    for rel in SQL_RELS:
        d = os.path.join(dirpath, rel)
        if not os.path.isdir(d):
            continue
        for n in os.listdir(d):
            if n.endswith(".sql"):
                out.append((rel.replace("\\", "/"), n))
    return out


def scan_existing_versions():
    """返回 {version: 来源说明}，覆盖工作树、全部 worktree、全部 git 分支/标签。"""
    found = {}

    def add(version, source):
        if version and version not in found:
            found[version] = source

    for rel, n in sql_files_in(ROOT):
        add(version_of_script(n), rel + "/" + n)

    # git worktree（含未提交文件）
    for line in run_git("worktree", "list", "--porcelain").splitlines():
        if line.startswith("worktree "):
            wt = line[len("worktree "):].strip()
            if os.path.abspath(wt) != os.path.abspath(ROOT):
                for rel, n in sql_files_in(wt):
                    add(version_of_script(n), "worktree %s/%s/%s" % (wt, rel, n))

    # 所有分支 / 标签里已提交过的脚本
    refs = run_git("for-each-ref", "--format=%(refname)").splitlines()
    for ref in refs:
        for rel in SQL_RELS:
            out = run_git("ls-tree", "-r", "--name-only", ref, "--", rel.replace("\\", "/"))
            for path in out.splitlines():
                name = os.path.basename(path.strip())
                if name.endswith(".sql"):
                    add(version_of_script(name), "git %s %s" % (ref, rel.replace("\\", "/")))

    # 其它 worktree 里未合入的登记表（尚未提交的预留号）
    for line in run_git("worktree", "list", "--porcelain").splitlines():
        if line.startswith("worktree "):
            wt = line[len("worktree "):].strip()
            reg = os.path.join(wt, "docs", "migrations.md")
            if os.path.abspath(wt) != os.path.abspath(ROOT) and os.path.isfile(reg):
                for ver in read_registry(reg).keys():
                    add(ver, "worktree %s 登记表" % wt)

    for ver in read_registry(REGISTRY).keys():
        add(ver, "登记表")
    return found


def read_registry(path=None):
    """解析登记表，返回 {version: {"status":..., "task":..., "date":...}}（保持文件顺序）。"""
    path = path or REGISTRY
    rows = {}
    if not os.path.isfile(path):
        return rows
    with open(path, encoding="utf-8") as f:
        for ln in f:
            m = re.match(r"^\|\s*V([0-9_]+)\s*\|\s*([^|]+?)\s*\|\s*([^|]*?)\s*\|\s*([^|]*?)\s*\|\s*$", ln)
            if m:
                rows[m.group(1)] = {"status": m.group(2), "task": m.group(3), "date": m.group(4)}
    return rows


def write_registry(rows, order=None):
    keys = order or list(rows.keys())
    lines = [
        "# 迁移版本号登记表",
        "",
        "> 由 `scripts/migration_number.py` 维护，不要手改；同一版本号只一行，出现过的号（含取消/改号废弃的）不再复用。",
        "> 状态：已登记（写了任务/方案）→ 已建脚本（V*.sql 已写）→ 已合入；取消或改号也保留行。",
        "> 规则见 `ai/knowledge/db-migrations.md`。",
        "",
        "| 版本号 | 状态 | 任务 / 说明 | 登记日期 |",
        "|---|---|---|---|",
    ]
    seen = set()
    for ver in keys:
        if ver in seen:
            continue
        seen.add(ver)
        r = rows[ver]
        lines.append("| V%s | %s | %s | %s |" % (ver, r["status"], r["task"], r["date"]))
    lines.append("")
    os.makedirs(os.path.dirname(REGISTRY), exist_ok=True)
    with open(REGISTRY, "w", encoding="utf-8", newline="\n") as f:
        f.write("\n".join(lines))


def next_version(today=None):
    """当日最大序号 + 1（综合扫描结果与登记表），返回 (version, registry)。"""
    today = today or datetime.date.today()
    stamp = today.strftime("%Y%m%d")
    existing = scan_existing_versions()
    max_seq = 0
    for ver in existing:
        m = VERSION_RE.match("V" + ver)
        if m and m.group(1) == stamp:
            max_seq = max(max_seq, int(m.group(2)))
    return "%s_%02d" % (stamp, max_seq + 1), existing


def cmd_next(args):
    if not args.task.strip():
        die("--task 不能为空")
    ver, existing = next_version()
    rows = read_registry()
    rows[ver] = {"status": "已登记", "task": args.task.strip() + (("：" + args.note) if args.note else ""),
                 "date": datetime.date.today().isoformat()}
    write_registry(rows)
    print("已取号 V%s 并登记到 docs/migrations.md" % ver)
    print("脚本文件名建议：V%s__<英文描述>.sql" % ver)
    return 0


def cmd_check(args):
    target = args.version.lstrip("vV")
    if not re.match(r"^\d{8}_\d{2,}$", target):
        die("版本号格式应为 V{yyyyMMdd}_{序号}，当前：V%s" % target)
    rows = read_registry()
    existing = scan_existing_versions()
    if target not in rows:
        print("[提示] V%s 不在登记表里（未取号或已取消），建议先 next 登记" % target)
    # 目标号自身不计入已有最大号（还没合入）。业务库与时序库各自独立排序，
    # 因此只在目标所在的迁移目录内比较；跨库版本号只需全局唯一。
    target_source = existing.get(target, "")
    target_rel = None
    for rel in SQL_RELS:
        norm = rel.replace("\\", "/")
        if target_source.startswith(norm + "/"):
            target_rel = norm + "/"
            break
    max_applied = None
    for ver, row in rows.items():
        if row["status"] != "已合入":
            continue
        if target_rel and target_rel not in existing.get(ver, "").replace("\\", "/"):
            continue
        if max_applied is None or version_key(ver) > version_key(max_applied):
            max_applied = ver
    if target_rel:
        others = [v for v in existing if v != target and target_rel in existing[v].replace("\\", "/")]
    else:
        others = [v for v in existing if v != target]
    max_other = max(others, key=version_key) if others else None
    problems = []
    if max_applied and version_key(target) < version_key(max_applied):
        problems.append("V%s 小于登记表已合入的最大版本 V%s（outOfOrder=false，已执行更大版本后小版本会被拒）" % (target, max_applied))
    if max_other and version_key(target) < version_key(max_other):
        problems.append("V%s 小于仓库/分支/工作树中已有的最大版本 V%s（%s）" % (target, max_other, existing[max_other]))
    if problems:
        for p in problems:
            print("[未通过] " + p, file=sys.stderr)
        print("处理：python scripts/migration_number.py renumber V%s --task <任务名>" % target, file=sys.stderr)
        return 2
    print("[通过] V%s 大于现有最大版本%s" % (target, ("；已合入最大 V%s" % max_applied) if max_applied else ""))
    return 0


def cmd_renumber(args):
    old = args.version.lstrip("vV")
    rows = read_registry()
    if old not in rows:
        die("旧版本号 V%s 不在登记表里" % old)
    if not args.task.strip():
        die("--task 不能为空")
    new, _ = next_version()
    if version_key(new) <= version_key(old):
        die("新号 V%s 不大于旧号 V%s，无法改号" % (new, old))
    old_script = None
    old_dir = None
    for rel, n in sql_files_in(ROOT):
        if version_of_script(n) == old:
            old_script = n
            old_dir = os.path.join(ROOT, rel)
            break
    if old_script:
        new_script = "V%s__%s" % (new, old_script.split("__", 1)[1])
        os.rename(os.path.join(old_dir, old_script), os.path.join(old_dir, new_script))
        print("脚本已改名：%s -> %s" % (old_script, new_script))
    old_row = rows[old]
    rows[old] = {"status": "已改号", "task": ("原任务 %s，改为 V%s" % (old_row["task"], new)), "date": old_row["date"]}
    rows[new] = {"status": "已建脚本" if old_script else "已登记", "task": args.task.strip(), "date": datetime.date.today().isoformat()}
    write_registry(rows)
    print("改号完成：V%s -> V%s（旧号作废不复用）" % (old, new))
    return 0


def cmd_set(args):
    ver = args.version.lstrip("vV")
    rows = read_registry()
    if ver not in rows:
        die("V%s 不在登记表里，先 next 取号" % ver)
    if args.status not in STATUSES:
        die("状态只能是：%s" % " / ".join(STATUSES))
    rows[ver]["status"] = args.status
    write_registry(rows)
    print("V%s 状态已更新为 %s" % (ver, args.status))
    return 0


def cmd_list(args):
    rows = read_registry()
    if not rows:
        print("登记表为空（docs/migrations.md 尚未生成）")
        return 0
    for ver, r in rows.items():
        print("V%-14s %-6s %s  (%s)" % (ver, r["status"], r["task"], r["date"]))
    return 0


def main():
    ap = argparse.ArgumentParser(description="迁移版本号取号 / 校验 / 改号", formatter_class=argparse.RawDescriptionHelpFormatter,
                                 epilog=__doc__.split("用法：", 1)[1] if "用法：" in __doc__ else "")
    sub = ap.add_subparsers(dest="cmd", required=True)

    p = sub.add_parser("next", help="取号并登记")
    p.add_argument("--task", required=True, help="任务名或用途")
    p.add_argument("--note", default="", help="备注")
    p.set_defaults(func=cmd_next)

    p = sub.add_parser("check", help="合入前检查版本号是否够大")
    p.add_argument("version")
    p.set_defaults(func=cmd_check)

    p = sub.add_parser("renumber", help="把版本号改大（同步改脚本文件名）")
    p.add_argument("version")
    p.add_argument("--task", required=True)
    p.set_defaults(func=cmd_renumber)

    p = sub.add_parser("set", help="更新登记状态")
    p.add_argument("version")
    p.add_argument("--status", required=True)
    p.set_defaults(func=cmd_set)

    p = sub.add_parser("list", help="打印登记表")
    p.set_defaults(func=cmd_list)

    args = ap.parse_args()
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
