import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { ScriptTarget, transpileModule } from 'typescript'

// 使用构建已有的 TypeScript 编译器加载单个无依赖模块。
const source = readFileSync(new URL('../src/api/http.ts', import.meta.url), 'utf8')
const { outputText } = transpileModule(source, { compilerOptions: { target: ScriptTarget.ES2022 } })
const { apiFetch, ApiError, setApiSession } = await import('data:text/javascript,' + encodeURIComponent(outputText))

function mockFetch(context, fetch) {
  const original = globalThis.fetch
  globalThis.fetch = fetch
  context.after(() => { globalThis.fetch = original })
}

test('业务请求携带会话，登录错误保持当前会话', async (context) => {
  const requests = []
  let unauthorized = 0
  const token = randomUUID()
  setApiSession(token, () => { unauthorized += 1 })
  mockFetch(context, async (url, init) => {
    requests.push({ url, headers: init.headers })
    if (url.endsWith('/login')) {
      return Response.json({ error: { code: 'invalid_credentials', message: '登录失败' } }, { status: 401 })
    }
    return Response.json({ devices: [] })
  })
  await assert.rejects(apiFetch('/api/v1/auth/login', { method: 'POST', body: '{}' }, true),
    (error) => error instanceof ApiError && error.status === 401 && error.code === 'invalid_credentials')
  assert.deepEqual(await apiFetch('/api/v1/devices'), { devices: [] })
  assert.equal(requests[0].headers.get('Authorization'), null)
  assert.equal(requests[0].headers.get('Content-Type'), 'application/json')
  assert.equal(requests[1].headers.get('Authorization'), 'Bearer ' + token)
  assert.equal(unauthorized, 0)
})

test('当前会话的 401 触发失效处理', async (context) => {
  let unauthorized = 0
  setApiSession(randomUUID(), () => { unauthorized += 1 })
  mockFetch(context, async () => new Response(null, { status: 401 }))
  await assert.rejects(apiFetch('/api/v1/devices/tree'), { status: 401 })
  assert.equal(unauthorized, 1)
})

test('切换会话后丢弃旧会话的成功响应及 401', async (context) => {
  let invalidated = false
  const resolveResponse = []
  setApiSession(randomUUID(), () => { invalidated = true })
  mockFetch(context, () => new Promise((resolve) => resolveResponse.push(resolve)))
  const earlierData = apiFetch('/api/v1/devices/tree')
  const earlierError = apiFetch('/api/v1/auth/profile')
  setApiSession(randomUUID(), () => { invalidated = true })
  resolveResponse[0](Response.json({ tree: [{ id: 1 }] }))
  resolveResponse[1](Response.json({}, { status: 401 }))
  await Promise.all([
    assert.rejects(earlierData, { name: 'AbortError' }),
    assert.rejects(earlierError, { name: 'AbortError' }),
  ])
  assert.equal(invalidated, false)
})

test('丢弃切换前已开始解析的响应', async (context) => {
  let resolveJSON
  const json = new Promise((resolve) => { resolveJSON = resolve })
  setApiSession(randomUUID(), () => undefined)
  mockFetch(context, async () => ({ ok: true, status: 200, json: () => json }))
  const earlier = apiFetch('/api/v1/devices/tree')
  await Promise.resolve()
  setApiSession(randomUUID(), () => undefined)
  resolveJSON({ tree: [{ id: 1 }] })
  await assert.rejects(earlier, { name: 'AbortError' })
})
