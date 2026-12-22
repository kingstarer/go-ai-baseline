# -*- coding: utf-8 -*-
"""统计 Claude Code 会话 token：从会话 JSONL 的 usage 字段汇总，只回数字、不把会话正文读进上下文。

用法: python stat.py [jsonl路径]
      不给路径时按当前工作目录匹配 ~/.claude/projects/ 下的会话目录，取最新的 jsonl。
"""
import glob
import json
import os
import re
import sys

PROJECTS = os.path.join(os.path.expanduser("~"), ".claude", "projects")


def cwd_slug():
    """Claude Code 把 cwd 的非字母数字替换成 '-' 作为项目目录名，如 D:\\code\\app -> D--code-app。"""
    return re.sub(r"[^A-Za-z0-9]", "-", os.getcwd())


def project_jsonls():
    if not os.path.isdir(PROJECTS):
        return []
    want = cwd_slug()
    files = []
    for d in os.listdir(PROJECTS):
        if d.lower() == want.lower() or d.lower().endswith(want.lower()):
            files += glob.glob(os.path.join(PROJECTS, d, "*.jsonl"))
    return files


def main():
    if len(sys.argv) > 1:
        path = sys.argv[1]
    else:
        files = project_jsonls()
        if not files:
            sys.exit("未找到当前工作目录的会话 jsonl（%s 下无匹配 %s 的目录）" % (PROJECTS, cwd_slug()))
        path = max(files, key=os.path.getmtime)
    ci = co = cc = cr = turns = 0
    with open(path, encoding="utf-8") as f:
        for ln in f:
            try:
                o = json.loads(ln)
            except Exception:
                continue
            m = o.get("message")
            u = m.get("usage") if isinstance(m, dict) else None
            if u:
                turns += 1
                ci += u.get("input_tokens", 0)
                co += u.get("output_tokens", 0)
                cc += u.get("cache_creation_input_tokens", 0)
                cr += u.get("cache_read_input_tokens", 0)
    sid = os.path.basename(path)[:8]
    print("会话%s 轮%d | 非缓存输入%d 缓存读%d 缓存写%d 输出%d"
          % (sid, turns, ci, cr, cc, co))


if __name__ == "__main__":
    main()
