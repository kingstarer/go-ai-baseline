# IoT 数据模型

建表脚本：业务库 `backend/internal/migrate/sql/`（`V1__init.sql`、`V20261222_01`、`V20261222_02`）；时序库 `backend/internal/migrate/timeseries/`（`V20261222_04__timeseries_baseline.sql`）。两者由 `cmd/migrate` 分别执行，见 `db-migrations.md`。

## 两库划分

- **业务库**（`APP_DATABASE_URL`）：`iot_product`、`iot_thing_model`、`iot_device`、`iot_telemetry_latest`（`V1__init.sql` 直接定义最终表结构，不创建历史表，`str_val` 为 `VARCHAR(1024)`）。
- **时序库**（`APP_TIMESERIES_URL`，同实例第二库，TimescaleDB）：只放 `iot_telemetry_history` 超表，不放普通业务表。两库各自有 `schema_migrations`，跨库不 JOIN；时间列统一存 UTC 墙钟 `TIMESTAMP(6)`（无时区）。

## 表

| 表 | 库 | 说明 |
|---|---|---|
| `iot_product` | 业务库 | 产品：`code` 唯一、`model_id` 等于产品编码（产品自有物模型 ID）、名称、描述、`params` JSONB 默认 `'{}'`（按模型 `productParams` 校验后的产品参数） |
| `iot_thing_model` | 业务库 | 产品物模型快照：`product_id` 主键兼外键 → `iot_product(id)` `ON DELETE CASCADE`，`model_id` 唯一，`definition` JSONB 存 `Snapshot{templateId, model, modules}`；模块与功能带 `origin`（`standard`/`custom`），可经编辑接口改名/新增或重置为模板（ADR-0008）；`updated_at` 随之刷新 |
| `iot_device` | 业务库 | 设备：挂在产品下（`product_id` 外键，无级联），`sn` 唯一，`parent_did` 单父树、`root_did` 通讯根，`lifecycle_state` 默认 1（1 启用、2 停用），更新时刷新 `updated_at` |
| `iot_telemetry_latest` | 业务库 | 每设备每个 `(module_instance, identifier)` 一行，主键 `(did, module_instance, identifier)`；值列与历史表同名同宽（`str_val VARCHAR(1024)`） |
| `iot_telemetry_history` | 时序库 | 超表：`id` 库内序列（无主键/外键）、`did`、`module_instance`、`identifier`、`bool_val`、`long_val`、`double_val`、`str_val VARCHAR(1024)`、`json_val JSONB`、`observed_at TIMESTAMP(6) NOT NULL`、`create_time TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP`；按 `observed_at` 每天一个 chunk；索引 `idx_iot_telemetry_history_trend (did, module_instance, identifier, observed_at DESC)`；压缩 `segmentby = did, module_instance, identifier`、`orderby = observed_at DESC`，7 天后压缩；保留策略 180 天整块清理 |

## 产品与物模型（一对一）

- 每个产品拥有且仅有一份自己的物模型：创建产品时按请求的 `templateId` 从内置模板（`backend/internal/thingmodel/specs/`）复制模型定义与它引用的模块定义，序列化为 `Snapshot{model, modules}` 写入 `iot_thing_model.definition`；`iot_product.model_id` 与 `iot_thing_model.model_id` 都等于产品 `code`。
- 内置模板只在创建时作来源，之后产品与模板互不影响；模板列表见 `GET /api/v1/thing-model-templates`，产品物模型展开见 `GET /api/v1/products/{id}/thing-model`。
- `thingmodel.ExportModel(templateID, modelID)` 负责复制（含 `functionRefs` 所属模块）与改写 `modelId`，`LoadSnapshot(data)` 用 `DisallowUnknownFields` 反序列化并复用 `validate*` 校验（模型只含 `modelId`、模块只含 `moduleId`、引用与类型白名单合法、PRODUCT_COUNT 计数源与 productParams 一致等）；`iot.Service` 按产品缓存已加载的注册表。
- 删除产品：事务内先删 `iot_product`，`iot_thing_model` 随外键级联删除；产品下仍有设备时外键 `23503` 被翻译为 409 `conflict`。
- 产品参数：创建产品时 `CreateProduct` 用模板的 `productParams` 校验 `params` 并补齐 `required` 默认值，结果写入 `iot_product.params`；`UpdateProduct` 带 `params` 时按产品自有物模型整体替换并重新校验（不带则保留原值）。产品列表、创建、更新、读取都返回 `params`。

## 模块实例与寻址

- 模块 `instances.kind` 两种：`SINGLE`（实例名 = `moduleId`）与 `PRODUCT_COUNT`（实例名 `moduleId:1 … moduleId:N`，`N` 取产品参数 `params[countSource]`，缺省按 `instances.min`，越界或非整数按 0 处理）。
- 遥测上报与历史查询都用 `LookupTelemetry(modelID, moduleInstance, identifier, params)` 校验：模块实例必须满足 `Contains`（`PRODUCT_COUNT` 后缀须为规范十进制且 `1<=index<=N`，拒绝 `01`、`0`、超界）；典型示例 `screen` 模板的 `output` 模块按 `outputCount`（默认 1，范围 1–4）展开 `output:1`、`output:2`。
- 物模型详情按当前产品 `params` 输出各模块的 `expandedInstances`；产品 `params` 变化后，新上报/历史查询立即按新实例数校验，无需重建物模型快照。
- 收缩实例数（如 `outputCount` 2 → 1）后，旧实例（`output:2`）的上报和按该实例的历史查询都返回 400 `unknown_telemetry`；已写入时序库的历史行保留到保留期，不再提供不带实例过滤的历史查询入口。

## 实体 CRUD 规则

- 产品：查列表、增（模板复制物模型、校验 `params`）、改（`name`、`description`、`params`）、删（有设备引用拒绝）。`code` 与物模型创建后不可改。
- 设备：查列表与详情、增（校验产品存在）、改（`name`、`lifecycleState`）、删（有子设备引用拒绝；成功时删除业务库设备与最新值，最新值随 `ON DELETE CASCADE` 清理，时序库历史保留至 180 天保留期整块清理）。
- 被引用返回 `conflict`，目标不存在返回 `*_not_found`，删除成功返回 204。

## 设备树规则

- `iot_device.parent_did` 可空，指向父设备；`root_did` 非空，永远是顶层通讯根设备 ID。
- 创建设备在事务内完成：无父设备时插入后把 `root_did` 更新为自身 ID；有父设备时先查父设备 `root_did` 继承，且校验父设备存在。
- 单父树，不支持多父；跨产品挂父子当前不校验（沿用父设备存在校验）。
- 删除设备前检查是否有子设备（`parent_did = id`），有则外键 `23503` 翻译为 409 `conflict`。

## 遥测存储规则

- 值列映射（最新值表与时序历史表一致）：`bool → bool_val`；`int32/int64/enum/date → long_val`（`date` 为毫秒时间戳）；`float/double → double_val`；`text → str_val`；`struct/array → json_val`。
- 上报校验在 `iot.buildSample` 调用 `thingmodel.ValidateTelemetryValue`：`int32` 自然范围与 `specs.min/max`；`int64/date` 整数与范围；`enum` 必须命中 `specs.ref` 枚举；`float/double` 有限数且在 `specs.min/max`；`text` 满足 `minLength/maxLength` 且 ≤1024 字符；`struct` 必须是对象；`array` 必须是数组、满足 `minSize` 且按 `specs.item` 逐项校验（嵌套 array/struct 校验类型）；整数拒绝小数截断；失败返回 400 `invalid_value`。
- 最新值表用 `INSERT ... ON CONFLICT (did, module_instance, identifier) DO UPDATE`，每次上报刷新 `received_at`。
- 历史写入由物模型 `history.mode` 决定：`0` 不写；`1` 旧最新值不存在或值变化才写（`SaveSamples` 在业务事务内 `SELECT ... FOR UPDATE` 锁住该遥测键旧最新值后比较，bool / 数值 / 文本 / JSON 统一按 Go 值比较）；`2` 达到 `intervalSeconds` 才写，由服务层进程内缓存的上次成功写入时间节流（`observed_at` 不晚于上次或间隔不足跳过；冷启动/重启最多多写一行）。
- 历史写入在业务事务提交后异步执行：候选行进入有界队列，后台 worker 批量写时序库；失败重试一次，仍失败丢弃本批并限流记 `slog.Error`，连续失败 3 批熔断 30 秒；写入成功才更新 `mode=2` 缓存。历史写入失败不影响上报成功。
- 上报前校验设备所属产品的物模型快照与产品 `params`：遥测项不在模型内或 `moduleInstance` 不满足实例规则返回 400 `unknown_telemetry`；值不合法返回 400 `invalid_value`；快照缺失返回 `model_not_found`。
- `observed_at` 可省略（默认当前 UTC），也可由上报体传入；写入时序库统一转 UTC。
- 历史查询先用业务库校验设备与遥测项，再按时序库 `did + module_instance + identifier + 时间范围` 查询，跨度 ≤31 天；粒度 `raw/5m/1h/1d`（非数值只允许 `raw`，`raw` 跨度 ≤1 天）；时间条件格式化为 UTC `TIMESTAMP 'YYYY-MM-DD HH:MM:SS.ffffff'` 字面量写 `BETWEEN` 供规划期裁块；`raw` 按 `observed_at, id` 升序并 `LIMIT 1001` 判超 1000 点；聚合用 `time_bucket(..., '2000-01-01 00:00:00.000000')` 对齐 UTC 整点，数值列 `int32/int64 → long_val::double precision`、`float/double → double_val`，返回 `avg/min/max`。
- 设备更新（`UpdateDevice`）在 `UPDATE` 里回查产品名与模型 ID，`updated_at = now()`，设备不存在返回 `device_not_found`。

## 命名约定

- 业务库表名统一 `iot_` 前缀；时间列 `TIMESTAMPTZ`，默认 `now()`。
- 时序库 `iot_telemetry_history` 的时间列用无时区 `TIMESTAMP(6)` 存 UTC 墙钟（超表分块时间列 `observed_at` 必须 `NOT NULL`）。
