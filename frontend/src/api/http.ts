export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message)
    this.name = 'ApiError'
  }
}

interface ApiErrorBody {
  error?: { code?: string; message?: string }
}

let session = new AbortController()
let token = ''
let onUnauthorized: () => void = () => undefined

export function setApiSession(nextToken: string, unauthorized: () => void) {
  session.abort()
  session = new AbortController()
  token = nextToken
  onUnauthorized = unauthorized
}

export async function apiFetch<T>(url: string, init?: RequestInit, anonymous = false): Promise<T> {
  const requestSession = session
  const headers = new Headers(init?.headers)
  if (init?.body) headers.set('Content-Type', 'application/json')
  if (!anonymous && token) headers.set('Authorization', 'Bearer ' + token)
  const activeToken = token
  const res = await fetch(url, { ...init, headers, cache: 'no-store', signal: anonymous ? init?.signal : requestSession.signal })
  if (!anonymous) requestSession.signal.throwIfAborted()
  if (!res.ok) {
    let body: ApiErrorBody | undefined
    try {
      body = (await res.json()) as ApiErrorBody
    } catch {
      // 非 JSON 错误使用 HTTP 状态文案。
    }
    if (!anonymous) requestSession.signal.throwIfAborted()
    if (res.status === 401 && !anonymous && activeToken) onUnauthorized()
    throw new ApiError(res.status, body?.error?.code ?? '', body?.error?.message ?? ('请求失败（HTTP ' + res.status + '）'))
  }
  const data = res.status === 204 ? undefined : await res.json()
  if (!anonymous) requestSession.signal.throwIfAborted()
  return data as T
}

export function errorText(error: unknown, fallback = '请求失败') {
  return error instanceof Error ? error.message : fallback
}
