---
name: zip-pack
description: 把文件/目录打成 zip 并保证中文文件名不乱码（UTF-8）。触发词：「zip」「压缩」「打包成 zip」「打 zip 包」「归档成 zip」、把资料打包发给别人、担心 zip 命令产生 GBK 乱码、跨平台（Windows/macOS/Linux）分发压缩包、之前用 zip 命令打的包出现 ╕╓╣╡ 乱码需要重打。**不适用**：构建类打包（Maven/Gradle jar、npm/vite build、APK 等）——本技能只管「文件/目录 → .zip 归档」。
---

# zip-pack —— 中文文件名安全的 zip 打包

## 为什么需要它

在 Windows（Git Bash）下直接跑 `zip` 命令，文件名会按系统代码页 GBK 写入 zip 头，中文名变成 `╕╓╣╡` 类乱码，在 macOS / 非中文 Windows 上解压全乱甚至报错。

本技能用 Python `zipfile` 封装：默认按 UTF-8 写文件名（置 general purpose bit 11 标志位），跨平台不乱码。**对外的压缩包一律走本技能，不要裸用 `zip` 命令。**

## 用法

配套脚本：`ai/skills/zip-pack/zip_pack.py`（本技能唯一实现，别处只放指针）。

```
python ai/skills/zip-pack/zip_pack.py <输出.zip> <路径1> [路径2...] [--root <基准目录>]
```

- `<路径>`：文件或目录（目录递归打包）。
- `--root`：设定包内路径（arcname）的基准目录，使压缩包保留相对目录结构。默认当前目录；打包项目文件时建议传 `--root <项目根>`，否则目录层级会被拍平。
- 自动跳过：`.git`、`__pycache__`、`node_modules`。
- 不存在的路径会警告并跳过，不中断。

## 关键注意

- 脚本以 `'w'` 模式直接写输出文件，不调用删除命令；跨盘输出同样可用。
- 路径含空格或中文时正常，不需要额外转义。
- 脚本由系统原生 Python 执行（不是 Git Bash 自带环境）。**不要把 Git Bash 风格路径（`/c/Users/...`）传给脚本**：Windows Python 会把 `/c/...` 当相对路径拼到当前盘符下（写到 `D:\c\Users\...`）。输出到项目外目录时用完整 Windows 路径，如 `C:/Users/<user>/Desktop/out.zip`。

## 验证

打包后用 Python 列出包内文件名，确认无乱码：

```
python -c "import zipfile; print('\n'.join(zipfile.ZipFile('out.zip').namelist()))"
```
