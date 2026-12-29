# Go 开发约束

> 通用起步版。按具体项目调整；与项目现有约定冲突时，以项目为准。

## 格式与检查

- 代码以 `gofmt` 为准；提交前 `gofmt -l .` 无输出。
- `go vet ./...` 必须通过；项目有 lint 工具（golangci-lint 等）时一并跑。
- 测试命令：`go test ./...`；并发相关改动用 `go test -race ./...`。
- 保持文件原编码；shell 脚本用 LF 行尾（Windows 写出的 CRLF 在 Linux 上会报 `\r` 错误）。

## 错误处理

- 在掌握业务上下文的边界处理错误。中间层用 `%w` 保留原因，负责收口的一层记录结果。批量处理保留各项结果，区分无目标、部分成功和全部失败。提前返回或跳过预期动作时，优先用已有业务记录说明原因。
- 包装错误带上下文：`fmt.Errorf("load config %s: %w", path, err)`；用 `errors.Is` / `errors.As` 判断。
- 不用 `panic` 做普通错误控制；库代码不 panic，`main` 里不可恢复的启动错误除外。
- 日志不打印凭据、令牌、个人数据。
- 预期空态（查不到、不可见、尚未上报）用返回值或状态字段表达，不用错误兜成空；调用方能区分「没有数据」和「出错了」。
- 可降级只捕获具体错误并记录 WARN/ERROR（对象、操作、原因），返回带降级标记的结果；确实要忽略的清理错误才可空处理，并写注释说明。
- **默认不自动重试**：同步请求、HTTP 客户端、DAO 只做单次尝试 + 明确超时；确需重试时全链路只保留一层重试归属（通常是队列/任务层），并满足幂等（或确认未触达下游）+ 次数/退避/总时延上限，不在每层客户端再叠自动重试。
- 对外错误按稳定 `code` 判断，不按 `message` 文案匹配；已知业务失败用对应错误码，`500` 只留给无法归类的意外错误，不把内部错误信息返回调用方。

## 并发与资源

- `context.Context` 作为第一个参数，贯穿调用链；可取消的操作都接 context。
- 每个 goroutine 明确退出路径、错误去向和等待方。调度负责唤醒，业务层核实有效期。按业务允许范围处理短延迟与钟差，明确截止的操作仍要检查到期。定时任务用受控时间测边界，核对后续一轮能继续执行。
- channel 要有明确的归属与关闭方；不在接收端关闭 channel。
- 共享状态用锁或明确的所有权，不靠"感觉不会并发"。
- 注意循环变量、slice/map 并发读写等常见问题；用 `go vet` 和 `-race` 兜底。

## 接口与兼容

- 接口尽量小；接受接口、返回具体类型。
- 不随便改公开 API、函数签名和结构体字段；必须改时评估调用方并保持向后兼容。
- 不随意新增第三方依赖；新增前说明理由，确认维护状态和许可证。

## 测试

- 表驱动测试优先；测试名说清场景。
- 修 bug 先写复现，再改代码；断言行为，不断言实现细节。
- 改共享资源（公共函数、被多处调用的接口、公共组件）前先补保护性测试，见 `review.md`。
- 测试不依赖网络与外部服务；必须依赖时做成可选/集成测试并说明。

## 提交

- 一个提交只做一件事；提交信息说清做了什么、为什么。
- 不提交注释掉的死代码、临时调试代码和无关格式化。
- 构建命令以仓库 README / Makefile 为准；升级 Go 版本或依赖单独提交并说明影响。

## 分层与依赖方向

- `cmd/<入口>` 只做装配：读配置、建日志、连库、跑迁移、起 HTTP、等退出信号。
- `internal/httpapi` 只管 HTTP：路由、中间件、解码、错误码映射；不写 SQL、不放业务规则。
- 业务包（如 `internal/iot`）定义 `Store` 接口与领域错误，规则写在 Service；DB 实现单独放 `store_pg.go`，不把 `pgx` 类型漏进接口。
- 领域错误用 `iot.Error{Code, Message}` 这类结构，HTTP 层集中映射状态码，不在业务层写 `http.Status*`。
- 配置全部来自环境变量，带本地默认值；凭据不进仓库。

## 扩展点：显式类型码 + 单一注册表

- 存在多种实现/协议/厂商/策略时，在配置或数据里用显式类型码标识，按类型码从**唯一注册表**分派；核心流程只依赖接口，不写「如果是 A 实现就…」的分支。
- 类型码与配置在入口校验，之后只传已解析的类型和接口。测试地址、账号、样本编号和模拟器特例放入配置或夹具。协议常量注明依据并用测试固定。
- 新增一种实现 = 类型码 + 实现 + 注册项 + 测试 + 配置示例，不改核心编排流程。
- 兼容旧数据缺类型码时只允许一处写明范围的默认值或迁移，不靠字符串/地址猜类型。

## 数据访问与迁移

- 改表结构、迁移或物模型前先核对 `docs/adr/README.md` 已接受决策；与决策冲突先写新 ADR 取代，不在实现里绕开。
- SQL 用 `pgx/v5`，显式写列名，不写 `SELECT *`。
- 单库内必须同时生效的写入用短事务，检查 `Commit` 的返回值，冲突按唯一约束、条件更新或必要的行锁处理。避免在事务里等待网络。业务库和时序库分别提交，写明第二步失败时的可见结果、重试依据与恢复入口。
- **实体引用用关联表**：字段值是「引用另一实体的多个 id」时一行一个引用建关联表，不用 JSON 数组或逗号串（删除反查要能走索引）；时刻列表、星期、纯展示配置这类非实体引用不拆。
- 驱动错误在 store 层翻译成领域错误（如唯一冲突 `23505` → `conflict`），不把 PG 错误码漏到上层。
- 迁移脚本按库放 `internal/migrate/sql/`（业务）或 `internal/migrate/timeseries/`（时序），用 `//go:embed` 内嵌；命名 `V{版本}__{英文描述}.sql`：基线 `V1__init.sql`，增量 `V{yyyyMMdd}_{两位序号}__{描述}.sql`；版本按数字段比较；两库共用全局唯一版本号与 `docs/migrations.md` 登记表，各自目录内独立校验乱序。
- **已发布脚本不改、不改名**（`schema_migrations` 存 sha256，改了就校验失败）；只新增脚本。
- **禁止乱序**：新脚本的版本必须大于已应用的最大版本；并行任务（多人或多 AI 分支/worktree）先在 `scripts/migration_number.py next --task <任务>` 取号登记到 `docs/migrations.md`，合入前 `check`，号偏小就 `renumber` 改大（旧号作废不复用）。每个 V*.sql 都必须登记为「已建脚本/已合入」。
- **不自动 baseline**：库里有表却没有 `schema_migrations` 时迁移器拒绝执行，手工建过表的库先重建或人工处理。
- **迁移独立执行**：应用启动不跑 DDL（`cmd/server` 只做 `migrate.VerifyBusiness` / `VerifyTimeseries`）；部署/开发都显式跑 `cmd/migrate`。
- 种子数据只 `INSERT ... ON CONFLICT DO NOTHING`，迁移脚本不对已有行 UPDATE/DELETE（页面维护的数据以页面为准）。
- 破坏性变更（删列、改类型、收紧约束）分两步：先发兼容版本，再发清理脚本。
- 不提供 down 脚本；回滚靠恢复数据库备份。
- SQL 时间列用 `TIMESTAMPTZ` 并显式传 `time.Time`。

## HTTP 与 JSON

- 路由用标准库方法+模式（`GET /api/v1/devices/{id}`），不引第三方路由库。
- 请求体解码：`MaxBytesReader` 限制大小、`UseNumber`、`DisallowUnknownFields`；解码失败返回统一错误体。
- 错误体统一 `{"error":{"code":"...","message":"..."}}`；业务错误按 code 映射状态码，未识别错误记日志后返回 500，不把内部错误信息原样返回。
- 中间件顺序：recover 在最外层，其次日志、CORS、业务路由。
- 需要跨源时按白名单放行，不写 `*` 了事（除非确为公开接口）。

## 内嵌资源与启动校验

- 物模型、迁移 SQL 这类启动即需的资源用 `//go:embed`，校验失败直接阻止启动并打日志。
- 对外暴露的配置/规则文件不交给运行环境随意改；改定义 = 改代码 + 测试。

## 数据管理页面（增删改查完整）

- 面向实体（产品、设备、配置等）的数据管理页面，方案阶段逐项列出**增、删、改、查**的接口与页面入口；本轮不做某项必须写明原因与替代操作，不默认省略。
- 查：列表展示核心字段，并能进入详情或展开查看关联数据（如设备的最新与历史遥测）；空数据有空态。
- 增：表单创建，成功后刷新列表并给出反馈。
- 改：提供可编辑字段的编辑入口；唯一编码、已绑定物模型这类不可改字段只读展示并说明原因。
- 删：提供删除入口并二次确认；被其他记录引用时由服务端拒绝并返回 `conflict`，页面展示原因；无引用时按约定级联清理（如遥测随设备删除）。
- 后端配套：实体的列表、创建、更新、删除接口沿用同一路径前缀与错误口径；目标不存在返回 `*_not_found`，被引用返回 `conflict`，删除成功返回 204。

## 前端（Vue 3 + TypeScript + ESLint）

- `strict` 模式，`npm run build` 先过 `vue-tsc --noEmit` 再打包；提交前 `npm run lint` 必须为 0 错误。
- ESLint 用 flat config（`frontend/eslint.config.js`）：Vue essential 规则 + typescript-eslint recommended，只保留防错规则，不启用大段排版警告。
- 所有请求集中在 `src/api/` 封装。列表切换筛选时处理迟到响应，提交时固定本次确认的参数。等待期间改选不能影响在途操作。按条展示失败与待确认项，重试前先查清上次执行结果。
- 组件按页面放 `src/views/`，表单做基础校验，类型合法性以后端为准；数据管理页面按「数据管理页面（增删改查完整）」收口完整操作。
- 表格单元格内两个及以上可点击操作（链接、按钮）统一包在 `.row-actions` 容器，间距只在 `style.css` 定义一次；不靠手写 margin 或空格分隔。提交前跑 `python scripts/check-frontend-rules.py`（CI 也跑）。
- 开发代理 `/api` → 后端端口，见 `vite.config.ts`；不在前端硬编码后端地址。

## 容器与部署

- `backend/Dockerfile` 多阶段构建静态二进制（`server` + `migrate` 在同一个镜像）；`frontend/Dockerfile` Node 构建 + nginx 托管，nginx 把 `/api/` 反代到 `server:8080`。
- `deploy/docker-compose.yml` 顺序：`db`（healthcheck）→ `migrate`（一次性，完成后退出）→ `server`（等 migrate 成功）→ `web`。
- 镜像内不打包真实凭据；`deploy/.env` 不入库，模板 `deploy/.env.example`；入口脚本 `deploy/install.sh {up|down|ps|logs|migrate|restart}`。
- 本机验证命令：`python scripts/check-ai-assets.py`、`python scripts/sync_skill_pointers.py`、`python scripts/check-frontend-rules.py`、`bash scripts/smoke.sh`。

## 技能与指针

- 技能正文唯一放在 `ai/skills/<name>/SKILL.md`；`.claude/.agents/.codebuddy/.qoder/.workbuddy` 下的 `skills/<name>/SKILL.md` 是指针，由 `scripts/sync_skill_pointers.py --fix` 生成，禁止手改。
- 新增/删除技能或修改技能 `description` 后必须重跑同步脚本；CI 的 `assets` 任务会检查指针一致性。
