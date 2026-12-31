# 物模型规则（schemaVersion 1）

定义文件位于 `backend/internal/thingmodel/specs/*.json`，用 `//go:embed` 随二进制内嵌，启动时 `LoadEmbedded()` 全量校验，任一文件不合法即阻止启动。解析用 `DisallowUnknownFields`，字段名写错、多写字段都会报错。

加载顺序（`loader.go` 的 `build`）：文件级结构 → 跨文件 `fields` / `enums` 字典 → 模型 `productParams` 定义 → 模块四类功能 → 模型引用与 `actionCard`。产品自有物模型快照（`LoadSnapshot`）复用同一套校验，仅跳过 `modelId` 的命名正则（产品编码可含 `-`、`_` 等字符）。

当前共 6 个模板、8 个模块。双路示例选 `sending_card`（`outputCount` 为 1–16），`screen` 只有一路。其余模板为 `env_sensor`、`power_meter`、`power_supply` 和 `receiver_card`。协议、权限与配置回读见[设备接入](device-access.md)。

## 两层结构

- **模块定义**：`moduleId` 存在、`modelId` 为空。描述一类可复用功能（如 `device`、`output`）及其字段/枚举。
- **模型定义**：`modelId` 存在、`moduleId` 为空。用 `moduleRefs` / `functionRefs` 引用已登记的功能，可声明 `productParams` 与 `actionCard`，作为创建产品时可选的内置模板。
- 两者必须恰好存在其一。文件放 `specs/` 下任意 `*.json`，按字段区分，不按文件名；文件名不得重复，目录不得为空。

### 文件级规则

| 字段 | 规则 |
|---|---|
| `schemaVersion` | 只接受数字 `1` 或字符串 `"1"`，其它值（`2`、`"2"`、`1.0`、`"v1"`、`true`、缺失）拒绝 |
| `languages` | 必须精确等于 `["zh-CN","en","th"]` |
| `name` | 三语齐全且非空（`zh-CN` / `en` / `th`） |
| `revision` | 非空字符串 |
| `description` | 模块/模型的描述是普通字符串，可省略（功能、字段、参数、动作等嵌套对象的 `description` 是 I18n，写了就须三语齐） |

- `moduleId` 与 `modelId` 不得重复定义。
- **模型文件不得定义** `instances` / `properties` / `telemetry` / `services` / `events` / `fields`，且必须声明 `moduleRefs` 或 `functionRefs` 至少其一。
- **模块文件不得带** `moduleRefs` / `functionRefs` / `productParams` / `actionCard`，且必须声明 `instances`。

## 命名规则

| 对象 | 正则 |
|---|---|
| `moduleId` | `^[a-z][a-z0-9_]{0,15}$` |
| 功能 `identifier`、动作 `key`、`exclusiveGroup` | `^[a-z][a-zA-Z0-9_]{0,49}$` |
| 产品参数 `key`、`instances.countSource` | `^[a-z][a-zA-Z0-9]*$` |
| 产品编码 `code`（产品层，非物模型） | `^[a-z][a-z0-9_-]{1,63}$` |

## 数据类型与单位白名单

- `dataType` 白名单：`int32`、`int64`、`float`、`double`、`enum`、`bool`、`text`、`date`、`struct`、`array`。
- `unit` 非空时必须在白名单内：`byte`、`ms`、`s`、`%`、`px`、`dBm`、`°C`。适用于 properties、telemetry、fields、productParams。

## 实例规则（`instances`，模块必填）

| `kind` | 约束 |
|---|---|
| `SINGLE` | 单实例，实例名即 `moduleId`；不得带 `countSource` / `min` / `max` |
| `PRODUCT_COUNT` | 按产品参数计数；`countSource` 必须匹配 `^[a-z][a-zA-Z0-9]*$`，`min >= 1`，`max` 可空或 `max >= min` |

- 其它 `kind` 值拒绝。
- 模型引用的任一 `PRODUCT_COUNT` 模块，要求该模型 `productParams` 中声明同名（`key == countSource`）且 `dataType = int32` 的产品参数。
- 实例展开 `Expand(module, rule, params)`：`SINGLE` → `[module]`；`PRODUCT_COUNT` → `module:1 … module:N`。`N` 取产品参数 `params[countSource]`，缺省按 `min`；值非整数或越界（小于 `min` / 大于 `max`）按 0 处理，不展开任何实例。
- 实例匹配 `Contains(module, rule, params, instance)`：模块名须等于 `ModuleOf(instance)`（`:` 之前部分）；`PRODUCT_COUNT` 后缀必须是规范十进制整数（拒绝 `01`、`0`、`-1` 等），且 `1 <= index <= N` 并满足 `strconv.Itoa(index) == suffix`。
- `ModuleOf` 等价逻辑：取 `:` 之前的模块名；无 `:` 时返回原串。

## 四类功能

模块下分 `properties`、`telemetry`、`services`、`events` 四类；同一模块内四类的 `identifier` 合并去重，不能重名（全名 `模块.标识符` 全局唯一）。

所有功能共有：`identifier` 必填且匹配命名正则；`name` 三语齐；`description` 写了就须三语齐；`unit` 非空时在白名单内；`module` 可省略，显式给出时必须等于所在文件的 `moduleId`（用于明确归属，加载后归一化为显式值）。

| 允许字段 | `properties` | `telemetry` | `services` | `events` |
|---|---|---|---|---|
| `dataType`（白名单） | 必填 | 必填 | 禁止 | 禁止 |
| `unit` / `specs` | 可 | 可 | 禁止 | 禁止 |
| `sourceMode` | 必填 | 必填 | 禁止 | 禁止 |
| `valueSource` / `paramKey` | 必填 / 条件 | 禁止 | 禁止 | 禁止 |
| `accessMode` / `writeMode` | 缺省只读 / 读写必填 | 禁止 | 禁止 | 禁止 |
| `history` | 禁止 | 可 | 禁止 | 禁止 |
| `callType` | 禁止 | 禁止 | 必填（`sync` 或 `async`） | 禁止 |
| `input` / `output` | 禁止 | 禁止 | 可 | 禁止 |
| `type` / `params` | 禁止 | 禁止 | 禁止 | 必填 / 可 |
| `mandatory` | 可（只作声明） | 可（只作声明） | 禁止 | 可 |

- `dataType=enum` 的字段（含产品参数）必须在 `specs.ref` 引用本文件 `enums` 中存在的枚举名。
- **属性**：`valueSource ∈ {device_registry, device_report, product_params}`；`valueSource=product_params` 时必须带 `paramKey`，否则不得带 `paramKey`；不得带 `history`。
- **属性写入**。缺省 `readOnly`，只读属性省略 `writeMode`。`readWrite` 只允许搭配 `valueSource=device_report`、`writeMode=desired`。例如探头 `sample_interval` 的单位为秒，范围 5–300。是否允许该用户设置，还需结合实际设备能力和用户授权。
- **遥测**：`history` 可省略（缺省按 `mode=0`）；给了 `history` 则 `mode` 必须显式为 `0` / `1` / `2`；`mode=2` 须带 `intervalSeconds` 且 `60 <= intervalSeconds <= 86400`；`mode=0` 或 `1` 不得带 `intervalSeconds`；`specs.ref` 须在本文件 `enums` 中存在。
- **服务**：`callType` 仅可为 `sync` / `async`；`input` / `output` 是 `{ref, required}` 列表，`ref` 必须能在本文件 `fields` 或已合并的全局 `fields` 中找到；不得带 `type` / `params`。
- **事件**：`type ∈ {info, alert, error}`；`params` 为 `{ref, required}` 列表，`ref` 查找规则同服务；不得带 `callType` / `input` / `output`。
- `sourceMode ∈ {device_only, derivable}`，描述属性/遥测的状态来源（设备直报或可推导），目前只做声明校验并透传。

## 字段与枚举（`fields` / `enums`）

- `fields` 跨文件合并为全局字典，**不得跨文件重名**；`field.name` 三语齐；`dataType` 在白名单内；`unit` 在白名单内；`specs.ref` 必须指向本文件 `enums` 中存在的枚举。
- `enums` 跨文件合并为全局字典，**不得跨文件重名**；每个枚举项 `code` 非空、`name` 三语齐；同一枚举内 `value` 不得重复、`code` 不得重复。
- 服务 `input` / `output`、事件 `params` 的 `ref`：先查本文件 `fields`，再查全局合并的 `fields`，都找不到才报错。
- `specs` 支持键：`min`、`max`、`step`、`minLength`、`maxLength`、`minSize`、`ref`（枚举引用）、`item: {dataType, structRef}`、`structRef`。加载器校验 `ref` 存在与类型/单位白名单，数值范围类键在运行期按产品参数与遥测类型使用。

## 产品参数（`productParams`，模型级）

- 定义列表：`key` 匹配 `^[a-z][a-zA-Z0-9]*$` 且同一模型内不重复；`name` 三语齐；`dataType` 在白名单内；`unit` 在白名单内；`specs.ref` 指向本文件枚举；可声明 `required`、`default`、`description`。
- 交叉校验：`PRODUCT_COUNT` 模块的 `countSource` 必须是模型声明的 `int32` 产品参数键；`valueSource=product_params` 的属性 `paramKey` 必须在模型 `productParams` 中声明。
- 运行期校验 `ValidateProductParams(modelID, input)`（创建产品、`PATCH /api/v1/products/{id}` 带 `params` 时调用）：
  - 未知键拒绝；重复键在加载期已拒绝；
  - 必填且未提供时取 `default`，`default` 缺失或为 `null` 拒绝；可选项未提供且无默认值时不出现在结果中；
  - `int32`：整数且 int32 范围，`specs.min/max` 越界拒绝；`int64`：整数，`specs.min/max` 越界拒绝；`float` / `double`：数值，`specs.min/max` 越界拒绝；
  - `enum`：整数且在该 `specs.ref` 枚举的取值集合内；`bool`：布尔；
  - `text`：字符串，按字符数（rune）校验 `specs.minLength/maxLength`；
  - `array`：数组，`specs.minSize` 校验长度，`specs.item.dataType=text` 时要求每个元素都是字符串；
  - 值为 `null` 视为未提供；不支持的 `dataType` 直接拒绝。
  - 校验通过返回可直接落 `iot_product.params` 的对象。

## 动作卡片（`actionCard`，模型级）

- `actions` 必须非空；按 `priority` 升序输出，`priority` 必须是正整数且在同一卡片内唯一。
- 每项：`key` 匹配功能命名正则且唯一；`name` 三语齐；`service` 必须是本模型已装配的**服务**（先经 `moduleRefs`/`functionRefs` 属于模型，类别必须为 `services`）；`waitForSuccess` 必填（布尔）；`exclusiveGroup` 可空，非空时匹配功能命名正则；`preset` 的键必须在该服务 `input` 引用列表中（值只做透传预设，不做类型校验）。

## 模型引用（`moduleRefs` / `functionRefs`）

- `moduleRefs`：每个都必须指向已登记模块，不得重复；模块内全部功能随之装配进模型。
- `functionRefs`：每个都必须指向已登记功能全名（`模块.标识符`），不得重复，且不得与 `moduleRefs` 已带入的功能重复；只装配被点名的单项功能。
- 模型必须至少声明 `moduleRefs` 或 `functionRefs` 之一；两者都没有的模型拒绝。

## 模板、产品快照与运行期

- **内置模板**：`specs/` 下的模型定义只是模板，`GET /api/v1/thing-model-templates` 返回摘要 `ModelSummary{id,name,revision,modules,productParams,telemetry[]}`；摘要中的 `telemetry` 按模型 `productParams` 的 `default` 值（缺省按实例规则 `min`）展开 `moduleInstance`。
- **产品自有物模型（1:1）**：创建产品时 `ExportModel(templateID, code)` 复制模型定义与它引用的模块定义（`moduleRefs` 及 `functionRefs` 所属模块，按模块名排序），并写入 `Snapshot{templateId, model, modules}`：模块与四类功能 `origin=standard`；存入 `iot_thing_model.definition`。`LoadSnapshot(data)` 校验根对象必须只含 `modelId` 的模型、各模块只含 `moduleId`，必须有 `templateId`，模块和功能必须显式声明 `standard` 或 `custom`；`specs/` 标准定义文件不得携带 `origin`。快照缺失返回 `model_not_found`。
- **物模型详情**：`ModelDetail(modelID, params)` 返回 `{id,name,description,revision,functionRefs,productParams,actionCard,modules[]}`；每个模块含 `moduleId,name,description,instances,expandedInstances`（按产品 `params` 展开的实例名）、`properties,telemetry,services,events,fields,enums,origin`，四类功能含 `origin`（`standard`/`custom`）。`GET /api/v1/products/{id}/thing-model` 即返回该结构。
- **遥测寻址**：`LookupTelemetry(modelID, moduleInstance, identifier, params)` 只在模型 telemetry 功能中匹配，且 `Contains(module, rule, params, moduleInstance)` 必须成立；上报与历史查询都必传 `moduleInstance` 与 `identifier` 并用它校验，不匹配返回 400 `unknown_telemetry`。
- **上报值校验与列映射**：`ValidateTelemetryValue(fn, value)` 按 `specs` 校验（`int32` 自然范围与 `min/max`、`int64/date` 整数、`enum` 必须命中 `specs.ref` 枚举、`float/double` 有限数与范围、`text` 长度且 ≤1024、`struct` 对象、`array` 数组与 `minSize`/`item` 逐项；整数拒绝小数截断），失败返回 400 `invalid_value`。落库映射：`bool → bool_val`、`int32/int64/enum/date → long_val`（`date` 为毫秒时间戳）、`float/double → double_val`、`text → str_val`、`struct/array → json_val`；详见 `ai/knowledge/iot-data-model.md`。
- **历史策略**：遥测 `history.mode` 决定历史写入（`0` 不写、`1` 值变化才写、`2` 距上次历史达到 `intervalSeconds` 才写），最新值按观测时间和首次接收时间判新旧；历史在业务事务提交后异步写时序库，详见 `ai/knowledge/iot-data-model.md`。
- **产品参数**：`iot_product.params` 保存校验后的产品参数（JSONB，默认 `{}`）；创建产品可带 `params`，更新产品可整体替换 `params`（替换时按产品自有物模型的 `productParams` 重新校验）；产品详情结构与列表接口都返回 `params`。

## 产品物模型编辑（ADR-0008、0009）

- 编辑只针对产品自有快照，不改内置标准 JSON；`moduleId`/`identifier` 不可改（遥测/历史/服务引用寻址键），`name` 可改三语显示名称。
- 改名保留原 `origin`：标准项改名后仍是 `standard`；自定义项改名后仍是 `custom`。
- 支持新增模块（`SINGLE`，或 `PRODUCT_COUNT` 且 `countSource` 必须是模型已有 `int32` 产品参数）与四类功能（属性/遥测/服务/事件）；新增节点由服务端写 `origin=custom`，追加后复用 `LoadSnapshot` 全量校验：属性/遥测 `dataType/sourceMode/specs/history`、属性 `valueSource/paramKey`、服务 `callType/input/output`、事件 `type/params` 规则同标准定义；新增服务/事件只能引用模型已有 `fields`，枚举 `specs.ref` 只能引用所属模块已有 `enums`。
- `PATCH /api/v1/products/{id}/thing-model` 一次执行一个 `{op:"rename"|"add", kind:"module"|"property"|"telemetry"|"service"|"event", ...}` 操作；`POST /api/v1/products/{id}/thing-model/reset` 按快照 `templateId` 重新导出标准模板，恢复后自定义项与改名全部清除、产品参数不变。
- 编辑/恢复直接更新 `iot_thing_model.definition` JSONB 与 `updated_at`，不新增迁移；服务层有互斥锁并刷新产品模型缓存，修改后新上报与前端表单立即按新模型生效。
- 本轮不编辑 `productParams`/`actionCard`/`fields`/`enums`，不删除单个自定义项（只能恢复标准模板）。运行时通过[设备接口](http-api.md)查询属性、设置期望值、执行服务与查询事件。

## 恢复后的遥测标识

- 恢复标准模板会移除自定义功能。仍有设备观测的自定义遥测，在快照内部 `retainedTelemetry` 按 `模块.标识` 保留类型和单位。查询按租户与产品限定，覆盖已经缩减的实例。连续恢复会保留这些约束，模型详情只展示活动定义。
- 同名重建时须沿用已观测的类型和单位，否则返回 409。变更语义可使用新标识。未采样、或相关设备都已删除时可以重新定义。复验见 `TestIntegrationTelemetryReuseAfterReset`。

## 新增/修改物模型

1. 改 `specs/` 下的模块或模板模型 JSON（或新增文件）。
2. `cd backend && go test ./internal/thingmodel/` 验证加载、校验、快照导出/回读、实例展开与产品参数校验通过。
3. 前端上报表单、物模型页按产品自有物模型与产品参数自动渲染，无需改前端代码；模板变化影响之后新建或显式恢复模板的产品（产品参数仍可通过 `PATCH /api/v1/products/{id}` 调整）。
