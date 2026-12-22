# 本机配置模板

> 用法：复制成仓库根目录的 `AGENTS.local.md`（已 gitignore、不入库），按自己的机器填写，用不到的节删掉。
> 只写对这台机器、这个人成立的信息；对所有协作者都成立的规则写 `AGENTS.md`。
> 个人口令、私钥、个人账号只能写在本文件，不得写进模板或仓库里的任何文件。
> 本文件不放宽 `AGENTS.md` 的红线（安全、删除、git 规则仍按 `AGENTS.md`）。

## 本机工具

- Go：`<版本 / 安装路径>`（要求 >= 1.23）
- Node：`<版本 / 安装路径>`（要求 >= 20，前端用 Vite 6）
- Python：`<版本 / 路径>`（跑 `scripts/` 下的自检与指针同步脚本）

## 本机数据库

- 本机 PostgreSQL 连接串（仅供自己开发用，不要指向共享/生产库）：
  `postgres://postgres:postgres@localhost:5432/app?sslmode=disable`
- 集成测试会清空 `public` schema，`TEST_DATABASE_URL`（业务库）与 `TEST_TIMESERIES_URL`（TimescaleDB 时序库）必须指向专用测试库（不要复用开发库）：
  `postgres://postgres:postgres@localhost:5432/app_test?sslmode=disable`
  `postgres://postgres:postgres@localhost:5432/app_timeseries_test?sslmode=disable`

## 本机端口与部署

- 后端默认 `:8080`，前端 dev 默认 `:5173`，compose 前端默认 `:8088`；端口冲突时写这里你本机改的值。
- 是否有 Docker、是否用 `deploy/install.sh` 起全栈：`<是/否>`

## 个人偏好

- 沟通语言 / 格式偏好（如无，可删本节）。
