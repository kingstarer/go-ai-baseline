# frontend/：Vue 3 + TypeScript 约定

> 先读仓库根 `AGENTS.md`、`SOUL.md`，再读本文件。

## 技术栈与目录

Vue 3.5 + vue-router 4 + Vite 6 + TypeScript 5.7（strict），无状态管理库与 UI 组件库。

| 路径 | 内容 |
|---|---|
| `src/main.ts` | router 与会话守卫，`/login` 登录，`/`→`/devices`、`/products`、`/devices`、`/devices/:id`、`/thing-models` |
| `src/App.vue` | 顶部导航（设备 / 产品 / 物模型）+ `RouterView` |
| `src/api/http.ts` | `apiFetch<T>`：非 2xx 取后端 `error.message` 抛 Error；204 返回 undefined |
| `src/api/iot.ts` | 接口类型与 `iotApi.*` 调用封装（前缀 `/api/v1`） |
| `src/views/*.vue` | 产品列表（创建/编辑/删除）、设备列表（登记/删除）、设备详情（编辑/删除/模拟上报/最新遥测/按时间范围与粒度查询历史遥测）、物模型查看与编辑（按产品：标准/自定义颜色徽标、改名、新增模块/功能、恢复标准模板） |
| `eslint.config.js` | ESLint 9 flat config（Vue essential + TS recommended） |
| `vite.config.ts` | dev 代理 `/api` → `http://localhost:8080` |

## 命令

Windows 自动化先用 `Get-Command node.exe,npm.cmd` 定位可执行文件，再用 `node.exe -v` 核对版本。需要切换版本时，只在当前 PowerShell 进程把已安装的目标 Node.js 目录放到 `$env:Path` 最前面，复核版本后调用 `npm.cmd`，避免影响其他会话。本机特有的工具限制可写在仓库根目录的 `AGENTS.local.md`。

```bash
cd frontend
npm ci
npm run dev      # http://localhost:5173
npm run lint     # eslint .
node --test tests/http.test.mjs
npm run build    # vue-tsc --noEmit && vite build
```

## 约束

- 登录、会话与权限取自 `src/api/auth.ts`。控制入口按接口故障原因、设备能力和权限展示。分开标识受理、执行和实际回读。手工录入仅供手工型设备使用。

- 所有后端调用走 `src/api/`，页面里不裸写 `fetch`；不要硬编码后端地址（走代理）。
- 改页面后至少跑 `npm run lint` 和 `npm run build`；类型错误会阻止构建。
- 改页面或样式后跑 `python scripts/check-frontend-rules.py`（仓库根）：表格单元格里两个及以上操作必须包在 `.row-actions` 容器（间距在 `style.css` 定义）。
- 数据管理页面（产品、设备等）必须增删改查完整，缺项写原因；见 `ai/conventions.md`「数据管理页面」。
- 新页面延续现有 `<script setup lang="ts">` 写法与 `style.css` 的全局样式，不引入无关依赖。
- 模拟上报控件按 `dataType` 选（`bool` 开关；`float/double` 数字；`int32/int64/enum/date` 整数输入，`date` 为毫秒时间戳；`struct/array` JSON 文本；`text` 文本）；实例项遍历物模型 `expandedInstances`（多实例标注 `名称（output:1）`，以完整 `moduleInstance` 上报与过滤）；产品参数用 JSON 对象文本编辑，前端只校验 JSON 对象/数组语法，类型/范围/长度以后端 `invalid_value` / `invalid_request` 为准。历史遥测按必填时间范围与 `raw/5m/1h/1d`（可自动）查询，展示后端返回的 `interval` 与 `points`。
- 物模型页用文字徽标 + 颜色区分 `origin`（标准=蓝、自定义=橙，不只靠颜色）；改名/新增只通过接口提交，标识符不可改；表单中文名称必填，英文/泰文留空时自动用中文补齐。
- 更多细节见 `ai/knowledge/frontend.md`；Vue / TypeScript 技能在 `ai/skills/`（工具目录通过指针加载）。
