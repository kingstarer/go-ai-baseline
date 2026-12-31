# ADR-0003 遥测分列存储与最新值 upsert

- 状态：已接受（2026-12-21）；历史存储、写入时机与查询契约已由 [ADR-0007](0007-双库遥测架构与异步历史写入.md) 修订（2026-12-22），分列存储、最新值 upsert、`history.mode` 与设备树规则继续有效。最新值主键、租户范围和条件更新见 [ADR-0009](0009-设备接入与租户边界.md)。

## 背景

遥测值类型不同（bool / 整数 / 浮点 / 文本 / JSON），查询"最新值"要快，历史按时间查；又不想在底座阶段引入 TimescaleDB 等额外依赖。

## 决定

- `iot_telemetry_latest` 按 `(did, module_instance, identifier)` 建主键，值按类型分列（`bool_val`、`long_val`、`double_val`、`str_val`、`json_val`）；上报走一条 `INSERT ... ON CONFLICT DO UPDATE` 刷新最新值。
- 遥测历史存时序库 TimescaleDB 超表 `iot_telemetry_history`（业务库不再保留历史表，见 [ADR-0007](0007-双库遥测架构与异步历史写入.md)）；按 `history.mode` 写入：`0` 不写、`1` 值变化才写、`2` 达到 `intervalSeconds` 才写；按 `(did, module_instance, identifier, observed_at DESC)` 建索引。
- 设备单父树：`parent_did` 指父设备，`root_did` 永远是通讯根设备，创建子设备时继承父设备 `root_did`。

## 代价与边界

- 历史写入改为业务事务提交后异步执行，失败只记日志不阻断上报；查询契约见 ADR-0007（必填时间范围、`raw/5m/1h/1d` 降采样、点数上限）。
- 历史写入的历史策略判断仍在事务内锁最新值行后完成，并发首次插入同一遥测键可能各写一条历史。

## 重新评估条件

已由 ADR-0007 重新评估并修订；后续重新评估条件见 ADR-0007。
