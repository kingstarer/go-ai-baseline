import type { Adapter, I18n } from './api/iot'

export function modelLabel(name?: I18n) {
  return name?.['zh-CN'] || name?.en || Object.values(name ?? {})[0] || ''
}

export function adapterLabel(code: string, adapters: Adapter[]) {
  return adapters.find((item) => item.code === code)?.name || code || '未知接入'
}

export function formatTime(value?: string | number) {
  if (value === undefined) return '—'
  const time = new Date(value)
  return Number.isNaN(time.getTime()) ? String(value) : time.toLocaleString('zh-CN', { hour12: false })
}

export function displayValue(value: unknown) {
  if (value === null || value === undefined) return '—'
  if (typeof value === 'boolean') return value ? '是' : '否'
  if (typeof value === 'object') return JSON.stringify(value)
  return String(value)
}

export function lifecycleLabel(state: number) {
  if (state === 1) return '启用'
  if (state === 2) return '停用'
  return String(state)
}

export function onlineLabel(online?: boolean | null) {
  if (online === true) return '在线'
  if (online === false) return '离线'
  return '未知'
}
