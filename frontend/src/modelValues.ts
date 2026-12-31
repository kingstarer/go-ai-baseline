import type { EnumValue, I18n, Specs } from './api/iot'
import { modelLabel } from './presentation'

export interface ValueField {
  dataType: string
  name: I18n
  unit?: string
  specs?: Specs
  options?: EnumValue[]
}

export type ValueDraft = number | boolean | string

export function valueDraft(value: unknown): ValueDraft {
  if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') return value
  if (value !== undefined && value !== null) return JSON.stringify(value)
  return ''
}

export function parseValue(raw: ValueDraft | undefined, field: ValueField, required: boolean): unknown {
  const name = modelLabel(field.name)
  if (raw === undefined || raw === '') {
    if (required) throw new Error('请填写' + name)
    return undefined
  }
  switch (field.dataType) {
    case 'bool':
      return raw === true || raw === 'true'
    case 'text':
      return String(raw)
    case 'struct':
    case 'array': {
      let value: unknown
      try {
        value = JSON.parse(String(raw))
      } catch {
        throw new Error(name + '需要填写合法 JSON')
      }
      if (field.dataType === 'array' ? !Array.isArray(value) : value === null || typeof value !== 'object' || Array.isArray(value)) {
        throw new Error(name + (field.dataType === 'array' ? '需要填写 JSON 数组' : '需要填写 JSON 对象'))
      }
      return value
    }
    case 'float':
    case 'double':
    case 'int32':
    case 'int64':
    case 'enum':
    case 'date': {
      const value = Number(raw)
      if (!Number.isFinite(value)) throw new Error(name + '需要填写数字')
      if (field.dataType !== 'float' && field.dataType !== 'double' && !Number.isSafeInteger(value)) {
        throw new Error(name + '需要填写可精确表示的整数')
      }
      return value
    }
    default:
      return String(raw)
  }
}
