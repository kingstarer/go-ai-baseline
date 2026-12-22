# ADR-0001 标准库 net/http，不引 Web 框架

- 状态：已接受（2026-12-21）

## 背景

后端只需要少量 JSON 接口，Go 1.22+ 的 `net/http` 已支持方法 + 路径模式路由（`GET /api/v1/devices/{id}`、`r.PathValue("id")`），中间件用普通函数包装即可。

## 决定

- 路由、中间件、JSON 编解码全部使用标准库，不引入 gin/echo/chi/fiber 等框架。
- 中间件顺序固定：recover 最外层，其次请求日志、CORS、业务 mux。

## 代价与边界

- 参数绑定、校验、错误处理要自己写少量辅助函数（`decodeJSON`、`writeError`、`handleError`）。
- 需要路由分组、自动参数校验或大量 HTML 模板时，再评估引入框架；只增 JSON API 时保持现状。

## 重新评估条件

接口数量增长到路由表难以维护、或需要框架特有的能力（OpenAPI 自动生成、复杂中间件生态）且自写成本明显更高时。
