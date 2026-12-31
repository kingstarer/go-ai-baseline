# 本机配置模板

> 用法：复制成仓库根目录的 `AGENTS.local.md`（已 gitignore、不入库），按自己的机器填写，用不到的节删掉。
> 只写对这台机器、这个人成立的信息；对所有协作者都成立的规则写 `AGENTS.md`。
> 这里只记环境变量名和本机配置入口。凭据由运行环境或密钥管理器提供。
> 本文件不放宽 `AGENTS.md` 的红线（安全、删除、git 规则仍按 `AGENTS.md`）。

## 本机工具

- Go：`<版本 / 安装路径>`（后端 1.23+，可选 bugctl 1.24+）
- Node：`<版本 / 安装路径>`（建议 22，前端用 Vite 6）
- Python：`<版本 / 路径>`（跑 `scripts/` 下的自检与指针同步脚本）
- 可选的协作入口与角色偏好：`<当前 IDE / 可用的独立评审入口>`。写明适用范围，授权以用户指示为准。
- 项目缺陷入口：`<已有跟踪系统或本地 bugctl>`。使用 [bugctl](tools/bugctl/README.md) 时记录项目短码、可执行文件与数据库的绝对路径，供各工作树和工具复用。

## 本机数据库

- 开发库变量 `APP_DATABASE_URL` 和 `APP_TIMESERIES_URL`。本机口令用 `PGPASSWORD` 注入。示例
  `postgres://postgres@localhost:5432/app?sslmode=disable` 和 `postgres://postgres@localhost:5432/app_timeseries?sslmode=disable`
- 集成测试会清空 `public` schema，`TEST_DATABASE_URL`（业务库）与 `TEST_TIMESERIES_URL`（TimescaleDB 时序库）必须指向专用测试库（不要复用开发库）：
  `postgres://postgres@localhost:5432/app_test?sslmode=disable`
  `postgres://postgres@localhost:5432/app_timeseries_test?sslmode=disable`

## 本机端口与部署

- 后端默认 `:8080`，前端 dev 默认 `:5173`，compose 前端默认 `:8088`；端口冲突时写这里你本机改的值。
- 是否有 Docker、是否用 `deploy/install.sh` 起全栈：`<是/否>`

## 个人偏好

- 沟通语言 / 格式偏好（如无，可删本节）。
