# bugctl · AI 协作用的本地缺陷工具

用一个 Go 程序和一份本地 SQLite 数据库串起查重、登记、修复和复验。人和 AI 都通过 JSON 操作。适合个人开发、同一台机器上的多个工作树或隔离演练。团队已有统一跟踪系统时，可复用[缺陷流转规则](../../ai/workflow.md#6-排查缺陷与一次性操作)。

## 首次使用

从仓库根运行。需要 Go 1.24+。使用纯 Go SQLite 驱动。Windows 编译后文件名带 `.exe`。

```sh
go -C tools/bugctl build .
./tools/bugctl/bugctl --help
./tools/bugctl/bugctl project list
./tools/bugctl/bugctl project add --code DEMO --name Demo --path .
./tools/bugctl/bugctl stats --project DEMO --group-by status
```

首次使用选定自己的短码，只登记一次。默认数据放在程序目录的 `data/bugs.db`。多工作树建议设置同一个绝对路径 `BUGCTL_DB`，或对每条命令显式传 `--db`。本机配置放 `AGENTS.local.md`。数据库、备份和导出可能含本机路径及缺陷内容，放在忽略目录或仓库之外。

- [技能](../../ai/skills/bugctl/SKILL.md)给出创建、修复、复验和异常恢复的实际操作。
- [知识卡](../../ai/knowledge/bugctl.md)说明项目识别、统计口径和历史。`schema` 列出字段和枚举。成功输出 JSON，失败输出到 stderr。退出码 1 为存储或 I/O 错误，2 为参数或输入错误，3 为项目或对象错误，4 为状态、版本、幂等或资源冲突。
- [model.go](model.go) 定义项目、缺陷、事件、关联与状态流转。[store.go](store.go) 在事务内写记录、版本与事件。[query.go](query.go) 做工作树识别、查询及统计。[snapshot.go](snapshot.go) 做快照与在线备份。

## 备份与恢复

`backup --all-projects --out <新文件>` 生成一致的 SQLite 快照，`restore --input <快照> --db <新库路径>` 恢复到新文件。需结构化归档时使用 `export --all-projects --out <新文件>`，用 `import --input <归档> --db <空库路径>` 导入空库。回查项目、缺陷和变更历史后再切换。

## 开发验证

在 `tools/bugctl/` 运行。黑盒测试需要 Python 3 和 Git，使用独立临时目录、合成数据和编译后的命令行程序。Windows 将最后一个参数写为 `./bugctl.exe`。

```sh
gofmt -l .
go vet ./...
go test -race ./...
go build .
python tests/blackbox.py ./bugctl
```

覆盖工作树、中文 JSON、并发查重、过期版本、复验失败后重开、统计、导入导出和 WAL 在线备份。单独复制工具时保留 `go.mod`、`go.sum`、Go 源文件与测试。驱动 [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) 使用 BSD-3-Clause 许可。
