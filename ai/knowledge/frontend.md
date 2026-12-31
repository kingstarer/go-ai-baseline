# 前端结构与约定

`frontend/`：Vue 3.5 + vue-router 4 + Vite 6 + TypeScript 5.7（strict）+ ESLint 9（flat config），无状态管理库与 UI 组件库。

## 目录

| 路径 | 作用 |
|---|---|
| `src/main.ts` | 会话恢复与路由守卫，`/login` 登录。`/` 重定向 `/devices`，`/products`、`/devices`、`/devices/:id`、`/thing-models` |
| `src/App.vue` | 当前租户、角色、退出及顶部导航（设备 / 产品 / 物模型）+ `RouterView` |
| `src/api/auth.ts` | 在 sessionStorage 保存会话票据，启动后向服务端重新获取身份。登录、退出和到期切换会话版本，旧会话迟到响应丢弃 |
| `src/api/http.ts` | `apiFetch<T>(url, init)`：非 2xx 取后端 `error.message` 抛 Error；204 返回 undefined |
| `src/api/iot.ts` | 接口类型与 `iotApi.*` 调用封装（路径前缀 `/api/v1`） |
| `src/views/ProductsView.vue` | 产品列表与接入方式选择（创建后固定）+ 创建（模板下拉取自 `/thing-model-templates`，按模板 `productParams` 填 `params` JSON）+ 编辑（名称、描述、`params` JSON）+ 删除（确认） |
| `src/views/DevicesView.vue` | 设备树 + 登记（产品和父设备）+ 删除（确认） |
| `src/views/DeviceDetailView.vue` | 设备详情：编辑名称与生命周期状态、删除；按产品物模型快照与 `expandedInstances` 为手工型生成上报表单（多实例项显示 `名称（output:1）`）；展示最新遥测与历史遥测（遥测项下拉、`from`/`to` 本地时间输入默认最近 1 小时、粒度自动/raw/5m/1h/1d、查询按钮，表格按 `t` 毫秒渲染；raw 显示值，聚合显示平均/最小/最大） |
| `src/views/ThingModelsView.vue` | 物模型查看与编辑：按产品选择（`?product=<id>` 指定），展示来源模板、产品参数表、动作卡片表、模块实例规则与 `expandedInstances`、四类功能；用文字徽标 + 蓝/橙颜色区分 `standard`/`custom`，支持模块/功能改名、新增模块与四类功能表单、恢复标准模板 |
| `src/components/` | `DeviceDiagnostics` 展示合成协议和执行计数，`DeviceTimeline` 查询历史和事件，`ModelValueInput` 按模型取值 |
| `eslint.config.js` | ESLint 9 flat config：`@eslint/js` recommended + typescript-eslint recommended + `pluginVue.configs['flat/essential']` |

## 联调与验收

- 角色权限由 `profile.permissions` 给出，设备功能以 `attributes` 接口的 `supported/allowed/reason` 为准。查看产品和设备可用只读身份，服务、主动采集和配置同步用操作员，维护与模拟用管理员。接口校验见[权限清单](http-api.md)。
- 检查执行记录、最新遥测和配置目标时，分别确认请求号、实际观测时间、目标版本与同步状态。模拟 B 取回执行回执后须再采集。示例见[接入练习](device-access.md)。
- 运行 `node --test tests/http.test.mjs` 检查当前会话过期、登录错误和旧请求的迟到响应。窄屏核对 390px 下的读写标识、表格滚动和操作入口。

## 约定

- 身份调用走 `auth.ts`，IoT 调用走 `iotApi`，不散落 `fetch`。
- 产品与物模型一对一：创建时选择内置模板与接入方式，按模板填写产品参数，物模型列链接到 `/thing-models?product=<id>`；设备列表与设备详情的物模型也按 `productId` 跳转。
- 下拉选项带编码避免重名歧义：模板/产品选项文案 `名称（编码）`。
- 数据管理页面按 `ai/conventions.md`「数据管理页面（增删改查完整）」：列表 + 创建 + 编辑 + 删除（二次确认），删除冲突展示后端 `error.message`。
- 设备列表与详情页的状态文案统一：`1` 启用、`2` 停用，其他值显示原值。
- 历史遥测调用 `listTelemetryHistory(id, {moduleInstance, identifier, from, to, interval?})`（响应 `TelemetryHistoryResult`），时间输入转 RFC3339；默认选第一个 `history.mode` 非 0 的遥测项并在时间窗变化时重新查询，跨度和粒度错误以后端 `invalid_request` 为准。
- 遥测上报表单按 `dataType` 选控件并转换：`bool` → 开关；`float/double` 数字输入 `Number()`；`int32/int64/enum/date` 整数输入（`enum` 传枚举整数值、`date` 传毫秒时间戳）；`struct/array` 文本输入 JSON（分别要求对象/数组，提交前 `JSON.parse`）；`text` 文本。前端只做基础语法/非空校验，类型与 `specs` 合法性以后端 `invalid_value` 为准；实例项遍历 `expandedInstances`，多实例项用 `名称（output:1）` 文案并以完整 `moduleInstance` 作为上报与历史筛选键。
- 产品参数在表单中以 JSON 对象文本编辑（默认 `{}`），前端只校验 JSON 对象语法，键/类型/范围合法性以后端 `invalid_request` 为准；模板提示展示所选模板的 `productParams`。
- 物模型页用文字徽标 + 颜色区分来源（标准=蓝、自定义=橙，不只靠颜色）；改名/新增只提交变更操作，标识符（`moduleId`/`identifier`）只读不可改；名称中文必填，英文/泰文留空用中文补齐；`specs` 等 JSON 文本与字段引用只做语法/非空预校验，类型与模型规则由后端校验并显示 `error.message`；新增遥测后设备详情页自动按最新模型渲染上报表单。
- **表格操作列统一样式**：同一 `td` 里有两个及以上可点击元素（链接、按钮）时，必须包在 `.row-actions` 容器内（`style.css` 统一 `display:flex; align-items:center; gap:8px; white-space:nowrap`），不靠手写 margin 或空格分隔；`scripts/check-frontend-rules.py` 会扫描 `frontend/src/**/*.vue` 的 `<td>` 与 `style.css` 校验。
- `vite.config.ts` 代理 `/api` → `http://localhost:8080`，后端端口变动时改这里或设代理目标。
- 构建脚本 `npm run build` 先 `vue-tsc --noEmit` 再 `vite build`，类型不过不出包；`npm run lint` 必须 0 错误（Vue 只启用 essential 防错规则，不开 flat/recommended 的大量排版警告）。
- Docker 部署时 `nginx.conf` 代理 `/api/` 与 `/healthz` 到 `server:8080`，其余路径回退 `index.html`。
