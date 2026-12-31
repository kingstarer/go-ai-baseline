# IoT 数据模型

## 租户与两库

业务库和时序库各自维护 `schema_migrations`，迁移顺序及恢复见[迁移知识](db-migrations.md)。[业务迁移](../../backend/internal/migrate/sql/V20261231_01__iot_tenant_runtime.sql)与[时序迁移](../../backend/internal/migrate/timeseries/V20261231_02__tenant_history.sql)在空库基线上加入强制租户范围。产品编码、模型编码、序列号、请求号均在租户内唯一。

| 存储 | 归属和用途 |
|---|---|
| `system_tenant`、`system_users`、`system_role`、`system_user_role`、`system_role_permission` | 业务库按租户关联身份和权限。`system_session` 保存令牌摘要与过期时间，每次请求重新查询有效授权。`system_login_log` 记录登录结果 |
| `iot_product`、`iot_thing_model` | `adapter_code` 在产品创建时指定。自有快照随产品级联删除，模板独立于租户 |
| `iot_device` | 设备在租户内关联产品、父设备和通讯根。启用为 1，停用为 2 |
| `iot_telemetry_latest` | 主键 `(tenant_id,did,category,module_instance,identifier)`。区分设备报告属性与遥测，记录来源、主体和观测、接收时间 |
| `iot_device_desired` | 设备维度按实例和属性保存目标值与递增版本。同步状态 1 待同步、2 已同步、3 失败。确认须匹配版本和值 |
| `iot_service_call`、`iot_device_event` | 调用保留关联号及超时事实，事件按租户、设备和事件键去重。设备删除后保留原 ID，按 SN 重建时分配新 ID |
| `iot_telemetry_history` | 时序库按天分块，租户、设备、实例和标识参与趋势索引及压缩分段，7 天后压缩，保留 180 天。仅遥测进入历史 |

## 产品与物模型（一对一）

- 每个产品拥有且仅有一份自己的物模型：创建产品时按请求的 `templateId` 从内置模板（`backend/internal/thingmodel/specs/`）复制模型定义与它引用的模块定义，序列化为 `Snapshot{templateId, model, modules}` 写入 `iot_thing_model.definition`；`iot_product.model_id` 与 `iot_thing_model.model_id` 都等于产品 `code`。
- 创建和恢复时从内置模板导出，日常编辑只改产品快照。恢复会按已有观测保留自定义遥测的类型和单位，见[同名重建规则](thing-model.md#恢复后的遥测标识)；模板列表见 `GET /api/v1/thing-model-templates`，产品物模型展开见 `GET /api/v1/products/{id}/thing-model`。
- `thingmodel.ExportModel(templateID, modelID)` 负责复制（含 `functionRefs` 所属模块）与改写 `modelId`，`LoadSnapshot(data)` 用 `DisallowUnknownFields` 反序列化并复用 `validate*` 校验（模型只含 `modelId`、模块只含 `moduleId`、引用与类型白名单合法、PRODUCT_COUNT 计数源与 productParams 一致等）；`iot.Service` 按租户和产品缓存已加载的注册表。
- 删除产品：事务内先删 `iot_product`，`iot_thing_model` 随外键级联删除；产品下仍有设备时外键 `23503` 被翻译为 409 `conflict`。
- 产品参数：创建产品时 `CreateProduct` 用模板的 `productParams` 校验 `params` 并补齐 `required` 默认值，结果写入 `iot_product.params`；`UpdateProduct` 带 `params` 时按产品自有物模型整体替换并重新校验（不带则保留原值）。产品列表、创建、更新、读取都返回 `params`。

## 模块实例与寻址

- 模块 `instances.kind` 两种：`SINGLE`（实例名 = `moduleId`）与 `PRODUCT_COUNT`（实例名 `moduleId:1 … moduleId:N`，`N` 取产品参数 `params[countSource]`，缺省按 `instances.min`，越界或非整数按 0 处理）。
- 遥测上报与历史查询都用 `LookupTelemetry(modelID, moduleInstance, identifier, params)` 校验：模块实例必须满足 `Contains`（`PRODUCT_COUNT` 后缀须为规范十进制且 `1<=index<=N`，拒绝 `01`、`0`、超界）；典型示例 `sending_card` 模板的 `output` 模块按 `outputCount`（默认 1，范围 1–16）展开 `output:1`、`output:2`。
- 物模型详情按当前产品 `params` 输出各模块的 `expandedInstances`；产品 `params` 变化后，新上报/历史查询立即按新实例数校验，无需重建物模型快照。
- 收缩实例数（如 `outputCount` 2 → 1）后，旧实例（`output:2`）的上报和按该实例的历史查询都返回 400 `unknown_telemetry`；已写入时序库的历史行保留到保留期，不再提供不带实例过滤的历史查询入口。

## 实体 CRUD 规则

- 产品：查列表、增（模板复制物模型、校验 `params`）、改（`name`、`description`、`params`）、删（有设备引用拒绝）。创建时固定 `code`、`templateId` 与 `adapterCode`，产品自有模型通过专用接口编辑。
- 设备：查列表与详情、增（校验产品存在）、改（`name`、`lifecycleState`）、删（有子设备引用拒绝；成功时删除业务库设备、期望值与最新值，后两者随 `ON DELETE CASCADE` 清理，时序库历史保留至 180 天保留期整块清理）。
- 被引用返回 `conflict`，目标不存在返回 `*_not_found`，删除成功返回 204。

## 设备树规则

- `iot_device.parent_did` 可空，指向父设备；`root_did` 非空，永远是顶层通讯根设备 ID。
- 创建设备在事务内完成：无父设备时插入后把 `root_did` 更新为自身 ID；有父设备时先查父设备 `root_did` 继承，且校验父设备存在。
- 单父树，不支持多父；跨产品挂父子须在同租户且使用相同接入编码。
- 删除设备前检查是否有子设备（`parent_did = id`），有则外键 `23503` 翻译为 409 `conflict`。

## 遥测存储规则

- 值列映射（最新值表与时序历史表一致）：`bool → bool_val`；`int32/int64/enum/date → long_val`（`date` 为毫秒时间戳）；`float/double → double_val`；`text → str_val`；`struct/array → json_val`。
- 上报校验在 `iot.buildSample` 调用 `thingmodel.ValidateTelemetryValue`：`int32` 自然范围与 `specs.min/max`；`int64/date` 整数与范围；`enum` 必须命中 `specs.ref` 枚举；`float/double` 有限数且在 `specs.min/max`；`text` 满足 `minLength/maxLength` 且 ≤1024 字符；`struct` 必须是对象；`array` 必须是数组、满足 `minSize` 且按 `specs.item` 逐项校验（嵌套 array/struct 校验类型）；整数拒绝小数截断；失败返回 400 `invalid_value`。
- 写入先锁当前租户的设备行，按 `(observed_at,received_at)` 比较。新样本推进最新值，重放与乱序跳过。上下线变化事件和最新值在同一个事务提交。
- 历史写入由物模型 `history.mode` 决定：`0` 不写；`1` 旧最新值不存在或值变化才写（在设备行锁内读取并比较旧值，bool / 数值 / 文本 / JSON 统一按 Go 值比较）；`2` 达到 `intervalSeconds` 才写，由服务层进程内缓存的上次成功写入时间节流（`observed_at` 不晚于上次或间隔不足跳过；冷启动/重启最多多写一行）。
- 历史写入在业务事务提交后异步执行：候选行进入有界队列，后台 worker 批量写时序库；失败重试一次，仍失败丢弃本批并限流记 `slog.Error`，连续失败 3 批熔断 30 秒；写入成功才更新 `mode=2` 缓存。历史写入失败不影响上报成功。
- 上报前校验设备所属产品的物模型快照与产品 `params`：遥测项不在模型内或 `moduleInstance` 不满足实例规则返回 400 `unknown_telemetry`；值不合法返回 400 `invalid_value`；快照缺失返回 `model_not_found`。
- 手工录入由服务端生成观测和接收时间。适配器报告携带首次接收时间。写入时序库统一转 UTC。
- 历史查询先用业务库校验设备与遥测项，再按时序库 `tenant_id + did + module_instance + identifier + 时间范围` 查询，跨度 ≤31 天；粒度 `raw/5m/1h/1d`（非数值只允许 `raw`，`raw` 跨度 ≤1 天）；时间条件格式化为 UTC `TIMESTAMP 'YYYY-MM-DD HH:MM:SS.ffffff'` 字面量写 `BETWEEN` 供规划期裁块；`raw` 按 `observed_at, id` 升序并 `LIMIT 1001` 判超 1000 点；聚合用 `time_bucket(..., '2000-01-01 00:00:00.000000')` 对齐 UTC 整点，数值列 `int32/int64 → long_val::double precision`、`float/double → double_val`，返回 `avg/min/max`。
- 设备更新（`UpdateDevice`）在 `UPDATE` 里回查产品名与模型 ID，`updated_at = now()`，设备不存在返回 `device_not_found`。

## 命名约定

- 业务设备表用 `iot_` 前缀，身份表用 `system_` 前缀；时间列 `TIMESTAMPTZ`，默认 `now()`。
- 时序库 `iot_telemetry_history` 的时间列用无时区 `TIMESTAMP(6)` 存 UTC 墙钟（超表分块时间列 `observed_at` 必须 `NOT NULL`）。
