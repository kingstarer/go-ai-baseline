# HTTP 接口约定

路由集中注册在 `backend/internal/httpapi/router.go`，用 Go 1.22+ `net/http` 方法+路径模式（`GET /api/v1/devices/{id}`、`r.PathValue("id")`），不引第三方路由库。

## 认证与操作权限

`POST /api/v1/auth/login` 传 `{tenantId,username,password}`，响应 `{token,expiresAt,profile}`。健康检查、预检和登录允许匿名。其他请求携带 `Authorization: Bearer <token>`。`GET /api/v1/auth/profile` 回读租户、账号、角色和当前权限，`POST /api/v1/auth/logout` 撤销会话并返回 204。令牌有效期 24 小时，租户来自认证结果。缺失或过期 401，缺权限 403，他租户对象 404。JSON 请求只接受一个值，拒绝未知字段。

- 三个角色均有 `iot:read`，可查看设备、模型、历史、事件和操作记录。
- `operator`、`admin` 有 `iot:service:call`，可控制、取回执行回执、采集和同步配置。
- `admin` 有 `iot:write`，可维护产品、模型和设备，触发模拟情景及手工录入。

## 接口清单

| 方法与路径 | 说明 |
|---|---|
| `GET /healthz` | 存活检查，返回 `{"status":"ok"}` |
| `GET /api/v1/thing-model-templates` | 内置物模型模板摘要列表 `{"templates":[{id,name,revision,modules,productParams,telemetry}]}`（只用于创建产品时初始化；`telemetry` 按默认产品参数展开 `moduleInstance`） |
| `GET /api/v1/products` | 产品列表（每项含 `modelId` 与 `params`） |
| `POST /api/v1/products` | 创建产品（`code`、`name`、`templateId`、`adapterCode`，可选 `description` 和 `params`）；按模板复制一份产品自有物模型并校验 `params`（缺省必填取默认值）；返回 201 `{"product": ...}` |
| `PATCH /api/v1/products/{id}` | 改产品 `name`、`description`、`params`（至少一项，`params` 为整体替换并按物模型重新校验）；创建时固定 `code`、`templateId` 与 `adapterCode`，产品自有模型通过专用接口编辑；返回 `{"product": ...}` |
| `DELETE /api/v1/products/{id}` | 删除产品（连同其物模型与无引用数据）；仍有设备引用 → 409 `conflict`；成功 204 |
| `GET /api/v1/products/{id}/thing-model` | 该产品自有物模型完整展开 `{"model": {id, name, description, revision, functionRefs, productParams, actionCard, modules: [{moduleId, name, description, instances, expandedInstances, properties, telemetry, services, events, fields, enums, origin}]}}`；模块与四类功能带 `origin: standard|custom`；`expandedInstances` 按产品 `params` 展开，产品不存在 → 404 `product_not_found` |
| `PATCH /api/v1/products/{id}/thing-model` | 编辑产品自有物模型，一次一个操作：`{"op":"rename","kind":"module|property|telemetry|service|event","moduleId","identifier"?,"name":{zh-CN,en,th}}` 或 `{"op":"add","kind":"module|property|telemetry|service|event",...}`；同名恢复已经采样的遥测时变更单位或类型返回 409；标识符不可改；改名保留 `origin`，新增节点标记 `custom`；成功返回 `{"model": ...}`（同 GET） |
| `POST /api/v1/products/{id}/thing-model/reset` | 无请求体，按创建时模板恢复产品物模型为标准模板（清除自定义项与改名，不改产品 `params`）；返回 `{"model": ...}`；无法确定基线模板 → 400 `invalid_request` |
| `GET /api/v1/devices` | 设备列表 |
| `POST /api/v1/devices` | 登记设备（`productId`、`name`、`sn`、可选 `parentId`） |
| `GET /api/v1/devices/{id}` | 设备详情 + 最新遥测 `{"device": ..., "latestTelemetry": [...]}` |
| `PATCH /api/v1/devices/{id}` | 改设备 `name` 与/或 `lifecycleState`（1 启用、2 停用），至少一项；返回 `{"device": ...}` |
| `DELETE /api/v1/devices/{id}` | 删除设备（无子设备时删除业务库设备、期望值和最新值，保留调用与事件；时序库历史保留至保留期）；有子设备引用 → 409 `conflict`；成功 204 |
| `POST /api/v1/devices/{id}/telemetry` | 手工型录入遥测（`items: [{moduleInstance, identifier, value}]`，时间和来源由服务端生成），按产品物模型与产品 `params` 校验实例与值（`specs` 范围/枚举/长度/数组/有限数等）；事务提交后异步写历史，历史失败不影响响应 |
| `GET /api/v1/devices/{id}/telemetry/history` | 历史遥测：必填 `moduleInstance`、`identifier`、`from`、`to`（RFC3339，`from <= to`，总跨度 ≤31 天）；可选 `interval` 为 `raw/5m/1h/1d`（不传自动选最细粒度使点数 ≤1000：跨度 ≤1 天为 `raw`，非数值类型只允许 `raw`）。响应 `{"moduleInstance","identifier","dataType","unit","interval","points":[{t,value?}|{t,avg,min,max}]}`，`t` 为毫秒时间戳；raw 按时间升序，聚合按 UTC 桶升序 |

## 接入与运行时

`GET /api/v1/adapters` 列出可选接入方式。`GET /api/v1/devices/tree` 返回当前租户的设备树。以下路径接在 `/api/v1/devices/{id}` 之后。[第三家练习及复核方法](device-access.md)

| 方法与路径 | 输入及结果 |
|---|---|
| `GET /attributes` | `attributes` 展示属性值及其来源，`capabilities` 给出支持、可操作及原因 |
| `GET /desired`、`PUT /properties/{moduleInstance}/{identifier}` | 查询目标，或传 `{"value":30,"expectedVersion":0}` 保存目标。版本必填，首次用 0，修改用当前版本。返回 `desired` |
| `POST /desired/sync`、`POST /refresh` | 均无请求体，同步目标或主动采集。返回 `observation`，按观测结果回读最新数据 |
| `POST /simulate` | 管理员传 `{"scenario":"fault"}` 等受支持情景，返回 `observation` |
| `POST /services/{moduleInstance}/{identifier}` | 例如 `output:2/set_brightness`，传 `{"requestNo":"example-1","input":{"brightness":80}}`。可选 `timeoutMs` 为 1–300000，默认 30000。201 已完成、202 等待结果、200 同号重放，响应 `call` |
| `GET /service-calls`、`GET /service-calls/{callId}` | 分别查询调用列表及详情 |
| `POST /service-calls/{callId}/refresh` | 无请求体，按调用记录的关联号取回执行结果。设备主动采集另用 `POST /refresh` |
| `GET /events` | 必传 RFC3339 的 `from`、`to`，跨度最多 31 天，可选 `moduleInstance`、`identifier` |

## 错误体与状态码

- 统一错误体：`{"error":{"code":"...","message":"..."}}`，由 `respond.go` 的 `writeError` 输出。
- 领域错误 `iot.Error{Code, Message}` 由 `handleError` 映射状态码：`invalid_request` / `unknown_telemetry` / `invalid_value` → 400；`unsupported` / `conflict` → 409（PG 唯一约束冲突 `23505`、外键引用 `23503` 均在 `store_pg.go` 翻译成领域错误）；`product_not_found` / `device_not_found` / `model_not_found` → 404；未识别错误记日志并返回 500 `internal_error`。
- 产品 `params` 校验失败（未知键、缺必填、类型/范围/枚举/数组不合法）返回 400 `invalid_request`。
- 上报的 `moduleInstance` 不满足实例规则（如 `output:3`、`output:01`、`output` 而非规范 `output:1`）或遥测项不在模型内返回 400 `unknown_telemetry`。
- `invalid_id` → 400（路径参数不是正整数）。
- 历史查询缺少 `moduleInstance`/`identifier`/`from`/`to`、时间非 RFC3339、`from > to`、跨度 >31 天、`interval` 不在白名单、显式 `raw` 跨度 >1 天或点数超 1000（SQL `LIMIT 1001` 判定）、聚合桶数超 1000、非数值类型请求聚合粒度 → 400 `invalid_request`；遥测项不在当前模型内 → 400 `unknown_telemetry`；设备不存在 → 404 `device_not_found`。
- 上报值不满足 `specs` 或类型校验（含 `int32` 越界、`enum` 未命中枚举、`text` 超 1024、`float/double` 非有限数、`array` 元素不合法）→ 400 `invalid_value`。
- 物模型编辑载荷非法/校验失败（未知 `op`/`kind`、缺名称、重复或非法标识符、引用不存在字段/枚举、PRODUCT_COUNT 计数参数不存在）→ 400 `invalid_request`；产品不存在 → 404 `product_not_found`。
- 删除被引用实体（有设备的产品、有子设备的设备）→ 409 `conflict`；目标不存在 → 404 `*_not_found`；删除成功无响应体（204）。

## 中间件

- `recoverMiddleware`：panic 转 500 `internal_error` 并记日志。
- `requestLogMiddleware`：`slog` JSON 记录方法、路径、状态码、耗时。
- `corsMiddleware`：按 `APP_CORS_ORIGINS` 白名单放行，`OPTIONS` 预检返回 204，允许 PUT 和 Authorization。
- `authMiddleware` 在 CORS 之后解析身份，`withPermission` 校验路由对应权限。

## 请求解码

- `decodeJSON`：`http.MaxBytesReader` 限 1MB、`json.Decoder` 开 `UseNumber`、`DisallowUnknownFields`。
