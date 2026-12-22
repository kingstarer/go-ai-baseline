---
name: playwright-shot
description: 用 Playwright 对网页做登录、批量截图（给报告配图、逐页取证、截某功能页面）。触发：要截平台页面、登录后批量截图、给文档配功能截图、复现前端页面状态；也用于排查「Playwright 报证书错误 / 浏览器版本缺失 / 截图截到登录页」这类问题。
---

# Playwright 平台截图

对任意站点做登录与批量截图的固定套路。核心结论：**默认用 Python playwright（headless 脚本），不要一上来用 Playwright MCP**。Python playwright 库可完全控制证书、会话、等待与批量流程；MCP 只适合需要人工看着浏览器交互调试的场景。

## 环境排查

- 先确认 `python -c "import playwright"` 可用；浏览器内核在 `%LOCALAPPDATA%\ms-playwright\`（Windows）。
- Playwright MCP Server 需要的浏览器版本号可能与已装版本不一致（报 `Executable doesn't exist at ...\chromium-xxxx\chrome-win64\chrome.exe`）。**不要急着 `npx playwright install` 重新下载**，可先看已装内核版本，用目录联接复用相邻版本：

  ```
  cmd /c mklink /J "%LOCALAPPDATA%\ms-playwright\chromium-<需要版本>" "%LOCALAPPDATA%\ms-playwright\chromium-<已装版本>"
  ```

  前提是两者目录结构一致（`chrome-win64\chrome.exe`）。
- MCP 对 **IP + 自签名证书** 的站点必报 `net::ERR_CERT_COMMON_NAME_INVALID`（MCP 没有 ignoreHTTPSErrors 参数），此类站点直接用 Python playwright，`new_context(ignore_https_errors=True)` 即可。

## 标准流程

1. **探测页**：先 `goto` 目标页 → 截图 → 用 `eval_on_selector_all('input'/'button', ...)` 抓表单元素，确认登录页的选择器与跳转行为。
2. **登录**：填用户名/密码输入框，点登录按钮；`<账号>`、`<密码>` 等凭据不要写进脚本文件或提交进仓库，用环境变量传入。
3. **多页截图**：优先直接 `goto` 已知路由；每页 `wait_for_timeout` 约 3 秒等 SPA 渲染。
4. **会话复用**：登录后 `ctx.storage_state(path='state.json')` 保存，后续脚本 `new_context(storage_state='state.json')` 免重复登录（登录便宜时也可每脚本重登，更简单可靠）。`state.json` 含凭据，不要入库。
5. **逐张核验**：截图后必须逐张看图，确认不是登录页、空白页或旧皮肤页——「截到登录页」是本套路的最高频事故。

参考骨架（每任务按需改 `PAGES` 清单）：

```python
# -*- coding: utf-8 -*-
import os
import sys
sys.stdout.reconfigure(encoding='utf-8')   # 中文输出必须
from playwright.sync_api import sync_playwright

OUT = os.path.join('temp', '<日期>', '<任务>', 'shots')
os.makedirs(OUT, exist_ok=True)
BASE = os.environ.get('SHOT_BASE_URL', 'https://<站点地址>')

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True)
    ctx = browser.new_context(viewport={'width': 1440, 'height': 900}, ignore_https_errors=True)
    page = ctx.new_page()
    page.goto(BASE + '/login', timeout=60000, wait_until='domcontentloaded')
    page.wait_for_timeout(2500)
    page.fill('input[name=username]', os.environ['SHOT_USER'])
    page.fill('input[name=password]', os.environ['SHOT_PASS'])
    page.click('button:has-text("登录")')
    page.wait_for_timeout(6000)
    if '/login' in page.url:
        raise SystemExit('登录未成功，当前 URL: ' + page.url)
    for name, path in PAGES:          # PAGES 为 [(文件名, 路由)] 清单
        page.goto(BASE + path, wait_until='domcontentloaded')
        page.wait_for_timeout(3500)
        page.screenshot(path=os.path.join(OUT, name + '.png'))
    ctx.storage_state(path=os.path.join(OUT, 'state.json'))
    browser.close()
```

## 坑清单

1. **跳转丢端口**：有的平台登录成功后跳到去掉端口的 URL（如 `:11443` → `:443`，实际打不开）。goto 后检查 `page.url`，丢了端口就补回再 goto。
2. **SPA 菜单不是 a[href]**：`eval_on_selector_all('a[href]')` 抓不到菜单路由（Vue 菜单是 div/span + click）。用 `page.locator('text=菜单名').last.click()` 点击导航，等待约 3.5 秒截图；或先点一次抓 `page.url` 记录真实路由，后续直接 goto。
3. **子系统会话独立**：主站登录后访问 `/xxx/...` 等子系统会跳各自登录页，需单独登录。
4. **页面标题可能带旧名称/旧皮肤**：截图前先看图确认页头文字，带旧名称或旧皮肤的截图不能用于交付文档。
5. **只读纪律**：对生产/交付环境截图，只浏览与导航，不点「保存/删除/确定」类按钮，不下发写指令；打开弹窗可以，落库操作不做。
6. **脚本一律写成 .py 文件执行**：Shell 内联 `python -c` 对中文、正则转义、多层引号极易出错；输出中文前 `sys.stdout.reconfigure(encoding='utf-8')`。
7. **截图统一放 `temp/<日期>/<任务>/shots/`**，按 `序号_页面名.png` 命名，方便与文档图题对应。
8. **wait 宁可偏长**：SPA 首帧常需 2~3 秒，`domcontentloaded` 后固定 `wait_for_timeout(2500~6000)`，比等选择器稳（部分页面无稳定标志元素）。

## 与其他技能的分工

- 截本机屏幕/剪贴板（非网页）用截图类工具或系统快捷键，不用 Playwright。
- 需要已登录态又不想模拟登录时，优先从后端取真实 token 注入或复用已保存的 `storage_state`。
- 截图产物写进 Word 交付文档时配合文档技能流程，统一图片宽度与图题。
