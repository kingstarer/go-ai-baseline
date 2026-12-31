---
name: bugctl
description: 项目选用本地 bugctl 时，查重和登记已确认的缺陷，跟踪修复、复验、交接和统计。疑点、需求建议和临时环境纠错先在任务内处理。已有外部缺陷系统时沿用项目指定入口。
---

# 缺陷登记与复验

从[工作流程 §6](../../workflow.md#6-排查缺陷与一次性操作)确认是否登记。先核实项目指定的工具、库和短码。命令适用于 Windows、macOS 和 Linux，以下从仓库根执行。Windows 使用编译出的 `bugctl.exe`。项目已配置固定的可执行文件或数据库时采用该配置。演练只用临时库。

## 核对项目

按[工具说明](../../../tools/bugctl/README.md)构建和登记。先看项目和字段定义。以下 `DEMO` 是示例项目短码。

```sh
./tools/bugctl/bugctl project list
./tools/bugctl/bugctl schema
./tools/bugctl/bugctl schema --field detected_stage
./tools/bugctl/bugctl search --project DEMO --keyword "重复登记" --fields id,title,status,version
```

已有同一问题时复用编号，按最新版本用 `update` 补证据。记录较多时用 `--limit` 和 `--offset` 翻页。按需用 `stats --project DEMO --group-by escape_reason` 查漏检分布。

## 确认缺陷后创建

使用 UTF-8 JSON 文件或 `--input -` 读取标准输入。临时材料放 `temp/`，仅记录已脱敏的复现信息。创建只必填 `title`。例如创建 `temp/issue.json`，以下为合成样例。

```json
{"title":"双击后重复登记","module":"设备登记","detected_stage":"integration_test","description":"连续提交两次同一登记请求","expected":"一条记录","actual":"两条记录"}
```

```sh
./tools/bugctl/bugctl create --project DEMO --request-key demo-double-click --input temp/issue.json
./tools/bugctl/bugctl show DEMO-0001 --project DEMO
```

项目内相同创建重试使用原请求键、字段、操作者和备注。使用实际返回的编号。记录发现阶段、环境、版本或提交号时以实测为准。字段枚举以 `schema` 为准。

## 修复与复验

每次写入前读取 `show` 的最新 `version`。下例为新建后直接修复并一次复验通过的顺序。使用 `start` 或 `update` 也会推进版本。

```sh
./tools/bugctl/bugctl resolve DEMO-0001 --project DEMO --version 1 --input temp/fix.json
./tools/bugctl/bugctl show DEMO-0001 --project DEMO
./tools/bugctl/bugctl close DEMO-0001 --project DEMO --version 2 --input temp/verify.json
./tools/bugctl/bugctl history DEMO-0001 --project DEMO
```

- `fix.json` 写实际根因 `root_cause`、漏检原因 `escape_reason`、预防措施 `prevention_action`、修复提交 `fix_commit`、回归用例 `regression_case`。`resolve` 标记待验证。
- `verify.json` 用 `verification_detail` 记录复验版本、环境、原步骤和实际结果。通过才执行 `close`。失败用 `reopen DEMO-0001 --project DEMO --version 2 --note "复验仍产生两条记录"` 退回，替换为实际版本和证据。交接引用原编号、状态、证据。
- 已有独立记录后判定重复可用 `duplicate` 指向原编号。同源或复发用 `link` 关联，参数见 `--help`。

## 返回与冲突

读取 stdout 的 JSON 结果。非零退出时读取 stderr 的 `error.code`。`VERSION_CONFLICT` 先看当前详情与历史再合并。`IDEMPOTENCY_CONFLICT` 先核对原键和负载。`DB_BUSY` 或返回中断先回查，操作已生效就引用原结果。项目识别和备份问题见[知识卡](../../knowledge/bugctl.md)。
