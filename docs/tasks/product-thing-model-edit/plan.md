# 方案：产品自有物模型编辑与标准/自定义标识

> 状态：已完成并验证 ｜ 日期：2026-12-22 ｜ 关联：ADR-0005（产品与物模型快照）、ADR-0006（产品参数与多实例寻址）、ADR-0008（产品物模型编辑与标准/自定义标识）

## 0. 一句话结论

在“创建产品时选择内置标准物模型模板”的基础上，开放**产品自有物模型编辑**：允许改模块/功能的显示名称、新增模块与四类功能（属性/遥测/服务/事件）；标识符不可改，改名不改变标准身份，新增项显式标记为自定义；物模型页用文字标签 + 颜色区分标准/自定义，并支持一键恢复标准模板。

## 1. 目标与范围

- 目标：标准物模型仍是内置 JSON；产品创建时选择模板生成自有快照；产品可在页面上基于快照编辑自己的物模型，并清楚区分哪些是标准、哪些是产品自定义。
- 做：
  - 快照增加 `templateId` 与节点级 `origin`（`standard` / `custom`）元数据；
  - 新增产品物模型编辑接口与恢复标准模板接口；
  - 物模型详情接口对模块与四类功能返回 `origin`；
  - 前端物模型页：标准/自定义颜色 + 文字标签、改名表单、新增模块/属性/遥测/服务/事件表单、恢复标准模板按钮；
  - 单测、PG 集成测试、冒烟与文档/知识卡/ADR 同步。
- 本轮不做：
  - 不支持修改 `moduleId` / `identifier`（标识符是上报、历史与服务引用的寻址键）；
  - 不支持编辑 `productParams`、`actionCard`、`fields`、`enums`（该项新增服务/事件只能引用模型已有的 `fields`；新增属性/遥测的 `specs.ref` 只能引用所在模块已有的 `enums`）；
  - 不支持删除单个自定义项（只支持“恢复标准模板”整体恢复）；
  - 不做标准物模型管理页（标准定义继续在 `backend/internal/thingmodel/specs/*.json` 维护并内嵌）；
  - 不做属性/服务/事件的运行期读写调用（仍只提供遥测上报与历史查询）。
- 已定决策（用户确认，2026-12-22）：
  - “改名”只改显示名称 `name`，不改 `moduleId`/`identifier`；改名后仍是标准项（平台按 `moduleId + identifier` 识别，不按显示名）。
  - 新增支持模块与四类功能（属性、遥测、服务、事件）。
  - 标准/自定义按项标记：未改标准项保持标准；新增模块/功能为自定义；改名保留原 `origin`；自定义项改名后仍为自定义。
  - 编辑方式为结构化表单，并提供“恢复标准模板”。
  - 标准物模型/模块保持内置 JSON。
- 依赖的既有能力 / 已接受 ADR：ADR-0002（物模型内嵌 JSON 启动校验）、ADR-0005（产品与物模型 1:1 快照）、ADR-0006（产品参数展开与多实例寻址）、ADR-0007（遥测历史）。不新增表结构或迁移。
- 与 ADR 的核对：沿用产品自有物模型快照（ADR-0005），新增编辑只更新 `iot_thing_model.definition` JSONB；`moduleId + identifier` 身份与实例展开规则不变（ADR-0006）；不触碰遥测历史存储（ADR-0007）。

## 2. 现状与影响面

- 现状（公开基线 `2db84e2`）：
  - 标准定义在 `backend/internal/thingmodel/specs/*.json`，`LoadEmbedded()` 启动校验；模型只引用标准模块/功能（`loader.go` 拒绝模型自定义功能）。
  - `ExportModel(templateID, modelID)` 生成 `Snapshot{model, modules}` 存 `iot_thing_model.definition`；产品创建后无编辑接口（只有 `PATCH /api/v1/products/{id}` 改 name/description/params）。
  - `iot.Service.ModelDetail` 使用按产品缓存的快照 Registry；`ThingModelsView` 只读展示模块与四类功能、产品参数、动作卡片。
- 会碰到的共享资源与调用方：
  - `thingmodel`：`Snapshot` / `Definition` / `Function` 结构、`ExportModel` / `LoadSnapshot` / `ModelDetail`、`loader.go` 校验（标准定义禁止 `origin`）；影响 `Service`、测试、快照导出回读。
  - `iot`：`BusinessStore` 增加保存产品模型方法；`Service.ModelDetail` 返回 origin 并新增编辑/重置方法；`modelCache` 在编辑/重置后失效；`fakeStore` / 集成测试适配。
  - `httpapi`：`GET /api/v1/products/{id}/thing-model` 响应加 `origin`；新增 `PATCH /api/v1/products/{id}/thing-model`、`POST /api/v1/products/{id}/thing-model/reset`。
  - `frontend`：`src/api/iot.ts` 类型与调用；`ThingModelsView.vue` 表单/颜色/重置；`DeviceDetailView.vue` 自动读取最新模型（新增遥测后即可上报/查历史）。
- 已有测试保护：`thingmodel` 加载/快照/导出回读测试、`iot` fake 与 PG 集成测试、`httpapi` handler 测试、`scripts/smoke.sh`。编辑能力属于新增行为，需要新测试覆盖。

## 3. 方案

### 3.1 数据与存储

- **不新增数据库迁移**：继续使用 `iot_thing_model.definition` JSONB。
- `Snapshot` 扩展：
  - `templateId`：记录产品创建时选择的基线标准模板，用于“恢复标准模板”；`ExportModel` 写入。
  - 模块 `Definition.origin` 与功能 `Function.origin`：`standard` / `custom`；`ExportModel` 统一写 `standard`；加载旧快照缺失时归一化为 `standard`；`LoadSnapshot` 只接受 `standard` / `custom`（空视为 `standard`）；内置 `specs/*.json` 禁止携带 `origin`（`LoadFS` 校验）。
  - 新增模块/功能由编辑接口写入 `origin=custom`；改名保留原 `origin`；恢复模板重新 `ExportModel`，全部回到 `standard`。
- 旧快照兼容：`templateId` 缺失时，恢复模板按 `ExportModel(每个内置模板, product.ModelID)` 对比模块/模型定义匹配唯一模板；匹配不到返回 400 `invalid_request`。
- Store：`BusinessStore.UpdateProductModel(ctx, productID, definition []byte) error` 更新 `iot_thing_model.definition` 与 `updated_at`（不存在返回 `product_not_found`/`model_not_found` 由服务层先查产品）。`PostgresStore`、`fakeStore`、`memStore` 同步实现。
- 服务层编辑流程：读取产品与当前定义 → 解析 `Snapshot` → 校验操作并修改副本 → 序列化 → `LoadSnapshot` 全量校验 → 保存 → 删除 `modelCache` 对应项。进程内用互斥锁串行化同一 Service 的编辑/重置；多实例并发最后写入生效（单实例基线，写入文档边界）。

### 3.2 接口与行为

- `GET /api/v1/products/{id}/thing-model`：现有响应不变，模块 `ModuleDetail` 与四类功能 `Function` 增加 `"origin": "standard" | "custom"`；`productParams` / `actionCard` 保持模板定义，不标记 `origin`、本轮不可编辑。
- `PATCH /api/v1/products/{id}/thing-model`：一次请求一个编辑操作，成功返回更新后的完整 `ModelDetail`（同 GET）。
  - 改名：
    ```json
    {"op":"rename","kind":"module|property|telemetry|service|event","moduleId":"device","identifier":"online","name":{"zh-CN":"...","en":"...","th":"..."}}
    ```
    `kind=module` 时省略 `identifier`；三项名称必填非空；仅更新显示名称，保留 `origin`。
  - 新增模块：
    ```json
    {"op":"add","kind":"module","moduleId":"custom_sensor","name":{"zh-CN":"...","en":"...","th":"..."},"description":"可选",
     "instances":{"kind":"SINGLE"} }
    ```
    `PRODUCT_COUNT` 时 `instances` 为 `{"kind":"PRODUCT_COUNT","countSource":"outputCount","min":1,"max":4}`，`countSource` 必须是当前模型 `productParams` 中已声明的 `int32` 参数。新模块 `origin=custom`，无函数/字段/枚举，可继续在其中新增功能。
  - 新增功能：`kind` 为 `property` / `telemetry` / `service` / `event`，`moduleId` 指向已有模块（标准或自定义），`identifier` 在该模块全模型命名规则下唯一，`name` 三项必填；按类别带字段：
    - `property`：`dataType`（白名单）、`unit`（可选白名单）、`sourceMode`（`device_only`/`derivable`）、`valueSource`（`device_registry`/`device_report`/`product_params`，后者必须带 `paramKey` 且指向模型 `productParams`），`specs` 可选（`enum` 的 `ref` 必须在该模块已有 `enums` 中）。
    - `telemetry`：`dataType`、`unit` 可选、`sourceMode`、`specs` 可选、`history` 可选（`mode` 0/1/2；`mode=2` 带 `intervalSeconds` 60..86400）。
    - `service`：`callType`（`sync`/`async`）、`input`/`output` 可选 `[{ref, required?}]`，`ref` 必须能在该模块或模型已有 `fields` 中找到。
    - `event`：`type`（`info`/`alert`/`error`）、`params` 可选 `[{ref, required?}]`，`ref` 规则同服务。
  - 所有新增节点写 `origin=custom`；标识符/大小写等规则复用 `LoadSnapshot` 全量校验，失败统一返回 400 `invalid_request` 并带明确原因。
- `POST /api/v1/products/{id}/thing-model/reset`：无需请求体；用产品快照的 `templateId`（旧快照按匹配）重新导出标准模板快照并保存，返回更新后的 `ModelDetail`；产品 `params` 不变；匹配不到模板返回 400 `invalid_request`。
- 错误映射：产品不存在 `product_not_found` 404；编辑载荷/模型校验失败 `invalid_request` 400；快照缺失 `model_not_found` 404；未知遥测查询行为不变。

### 3.3 前端与交互

- `frontend/src/api/iot.ts`：`FunctionSpec` / `ModuleDetail` 增加 `origin?: 'standard' | 'custom'`；新增 `editProductThingModel(productId, body)`、`resetProductThingModel(productId)`。
- `ThingModelsView.vue`：
  - 顶部增加图例：`标准`（蓝/灰标签）与 `自定义`（橙色标签）；模块标题、模块卡片左边框、每类功能的名称单元格显示文字徽标 + 对应颜色（不只用颜色区分）。
  - 每个模块与功能行提供“改名”内联表单（中文/英文/泰文三个名称输入，空英文/泰文自动用中文补齐；保存后调用 rename 并刷新详情）。
  - 提供“新增模块”按钮与各模块下的“新增属性/遥测/服务/事件”按钮，打开结构化表单：按 3.2 字段渲染控件；`specs`/`history` 用 JSON 文本输入并做语法预校验，其余类型/范围严格以后端 `invalid_request` 为准；服务/事件 refs 用逗号分隔文本转数组。
  - 提供“恢复标准模板”按钮（二次确认），成功后刷新；页面显示后端错误信息。
  - 新增遥测后，设备详情页现有模拟上报表单/历史查询自动按最新模型渲染，无需改 DeviceDetail 代码。
- 样式沿用 `style.css` 全局类（新增 `.origin-badge`、`.origin-standard`、`.origin-custom`），不改现有表格操作列约定。

### 3.4 边界与异常

- 校验集中在服务层 + `LoadSnapshot`（信任边界）：操作字段未知/缺必填/标识符重复/新增标识符与原标准冲突/枚举引用不存在/服务事件 ref 不存在等一律 400 `invalid_request`；不静默修正输入（除英文/泰文为空由前端补齐后再提交）。
- 所有编辑仅通过 API 进行；前端不直接发送整份快照，也不允许修改 `moduleId`/`identifier`；旧快照默认标准、模板匹配失败给出可读错误。
- 改名不改身份，因此遥测寻址与历史查询不受影响；新增遥测只有上报过才有历史，旧历史不因新增模型项改变。
- 无新增重试链路；保存失败不修改内存/缓存。

## 4. 取舍、风险与兼容

- 放弃方案：
  - 直接编辑整份快照 JSON：实现小但用户容易写出非法物模型且不符合“表单编辑”。
  - 按内置标准库在读取时动态判定 `origin`：无法表达“新增一个与标准同名的模块/功能”且与“标准/自定义是显式业务属性”的约定冲突；采用快照显式 `origin`，改名时由后端保留。
  - 新增 `template_id` 列/表：需要迁移；改用快照 `templateId` 元数据，旧快照用模板匹配回退。
- 风险与边界：
  - 修改产品模型后，已上报的旧遥测/历史按旧 `moduleInstance + identifier` 仍在库里；改显示名称不影响寻址，后续若删除标识符（本轮不支持）才会失配。
  - 并发编辑在单实例内串行，多实例最后写入生效；不提供版本号/冲突检测。
  - 新增 `fields`/`enums`、编辑 `productParams`/`actionCard`、删除单项未做，留在后续需求。
- 是否过度设防：只做一层模型校验（复用 `LoadSnapshot`）+ API 约束不可改标识符，不叠加多套校验器。

## 5. 验证与验收（写成真实动作）

| V# | 动作（入口 / 命令 / 操作） | 期望结果 | 证据 |
|---|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 无输出、四包通过 | 终端输出 |
| V2 | `TEST_DATABASE_URL=... TEST_TIMESERIES_URL=... go test -p 1 -count=1 ./...` | 含 PG 集成测试：创建产品后改名保持 `standard`、新增模块/四类功能为 `custom`、新增遥测可上报、恢复模板后回到 `standard` 且自定义项消失 | 终端输出 |
| V3 | 启动后端后跑 `scripts/smoke.sh` 并补充产品物模型编辑/恢复请求（curl） | 原 15 步冒烟通过；改名/新增/恢复各断言成功，标准/自定义 `origin` 与遥测上报正确 | 终端输出 |
| V4 | `cd frontend && npm run lint && npm run build`；页面人工检查 `http://localhost:5173/thing-models` | 构建通过；标准/自定义颜色与文字标签、改名/新增表单、恢复按钮可用（Playwright 或人工核对） | 终端输出/页面截图路径 |
| V5 | `python scripts/check-ai-assets.py && python scripts/sync_skill_pointers.py && python scripts/check-frontend-rules.py` | 全过 | 终端输出 |

## 6. 待确认事项

- 无待确认；已按用户 2026-12-22 确认的范围（只改名不改标识符、改名仍标准、新增四类功能与模块、按项标记、表单编辑+恢复标准模板、标准定义保持内置 JSON）编写。确认本方案后建任务书与台账实施。

## 7. 评审记录

- 用户 2026-12-22 已通过问答确认范围；未指定独立评审方，按用户确认执行。
