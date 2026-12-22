#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
zip_pack.py —— 中文文件名安全的 zip 打包工具

为什么不用 Git Bash 的 zip 命令：
  Windows(Git Bash) 下的 zip 按系统代码页(GBK)写文件名，
  包里中文名会变成 ╕╓╣╡ 这类乱码，在 macOS / 非中文 Windows 上
  解压会全乱甚至报错。Python 的 zipfile 默认按 UTF-8 写文件名(置 general
  purpose bit 11 标志位)，跨平台不乱码。本脚本即封装此能力。

用法:
  python zip_pack.py <输出.zip> <路径1> [路径2...] [--root <基准目录>]
    <路径>  可为文件或目录(目录递归); 相对路径基于 --root(默认当前目录)
    --root  设定 arcname 基准, 使包内保留相对目录结构(如 docs/...、.ai-memory/...)

自动跳过(避免把仓库元数据/缓存打进去):
  .git  __pycache__  node_modules

注意:
  - 直接以 'w' 模式写输出文件(截断覆盖), 不调用任何删除命令,
    不会触发本机 safe-delete 钩子; 跨盘输出同样可用。
  - 不存在的路径会警告并跳过, 不会中断。
"""
import os
import sys
import zipfile
import argparse

SKIP_DIRS = {'.git', '__pycache__', 'node_modules'}


def collect(path, base):
    """yield (abs_src, arcname) —— arcname 相对 base，保留目录结构"""
    path = os.path.abspath(path)
    if os.path.isfile(path):
        yield path, os.path.relpath(path, base)
        return
    for root, dirs, files in os.walk(path):
        dirs[:] = [d for d in dirs if d not in SKIP_DIRS]
        for fn in files:
            fp = os.path.join(root, fn)
            yield fp, os.path.relpath(fp, base)


def main():
    ap = argparse.ArgumentParser(description='UTF-8 安全的 zip 打包工具')
    ap.add_argument('output', help='输出 zip 路径')
    ap.add_argument('paths', nargs='+', help='要打包的文件或目录')
    ap.add_argument('--root', default=os.getcwd(),
                    help='arcname 基准目录(默认当前目录)，决定包内目录结构')
    args = ap.parse_args()

    base = os.path.abspath(args.root)
    entries = []
    missing = []
    for p in args.paths:
        if os.path.exists(p):
            entries.extend(collect(p, base))
        else:
            missing.append(p)

    if missing:
        print('[警告] 以下路径不存在, 已跳过:')
        for m in missing:
            print('   ', m)

    out = os.path.abspath(args.output)
    os.makedirs(os.path.dirname(out) or '.', exist_ok=True)
    with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED) as z:
        for src, arc in entries:
            z.write(src, arcname=arc)

    print(f'已生成: {out}')
    print(f'条目数: {len(entries)}')
    if missing:
        print(f'跳过(不存在): {len(missing)}')


if __name__ == '__main__':
    main()
