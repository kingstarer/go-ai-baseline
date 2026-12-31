# 知识卡索引

> 用任务关键词 grep 本文件，命中后再读对应文件；不要全文读取。每张卡一个主题，文件名用短横线。只登记已验证的内容。

| 关键词 | 文件 | 一句话结论 |
|---|---|---|
| 主线 独立评审 避免过度设防 证据复用 重复派活 任务交接 复核 同版本 反例 验收 恢复 | review-evidence.md | 从真实入口检查触发条件和已有保护，用可重放样例判断是否补防护。核对工作树、输入与版本后复用证据 |
| bugctl SQLite 缺陷 查重 复验 request-key VERSION_CONFLICT worktree 漏检原因 | bugctl.md | 同一数据库按项目短码编号，重试核对请求键和版本。保留失败复验和再次修复记录，统计排除拒绝与重复项 |
| 接入 适配器 厂家 第三家 sim-a sim-b sim-c manual adapterCode 亮度 回执 requestNo result_unavailable 期望值 desired 采样周期 能力 | device-access.md | 按产品绑定协议，公共服务管归属与落库。用三个协议样本检验受理、执行、回读和版本确认 |
| 物模型 retainedTelemetry accessMode writeMode moduleId modelId moduleRefs functionRefs 三语 dataType unit history sourceMode valueSource paramKey specs fields enums 实例 instances SINGLE PRODUCT_COUNT productParams actionCard 校验 新增遥测 模板 快照 ExportModel LoadSnapshot origin standard custom 编辑 恢复模板 | thing-model.md | 模块+模型两层内嵌 JSON 启动全量校验（四类功能字段隔离、实例规则、productParams、actionCard、fields/enums）；PRODUCT_COUNT 按产品参数展开 `module:1..N` 并参与上报/历史寻址；产品创建时复制自有快照（1:1），可改名显示名/新增自定义模块与四类功能/恢复标准模板，标识符不可改、来源按项标 standard/custom |
| 表结构 租户 角色 system_session iot_device_desired iot_service_call iot_device_event iot_product params iot_thing_model iot_device root_did parent_did 遥测分列 最新值 历史 history.mode 变化记录 周期上报 设备更新 产品物模型一对一 级联 删除冲突 多实例寻址 两库 TimescaleDB 超表 双库 异步历史 降采样 值校验 origin 编辑快照 | iot-data-model.md | 业务库存产品/物模型/设备/最新值，时序库（TimescaleDB）存 `iot_telemetry_history` 超表（按天分块、7 天压缩、180 天保留）；提交后异步写历史、失败不影响上报；历史查询必填时间范围与 `raw/5m/1h/1d` 粒度；值列映射 `enum/date→long_val`、`struct/array→json_val`、`text→str_val(1024)` 并按 `specs` 校验；删除设备级联清除最新值和目标，调用与事件保留原设备 ID；产品物模型快照带 templateId/origin 可编辑恢复 |
| 迁移 migration schema_migrations checksum 0A000 压缩 恢复 乱序 baseline V1 cmd/migrate 建表 加字段 取号 撞号 renumber 登记表 双目录 timeseries | db-migrations.md | 两套嵌入目录（业务 sql/、时序 timeseries/）各自独立迁移与校验，共用全局唯一版本号与 docs/migrations.md 登记表；server 启动只校验两库；并行取号用 migration_number.py |
| 接口 API 路由 认证 登录 auth 权限 401 403 跨租户 404 错误体 error.code 状态码 CORS 中间件 历史查询 降采样 interval from to PATCH 产品编辑删除 设备删除 模板列表 产品物模型 params origin 物模型编辑 reset unknown_telemetry invalid_value | http-api.md | 标准库 ServeMux，错误体 `{"error":{"code","message"}}`，code 映射 400/401/403/404/409/500；历史查询必有 `moduleInstance/identifier/from/to` 与 `raw/5m/1h/1d` 降采样；产品/设备 CRUD、产品参数与多实例寻址；产品物模型 `PATCH` 改名/新增与 `POST reset` 恢复模板 |
| 构建 运行 环境变量 APP_DEMO_PASSWORD APP_ADMIN_USERNAME APP_ADMIN_PASSWORD PGPASSWORD APP_DATABASE_URL APP_TIMESERIES_URL APP_HTTP_ADDR 测试 TEST_DATABASE_URL TEST_TIMESERIES_URL smoke 冒烟 自检 脱敏 AI_ASSET_FORBIDDEN_WORDS 前端规则扫描 TimescaleDB | build-and-run.md | 后端 go build/vet/test；两库迁移与启动；前端 dev/lint/build；集成测试需两库测试连接串；smoke.sh 端到端冒烟含降采样断言；三个自检脚本 |
| Docker Dockerfile compose install 部署 nginx 容器 WEB_PORT TimescaleDB db-init app_timeseries | deploy.md | 多阶段镜像 + compose（TimescaleDB 含 app/app_timeseries → migrate → server → web），deploy/install.sh 入口，web 8088 |
| 前端 Vue router 会话 守卫 迟到响应 401 页面 代理 apiFetch 遥测表单 eslint 设备编辑 历史遥测 时间范围 粒度 物模型页 操作列 row-actions 产品参数 expandedInstances struct array JSON origin 标准 自定义 颜色 改名 新增 恢复模板 | frontend.md | 登录、产品、设备树、详情和物模型+ api 封装，/api 代理到 8080，lint/build 双检查，操作列统一 .row-actions；产品参数 JSON 编辑、多实例展开，历史按时间范围与粒度查询展示；物模型页以文字徽标+颜色区分标准/自定义并支持编辑/恢复模板 |
| ADR 决策 架构 | ../../docs/adr/README.md | 既有取舍：标准库 HTTP、物模型内嵌 JSON、遥测分列、迁移器语义、产品物模型 1:1 快照、产品参数与多实例寻址、双库遥测与异步历史写入、产品物模型编辑与标准自定义标识、设备接入与租户边界 |

新增知识卡时：先在 INDEX 登记关键词和一句话结论，再写卡片正文；只写已验证的内容。
