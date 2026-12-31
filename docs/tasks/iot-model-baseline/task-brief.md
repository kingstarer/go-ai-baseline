# 任务书 · IoT 物模型与设备接入示范

> 2026-12-31 · 用户授权实施 · 主线负责集成与验收，开发按工作树分工。基准为 206fea5，按[定稿](plan.md)交付。

## 开工与范围

读根 AGENTS、SOUL、ai/README、子目录 AGENTS、[派活约束](../../../ai/delegation.md)、[决策索引](../../adr/README.md)和方案。按关键词查知识。首版全新安装，物模型、双厂家、双租户、权限和真实回读构成一条可运行主线。只使用本地模拟设备与本任务独立数据库。各工作树按文件归属开发，主线同步文件并维护共享资料、台账及报告。按本机启动流程验收，验收后合入并推送 `main`。具体路径与人员由本地会话传达。

| 需求 | 交付和修改范围 | 实测入口 |
|---|---|---|
| R1 | 身份与初始化。主线负责认证、HTTP、启动、演示数据、CI、冒烟集成和部署配套 | V1–V3、V10 |
| R2 | 物模型与协议。接入开发负责 `backend/internal/thingmodel/`、`backend/internal/access/` 和冒烟脚本，六模板八模块，A/B 及 C 验证样例 | V4–V9 |
| R3 | 公共层与双库。核心开发负责 `backend/internal/iot/`（认证除外）、`backend/internal/migrate/`。已取号 V20261231_01 业务，V20261231_02 时序。身份表由主线合入业务迁移 | V1–V8 |
| R4 | 前端开发负责 `frontend/`，从登录、授权到产品、设备、模型编辑和回执、配置、事件、模拟演示 | V2–V8、V10 |
| R5 | 主线核对各方最终差异、真实数据库与浏览器验收、知识回写 | V1–V10 |
| R6 | 主线整理协作规则与开源脱敏检查，交付可选的本地缺陷工具、实体、技能、知识卡与各 IDE 指针 | 独立构建、并发和备份黑盒、自检、缺陷复验 |

## 接口约定

- 路径、角色、状态按方案 §5、§6。JSON 小驼峰。新增产品传 `adapterCode`（`manual`、`sim-a`、`sim-b`），产品与设备返回该字段。账号登录 `{tenantId,username,password}` 返回 `{token,expiresAt,profile}`，profile 含 `tenantId,userId,username,permissions,roles`。演示租户 1、2，各有 admin、operator、viewer，口令运行时注入。
- `GET /adapters` 返回 `{adapters:[{code,name}]}`。设备树 `{tree:[{...device,children}]}`。设备 `GET /attributes` 返回 `{attributes:[...],capabilities:[...]}`，能力项含 `moduleInstance,identifier,category,supported,allowed,reason`。类别用复数 `properties,telemetry,services,events`。设备属性含 `value,accessMode,valueSource`。目标读写返回 `desired`，提交 `{value,expectedVersion}`，响应字段 `value,desiredVersion,syncState,syncReason`。`POST /desired/sync` 同步该设备，`POST /refresh` 采集，`POST /simulate` 传 `{scenario}`。动作完成后重读面板。
- `POST /services/{moduleInstance}/{identifier}` 传 `{requestNo,input,timeoutMs?}`，调亮度时 `input` 为 `{"brightness":80}`。服务动作和取回返回 `{call}`，列表 `{calls}`。事件 `{events}`。标准状态、关联号、原始模拟值与执行次数可查。现有详情、模型、遥测格式沿用项目封装。跨模块变更先通知相关方并在此同步。

## 影响与验收

按[影响面及已有测试](plan.md#8-实施顺序与影响面)和[验收表](plan.md#9-验收设计)执行，补关键防回归用例。独立测试库与启动库分开。执行者交回改动、验证、未验项和接口差异，主线写交付报告、登记工作日志。
