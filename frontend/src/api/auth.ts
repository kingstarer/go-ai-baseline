import { readonly, ref } from 'vue'
import { apiFetch, setApiSession } from './http'

interface Profile {
  tenantId: number
  userId: number
  username: string
  permissions: string[]
  roles: string[]
}

interface SessionTicket {
  token: string
  expiresAt: string
}

type Permission = 'iot:read' | 'iot:service:call' | 'iot:write'

const storageKey = 'iot-session'
const profile = ref<Profile | null>(null)
const sessionVersion = ref(0)
const sessionMessage = ref('')
let expiration: number | undefined
let ticket: SessionTicket | null = null

export const currentProfile = readonly(profile)
export const currentSessionVersion = readonly(sessionVersion)
export const currentSessionMessage = readonly(sessionMessage)

export function hasPermission(permission: Permission) {
  return profile.value?.permissions?.includes(permission) ?? false
}

export function roleLabel(role: string) {
  const roles: Record<string, string> = { admin: '租户管理员', operator: '操作员', viewer: '只读用户' }
  return roles[role] ?? role
}

function persist(value: SessionTicket | null) {
  try {
    if (value) sessionStorage.setItem(storageKey, JSON.stringify(value))
    else sessionStorage.removeItem(storageKey)
  } catch {
    // 禁用浏览器存储时仍可使用内存会话。
  }
}

function changeTicket(next: SessionTicket | null, message = '') {
  window.clearTimeout(expiration)
  ticket = next
  profile.value = null
  sessionVersion.value += 1
  sessionMessage.value = message
  persist(next)
  setApiSession(next?.token ?? '', () => changeTicket(null, '会话已过期，请重新登录。'))
  if (next) {
    expiration = window.setTimeout(
      () => changeTicket(null, '会话已过期，请重新登录。'),
      Math.max(0, Date.parse(next.expiresAt) - Date.now()),
    )
  }
}

function storedTicket(): SessionTicket | null {
  try {
    const raw = sessionStorage.getItem(storageKey)
    if (!raw) return null
    const data = JSON.parse(raw) as Partial<SessionTicket> | null
    if (typeof data?.token === 'string' && typeof data.expiresAt === 'string' && Number.isFinite(Date.parse(data.expiresAt))) {
      return { token: data.token, expiresAt: data.expiresAt }
    }
  } catch {
    // 浏览器存储不可用或原会话票据损坏。
  }
  return null
}

export async function restoreSession() {
  if (profile.value) return
  const previous = storedTicket()
  if (!previous) return
  if (Date.parse(previous.expiresAt) <= Date.now()) {
    changeTicket(null, '会话已过期，请重新登录。')
    return
  }
  changeTicket(previous)
  try {
    const result = await apiFetch<{ profile: Profile }>('/api/v1/auth/profile')
    profile.value = result.profile
  } catch {
    if (ticket === previous) changeTicket(null, '暂时无法恢复会话，请重新登录。')
  }
}

export async function login(input: { tenantId: number; username: string; password: string }) {
  const result = await apiFetch<SessionTicket & { profile: Profile }>('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify(input),
  }, true)
  changeTicket({ token: result.token, expiresAt: result.expiresAt })
  profile.value = result.profile
}

export async function logout() {
  const previous = ticket
  try {
    await apiFetch<void>('/api/v1/auth/logout', { method: 'POST' })
    if (ticket === previous) changeTicket(null)
  } catch {
    if (ticket === previous) changeTicket(null, '本机已退出，服务端暂未确认撤销会话。')
  }
}
